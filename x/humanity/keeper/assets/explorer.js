const PS = '/api'; // proof calls proxied via /api/prove on this node (avoids browser CORS)
// CHAIN-ID-BEGIN -- die EVM-Chain-ID ist NICHT fest. Die Kette wechselt zu
// einem Stichtag von 1926 auf 19260930 (docs/CHAIN_ID_WECHSEL.md). Signiert
// und ins Wallet eingetragen wird nur die ID, die dieser Knoten live meldet
// (/api/status chain_evm_id UND /rpc eth_chainId, beide gleich) -- und nur
// 1926 oder 19260930. Unerreichbar, unbekannt, uneinig: nichts signieren.
// Eingefroren bleibt die 1926 in der Netzkennung aequitas-1926-<genesis>
// (V8-Block unten). Getestet in test/Explorer_registerV8.ts.
const AEQ_CHAIN_IDS = [1926, 19260930];
const AEQ_UHR_TOLERANZ_S = 300; // Spielraum der Geraeteuhr gegen den Stichtag
const AEQ_FRIST_MS = 15000;     // Zeitgrenze je Abfrage, samt Lesen der Antwort

// Prueft chain_evm_id/chain_id_wechsel_ab aus /api/status und das Ergebnis
// von eth_chainId, dazu gegen die Uhr des Geraets: 1926 nicht mehr ab
// Stichtag + 300 s, 19260930 nicht vor Stichtag - 300 s (veraltete oder
// gefaelschte Meldung). Gibt die ID oder null.
function aeqChainIdPruefen(status, rpcErgebnis, jetztS) {
  const jetzt = jetztS === undefined ? Math.floor(Date.now() / 1000) : jetztS;
  if (!status || typeof status !== 'object') return null;
  const id = status.chain_evm_id;
  const ab = status.chain_id_wechsel_ab === undefined || status.chain_id_wechsel_ab === null ? 0 : status.chain_id_wechsel_ab;
  if (!AEQ_CHAIN_IDS.includes(id)) return null;
  if (!Number.isSafeInteger(ab) || ab < 0) return null;
  if (id === 19260930 && ab === 0) return null; // neue ID ohne Stichtag: widerspruechlich
  if (typeof rpcErgebnis !== 'string' || rpcErgebnis.toLowerCase() !== aeqChainHex(id)) return null;
  if (!Number.isFinite(jetzt)) return null;
  if (id === 1926 && ab > 0 && jetzt >= ab + AEQ_UHR_TOLERANZ_S) return null;
  if (id === 19260930 && jetzt < ab - AEQ_UHR_TOLERANZ_S) return null;
  return id;
}

// fetch + JSON mit Zeitgrenze (AbortController), die auch das Lesen gilt.
async function aeqHoleJson(url, init) {
  const ctrl = new AbortController();
  const t = setTimeout(function() { ctrl.abort(); }, AEQ_FRIST_MS);
  try {
    const r = await fetch(url, Object.assign({}, init || {}, { signal: ctrl.signal }));
    if (!r.ok) return null;
    const text = await r.text();
    if (text.length > 65536) return null;
    return JSON.parse(text);
  } finally {
    clearTimeout(t);
  }
}

function aeqChainHex(id) {
  if (!AEQ_CHAIN_IDS.includes(id)) throw new Error('chain id not in the Aequitas network');
  return '0x' + id.toString(16);
}

const AEQ_NICHT_BESTAETIGT = 'Aequitas network not confirmed (chain ID from the node missing or unknown) — nothing was signed. Please try again.';

async function aeqChainId() {
  let st = null, rpc = null;
  try {
    [st, rpc] = await Promise.all([
      aeqHoleJson('/api/status'),
      aeqHoleJson('/rpc', { method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'eth_chainId', params: [] }) }),
    ]);
  } catch (e) { /* unten: fail-closed */ }
  const id = aeqChainIdPruefen(st, rpc && rpc.result);
  if (id === null) throw new Error(AEQ_NICHT_BESTAETIGT);
  return id;
}
// CHAIN-ID-END
const V7_CONTRACT = '0x20D271028f32577FCd07b4583A8e0E4eBBdB4F78';
const WC_PROJECT_ID = '32365adb6cf733a385948841ad399cf9';
let waddr = '', proofData = null, curLang = 'en';
let knownHuman = false; // die verbundene Wallet ist laut /api/balance ein Mensch
let wcProvider = null; // WalletConnect EthereumProvider instance, once connected via connectWalletConnect()

// The EIP-1193 provider actually in use for signing — WalletConnect if that's
// how the user connected, otherwise the injected MetaMask provider. Both
// expose the same request()/on() surface, so call sites don't need to care
// which one they're talking to.
function activeProvider() { return wcProvider || window.ethereum; }

const T = {
en:{
  'g-full-guide':'📘 Full guide (GitHub, in German)',
  'g-need-t':'What you need',
  'g-ssh-t':'Step 1 — Connect to your server',
  'g-ssh-d':'Rent a server with Ubuntu 22.04 or 24.04 at any provider; the IP address and the password arrive by e-mail. On Windows open “PowerShell”, on a Mac “Terminal”, type the line below with your server\'s IP address and enter the password. Nothing appears while you type the password — that is normal.',
  'g-paste-t':'Step 2 — Paste three lines',
  'g-check-t':'Is it running?',
  'g-update-t':'Updating',
  'g-safe-t':'Back up one file',
  'g-help-t':'If something goes wrong',
  'ng-kopf':'One command · no crypto knowledge needed · about 20 minutes, most of it waiting',
  'ng-need-d':'<strong style="color:var(--text)">A rented Linux server (VPS)</strong> with Ubuntu 22.04 or 24.04, a public IPv4 address and ports 8080 and 4001 open. <strong style="color:var(--text)">Minimum hardware, no exceptions:</strong> 4 CPU cores of a current generation, 8 GB RAM, 40 GB of free space on an NVMe SSD. That costs about 10–15 € a month at most providers. <strong style="color:var(--text)">The Aequitas app</strong> on your phone, with your registration done. That is all: no domain, no MetaMask, no private key to copy. Your wallet, its word list and its private key never go on the server, only its address does.<br><br><strong style="color:var(--text)">Hardware that is too weak is rejected automatically.</strong> This happens at three points, without any person deciding: (1) Before installing, the script checks cores, memory and free space and stops if any is below the minimum. (2) After starting, the node measures itself. It needs at least 20,000 signature checks per second and at most 5 ms per database commit, otherwise the script stops it. (3) When the node signs up, the network measures the server once more with its own computing test. A server that fails is rejected as a validator, and the node is stopped. The reason: a validator that is too slow holds up every block for everyone.',
  'ng-s2-d':'Copy the three lines, paste them into the window and press Enter. The first installs Docker, the second fetches Aequitas, the third sets everything up. The script asks for <strong style="color:var(--text)">your wallet address</strong> from the app (under “Receive”, starts with 0x) and lets you confirm the server\'s IP address. It then shows the list of block producers it read from the network. Compare it with the field <code style="color:var(--teal)">produzenten</code> at <code style="color:var(--teal)">aequitas.digital/api/status</code> and confirm with y. After that it builds and starts the node by itself; the first time takes about 10 minutes.',
  'ng-s3-t':'Step 3 — Confirm in the app',
  'ng-s3-d':'At the end a six-digit check number appears in the window. In the app open the <strong style="color:var(--text)">Node</strong> tab: the request of your server appears there with a number. Only if it matches exactly, tap <strong style="color:var(--text)">Confirm</strong>. Your wallet asks for up to two signatures — one binds the node to you, the other enters it into the validator register on the chain. Both cost nothing and move no money. The app checks that the request was made for your wallet and that the node really holds the key it shows — a foreign or altered request is refused before you sign. The script notices the confirmation by itself and restarts the node. Nothing to copy, nothing to type.',
  'ng-s4-t':'Step 4 — Admission as a block producer',
  'ng-s4-d':'Your node now runs as a full observer: it keeps the whole chain and checks every block itself. Block producers are still admitted by the operator by hand — as long as not every node recomputes every value of a block itself, a malicious producer could otherwise create money. Send your node\'s signing address (the script shows it) to the Telegram group linked on the front page. Once that check is complete, admission falls away and every registered human with a node becomes a producer automatically.',
  'ng-check-d':'Both numbers should be the same, give or take a few blocks. To watch the log: <code style="color:var(--teal)">docker compose logs -f node</code> — Ctrl+C only closes the view, the node keeps running.',
  'ng-update-d':'The node comes back by itself after a restart and catches up on what it missed.',
  'ng-safe-d':'The file .env holds your node\'s keys. Copy it to your own computer (the line below, run there). If it is lost, the node gets a new identity: bind it again and be admitted again. Moving to a new server? Take the old .env along and everything stays as it was.',
  'ng-help-d':'<strong style="color:var(--text)">“not a registered human”</strong> — register in the app first. <strong style="color:var(--text)">“No confirmation from the app”</strong> — run <code style="color:var(--teal)">bash einrichten.sh</code> again and confirm again in the app under Node. <strong style="color:var(--text)">App: “made for a different wallet”</strong> — you entered another address during setup; set up again with the address shown in the app. <strong style="color:var(--text)">Height falls behind</strong> — open ports 8080 and 4001 in your provider\'s firewall. Still stuck? Ask in the Telegram group — never send a private key or the .env file.',
  'vg-kopf':'One command · one question · about 20 minutes, most of it the download',
  'vg-need-d':'<strong style="color:var(--text)">A rented Linux server (VPS)</strong> with Ubuntu 22.04 or 24.04, a public IPv4 address and ports 80 and 443 open. <strong style="color:var(--text)">Minimum hardware:</strong> 2 CPU cores, 4 GB RAM, 40 GB of free space on an SSD. The program with its face models alone is about 5 GB. <strong style="color:var(--text)">Hardware that is too weak is rejected automatically:</strong> before installing, the script checks cores, memory and space and stops if any is below the minimum. A comparison service that is too slow would keep every registration waiting. <strong style="color:var(--text)">No domain of your own:</strong> the script uses the address https://&lt;your-IP-with-dashes&gt;.sslip.io, and the server fetches its HTTPS certificate itself. <strong style="color:var(--text)">Registered in the Aequitas app.</strong> Only your wallet\'s address goes on the server. A verifier and a validator can share one server; it should then have at least 10 cores, 20 GB RAM and 100 GB SSD.',
  'vg-s2-d':'Copy the three lines, paste them into the window and press Enter. The script asks for one thing: <strong style="color:var(--text)">your wallet address</strong> from the app (under “Receive”, starts with 0x). It generates <strong style="color:var(--text)">all keys on your own server</strong> — never take keys from anyone else, not even from us: two verifiers with the same secret count as one. It fetches the list of recognised coordinators from the network, downloads the program (about 5 GB the first time), starts it and sets up HTTPS.',
  'vg-s3-t':'Step 3 — Approve the key and apply as verifier (in the app)',
  'vg-s3-d':'At the end the script shows your verifier\'s address. Open the app: <strong style="color:var(--text)">Node tab → “Verifier” card → “Approve key”</strong>, enter your verifier\'s address (https://…), tap “Fetch proof”, then approve with your wallet. Then open the <strong style="color:var(--text)">verifier register</strong> and tap “Apply”. As soon as two thirds of the verifiers agree, you are admitted — from then on your verifier announces itself to the network and is used automatically. Nobody has to enter anything by hand. If your server goes down, it stops being used by itself after 30 minutes.',
  'vg-check-d':'<code style="color:var(--teal)">"status":"ok"</code> and <code style="color:var(--teal)">"sketch_seed_configured":true</code> mean: running, with your own projection. To watch the log: <code style="color:var(--teal)">docker compose logs -f verifier</code>.',
  'vg-update-d':'The program version is fixed in the script, so every verifier checks the same way; a new version comes with the repository.',
  'vg-safe-d':'The file .env holds your verifier\'s keys. Copy it to your own computer (the line below, run there). If it is lost, your verifier is a new one: new keys, new admission. The script starts in <strong style="color:var(--text)">test mode</strong> (ALLOW_REAL_BIOMETRIC_DATA=false), like every verifier today; real operation needs a separate decision and legal clearance.',
  'vg-help-d':'<strong style="color:var(--text)">“This server is too weak”</strong>: it is below the minimum hardware above. Use a bigger server. <strong style="color:var(--text)">“image not available”</strong>: the download was interrupted, or GitHub was briefly unreachable. Run <code style="color:var(--teal)">bash einrichten.sh</code> again. <strong style="color:var(--text)">“Port 80 is in use”</strong>: a web server is already running there. Use a separate server. <strong style="color:var(--text)">“HTTPS not reachable yet”</strong>: open ports 80 and 443 in your provider\'s firewall, then run <code style="color:var(--teal)">bash einrichten.sh</code> again. <strong style="color:var(--text)">“coordinator list unreadable”</strong>: the network was briefly unreachable. Try again later. Never send a private key or the .env file to anyone.',
  'ubi-src-exit':'Exit levy','ubi-src-exit-d':'2% when AEQ is exchanged into a stable coin. What you paid in yourself goes back free; people also exchange 3,000 AEQ a month free. 100% goes to UBI. From 26 Sep 2026.',  'ubi-src-tx':'Transfer fees','ubi-src-tx-d':'Every AEQ transfer pays 0.1% on top. People spend their first 1,000 AEQ a month free; businesses pay nothing on wages. The full fee goes here.','pool-badge-v':'40% of swap fees','pool-badge-l':'30% of swap fees','pool-badge-u':'all redistribution','pool-next':'⏰ Next:','treasury-retired':'The former treasury is retired since 24 Sep 2026: it receives nothing and nobody can pay out of it. Remaining balance:','x-flow-1':'● Transfer fee → 100% UBI','x-flow-2':'● Idle money, exit, cap → 100% UBI','x-flow-3':'● Swap fee → 30% UBI','x-flow-4':'40% validators · 30% LP',
  'x-consensus-ghostdag-knightdag':'◆ Consensus: GHOSTDAG + KNIGHTDAG',
  'x-contract-code':'Contract Code',
  
  'x-network-consensus':'→ Network / Consensus',
  'x-node-decentralization-roadmap':'Node Decentralization Roadmap',
  'x-open-source-chain-logic':'Open Source Chain Logic',
  'x-phase-0-now':'Phase 0 (now):',
  'x-phase-1-100-humans':'Phase 1 (100+ humans):',
  'x-phase-2-10-000-humans':'Phase 2 (10,000+ humans):',
  'x-phase-3-1m-humans-gini':'Phase 3 (1M+ humans and Gini below 0.30):',
  'nr-intro':'Since the restart on 30 September 2026 one validator produces the blocks; the second is paused for now. Only registered humans can run validator nodes — this is a security requirement. The steps below are goals tied to the protocol phases: the protocol sets the phase automatically, but it does not yet enforce a minimum number of nodes.',
  'nr-0':'One server produces the blocks, with its own database and its own proof server; the second is paused for now. Trust established through code transparency. Any registered human can run a node that checks every block itself — one command, no stake. New block producers are admitted by hand until every node recomputes every value itself.',
  'nr-1':'More independent node operators; each earns a share of the validator pool (40% of swap fees).',
  'nr-2':'Goal: at least 10 independent node operators.',
  'nr-3':'Goal: a fully decentralized BlockDAG — no single operator can censor or halt the chain.',
  'nr-outro':'The step-by-step guide is under Network → Run a Node: one command on a rented server, then confirm once in the app. Block producers earn from the validator pool — the more nodes, the more resilient the network.',
  'x-protocol-mechanisms':'Protocol Mechanisms',
  'x-what-happens-to-aeq-when':'What happens to AEQ when people die or become permanently incapacitated? In Bitcoin and most cryptocurrencies, lost wallets mean permanently lost supply — millions of BTC are estimated to be inaccessible forever. Aequitas solves this through a multi-stage inactivity recovery system: if a wallet shows no activity for an extended period, its balance is gradually returned to the community through the UBI pool, ensuring the total effective supply remains meaningful.',
  'x-what-if-someone-is-hospitalized':'What if someone is hospitalized, incarcerated, or otherwise unable to access their device for months? The Guardian system allows a trusted person — another verified human — to confirm that the wallet owner is still alive, preventing their AEQ from being moved to escrow. The Guardian has strictly zero financial access: they can only call a single function that resets the inactivity clock. They cannot move, spend, or access any funds under any circumstances.',
  'bv-desc':'A validator secures that the <strong style="color:var(--text)">numbers add up</strong>. It does not secure the one thing everything else rests on: that <strong style="color:var(--text)">nobody registers twice</strong>. Without that, “one human, one income” is only a slogan — the ledger would be perfectly correct and completely worthless. Today that promise rests on very few machines, and every one you add makes it harder to break. The two roles that carry it — the <strong style="color:var(--text)">verifier</strong> that decides whether a face is already enrolled, and the <strong style="color:var(--text)">coordinator</strong> that collects those decisions — are separate jobs. The coordinators are run by the network operator today; this guide sets up a verifier, with one command.',
  'bv-honest-d':'This part is in beta and the limits are real. The joint comparison consumes one-time cryptographic material, and one delivery currently covers a few dozen registrations before more is needed — so the confidential path proves itself at small scale first, not at millions. The work also grows with the number of people enrolled. We publish these numbers rather than round them off: a system that asks for your face has no business being vague about what it can and cannot do yet.',
  'bv-honest-t':'Where this stands today — plainly',
  'bv-status-d':'Anyone registered can set up a verifier today with the command below; it generates all keys on your own server. New verifiers are admitted into the check <strong style="color:var(--text)">by the operator, by hand</strong> (audit finding K2, 30 Sep 2026): if every self-registered key counted at once, one person with enough keys could form a whole quorum alone. The operator checks that a registered human stands behind each verifier and that this human runs only one. Until admitted, your verifier runs but receives no requests.',
  'bv-status-t':'Status: open — one command, admission by the operator',
  'bv-title':'Running a Validator Is Not Enough — and Here Is Why',
  'bv-what-d':'A face is never sent to you as a picture: the image is discarded after checking, and your machine stores only a 64-byte sketch of it (512 yes/no values) — enough to recognise a returning person, not enough to rebuild a face. A split-share mode exists in which your machine would hold only one additive share of that sketch — indistinguishable from noise on its own, compared jointly with your committee so that none of you learns more than the answer. It is built and tested but <strong style="color:var(--text)">not active yet</strong>, because its threshold has never been calibrated. Until it is, each verifier holds the whole sketch, and we would rather say so than imply a protection you are not yet giving.',
  'bv-what-t':'What you would hold — and what you would never see',
  'bv-why-d':'A registration is accepted only once <strong style="color:var(--text)">several different verifiers</strong> have attested it. One stolen key is not enough — an attacker needs a whole committee. And because <strong style="color:var(--neon)">one human may hold exactly one validator key</strong>, buying a committee means being that many people. With 100 verifiers, an attacker controlling 10 of them has under a 1-in-1,000 chance of owning a full committee of three. Every person who joins makes that number smaller. This is the one place where the count of participants <em>is</em> the security. <strong style="color:var(--text)">This arithmetic assumes one human per verifier key.</strong> For block production the chain enforces that; for verifier keys the operator checks it at admission; the chain does not yet. Until it does, the number above is an upper bound on the security, not a measurement of it.',
  'bv-why-t':'Why every additional verifier makes the network harder to corrupt',
  'x-0-1-split-40-30':'0.1% · split 40/30/30',
  'x-0-8211-100-humans-sliding':'0 &#8211; 100 humans. Sliding wealth cap 5x &#8594; 25x. Foundation building.',
  'x-0-8211-2-years':'0 &#8211; 2 years',
  'x-0-perfect-equality':'0 = perfect equality',
  'x-1-000-aeq-minted':'+1,000 AEQ minted',
  'x-1-000-aeq-per-human':'1,000 AEQ per human',
  'x-10-000-8211-1m-humans':'10,000 &#8211; 1M humans. Goal: at least 10 independent node operators.',
  'x-100-8211-10-000-humans':'100 &#8211; 10,000 humans. Cap 25×. Goal: more independent node operators.',
  'x-100-maximum-concentration':'100 = maximum concentration',
  'x-1m-humans-global-ubi-at':'1M+ humans and a Gini below 0.30 — both must hold. Global basic income at scale.',
  
  
  
  'x-active-validators':'Active Validators',
  'x-add-aequitas-chain-to-metamask':'Add Aequitas Chain to MetaMask to view your AEQ balance, send transactions, and interact with the V8 contract directly from your browser or mobile wallet.',
  'x-admin-keys-or-governance-votes':'admin keys or governance votes',
  'x-aeq-activity':'AEQ ACTIVITY',
  'x-aeq-reserve-tusd-reserve-k':'AEQ_reserve × tUSD_reserve = k (constant)',
  'x-aequitas-blockdag-nothing-wasted':'Aequitas BlockDAG — nothing wasted',
  'x-aequitas-chain':'Aequitas Chain',
  'x-aequitas-chain-blockdag':'Aequitas Chain (BlockDAG)',
  'x-aequitas-implements-this-mathematically-ever':'Aequitas implements this mathematically. Every verified human receives exactly 1,000 AEQ — billionaire or subsistence farmer, no exceptions. Fixed rules — the idle-money levy, the wealth cap and the daily basic income — keep inequality from accumulating indefinitely. The Gini coefficient is computed from the live balances and can be checked by anyone.',
  'x-aequitas-index-g-100':'Aequitas Index = G × 100',
  'x-aequitas-now':'Aequitas Now',
  'x-aequitas-proof-of-humanity-chain':'Aequitas — Proof of Humanity Chain',
  'x-android-apk-direct-download':'Android APK · direct download',
  'x-architecture':'Architecture',
  'x-automatic-on-chain':'automatic on-chain',
  'x-bitcoin-gini':'Bitcoin Gini',
  'x-blockdag-directed-acyclic-graph':'BlockDAG (Directed Acyclic Graph)',
  
  'x-blockdag-proof-of-humanity':'BlockDAG + Proof of Humanity',
  'x-blue-score':'"blue score"',
  'x-both-blocks-are-kept-ghostdag':'Both blocks are kept — GHOSTDAG merges the concurrent one in and still counts it toward the canonical order.',
  'x-canonical-winner':'canonical winner',
  'x-comparable-to-the-usa-0':'Comparable to the USA (~0.41) or France (~0.32). Within the range of most developed economies.',
  'x-confirm-ward-is-alive':'✓ CONFIRM WARD IS ALIVE',
  'x-core-technology':'Core Technology',
  'x-daily-ubi-returns-to-all':'daily UBI returns to all verified humans',
  'x-demurrage-0-5-mo':'Idle-money levy (0.5–1%/mo)',
  
  'x-diagonal-line-perfect-equality':'diagonal line = perfect equality',
  'x-disconnect-wallet':'⊘ DISCONNECT WALLET',
  'x-distinct-proposers-recent-blocks':'Distinct proposers, recent blocks',
  'x-distribution':'📈 Distribution',
  'x-elliptic-curve':'Elliptic Curve',
  'x-entire-distribution':'entire distribution',
  'x-evm-compatible':'EVM Compatible',
  'x-fill-ghostdag-verdict-thin-ring':'Fill = GHOSTDAG verdict · thin ring = proposer · one column per height. Hover any block for details.',
  'co-power-t':'What a coordinator can do — and what it cannot',
  'co-power-d':'It <strong style="color:var(--text)">cannot invent a human</strong>. No bio_hash exists until several different verifiers have attested it, and a coordinator holds none of their keys. What it can do is bind an <strong style="color:var(--text)">existing</strong> bio_hash to a wallet — so a dishonest one could redirect an allocation to an address of its choosing. That is a real power, it grows with every coordinator added, and anyone weighing whether to trust one should know the difference.',
  'x-ghostdag-2018-one-true-order':'GHOSTDAG (2018) — one true order out of a tangled graph',
  'x-ghostdag-knightdag':'GHOSTDAG + KnightDAG',
  'x-gini-coefficient':'Gini coefficient',
  'x-gini-coefficient-0-1':'Gini coefficient (0–1)',
  'x-gini-index-history':'Gini Index History',
  'x-gini-target-scandinavian-level':'Gini target (Scandinavian level)',
  'x-github-open-source':'GitHub — Open Source',
  'x-go-1-24-chain-node':'Go 1.24 (chain) · Node.js (proof server)',
  'x-groth16-bn128':'Groth16 / BN128',
  'x-groth16-snarkjs-circom':'Groth16 / snarkjs / circom',
  'x-groth16-zkp-zero-knowledge':'Groth16 ZKP (Zero-Knowledge)',
  'x-guardian-system-8212-human-failsafe':'Guardian System &#8212; Human Failsafe for Lost Wallets',
  'x-hash-wallet':'Hash / Wallet',
  'x-healthier-than-most-nations-on':'Healthier than most nations on Earth. Comparable to Scandinavia (~0.27) and Germany (~0.31).',
  'x-higher-than-most-european-nations':'Higher than most European nations — comparable to Brazil (~0.53). The rules do not change with the index; the idle-money levy and the wealth cap work continuously.',
  'x-honest-limitation':'Honest limitation:',
  'x-why-sybil-resistance':'Why Sybil resistance?','x-how-it-works':'How It Works',
  'x-how-to-read-this-chart':'How to read this chart:',
  'x-https-aequitas-digital-rpc':'https://aequitas.digital/rpc',
  'x-humans-could-register':'humans could register',
  'x-imagine-a-world-where-every':'"Imagine a world where every person on Earth &#8212; regardless of where they were born, what language they speak, or how much money their parents had &#8212; receives a guaranteed daily income simply for being human. Not as charity. As a mathematical right, enforced by code that no government or corporation can override."',
  'x-inactive-escrow':'Inactive escrow',
  'x-inactivity-timeline':'Inactivity Timeline',
  'x-ip4-84-247-160-213':'/ip4/84.247.160.213/tcp/4001/p2p/12D3KooWFQyUpthkkVAii4ayMX4wpFGjDaGJxkNQXRBrmC2kx1gc',
  'x-bio-hash-random':'random value, issued after the face check (not derived from the face)',
  'x-key-protections':'Key protections:',
  'x-knightdag-2026-aequitas-s-own':'◆ KNIGHTDAG (2026) — Aequitas\'s own upgrade beyond fixed-K GHOSTDAG',
  'x-knightdag-secured':'· KnightDAG-secured',
  'x-libp2p-bootstrap-addresses':'LIBP2P BOOTSTRAP ADDRESSES',
  'x-libp2p-go-implementation':'libp2p (Go implementation)',
  'x-like-scandinavia-0-27':'Like Scandinavia (~0.27)',
  'x-liquidity-pool-30':'Liquidity Pool (30%)',
  'x-loading-blocks':'Loading blocks...',
  'x-seite-neueste':"Newest",
  'x-seite-neuer':"← Newer",
  'x-seite-aelter':"Older →",
  'x-seite-gehe':"Go to height",
  'x-pq-stempel':'Quantum-safe stamp: the producer also signed this block with ML-DSA-65 (every 60th block). Every node checks it.',
  'x-qg-titel':"Decentralized quantum money",
  'x-qg-k-status':"Status",
  'x-qg-k-saetze':"Parameter sets (enabled by ⅔ of verifiers)",
  'x-qg-k-noten':"Registered quantum notes",
  'x-qg-k-gedeckt':"Backing in the pool",
  'x-qg-k-topf':"Pool address (no key exists)",
  'x-qg-hinweis':"Anyone can mint a quantum note; the chain registers it once, with backing in AEQ, and every recipient checks it themselves. A parameter set is enabled by ⅔ of the verifiers — and only once quantum hardware holds a note longer than a payment takes. On today's real chips a note lives about 20 µs. Until then Aequitas protects itself with post-quantum signatures.",
  'x-qg-aktiv':"active on the main network",
  'x-qg-ab':"active on the main network from",
  'x-qg-wartet':"No parameter set enabled yet – notes can only be registered after that",
  'x-loading-topology':'Loading topology…',
  'x-loading-transactions':'Loading transactions...',
  'x-lorenz-curve':'Lorenz Curve',
  'x-lorenz-curve-aeq-distribution-across':'Lorenz Curve — AEQ Distribution Across Humans',
  
  'x-metamask-mobile-if-aeq-balance':'📱 MetaMask Mobile: if AEQ balance shows 0 after registration, go to Settings → Networks → delete Aequitas Chain → re-add via this website',
  'x-metamask-mobile-if-aeq-shows':'📱 MetaMask Mobile: if AEQ shows 0 after adding, delete the network and re-add it using the button above.',
  'x-money-exists-because-people-exist':'Money exists because people exist. Therefore every person should have an equal share of money simply by virtue of being human.',
  'x-money-exists-because-people-exist-2':'"Money exists because people exist. Nothing more, nothing less."',
  'x-most-unequal-currency-ever':'Most unequal currency ever',
  'x-multi-validator-network':'Multi-validator network',
  'x-n-lt-10-not-yet':'⚠ N&lt;10: not yet significant',
  'x-no-snapshots-yet-first-one':'No snapshots yet — first one saved after the next UBI distribution.',
  'x-no-stake-blockchain':'No-Stake Blockchain',
  'x-one-human-one-wallet-1':'One Human = One Wallet = 1,000 AEQ',
  'x-p2p-protocol':'P2P Protocol',
  'x-paid-out-daily':'paid out daily',
  'x-permanent-on-chain':'Permanent · On-chain',
  'x-phase-roadmap-8212-the-path':'Phase Roadmap &#8212; The Path to Global Scale',
  'x-phase-transitions-are-automatic-8212':'The protocol sets the phase automatically — phases 0 to 2 by the number of humans, phase 3 only when there are 1 million humans and the Gini is below 0.30. No governance vote, no admin key. The phase is a status: the wealth cap and the idle-money levy do not depend on it, and the node goals are not enforced by code yet.',
  'x-postgresql-persistent':'PostgreSQL (persistent)',
  'x-protocol-v7':'📜 Protocol V8',
  'x-provide-aeq-tusd-liquidity-to':'Provide AEQ / tUSD liquidity to earn 30% of all swap fees, distributed daily.',
  'x-recorded-after-each-ubi-distribution':'Recorded after each UBI distribution. Shows how equality evolves as the network grows. Lower is better — target is Gini below 0.30.',
  'x-redistribution':'REDISTRIBUTION',
  'x-run-a-node':'⚙️ Run a Node',
  'x-run-a-verifier':'⚙️ Run a Verifier',
  'x-set-guardian':'🛡 SET GUARDIAN',
  'x-swap-fees-0-1':'Transfer & swap fees (0.1%)',
  'x-sybil-resistance-8212-current-state':'Sybil Resistance &#8212; Current State, Honestly',
  'x-the-4-redistribution-mechanisms':'The 3 redistribution pools',
  'x-the-core-innovation':'The Core Innovation',
  'x-the-matching-threshold-has-not':'The matching threshold has not yet been calibrated against real captures',
  'x-the-vision-8212-a-global':'The Vision &#8212; A Global Basic Income Protocol',
  'x-the-year-is-2009-satoshi':'The year is 2009. Satoshi Nakamoto releases Bitcoin. For the first time, value can transfer between any two people without a bank. A genuine revolution. But something goes wrong almost immediately.',
  'x-this-is-not-a-0815':'This is not a 0815 blockchain with one block at a time. Aequitas runs a real BlockDAG, ordered by GHOSTDAG — and since 2026, secured by KnightDAG, Aequitas\'s own adaptive evolution of it. This is the mechanism every balance, every UBI payout, and every wealth-cap enforcement ultimately depends on for a single, agreed-upon history.',
  
  'x-traditional-blockchain-wasted-work':'Traditional blockchain — wasted work',
  'x-trusted-verified-human':'trusted verified human',
  'x-two-validators-produce-at-once':'Two validators produce at once → one wins, one is discarded — wasted work, and it caps how fast the network can safely go.',
  'x-ubi-pool-20':'UBI Pool',
  'x-validators-pool-40':'Validators Pool (40%)',
  'x-view-source-on-github':'🐙 View Source on GitHub',
  'x-wealth-cap-multiplier-bootstrap-slider':'Wealth Cap Multiplier — Bootstrap Slider',
  'x-wealth-cap-overflow':'Wealth cap overflow',
  'x-wealth-distribution-analysis':'Wealth Distribution Analysis',
  'x-what-happens-when-someone-is':'What happens when someone is hospitalized, incarcerated, or dies? In most crypto systems, lost wallets mean lost coins forever. Aequitas has a three-layer inactivity recovery system.',
  'x-what-is-a-guardian':'What is a Guardian?',
  'x-what-is-and-is-not':'What is and is not private:',
  'x-what-would-a-cryptocurrency-look':'"What would a cryptocurrency look like if designed from first principles to be fair to every human being?"',
  'x-why-a-normal-blockchain-isn':'Why a normal blockchain isn\'t enough',
  'x-worse-than-any-country-on':'Worse than any country on Earth (South Africa record: ~0.63). Approaching Bitcoin (~0.85). With few registered humans this happens quickly; the rules stay the same.',
  'x-year-2-180d':'Year 2 +180d',
  'x-zk-device-key-proof':'ZK Device-Key Proof',
  'swap-price-flat':'No trades in this period — the price has not moved. The chart is working; the market is quiet.',
  'logo-sub':'PROOF OF HUMANITY','phase0-badge':'Beta · face check','nav-register':'Register','foot-launched':'Restarted at zero on 15 Nov 2026','foot-phase':'Beta','foot-quote':'Money exists because people exist. Nothing more, nothing less.',
  'nav-home':'Home','nav-why':'Why Aequitas','nav-biz':'For businesses','nav-how':'How it works','nav-join':'Join','nav-trans':'Transparency','nav-explorer':'Explorer','nav-equality':'Equality','nav-network':'Network','nav-exchange':'Exchange',
  'reg-title':'🔐 Register as a Verified Human',
  'reg-disclaimer':'Beta: every registration needs the signed attestation of an independent matching service — a second phone does not give the same face a second account. Since 3 October 2026 only one matching service is running (the second server was shut down); until a second one runs again, at most 25 new registrations per day are accepted. Since the restart on 30 September 2026 this holds for every account on the network. What is not yet true: error rates are not calibrated (that needs ~1,000 impostor pairs). Liveness: only the glance task is binding today; colour flashes, pulse and parallax are measured but do not decide yet. Read “one human, one account” as “checked, with named limits” — not as “impossible to circumvent.” Long term, Aequitas will rely on iris scans to truly guarantee one person, one registration. How that can be implemented reliably and privacy-preserving is being worked on now; hardware and timing are not decided yet.',
  'reg-disc-sum':'Beta notice: what already holds and what does not yet (open)',
  'beta-why':'<strong>What the beta is for:</strong> it tests whether a person can be recognised again without anyone keeping their picture or a whole face template. The photo and the full face description are deleted within seconds; each matching service keeps only a 64-byte sketch (512 yes/no values) from which the face cannot be reconstructed, but which still recognises a second registration by the same person. This is the groundwork for the iris scan, which is meant to work on the same principle. <strong>Where it stands today:</strong> each service still holds the whole sketch; splitting it so that no service holds it whole is built and tested but not yet active, and error rates are not yet calibrated.',
  'reg-sub':'Join the Aequitas network and receive your 1,000 AEQ start grant. Registration is one-time and permanent. It is in beta: checked, with named limits — see the beta notice below.',
  'app-title':'REGISTRATION VIA ANDROID APP',
  'app-text':'Registration runs only in the Android app: a short face capture, checked by an independent matching service (currently one; normally at least two). After that, <strong style="color:var(--gold)">1,000 AEQ are credited automatically</strong>. What is and is not stored: step 1 and the beta notice below.',
  's1t':'Connect','s1d':'The app records your face and a short liveness sequence (blink, a glance to a random side, colour flashes) and sends them to the matching services (currently one, see the beta notice). They compare the face against everyone registered with a face. The photo is discarded within seconds; only a 64-byte sketch is kept.',
  's2t':'Prove','s2d':'A Groth16 ZK proof binds your bio_hash into a commitment (Poseidon of bio_hash, wallet and a salt) without revealing it. The proof server only issues it with the wallet binding and the signed attestation of the matching services (currently one), and the nullifier can be spent once — so the same face does not count twice.',
  's3t':'Receive','s3d':'Registration confirmed on Aequitas BlockDAG within 1 second · 1,000 AEQ credited instantly · your identity is permanently recorded as a verified human',
  'priv-bar':'🔒 Beta · Face check by an independent matching service (currently one) · Signed attestation required · Groth16 ZKP · Only a 64-byte sketch kept',
  'conn-wallet':'CONNECTED WALLET','proof-recv':'⚡ ZK PROOF RECEIVED','proof-hint':'Connect wallet to register',
  'btn-conn':'🦊 CONNECT METAMASK','btn-reg':'🔐 REGISTER ON-CHAIN','reg-apk-note':'Registration needs the app with the face check (app.apk from this site; use the current version so that a rejection shows its objection code).',
  'btn-wc':'🔗 CONNECT WALLETCONNECT',
  'reg-log-hint':'// The app registers you by itself. The buttons above are only needed if a link with a finished proof brought you here.',
  'reg-details':'Registration Details','k-network':'Network','k-chainid':'Chain ID','k-grant':'UBI Grant',
  'k-fee':'Gas Fee','free':'0.1% protocol fee — no EVM gas','k-limit':'Registrations','k-limit-v':'Once per person · permanent · immutable',
  'k-bio':'Face','never-stored':'Photos discarded within seconds — each matching service keeps only a 64-byte sketch',
  'k-proof':'Proof System','k-conf':'Confirmation','k-conf-v':'Within 1 second (1 block)',
  'k-sybil':'Sybil Protection','k-sybil-v':'Beta: one identity per face · attestation required · threshold not yet calibrated',
  's-height':'Block Height',
  's-humans':'Verified Humans',
  's-supply':'Total Supply',
  's-uptime':'Uptime',
  'k-chain':'Chain Name','k-symbol':'Symbol','k-btime':'Block Time',
  'k-cons':'Consensus','k-storage':'Storage','k-dec':'Decimals',
  'btn-add-mm':'+ ADD AEQUITAS NETWORK',
  'humans-title':'Verified Humans on Aequitas Chain',
  'h-what':'What is a Verified Human?','h-what-t':'A Verified Human is a wallet address proven to belong to someone whose face is not already registered. Independent matching services must agree by quorum before it counts, and only a Groth16 ZK proof reaches the chain — no image and no template. <strong style="color:var(--gold)">Until 2026-08-23 this verified one device rather than one person; that is no longer the case.</strong>',
  'h-zkp':'Zero-Knowledge Proof System','h-zkp-t':'Aequitas uses Groth16 on BN128 — same curve as Ethereum and Zcash. Proof: ~200 bytes. Verification: ~10ms. commitment = Poseidon(bioHash, wallet, deviceSalt), nullifier = Poseidon(bioHash). The nullifier comes from the face, not the phone: a second device does not let the same person register again, and losing your phone does not cost you your registration. Poseidon is used rather than multiplication because the earlier circuit\'s nullifier was invertible — anyone could have recovered the bioHash from it.',
  'h-sybil':'Sybil Resistance — Current State','h-sybil-t':'The proof server refuses a registration without the signed attestation of the matching services (currently one) — so the same face cannot be registered twice, across devices as well, which a device key never could. Since the restart on 30 September 2026 every account on the network has passed this check. Named limit: the matching threshold has not been calibrated against real captures: the cryptography is exact, the biometrics underneath it is a measurement whose error rate has not been quantified. Liveness: only the glance task is binding today; colour flashes, pulse and parallax are measured and will decide once calibrated.',
  'h-global':'Global Financial Inclusion','h-global-t':'No bank account, no credit card, no prior cryptocurrency required. Just an Android smartphone with a camera. Aequitas is designed to be accessible to every human on Earth.',
  'h-bio-hw':'Identity Verification Roadmap','h-bio-hw-t':'Today (Beta): a face check by independent matching services whose majority must agree (since 3 Oct 2026 only one is running, so at most 25 new registrations per day are accepted until a second one runs), and a proof server that refuses registrations without their signed attestations. Only a 64-byte sketch is stored, never the photo or a whole template. The threshold has not yet been calibrated against real captures — that needs about 1000 impostor pairs before any number is quoted. Planned: that calibration, binding liveness from the signals already measured (colour flashes, pulse, parallax), a staged grant for uncertain captures, and a duplicate check in which no service holds even the whole sketch. Long term, Aequitas will rely on iris scans to truly guarantee one person, one registration. How that can be implemented reliably and privacy-preserving is being worked on now; hardware and timing are not decided yet.',
  'reg-humans':'Registered Humans','h-desc':'Every address below is a registered human credited exactly 1,000 AEQ. Every registration passed a face check against all earlier registrations by independent services, proven with a ZK proof — since the restart on 30 September 2026 without exception. The registry is permanent, immutable and on-chain.',
  'no-humans':'No humans registered yet.\n\nDownload the Aequitas Android App and be the first human on the chain!',
  'reg-stats':'Registry Stats','total-humans':'Total Humans',
  'idx-title':'Aequitas Index — Real-Time Economic Equality Score',
  'idx-desc':'The Aequitas Index is derived from the <strong style="color:var(--teal)">Gini coefficient</strong> — the international standard for measuring wealth inequality, adopted by the World Bank, OECD, and UN. It captures the complete balance distribution across every verified human simultaneously. <strong style="color:var(--neon)">0 = perfect equality</strong> (every wallet holds the same AEQ). <strong style="color:var(--red)">100 = total concentration</strong> (one wallet holds all AEQ). Bitcoin Gini ≈ 0.85 (Index 85) · South Africa (world record) ≈ 0.63 · Scandinavia ≈ 0.27 · Aequitas long-term target: Gini below 0.30 — comparable to the most equal developed economies, enforced by the wealth cap and redistribution pools.',
  'gini-what-title':'What is the Gini Coefficient?',
  'gini-what-text':'Developed by Italian statistician Corrado Gini (1912). Measures wealth distribution by comparing actual balances against a hypothetical perfectly equal baseline — visualized as the Lorenz curve. Scale: 0 (everyone holds the same) to 1 (one person holds everything). Used by World Bank, OECD, UN to compare countries. Reference values: Bitcoin ≈ 0.85 · South Africa (world record) ≈ 0.63 · USA ≈ 0.41 · Germany ≈ 0.31 · Scandinavia ≈ 0.27 · Aequitas long-term target: Gini below 0.30 — comparable to Scandinavian countries, enforced by wealth cap (bootstrap: 5×→25× per human). Phase 3 (maturity) is only reached with 1 million humans and a Gini below 0.30.',
  'gini-calc-title':'How is the Aequitas Index calculated?',
  'gini-calc-text':'All AEQ balances of verified humans are collected. The formula computes the mean absolute difference between every possible pair of balances, normalized by population squared (n²) and the mean balance (x̄). Result 0–1 multiplied by 100 = Aequitas Index. The node computes it from the live balances; after every daily basic-income payout a snapshot is stored for the history chart.',
  'gini-why-title':'Why Gini — and not a simpler metric?',
  'gini-why-text':'A simple richest-vs-poorest ratio is easy to game: 10,000 wallets could show a low spread while 90% of AEQ sits in 100 hands — the Gini detects this, a ratio does not. It captures the complete distribution across all verified humans in one number that anyone can recompute. It is a measurement, not a control lever: phases and the wealth cap follow the number of registered humans, and the redistribution rules are fixed in the protocol. Nobody can adjust the reading.',
  'curr-idx':'Current Index','bar-0':'0 — Perfect Equality','bar-100':'100 — Max Inequality','wcap-lbl':'Current Wealth Cap:','wcap-mult':'Multiplier:','wcap-avg':'Fair share:',
  'gini':'Gini Coefficient','gini-desc':'0 = equal · 1 = unequal',
  'supply-desc':'Always = Humans × 1,000 AEQ',
  'phase':'Protocol Phase','phase-desc':'Auto-advances by human count',
  'humans-desc':'Face-verified registrations',
  'pools-title':'Redistribution Pools',
  'pools-desc':'Transfer fees go 100% to UBI. Swap fees are split 40% validators / 30% liquidity providers / 30% UBI. The idle-money levy, the 2% exit levy and cap overflow go 100% to UBI. Nobody can pay out of a pool, not even with its key; only the protocol distributes, daily.',
  'vel-pool':'Validators Pool','vel-pool-desc':'40% of swap fees → every verified human who runs a validator gets an equal share, weighted only by the minutes their node was online that day.',
  'liq-pool':'Liquidity Pool','liq-pool-desc':'30% of swap fees → AEQ/tUSD liquidity providers, proportional to their LP share. Deeper liquidity = lower price impact for everyone.',
  'ubi-pool':'UBI Pool',
  'phases-title':'Protocol Phases',
  'phases-desc':'The cap for people uses a bootstrap multiplier during Phase 0: max(5, min(N, 25))× the fair share (1,000 AEQ per human). With 1–4 humans: 5× the fair share. Each new human adds 1×. At 25+ humans: locks permanently at 25× = 25,000 AEQ. All transitions trigger automatically by human count. The cap applies to people only: businesses have no fixed limit and pay the idle-money levy instead; other addresses may hold at most 1,000 AEQ.',
  'p0':'Bootstrap · &lt;100 humans · Wealth Cap: max(5,min(N,25))× fair share · Slides 5×→25× until 25th human · Currently active',
  'p1':'Growth · 100–10,000 humans · Wealth Cap: 25× the fair share = 25,000 AEQ',
  'p2':'Stability · 10,000–1M humans · Wealth Cap: 25× the fair share = 25,000 AEQ',
  'p3':'Maturity · 1M+ humans and Gini below 0.30 · Wealth Cap: 25× the fair share = 25,000 AEQ',
  'wealth-cap-explain':'The cap for people in Phase 0 (Bootstrap) is max(5, min(N, 25))× the fair share of 1,000 AEQ, where N = registered humans. 1–4 humans: 5×. Each new human adds 1×. 25+ humans: 25× = 25,000 AEQ, permanently. Businesses have no fixed cap (they pay the idle-money levy); other addresses hold at most 1,000 AEQ.',
  'demurrage-title':'Idle-money levy: an incentive to circulate',
  'demurrage-desc':'Since 26 September 2026, money that sits idle pays a small levy that depends on the account type. Everyday life and normal saving stay untouched, and the levy goes 100% to the basic income.',
  'dem-rate-k':'Rates','dem-rate-v':'People: 0.5%/month above 5,000 AEQ · Businesses: 0.5%/month above 1.5 months\' turnover, 1% above 3 months\' turnover · Other addresses: 1%/month',
  'dem-grace-k':'Free amounts','dem-grace-v':'People: 5,000 AEQ of savings · Businesses: 1.5 months\' turnover, at least 2,000 AEQ; in the first six months never more than a person (up to 25,000 AEQ), once per person a year',
  'dem-reset-k':'Turnover','dem-reset-v':'Average of the last 90 days, or of the last 12 months if higher (seasonal businesses). Purchases count up to 9,000 AEQ per person and quarter; between businesses only the surplus counts, so circles add nothing; wages, own payments and exchanges into AEQ do not count',
  'dem-dest-k':'Decayed AEQ goes to','dem-dest-v':'UBI pool (100%) — shared equally by all humans',
  'dem-warn-k':'Transparency','dem-warn-v':'The expected levy per month is shown for every address (/api/wirtschaft/konto); it is settled once a day, before the basic income is paid out',
  'story-title':'The Story of Aequitas — Why This Exists',
  'nodes-title':'Active Nodes — Current Network Topology',
  'nodes-desc':'The Aequitas network currently operates on multiple geographically distributed nodes (live count above). All of them participate in block production, state synchronization, and API serving. They communicate peer-to-peer via libp2p and synchronize block state via HTTP. Each node runs its own PostgreSQL database for persistent state. The network is designed to support additional nodes — any operator can join.',
  'run-node-title':'Run Your Own Node — Help Secure the Network',
  'run-node-desc':'Every registered human can run an Aequitas node — no stake, no crypto knowledge, one command. The node keeps the whole chain and checks every block itself. You link it to yourself with one confirmation in the app; your wallet\'s private key never goes on the server. <strong style="color:var(--text)">One human, one validator:</strong> a node whose operator is not a registered human is refused. Block producers are admitted by the operator by hand today, until every node recomputes every value of a block itself. They receive a daily share of the Validators Pool (40% of all swap fees), weighted only by the minutes of the day in which their node took part.',
  'bootstrap-title':'Connect a New Node','bootstrap-desc':'To run your own Aequitas node you configure no entry point at all — the validator addresses are compiled in. Your node registers automatically, syncs the full chain state, and begins participating in block production. Set PRIMARY_NODE_URL only if you deliberately want to pin one specific entry point.',
  'tech-title':'Technical Specifications','mm-config':'MetaMask Configuration',
  'k-lang':'Language','k-src':'Source','evm-yes':'Yes — JSON-RPC /rpc · MetaMask compatible',
  'proto-label':'Aequitas V8 Protocol — Technical Documentation',
  'ca-title':'Contract Addresses',
  'ca-text':'Chain: Aequitas Chain (Chain ID: <span class="aeq-cid-voll">—</span>)<br>RPC: __RPC__<br><br>BioVerifier: 0xc369D27b49DE017d113Bbcb9A1884a9e745B6BE2<br>AequitasV8 (Main): 0x20D271028f32577FCd07b4583A8e0E4eBBdB4F78',
  'ca-desc':'AequitasV8 holds the register of humans: every nullifier and every commitment exactly once, and who is a registered human. It also shows balances to wallets (ERC-20 view). Everything else — balances, basic income, wealth cap, levies, fees — is booked by the chain itself (Go L1): a transfer to the contract is intercepted before the EVM and booked there, in under a second, no EVM gas, 0.1% fee.<br><br>A registration needs three things: a Groth16 zero-knowledge proof created on the phone, the signed attestations of the face check, and the person\'s own signature (EIP-712) over exactly this proof, this network and a deadline. The BioVerifier contract checks the proof on-chain in about 10 ms, and the chain refuses any nullifier it has already seen — without ever learning a name, an identity or biometric data.<br><br>What is new here: the register has no owner, no admin function and no upgrade path, and the code that carries it out is open source and reproducible from this repository. What still requires trust is the operation of the nodes themselves, and the honest way to reduce that is more independent validators and verifiers, not a stronger sentence here.',
  'poa-title':'1. PROOF OF ALIVE','poa-text':'<p>What happens to AEQ when people die or disappear? In Bitcoin, millions of BTC are permanently lost. In Aequitas, if someone is inactive for an extended period, their AEQ eventually returns to the community through the UBI pool.</p>',
  'poa-box':'Year 0-2: Normal usage<br>Year 2: Warning 1 — Guardian can respond<br>Year 2 + 60 days: Warning 2<br>Year 2 + 120 days: Warning 3<br>Year 2 + 180 days (2.5 years total, day 910): AEQ goes to PERSONAL ESCROW<br>Year 4 (day ~1460): If still inactive — returns to UBI Pool',
  'guard-text':'<p>What if someone cannot access their device for months? A trusted Guardian — another verified human — can confirm they are still alive, without any transaction rights.</p>',
  'guard-box':'1 Guardian per human (must be another verified human)<br>Guardian can ONLY call confirmAlive() — zero transaction rights<br>Guardian CANNOT move funds or transfer AEQ<br>Max 3 wards · 7-day timelock · No circular relationships allowed',
  'dem-title':'3. IDLE-MONEY LEVY: Anti-Hoarding Mechanism',
  'dem-box':'People: 0.5%/month only on the part above 5,000 AEQ; everyday life and saving stay untouched<br>Businesses: up to 1.5 months\' turnover free (at least 2,000 AEQ), then 0.5%/month, above 3 months\' turnover 1%/month<br>Other addresses: 1%/month, at most 250 AEQ<br>Settled daily, 100% to the basic income (not burned)',
  'dem-text':'<p>Historical precedent: The Wörgl experiment (Austria, 1932) used a demurrage currency and reduced unemployment by 25% in one year. The Chiemgauer (Germany, 2003) has operated successfully for over 20 years using a similar mechanism.</p><p>These rules have applied since 26 September 2026 and apply unchanged on the network restarted on 30 September 2026.</p>',
  'cap-title':'4. WEALTH CAP — Mathematical Fairness','cap-box':'Cap for people: max(5,min(N,25))× the fair share (1,000 AEQ)<br>1–4 humans: 5× · +1× per human · 25+: 25× permanently<br>Excess instantly redistributed · Businesses: no fixed cap, idle-money levy instead · Other addresses: at most 250 AEQ',
  'ubi-title':'5. UNIVERSAL BASIC INCOME','ubi-box':'Sources: Transfer fees (100%) · Swap fees (30%) · Idle-money levy · Exit levy (2%) · Cap overflow · Inactive escrow<br><br>Daily: UBI Pool divided equally among all registered humans. Pool resets to zero after each distribution and refills continuously.',
  'inf-title':'6. NO ALGORITHMIC INFLATION','inf-box':'The ONLY rule that creates new AEQ: a new verified human registers.<br><br>Total Supply = Verified Humans × 1,000 AEQ<br><br>Honestly, during the beta: this rule is applied by the node that produces blocks, and today that is a single node run by the operator, with a single matching service. Other nodes cannot yet check by themselves that a registration passed the face check. Until that check is part of consensus, the operator could create AEQ. No founder allocation was minted.',
    'btn-download-app':'DOWNLOAD AEQUITAS APP',
  'usp-headline':'For the first time in history — everyone starts equal',
  'usp-sub':'If you own an Android smartphone, you qualify. No bank, no crypto background, no investment needed.',
  'usp-c1-title':'0.1% fee · no EVM gas','usp-c1-desc':'No ETH/MATIC gas to register. Transfers use a 0.1% protocol fee (live from the node) — not “zero cost forever.”',
  'usp-c2-title':'1,000 AEQ for every human','usp-c2-desc':'Billionaire or subsistence farmer — everyone gets exactly 1,000 AEQ. Not more, not less. The same start for everyone, fixed in the code.',
  'usp-c3-title':'Accessible to all','usp-c3-desc':'No bank account, no credit card, no government ID, no extra hardware to buy — just the camera already in your Android phone.',
  'usp-c4-title':'Daily UBI forever','usp-c4-desc':'Once registered, you take part in the daily basic-income round automatically, with no action required. It shares out what fees and the wealth cap have put into the common pot — on quiet days that can be little or nothing.',
  'ubi-hero-title':'UNIVERSAL BASIC INCOME POOL','ubi-hero-sub':'Accumulating — next payout distributed equally to all verified humans in:',
  'ubi-hero-sub-empty':'Pool empty since last 20:00 payout. It fills from transfer fees, swap fees (30% of 0.1%), the idle-money levy, the exit levy and cap overflow.',
  'ubi-time-bar-lbl':'Time until daily payout (20:00 Berlin)',
  'ubi-hero-desc':'Split equally among all verified humans · paid every 24h · pool resets to zero after each payout · no minimum balance required',
  'ubi-bal-lbl':'current pool balance','ubi-how-fills':'HOW THE UBI POOL FILLS UP',
  'ubi-see-above':'see countdown above','ubi-timer-above':'⏰ countdown displayed above',
  'ubi-src-swap':'30% Swap Fees','ubi-src-swap-d':'Every AEQ↔tUSD swap contributes 30% of its 0.1% fee here. More trading activity = faster pool fill.',
  'ubi-src-dem':'Idle-money levy','ubi-src-dem-d':'People above 5,000 AEQ (0.5%/month), businesses above 1.5 months\' turnover (0.5–1%/month) and other addresses (1%/month). Settled daily, 100% goes to UBI. From 26 Sep 2026.',
  'ubi-src-cap':'Wealth cap overflow','ubi-src-cap-d':'People above the cap (25× the fair share = 25,000 AEQ; lower while fewer than 25 humans are registered: 1,000 AEQ per human, at least 5,000) have the excess redistributed instantly. 100% flows to UBI. Businesses have no fixed cap.',
  'ubi-pool-desc':'100% of transfer fees + 30% of swap fees + 100% of the idle-money levy, exit levy and cap overflow → split equally among all verified humans every 24 hours.',
  'pools4-header':'THE THREE REDISTRIBUTION POOLS',
  'swap-title':'🔄 Swap AEQ ↔ tUSD',
  'swap-sub':'Exchange AEQ for tUSD (a simulated test-dollar) through the native liquidity pool. A 0.1% fee applies to swaps; ordinary AEQ transfers also carry a 0.1% protocol fee (no EVM gas).',
  'swap-faucet-desc':'Claim 1,000 tUSD once to pair with your AEQ — for your first liquidity deposit.',
  'swap-btn-faucet':'CLAIM TEST tUSD (once)','swap-btn-go':'🔄 SWAP',
  'swap-rate-lbl':'Rate','swap-fee-bps':'Fee','swap-out-lbl':'You receive approx.','swap-impact-lbl':'Price Impact',
  'swap-depth-lbl':'Pool Depth','swap-pool-aeq':'Pool AEQ','swap-pool-tusd':'Pool tUSD','swap-pool-price':'Price',
  'swap-pool-title':'AMM Liquidity Pool','swap-no-liquidity':'No liquidity yet','swap-details-hdr':'Swap Details',
  'swap-lp-title':'Your LP Position','swap-lp-share':'Pool Share','swap-lp-withdrawable':'Withdrawable',
  'swap-lp-youget':'You get approx.','swap-lp-pct-label':'of pool','swap-lps':'LP Shares',
  'swap-your-aeq':'Your AEQ','swap-your-tusd':'Your tUSD',
  'swap-addliq-title':'Add Liquidity','swap-addliq-desc':'Deposit AEQ and tUSD to earn 30% of all swap fees proportional to your share.',
  'swap-btn-addliq':'+ ADD LIQUIDITY','swap-btn-removeliq':'− REMOVE LIQUIDITY',
  'swap-fee-est':'Estimated fee','swap-log-hint':'// Connect wallet to swap AEQ ↔ tUSD...',
  'swap-ubi':'30% UBI','swap-validators':'40% Validators','swap-treasury':'0% Treasury',
  'amm-title':'How the AMM works','amm-text':'Automated Market Maker using the x·y=k formula. Price is determined by pool ratio. Deeper pools = lower price impact per swap.',
  'swap-pools-addr-title':'Pool Addresses','swap-priv-bar':'🔒 Non-custodial · AMM x·y=k · 0.1% fee · Instant settlement · No slippage protection needed at small sizes',
  'v7-intro-title':'What is AequitasV8?',
  'v7-intro-text':'AequitasV8 has exactly two jobs: the register of humans and the ERC-20 view of balances for wallets. Every registration carries the person\'s own signature (EIP-712), bound to this network, this proof and a deadline — a signature from before the restart of 30 September 2026 is void here. No owner, no admin function, no upgrade. Balances, basic income and fees are booked by the chain itself (Go L1), transfers too (no EVM gas, 0.1% fee).',
'swap-sell-label':'Sell','swap-receive-label':'Receive',
  'guard-title':'🛡 Guardian System','guard-my-lbl':'My Guardian','guard-none':'None',
  'guard-set-lbl':'Set / Change Guardian','guard-set-hint':'Must be a registered Aequitas human · 7-day timelock · Guardian can only confirm your liveness, not access funds · Max 3 wards per guardian',
  'guard-confirm-lbl':'Confirm Alive (As Guardian)','guard-confirm-hint':'If your ward cannot access their wallet, confirm their liveness to prevent their funds moving to escrow after 910 days of inactivity.','guard-recover-btn':'🔓 RECOVER FROM ESCROW',
  'faq-title':'❓ FAQ','faq-q1':'Is my biometric data safe?','faq-a1':'Your face is captured and sent to the independent matching services (currently one) — that is the only way “one person, one account” can be checked at all. The photo and the full face description are discarded within seconds; they are not stored. What is kept is a 64-byte sketch (512 yes/no values): the face cannot be reconstructed from it, but it recognises a returning person, so it is treated as biometric data. One honest limit, stated rather than hidden: each service holds the whole sketch. A split mode in which no single service holds it whole is built and tested, not yet the binding check.',
  'faq-q1b':'Does registration prove I am a unique real person?','faq-a1b':'Better than a device key ever could, and not yet provable as a number. The face is compared by independent matching services whose majority must agree (since 3 Oct 2026 only one is running, with at most 25 new registrations per day), and the proof server refuses a registration without their signed attestations — so the same person on a second phone is caught, which a device key never could. Since the restart on 30 September 2026 this holds for every account. Named limit: the error rate is not established: the threshold has not been calibrated on real captures, which needs about 1,000 impostor pairs. Liveness: only the glance task is binding today; stronger signals are measured and being calibrated. Long term, Aequitas will rely on iris scans to truly guarantee one person, one registration. How that can be implemented reliably and privacy-preserving is being worked on now; hardware and timing are not decided yet.',
  'faq-q2':'Can I register with a different wallet later?','faq-a2':'Not register again, but move. A registration belongs to exactly one wallet: the nullifier derived from your face is spent once. If you lose your wallet, you move your humanity to a new wallet in the app with your face (“Recover account”): immediately with your recovery code, otherwise after 14 days during which the old wallet can object. The balance stays with the old wallet, and there is no second starting grant.',
  'faq-q3':'What happens if I lose my phone?','faq-a3':'Your AEQ are tied to your private key, not your phone: with your seed phrase you reach your wallet on any device. If the seed phrase is gone too, you move your humanity to a new wallet with your face: immediately with the recovery code (the app offers it right after registration; exactly one per wallet, it cannot be changed), otherwise after 14 days. The balance of the old wallet is then lost, though.',
  'path-title':'Choose Your Path','path-human-title':'I am a Human','path-human-desc':'I want to register, receive 1,000 AEQ, and join the basic income network.','path-human-steps':'1. Download the Aequitas Android App<br>2. Take the short live face check in the app<br>3. Connect MetaMask<br>4. Receive 1,000 AEQ once the check passes',
  'path-node-title':'I am a Node Operator','path-node-desc':'I want to run a full node, participate in block production, and earn from the 40% validator pool.','path-node-steps':'1. Register as a human in the app (required)<br>2. Rent a small Linux server<br>3. Paste one command — it asks only for your wallet address<br>4. Confirm the request in the app (Node tab)<br>5. Once admitted as a block producer: a daily share of the validator pool',
  'path-dev-title':'I am a Developer','path-dev-desc':'I want to build on Aequitas, integrate the API, or contribute to the protocol.','path-dev-steps':'1. EVM-compatible JSON-RPC<br>2. Chain ID: <span class="aeq-cid">—</span> · RPC: /rpc<br>3. OpenAPI: /api/* endpoints<br>4. Metrics: /metrics (Prometheus)',
  'story-flow-title':'AEQ Token Flow Diagram','story-topo-title':'Network Topology — Current State',
  'swap-price-title':'AEQ / tUSD — Live Price','swap-price-desc':'Real-time price derived from pool reserves (x·y=k). Updates every 8 seconds as new pool data arrives.','swap-price-empty':'No pool data yet — add liquidity to see the price chart.',
  'k-zkp':'ZKP System','k-hash':'Hash System','k-sybil-prot':'Sybil Protection',
  
  
  's-validators':'Active Validators',
  'expl-heading':'Block Explorer'},
de:{
  'g-full-guide':'📘 Ausführliche Anleitung (GitHub)',
  'g-need-t':'Was Sie brauchen',
  'g-ssh-t':'Schritt 1 — Mit dem Server verbinden',
  'g-ssh-d':'Bei einem beliebigen Anbieter einen Server mit Ubuntu 22.04 oder 24.04 mieten; IP-Adresse und Passwort kommen per E-Mail. Unter Windows „PowerShell“ öffnen, auf dem Mac „Terminal“, die Zeile unten mit der IP-Adresse Ihres Servers eingeben und das Passwort eintippen. Beim Passwort erscheint nichts auf dem Bildschirm — das ist normal.',
  'g-paste-t':'Schritt 2 — Drei Zeilen einfügen',
  'g-check-t':'Läuft er?',
  'g-update-t':'Aktualisieren',
  'g-safe-t':'Eine Datei sichern',
  'g-help-t':'Wenn etwas nicht geht',
  'ng-kopf':'Ein Befehl · kein Krypto-Wissen nötig · etwa 20 Minuten, meist Warten',
  'ng-need-d':'<strong style="color:var(--text)">Ein gemieteter Linux-Server (VPS)</strong> mit Ubuntu 22.04 oder 24.04, öffentlicher IPv4-Adresse und offenen Ports 8080 und 4001. <strong style="color:var(--text)">Mindestausstattung, ohne Ausnahme:</strong> 4 CPU-Kerne aktueller Generation, 8 GB Arbeitsspeicher, 40 GB freier Platz auf einer NVMe-SSD. Das kostet bei den meisten Anbietern 10–15 € im Monat. <strong style="color:var(--text)">Die Aequitas-App</strong> auf dem Handy, mit abgeschlossener Registrierung. Mehr nicht: keine Domain, kein MetaMask, kein privater Schlüssel zum Kopieren. Ihre Wallet, ihre Wörterliste und ihr privater Schlüssel kommen nie auf den Server, nur ihre Adresse.<br><br><strong style="color:var(--text)">Zu schwache Hardware wird automatisch abgelehnt.</strong> Das geschieht an drei Stellen, ohne dass ein Mensch entscheidet: (1) Das Skript prüft vor der Installation Kerne, Arbeitsspeicher und freien Platz und bricht darunter ab. (2) Der Knoten misst sich nach dem Start selbst. Er braucht mindestens 20.000 Signaturprüfungen je Sekunde und höchstens 5 ms je Datenbank-Commit, sonst hält das Skript ihn an. (3) Das Netz misst den Server bei der Anmeldung noch einmal mit einer eigenen Rechenprobe. Wer sie nicht besteht, wird als Validator abgewiesen, und der Knoten wird angehalten. Der Grund: Ein zu langsamer Validator bremst jeden Block für alle.',
  'ng-s2-d':'Die drei Zeilen kopieren, in das Fenster einfügen und Enter drücken. Die erste installiert Docker, die zweite holt Aequitas, die dritte richtet alles ein. Das Skript fragt nach <strong style="color:var(--text)">Ihrer Wallet-Adresse</strong> aus der App (unter „Empfangen“, beginnt mit 0x) und lässt Sie die IP-Adresse des Servers bestätigen. Dann zeigt es die Liste der Blockproduzenten, die es vom Netz gelesen hat. Vergleichen Sie sie mit dem Feld <code style="color:var(--teal)">produzenten</code> unter <code style="color:var(--teal)">aequitas.digital/api/status</code> und bestätigen Sie mit j. Danach baut und startet es den Knoten selbst; beim ersten Mal dauert das etwa 10 Minuten.',
  'ng-s3-t':'Schritt 3 — In der App bestätigen',
  'ng-s3-d':'Am Ende erscheint eine sechsstellige Kontrollzahl im Fenster. In der App den Tab <strong style="color:var(--text)">Knoten</strong> öffnen: Dort erscheint die Anfrage Ihres Servers mit einer Zahl. Nur wenn sie genau gleich ist, auf <strong style="color:var(--text)">Bestätigen</strong> tippen. Die Wallet fragt bis zu zweimal nach einer Unterschrift — eine bindet den Knoten an Sie, die andere trägt ihn ins Validator-Register auf der Kette ein. Beides kostet nichts und bewegt kein Geld. Die App prüft, dass die Anfrage für Ihre Wallet erzeugt wurde und dass der Knoten den gezeigten Schlüssel wirklich hat — eine fremde oder verfälschte Anfrage wird abgelehnt, bevor Sie unterschreiben. Das Skript merkt die Bestätigung selbst und startet den Knoten neu. Nichts kopieren, nichts eintippen.',
  'ng-s4-t':'Schritt 4 — Aufnahme als Blockproduzent',
  'ng-s4-d':'Ihr Knoten läuft jetzt als vollwertiger Beobachter: Er führt die ganze Kette und prüft jeden Block selbst nach. Blockproduzenten nimmt der Betreiber noch von Hand auf — solange nicht jeder Knoten jeden Wert eines Blocks selbst nachrechnet, könnte ein böswilliger Produzent sonst Geld erzeugen. Schicken Sie die Signieradresse Ihres Knotens (das Skript zeigt sie) in die Telegram-Gruppe von der Startseite. Sobald diese Prüfung vollständig ist, entfällt die Aufnahme, und jeder registrierte Mensch mit Knoten wird automatisch Produzent.',
  'ng-check-d':'Beide Zahlen sollten bis auf ein paar Blöcke gleich sein. Das Log ansehen: <code style="color:var(--teal)">docker compose logs -f node</code> — Strg+C beendet nur die Anzeige, der Knoten läuft weiter.',
  'ng-update-d':'Der Knoten kommt nach einem Neustart von allein zurück und holt auf, was er verpasst hat.',
  'ng-safe-d':'Die Datei .env enthält die Schlüssel Ihres Knotens. Kopieren Sie sie auf Ihren eigenen Rechner (die Zeile unten, dort ausgeführt). Geht sie verloren, bekommt der Knoten eine neue Identität: neu binden, neu aufnehmen lassen. Umzug auf einen neuen Server? Die alte .env mitnehmen, dann bleibt alles, wie es war.',
  'ng-help-d':'<strong style="color:var(--text)">„not a registered human“</strong> — erst in der App registrieren. <strong style="color:var(--text)">„Keine Bestätigung aus der App“</strong> — <code style="color:var(--teal)">bash einrichten.sh</code> noch einmal starten und in der App unter „Knoten“ erneut bestätigen. <strong style="color:var(--text)">App: „für eine andere Wallet erzeugt“</strong> — beim Einrichten eine andere Adresse eingegeben; mit der Adresse aus der App neu einrichten. <strong style="color:var(--text)">Höhe bleibt zurück</strong> — Ports 8080 und 4001 in der Firewall des Anbieters öffnen. Weiter unklar? In der Telegram-Gruppe fragen — nie einen privaten Schlüssel oder die Datei .env schicken.',
  'vg-kopf':'Ein Befehl · eine Frage · etwa 20 Minuten, meist der Download',
  'vg-need-d':'<strong style="color:var(--text)">Ein gemieteter Linux-Server (VPS)</strong> mit Ubuntu 22.04 oder 24.04, öffentlicher IPv4-Adresse und offenen Ports 80 und 443. <strong style="color:var(--text)">Mindestausstattung:</strong> 2 CPU-Kerne, 4 GB Arbeitsspeicher, 40 GB freier Platz auf einer SSD. Das Programm mit den Gesichtsmodellen ist allein etwa 5 GB groß. <strong style="color:var(--text)">Zu schwache Hardware wird automatisch abgelehnt:</strong> Das Skript prüft vor der Installation Kerne, Arbeitsspeicher und Platz und bricht darunter ab. Ein zu langsamer Vergleichsdienst ließe jede Registrierung warten. <strong style="color:var(--text)">Keine eigene Domain:</strong> Das Skript nutzt die Adresse https://&lt;Ihre-IP-mit-Strichen&gt;.sslip.io, und das HTTPS-Zertifikat holt sich der Server selbst. <strong style="color:var(--text)">In der Aequitas-App registriert.</strong> Auf den Server kommt nur die Adresse Ihrer Wallet. Verifier und Validator können sich einen Server teilen; empfohlen sind dann mindestens 10 Kerne, 20 GB Arbeitsspeicher und 100 GB SSD.',
  'vg-s2-d':'Die drei Zeilen kopieren, in das Fenster einfügen und Enter drücken. Das Skript fragt nur nach einem: <strong style="color:var(--text)">Ihrer Wallet-Adresse</strong> aus der App (unter „Empfangen“, beginnt mit 0x). Es erzeugt <strong style="color:var(--text)">alle Schlüssel auf Ihrem eigenen Server</strong> — nehmen Sie nie Schlüssel von jemand anderem, auch nicht von uns: Zwei Verifier mit demselben Geheimnis zählen als einer. Es holt die Liste der anerkannten Coordinatoren vom Netz, lädt das Programm (beim ersten Mal etwa 5 GB), startet es und richtet HTTPS ein.',
  'vg-s3-t':'Schritt 3 — Schlüssel freigeben und als Prüfer bewerben (in der App)',
  'vg-s3-d':'Am Ende zeigt das Skript die Adresse Ihres Verifiers. Öffnen Sie die App: <strong style="color:var(--text)">Knoten-Tab → Karte „Prüfer“ → „Schlüssel freigeben“</strong>, die Adresse Ihres Verifiers eintragen (https://…), „Nachweis holen“ antippen und mit Ihrer Wallet freigeben. Dann das <strong style="color:var(--text)">Prüfer-Register</strong> öffnen und „Bewerben“ antippen. Sobald zwei Drittel der Prüfer zustimmen, sind Sie aufgenommen — ab dann meldet sich Ihr Verifier selbst beim Netz an und wird automatisch genutzt. Niemand muss etwas von Hand eintragen. Fällt Ihr Server aus, wird er nach 30 Minuten von selbst nicht mehr genutzt.',
  'vg-check-d':'<code style="color:var(--teal)">"status":"ok"</code> und <code style="color:var(--teal)">"sketch_seed_configured":true</code> heißt: läuft, mit Ihrer eigenen Projektion. Das Log: <code style="color:var(--teal)">docker compose logs -f verifier</code>.',
  'vg-update-d':'Die Programmversion steht fest im Skript, damit alle Verifier gleich prüfen; eine neue Version kommt mit dem Repository.',
  'vg-safe-d':'Die Datei .env enthält die Schlüssel Ihres Verifiers. Kopieren Sie sie auf Ihren eigenen Rechner (die Zeile unten, dort ausgeführt). Geht sie verloren, ist Ihr Verifier ein neuer: neue Schlüssel, neue Aufnahme. Das Skript startet im <strong style="color:var(--text)">Testbetrieb</strong> (ALLOW_REAL_BIOMETRIC_DATA=false), wie alle Verifier heute; Echtbetrieb braucht eine eigene Entscheidung und die rechtliche Freigabe.',
  'vg-help-d':'<strong style="color:var(--text)">„Dieser Server ist zu schwach“</strong>: Er liegt unter der Mindestausstattung oben. Einen größeren Server nehmen. <strong style="color:var(--text)">„Image nicht abrufbar“</strong>: Der Download wurde unterbrochen, oder GitHub war kurz nicht erreichbar. <code style="color:var(--teal)">bash einrichten.sh</code> erneut starten. <strong style="color:var(--text)">„Port 80 ist belegt“</strong>: Dort läuft schon ein Webserver. Einen eigenen Server nehmen. <strong style="color:var(--text)">„HTTPS noch nicht erreichbar“</strong>: Ports 80 und 443 in der Firewall des Anbieters öffnen, dann <code style="color:var(--teal)">bash einrichten.sh</code> erneut. <strong style="color:var(--text)">„Liste der Coordinatoren nicht lesbar“</strong>: Das Netz war kurz nicht erreichbar. Später erneut starten. Nie einen privaten Schlüssel oder die Datei .env an jemanden schicken.',
  'ubi-src-exit':'Ausstiegsabgabe','ubi-src-exit-d':'2 % beim Tausch von AEQ in einen Stable Coin. Was Sie selbst eingezahlt haben, geht frei zurück; Menschen tauschen zusätzlich 3.000 AEQ im Monat frei. 100 % gehen ins Grundeinkommen. Ab 26. Sept. 2026.',  'ubi-src-tx':'Überweisungsgebühren','ubi-src-tx-d':'Jede AEQ-Überweisung zahlt 0,1 % obendrauf. Menschen geben die ersten 1.000 AEQ im Monat gebührenfrei aus; Unternehmen zahlen auf Löhne nichts. Die ganze Gebühr geht hierher.','pool-badge-v':'40 % der Swap-Gebühren','pool-badge-l':'30 % der Swap-Gebühren','pool-badge-u':'alle Umverteilung','pool-next':'⏰ Nächste:','treasury-retired':'Die frühere Schatzkammer ist seit dem 24.09.2026 stillgelegt: Sie bekommt nichts mehr, und niemand kann aus ihr auszahlen. Restbestand:','x-flow-1':'● Überweisung → 100 % UBI','x-flow-2':'● Liegendes Geld, Ausstieg, Grenze → 100 % UBI','x-flow-3':'● Swap → 30 % UBI','x-flow-4':'40 % Validatoren · 30 % LP',
  'x-consensus-ghostdag-knightdag':'◆ Konsens: GHOSTDAG + KNIGHTDAG',
  'x-contract-code':'Vertragscode',
  
  'x-network-consensus':'→ Netz / Konsens',
  'x-node-decentralization-roadmap':'Fahrplan zur Node-Dezentralisierung',
  'x-open-source-chain-logic':'Offener Quelltext der Kettenlogik',
  'x-phase-0-now':'Phase 0 (jetzt):',
  'x-phase-1-100-humans':'Phase 1 (ab 100 Menschen):',
  'x-phase-2-10-000-humans':'Phase 2 (ab 10.000 Menschen):',
  'x-phase-3-1m-humans-gini':'Phase 3 (ab 1 Mio. Menschen und Gini unter 0,30):',
  'nr-intro':'Seit dem Neustart am 30. September 2026 erzeugt ein Validator die Blöcke; der zweite pausiert vorerst. Nur registrierte Menschen können Validator-Knoten betreiben — das ist eine Sicherheitsanforderung. Die Schritte unten sind Ziele, die an die Protokollphasen geknüpft sind: Das Protokoll bestimmt die Phase automatisch, setzt aber noch keine Mindestzahl an Knoten durch.',
  'nr-0':'Ein Server erzeugt die Blöcke, mit eigener Datenbank und eigenem Proof-Server; der zweite pausiert vorerst. Vertrauen durch offenen Code. Jeder registrierte Mensch kann einen Knoten betreiben, der jeden Block selbst nachprüft — ein Befehl, kein Einsatz. Neue Blockproduzenten werden von Hand aufgenommen, bis jeder Knoten jeden Wert selbst nachrechnet.',
  'nr-1':'Mehr unabhängige Knotenbetreiber; jeder erhält einen Anteil am Validator-Pool (40 % der Swap-Gebühren).',
  'nr-2':'Ziel: mindestens 10 unabhängige Knotenbetreiber.',
  'nr-3':'Ziel: ein vollständig dezentraler BlockDAG — kein einzelner Betreiber kann die Kette zensieren oder anhalten.',
  'nr-outro':'Die Schritt-für-Schritt-Anleitung steht unter Netzwerk → Node betreiben: ein Befehl auf einem gemieteten Server, dann einmal in der App bestätigen. Blockproduzenten verdienen am Validator-Pool mit — je mehr Knoten, desto widerstandsfähiger das Netz.',
  'x-protocol-mechanisms':'Protokoll-Mechanismen',
  'x-what-happens-to-aeq-when':'Was geschieht mit AEQ, wenn Menschen sterben oder dauerhaft handlungsunfähig werden? Bei Bitcoin und den meisten Kryptowährungen bedeuten verlorene Wallets dauerhaft verlorenes Geld — Schätzungen zufolge sind Millionen BTC für immer unerreichbar. Aequitas löst das über eine mehrstufige Wiederherstellung bei Untätigkeit: Zeigt eine Wallet über längere Zeit keine Aktivität, fließt ihr Guthaben schrittweise über den Grundeinkommens-Topf an die Gemeinschaft zurück, damit die tatsächlich umlaufende Menge aussagekräftig bleibt.',
  'x-what-if-someone-is-hospitalized':'Was, wenn jemand im Krankenhaus liegt, inhaftiert ist oder monatelang nicht an sein Gerät kommt? Die Vertrauensperson — ein anderer bestätigter Mensch — kann bestätigen, dass die Inhaberin noch lebt, und verhindert so, dass ihr AEQ in die Treuhand wandert. Die Vertrauensperson hat ausdrücklich keinerlei Zugriff auf Geld: Sie kann genau eine Funktion aufrufen, die die Untätigkeitsuhr zurücksetzt. Geld bewegen, ausgeben oder darauf zugreifen kann sie unter keinen Umständen.',
  'bv-desc':'Ein Validator sichert, dass die <strong style="color:var(--text)">Zahlen stimmen</strong>. Er sichert nicht das eine, worauf alles andere ruht: dass sich <strong style="color:var(--text)">niemand zweimal anmeldet</strong>. Ohne das ist „ein Mensch, ein Einkommen“ nur ein Spruch — das Hauptbuch wäre vollkommen richtig und vollkommen wertlos. Heute hängt diese Zusage an sehr wenigen Maschinen, und jede weitere macht sie schwerer zu brechen. Die beiden Rollen, die sie tragen — der <strong style="color:var(--text)">Verifier</strong>, der entscheidet, ob ein Gesicht schon eingeschrieben ist, und der <strong style="color:var(--text)">Coordinator</strong>, der diese Entscheidungen einsammelt — sind getrennte Aufgaben. Die Coordinatoren betreibt heute der Netzbetreiber; diese Anleitung richtet einen Verifier ein, mit einem Befehl.',
  'bv-honest-d':'Dieser Teil ist Beta, und die Grenzen sind echt. Der gemeinsame Vergleich verbraucht kryptografisches Einwegmaterial, und eine Lieferung reicht derzeit für einige Dutzend Registrierungen, bevor Nachschub nötig ist — der vertrauliche Weg bewährt sich also zuerst im Kleinen, nicht bei Millionen. Der Aufwand wächst außerdem mit der Zahl der Eingeschriebenen. Wir veröffentlichen diese Zahlen, statt sie zu runden: ein System, das nach Ihrem Gesicht fragt, hat kein Recht darauf, unklar zu bleiben, was es kann und was noch nicht.',
  'bv-honest-t':'Wo das heute steht — unverblümt',
  'bv-status-d':'Jeder Registrierte kann heute mit dem Befehl unten einen Verifier einrichten; er erzeugt alle Schlüssel auf Ihrem eigenen Server. Neue Verifier nimmt <strong style="color:var(--text)">der Betreiber von Hand</strong> in die Prüfung auf (Prüfbefund K2, 30.09.2026): Würde jeder selbst eingetragene Schlüssel sofort zählen, könnte ein Mensch mit genug Schlüsseln allein ein ganzes Quorum stellen. Der Betreiber prüft, dass hinter jedem Verifier ein registrierter Mensch steht und dieser nur einen betreibt. Bis zur Aufnahme läuft Ihr Verifier, bekommt aber noch keine Anfragen.',
  'bv-status-t':'Stand: offen — ein Befehl, Aufnahme durch den Betreiber',
  'bv-title':'Ein Validator allein genügt nicht — und das ist der Grund',
  'bv-what-d':'Ein Gesicht kommt nie als Bild bei Ihnen an: Das Bild wird nach der Prüfung verworfen, und Ihre Maschine speichert nur einen 64-Byte-Auszug davon (512 Ja/Nein-Werte) — genug, um einen Wiederkehrer zu erkennen, zu wenig, um ein Gesicht nachzubauen. Es gibt einen geteilten Modus, in dem Ihre Maschine nur einen additiven Anteil dieses Auszugs hielte — für sich allein nicht von Rauschen zu unterscheiden, gemeinsam mit Ihrem Komitee verglichen, sodass niemand mehr erfährt als die Antwort. Er ist gebaut und getestet, aber <strong style="color:var(--text)">noch nicht aktiv</strong>, weil seine Schwelle nie kalibriert wurde. Bis dahin hält jeder Verifier den ganzen Auszug, und das sagen wir lieber, als einen Schutz anzudeuten, den Sie noch nicht geben.',
  'bv-what-t':'Was Sie halten würden — und was Sie nie zu sehen bekommen',
  'bv-why-d':'Eine Registrierung wird erst angenommen, wenn <strong style="color:var(--text)">mehrere verschiedene Verifier</strong> sie bezeugt haben. Ein gestohlener Schlüssel genügt also nicht — ein Angreifer braucht ein ganzes Komitee. Und weil <strong style="color:var(--neon)">ein Mensch genau einen Validator-Schlüssel halten darf</strong>, heißt ein Komitee zu kaufen: so viele Menschen zu sein. Bei 100 Verifiern hat jemand, der 10 davon kontrolliert, weniger als eine Chance von 1 zu 1.000, ein ganzes Dreier-Komitee zu besitzen. Jede Person, die dazukommt, verkleinert diese Zahl. Das ist die eine Stelle, an der die Zahl der Teilnehmer die Sicherheit <em>ist</em>. <strong style="color:var(--text)">Diese Rechnung setzt einen Menschen je Verifier-Schlüssel voraus.</strong> Bei der Blockproduktion erzwingt die Kette das; bei Verifier-Schlüsseln prüft es heute der Betreiber bei der Aufnahme, die Kette noch nicht. Bis dahin ist die Zahl oben eine Obergrenze der Sicherheit, keine Messung.',
  'bv-why-t':'Warum jeder weitere Verifier das Netz schwerer zu unterwandern macht',
  'x-0-1-split-40-30':'0,1 % · Aufteilung 40/30/30',
  'x-0-8211-100-humans-sliding':'0 &#8211; 100 Menschen. Gleitende Vermögensobergrenze 5x &#8594; 25x. Aufbauphase.',
  'x-0-8211-2-years':'0 &#8211; 2 Jahre',
  'x-0-perfect-equality':'0 = vollkommene Gleichheit',
  'x-1-000-aeq-minted':'+1.000 AEQ geschöpft',
  'x-1-000-aeq-per-human':'1.000 AEQ je Mensch',
  'x-10-000-8211-1m-humans':'10.000 &#8211; 1 Mio. Menschen. Ziel: mindestens 10 unabhängige Knotenbetreiber.',
  'x-100-8211-10-000-humans':'100 &#8211; 10.000 Menschen. Obergrenze 25×. Ziel: mehr unabhängige Knotenbetreiber.',
  'x-100-maximum-concentration':'100 = maximale Konzentration',
  'x-1m-humans-global-ubi-at':'Ab 1 Mio. Menschen und Gini unter 0,30 — beides muss erfüllt sein. Globales Grundeinkommen im großen Maßstab.',
  
  
  
  'x-active-validators':'Aktive Validatoren',
  'x-add-aequitas-chain-to-metamask':'Fügen Sie die Aequitas-Chain zu MetaMask hinzu, um Ihr AEQ-Guthaben zu sehen, Überweisungen zu senden und direkt aus Browser oder Handy-Wallet mit dem V8-Vertrag zu arbeiten.',
  'x-admin-keys-or-governance-votes':'Admin-Schlüssel oder Abstimmungen',
  'x-aeq-activity':'AEQ-AKTIVITÄT',
  'x-aeq-reserve-tusd-reserve-k':'AEQ_reserve × tUSD_reserve = k (constant)',
  'x-aequitas-blockdag-nothing-wasted':'Aequitas-BlockDAG — nichts wird verworfen',
  'x-aequitas-chain':'Aequitas Chain',
  'x-aequitas-chain-blockdag':'Aequitas-Chain (BlockDAG)',
  'x-aequitas-implements-this-mathematically-ever':'Aequitas setzt das mathematisch um. Jeder verifizierte Mensch erhält genau 1.000 AEQ — Milliardär oder Kleinbauer, ohne Ausnahme. Feste Regeln — Liegegeld, Vermögensdeckel und tägliches Grundeinkommen — verhindern, dass sich Ungleichheit unbegrenzt anhäuft. Der Gini-Koeffizient wird aus den aktuellen Guthaben berechnet und ist für jeden überprüfbar.',
  'x-aequitas-index-g-100':'Aequitas Index = G × 100',
  'x-aequitas-now':'Aequitas Now',
  'x-aequitas-proof-of-humanity-chain':'Aequitas — Kette des Menschlichkeitsnachweises',
  'x-android-apk-direct-download':'Android-APK · Direkter Download',
  'x-architecture':'Aufbau',
  'x-automatic-on-chain':'automatisch auf der Kette',
  'x-bitcoin-gini':'Bitcoin Gini',
  'x-blockdag-directed-acyclic-graph':'BlockDAG (gerichteter azyklischer Graph)',
  
  'x-blockdag-proof-of-humanity':'BlockDAG + Menschlichkeitsnachweis',
  'x-blue-score':'„blauer Wert"',
  'x-both-blocks-are-kept-ghostdag':'Beide Blöcke bleiben erhalten — GHOSTDAG führt den gleichzeitigen mit ein und zählt ihn weiterhin für die verbindliche Reihenfolge.',
  'x-canonical-winner':'verbindlicher Gewinner',
  'x-comparable-to-the-usa-0':'Vergleichbar mit den USA (~0,41) oder Frankreich (~0,32). Im Bereich der meisten entwickelten Volkswirtschaften.',
  'x-confirm-ward-is-alive':'✓ BESTÄTIGEN, DASS DIE PERSON LEBT',
  'x-core-technology':'Kerntechnik',
  'x-daily-ubi-returns-to-all':'tägliches Grundeinkommen fließt an alle bestätigten Menschen zurück',
  'x-demurrage-0-5-mo':'Liegegeld (0,5–1 %/Monat)',
  
  'x-diagonal-line-perfect-equality':'Diagonale = vollkommene Gleichheit',
  'x-disconnect-wallet':'⊘ WALLET TRENNEN',
  'x-distinct-proposers-recent-blocks':'Verschiedene Erzeuger, jüngste Blöcke',
  'x-distribution':'📈 Verteilung',
  'x-elliptic-curve':'Elliptische Kurve',
  'x-entire-distribution':'gesamte Verteilung',
  'x-evm-compatible':'EVM-kompatibel',
  'x-fill-ghostdag-verdict-thin-ring':'Füllung = GHOSTDAG-Urteil · dünner Ring = Erzeuger · eine Spalte je Höhe. Für Einzelheiten über einen Block fahren.',
  'co-power-t':'Was ein Coordinator kann — und was nicht',
  'co-power-d':'Er <strong style="color:var(--text)">kann keinen Menschen erfinden</strong>. Eine bio_hash entsteht erst, wenn mehrere verschiedene Verifier sie bezeugt haben, und deren Schlüssel hat er nicht. Was er kann: eine <strong style="color:var(--text)">bestehende</strong> bio_hash an eine Wallet binden — ein unehrlicher könnte eine Zuteilung also auf eine Adresse seiner Wahl umlenken. Das ist eine echte Befugnis, sie wächst mit jedem zusätzlichen Coordinator, und wer über Vertrauen entscheidet, sollte den Unterschied kennen.',
  'x-ghostdag-2018-one-true-order':'GHOSTDAG (2018) — eine verbindliche Reihenfolge aus einem verworrenen Graphen',
  'x-ghostdag-knightdag':'GHOSTDAG + KnightDAG',
  'x-gini-coefficient':'Gini-Koeffizient',
  'x-gini-coefficient-0-1':'Gini-Koeffizient (0–1)',
  'x-gini-index-history':'Verlauf des Gini-Index',
  'x-gini-target-scandinavian-level':'Gini-Ziel (skandinavisches Niveau)',
  'x-github-open-source':'GitHub — Open Source',
  'x-go-1-24-chain-node':'Go 1.24 (chain) · Node.js (proof server)',
  'x-groth16-bn128':'Groth16 / BN128',
  'x-groth16-snarkjs-circom':'Groth16 / snarkjs / circom',
  'x-groth16-zkp-zero-knowledge':'Groth16-ZKP (Nullwissen)',
  'x-guardian-system-8212-human-failsafe':'Vertrauensperson &#8212; menschliche Absicherung für verlorene Wallets',
  'x-hash-wallet':'Hash / Wallet',
  'x-healthier-than-most-nations-on':'Gesünder als die meisten Länder der Erde. Vergleichbar mit Skandinavien (~0,27) und Deutschland (~0,31).',
  'x-higher-than-most-european-nations':'Höher als in den meisten europäischen Ländern — vergleichbar mit Brasilien (~0,53). Die Regeln ändern sich nicht mit dem Index; Liegegeld und Vermögensdeckel wirken ständig.',
  'x-honest-limitation':'Ehrliche Einschränkung:',
  'x-why-sybil-resistance':'Warum Sybil-Resistenz?','x-how-it-works':'Wie es funktioniert',
  'x-how-to-read-this-chart':'Wie diese Grafik zu lesen ist:',
  'x-https-aequitas-digital-rpc':'https://aequitas.digital/rpc',
  'x-humans-could-register':'Menschen könnten sich registrieren',
  'x-imagine-a-world-where-every':'„Stellen Sie sich eine Welt vor, in der jeder Mensch auf der Erde &#8212; gleich wo er geboren wurde, welche Sprache er spricht oder wie viel Geld seine Eltern hatten &#8212; ein gesichertes tägliches Einkommen erhält, einfach weil er ein Mensch ist. Nicht als Almosen. Als mathematisches Recht, durchgesetzt von Code, den keine Regierung und kein Konzern übergehen kann."',
  'x-inactive-escrow':'Treuhand bei Untätigkeit',
  'x-inactivity-timeline':'Zeitlauf bei Untätigkeit',
  'x-ip4-84-247-160-213':'/ip4/84.247.160.213/tcp/4001/p2p/12D3KooWFQyUpthkkVAii4ayMX4wpFGjDaGJxkNQXRBrmC2kx1gc',
  'x-bio-hash-random':'Zufallswert, ausgestellt nach der Gesichtsprüfung (nicht aus dem Gesicht abgeleitet)',
  'x-key-protections':'Wesentliche Schutzvorkehrungen:',
  'x-knightdag-2026-aequitas-s-own':'◆ KNIGHTDAG (2026) — Aequitas’ eigene Weiterentwicklung über GHOSTDAG mit festem K hinaus',
  'x-knightdag-secured':'· KnightDAG-gesichert',
  'x-libp2p-bootstrap-addresses':'LIBP2P BOOTSTRAP ADDRESSES',
  'x-libp2p-go-implementation':'libp2p (Go implementation)',
  'x-like-scandinavia-0-27':'Wie Skandinavien (~0,27)',
  'x-liquidity-pool-30':'Liquiditäts-Topf (30 %)',
  'x-loading-blocks':'Blöcke werden geladen …',
  'x-seite-neueste':"Neueste",
  'x-seite-neuer':"← Neuere",
  'x-seite-aelter':"Ältere →",
  'x-seite-gehe':"Zur Höhe",
  'x-pq-stempel':'Quantensicherer Stempel: Der Erzeuger hat diesen Block zusätzlich mit ML-DSA-65 unterschrieben (jeder 60. Block). Jeder Knoten prüft ihn.',
  'x-qg-titel':"Dezentrales Quantengeld",
  'x-qg-k-status':"Status",
  'x-qg-k-saetze':"Parametersätze (freigeschaltet von ⅔ der Prüfer)",
  'x-qg-k-noten':"Angemeldete Quanten-Noten",
  'x-qg-k-gedeckt':"Deckung im Topf",
  'x-qg-k-topf':"Topf-Adresse (zu ihr gibt es keinen Schlüssel)",
  'x-qg-hinweis':"Jeder kann eine Quanten-Note prägen; die Kette meldet sie einmal an, mit Deckung in AEQ, und jeder Empfänger prüft sie selbst. Einen Parametersatz schalten ⅔ der Prüfer frei – und erst, wenn Quanten-Hardware eine Note länger hält, als eine Zahlung dauert. Auf heutigen echten Chips lebt eine Note etwa 20 µs. Bis dahin schützt sich Aequitas mit Post-Quanten-Signaturen.",
  'x-qg-aktiv':"aktiv im Hauptnetz",
  'x-qg-ab':"aktiv im Hauptnetz ab",
  'x-qg-wartet':"Noch kein Parametersatz freigeschaltet – Noten lassen sich erst danach anmelden",
  'x-loading-topology':'Netzstruktur wird geladen …',
  'x-loading-transactions':'Überweisungen werden geladen …',
  'x-lorenz-curve':'Lorenz Curve',
  'x-lorenz-curve-aeq-distribution-across':'Lorenz-Kurve — AEQ-Verteilung über alle Menschen',
  
  'x-metamask-mobile-if-aeq-balance':'📱 MetaMask Mobile: zeigt das AEQ-Guthaben nach der Registrierung 0, dann unter Einstellungen → Netzwerke die Aequitas-Chain löschen und über diese Website neu hinzufügen',
  'x-metamask-mobile-if-aeq-shows':'📱 MetaMask Mobile: zeigt AEQ nach dem Hinzufügen 0, dann das Netzwerk löschen und mit dem Knopf oben neu hinzufügen.',
  'x-money-exists-because-people-exist':'Geld gibt es, weil es Menschen gibt. Also sollte jeder Mensch einen gleichen Anteil daran haben, allein weil er ein Mensch ist.',
  'x-money-exists-because-people-exist-2':'„Geld gibt es, weil es Menschen gibt. Nicht mehr und nicht weniger."',
  'x-most-unequal-currency-ever':'Ungleichste Währung aller Zeiten',
  'x-multi-validator-network':'Netz aus mehreren Validatoren',
  'x-n-lt-10-not-yet':'⚠ N&lt;10: noch nicht aussagekräftig',
  'x-no-snapshots-yet-first-one':'Noch keine Aufzeichnungen — die erste entsteht nach der nächsten Grundeinkommens-Ausschüttung.',
  'x-no-stake-blockchain':'Blockchain ohne Einsatz',
  'x-one-human-one-wallet-1':'Ein Mensch = eine Wallet = 1.000 AEQ',
  'x-p2p-protocol':'P2P-Protokoll',
  'x-paid-out-daily':'täglich ausgezahlt',
  'x-permanent-on-chain':'Dauerhaft · auf der Kette',
  'x-phase-roadmap-8212-the-path':'Phasenplan &#8212; der Weg zum globalen Maßstab',
  'x-phase-transitions-are-automatic-8212':'Das Protokoll bestimmt die Phase automatisch — Phase 0 bis 2 nach der Zahl der Menschen, Phase 3 erst bei 1 Mio. Menschen und einem Gini unter 0,30. Keine Governance-Abstimmung, kein Admin-Schlüssel. Die Phase ist ein Status: Vermögensobergrenze und Liegegeld hängen nicht davon ab, und die Knoten-Ziele setzt noch kein Code durch.',
  'x-postgresql-persistent':'PostgreSQL (dauerhaft)',
  'x-protocol-v7':'📜 Protocol V8',
  'x-provide-aeq-tusd-liquidity-to':'Stellen Sie AEQ/tUSD-Liquidität bereit und erhalten Sie 30 % aller Tauschgebühren, täglich ausgeschüttet.',
  'x-recorded-after-each-ubi-distribution':'Wird nach jeder Grundeinkommens-Ausschüttung festgehalten. Zeigt, wie sich die Gleichheit mit wachsendem Netz entwickelt. Niedriger ist besser — Ziel ist ein Gini unter 0,30.',
  'x-redistribution':'UMVERTEILUNG',
  'x-run-a-node':'⚙️ Node betreiben',
  'x-run-a-verifier':'⚙️ Verifier betreiben',
  'x-set-guardian':'🛡 VERTRAUENSPERSON FESTLEGEN',
  'x-swap-fees-0-1':'Überweisungs- & Swap-Gebühren (0,1 %)',
  'x-sybil-resistance-8212-current-state':'Sybil-Abwehr &#8212; der ehrliche Stand',
  'x-the-4-redistribution-mechanisms':'Die drei Umverteilungs-Töpfe',
  'x-the-core-innovation':'Der Kerngedanke',
  'x-the-matching-threshold-has-not':'Die Erkennungsschwelle ist noch nicht an echten Aufnahmen geeicht',
  'x-the-vision-8212-a-global':'Die Idee &#8212; ein weltweites Grundeinkommens-Protokoll',
  'x-the-year-is-2009-satoshi':'Wir schreiben 2009. Satoshi Nakamoto veröffentlicht Bitcoin. Zum ersten Mal kann Wert zwischen zwei beliebigen Menschen wandern, ohne Bank. Eine echte Revolution. Doch fast sofort läuft etwas schief.',
  'x-this-is-not-a-0815':'Das ist keine 08/15-Blockchain mit einem Block nach dem anderen. Aequitas betreibt einen echten BlockDAG, geordnet von GHOSTDAG — und seit 2026 gesichert durch KnightDAG, Aequitas’ eigene anpassungsfähige Weiterentwicklung davon. Von diesem Verfahren hängt am Ende jedes Guthaben, jede Auszahlung und jede Vermögensobergrenze ab, damit es eine einzige, unstrittige Geschichte gibt.',
  
  'x-traditional-blockchain-wasted-work':'Herkömmliche Blockchain — verworfene Arbeit',
  'x-trusted-verified-human':'vertrauenswürdiger, bestätigter Mensch',
  'x-two-validators-produce-at-once':'Zwei Validatoren erzeugen gleichzeitig → einer gewinnt, einer wird verworfen — verlorene Arbeit, und es deckelt, wie schnell das Netz sicher laufen kann.',
  'x-ubi-pool-20':'Grundeinkommens-Topf',
  'x-validators-pool-40':'Validatoren-Topf (40 %)',
  'x-view-source-on-github':'🐙 Quelltext auf GitHub ansehen',
  'x-wealth-cap-multiplier-bootstrap-slider':'Faktor der Vermögensobergrenze — gleitend in der Aufbauphase',
  'x-wealth-cap-overflow':'Überlauf der Vermögensobergrenze',
  'x-wealth-distribution-analysis':'Auswertung der Vermögensverteilung',
  'x-what-happens-when-someone-is':'Was geschieht, wenn jemand ins Krankenhaus kommt, inhaftiert wird oder stirbt? In den meisten Krypto-Systemen sind verlorene Wallets für immer verloren. Aequitas hat eine dreistufige Wiederherstellung bei Untätigkeit.',
  'x-what-is-a-guardian':'Was ist eine Vertrauensperson?',
  'x-what-is-and-is-not':'Was privat ist und was nicht:',
  'x-what-would-a-cryptocurrency-look':'„Wie sähe eine Kryptowährung aus, wenn man sie von Grund auf so entwürfe, dass sie zu jedem Menschen fair ist?"',
  'x-why-a-normal-blockchain-isn':'Warum eine gewöhnliche Blockchain nicht genügt',
  'x-worse-than-any-country-on':'Schlechter als jedes Land der Erde (Rekord Südafrika: ~0,63). Nähert sich Bitcoin (~0,85). Mit wenigen registrierten Menschen passiert das schnell; die Regeln bleiben dieselben.',
  'x-year-2-180d':'Jahr 2 +180 T',
  'x-zk-device-key-proof':'ZK-Beweis über den Geräteschlüssel',
  'swap-price-flat':'Keine Geschäfte in diesem Zeitraum — der Preis hat sich nicht bewegt. Der Chart funktioniert; der Markt ist ruhig.',
  'logo-sub':'MENSCHLICHKEITSNACHWEIS','phase0-badge':'Beta · Gesichtsprüfung','nav-register':'Registrieren','foot-launched':'Neustart bei null am 15.11.2026','foot-phase':'Beta','foot-quote':'Geld existiert, weil Menschen existieren. Nicht mehr und nicht weniger.',
  'nav-home':'Start','nav-why':'Warum Aequitas','nav-biz':'Für Unternehmen','nav-how':'So funktioniert’s','nav-join':'Mitmachen','nav-trans':'Transparenz','nav-explorer':'Explorer','nav-equality':'Gleichheit','nav-network':'Netzwerk','nav-exchange':'Umtausch',
  'reg-title':'🔐 Als verifizierter Mensch registrieren',
  'reg-disclaimer':'Beta: Jede Registrierung braucht die unterschriebene Bescheinigung eines unabhängigen Vergleichsdienstes — ein zweites Handy verschafft demselben Gesicht kein zweites Konto. Seit dem 3. Oktober 2026 läuft nur ein Vergleichsdienst (der zweite Server wurde abgeschaltet); bis wieder ein zweiter läuft, werden höchstens 25 neue Registrierungen je Tag angenommen. Seit dem Neustart am 30. September 2026 gilt das für jedes Konto im Netz. Was noch nicht stimmt: Die Fehlerraten sind nicht kalibriert (dafür braucht es ~1.000 Fremdpaare). Lebendigkeit: Verbindlich ist heute nur die Blickaufgabe; Farbblitze, Puls und Parallaxe werden gemessen, entscheiden aber noch nicht. Lies „ein Mensch, ein Konto“ als „geprüft, mit benannten Grenzen“ — nicht als „unmöglich zu umgehen“. Langfristig setzt Aequitas auf den Iris-Scan, um wirklich einen Menschen, eine Registrierung zu garantieren. Wie sich das zuverlässig und datenschutzfreundlich umsetzen lässt, daran wird jetzt gearbeitet; Hardware und Zeitplan stehen noch nicht fest.',
  'reg-disc-sum':'Beta-Hinweis: was schon gilt und was noch nicht (aufklappen)',
  'beta-why':'<strong>Wozu die Beta dient:</strong> Sie prüft, ob ein Mensch wiedererkannt werden kann, ohne dass jemand sein Bild oder ein vollständiges Gesichts-Template behält. Foto und vollständige Gesichtsbeschreibung werden nach wenigen Sekunden gelöscht; jeder Vergleichsdienst behält nur einen 64-Byte-Auszug (512 Ja/Nein-Werte). Aus ihm lässt sich das Gesicht nicht rekonstruieren, er erkennt aber eine zweite Registrierung desselben Menschen. Das ist die Grundlage für den Iris-Scan, der nach demselben Prinzip arbeiten soll. <strong>Stand heute:</strong> Jeder Dienst hält noch den ganzen Auszug. Ihn so aufzuteilen, dass kein Dienst ihn ganz hat, ist gebaut und getestet, aber noch nicht aktiv; die Fehlerraten sind noch nicht kalibriert.',
  'reg-sub':'Treten Sie dem Aequitas-Netz bei und erhalten Sie Ihren 1.000-AEQ-Startzuschuss. Die Registrierung ist einmalig und dauerhaft. Sie ist in der Beta: geprüft, mit benannten Grenzen — siehe Beta-Hinweis unten.',
  'app-title':'REGISTRIERUNG NUR ÜBER ANDROID-APP',
  'app-text':'Die Registrierung läuft nur in der Android-App: eine kurze Gesichtsaufnahme, geprüft von einem unabhängigen Vergleichsdienst (derzeit einer; im Normalbetrieb mindestens zwei). Danach werden <strong style="color:var(--gold)">1.000 AEQ automatisch gutgeschrieben</strong>. Was gespeichert wird und was nicht: Schritt 1 und der Beta-Hinweis unten.',
  's1t':'Verbinden','s1d':'Die App nimmt Ihr Gesicht und eine kurze Lebendigkeitsfolge auf (Blinzeln, Blick zu einer zufälligen Seite, Farbblitze) und schickt sie an die Vergleichsdienste (derzeit einer, siehe Beta-Hinweis). Diese vergleichen das Gesicht mit allen, die mit Gesicht registriert sind. Das Foto wird nach Sekunden verworfen; nur ein 64-Byte-Auszug bleibt.',
  's2t':'Beweisen','s2d':'Ein Groth16-ZK-Beweis bindet Ihren bio_hash in ein Commitment (Poseidon aus bio_hash, Wallet und einem Salt), ohne ihn preiszugeben. Der Proof-Server stellt ihn nur mit der Wallet-Bindung und der signierten Bescheinigung der Vergleichsdienste (derzeit einer) aus, und der Nullifier lässt sich nur einmal verbrauchen — dasselbe Gesicht zählt also nicht zweimal.',
  's3t':'Erhalten','s3d':'Registrierung auf Aequitas BlockDAG innerhalb von 1 Sekunde bestätigt · 1.000 AEQ sofort gutgeschrieben · Ihre Identität ist dauerhaft als verifizierter Mensch gespeichert',
  'priv-bar':'🔒 Beta · Gesichtsprüfung durch einen unabhängigen Vergleichsdienst (derzeit einer) · Signierte Bescheinigung Pflicht · Groth16-ZKP · Nur ein 64-Byte-Auszug bleibt',
  'conn-wallet':'VERBUNDENE WALLET','proof-recv':'⚡ ZK-BEWEIS EMPFANGEN','proof-hint':'Wallet verbinden um zu registrieren',
  'btn-conn':'🦊 METAMASK VERBINDEN','btn-reg':'🔐 ON-CHAIN REGISTRIEREN','reg-apk-note':'Die Registrierung braucht die App mit Gesichtsprüfung (app.apk von dieser Seite; nehmen Sie die aktuelle Version, damit eine Abweisung ihre Widerspruchs-Kennung zeigt).',
  'btn-wc':'🔗 WALLETCONNECT VERBINDEN',
  'reg-log-hint':'// Die App registriert Sie selbst. Die Knöpfe oben brauchen Sie nur, wenn ein Link mit fertigem Beweis Sie hierher gebracht hat.',
  'reg-details':'Registrierungsdetails','k-network':'Netzwerk','k-chainid':'Chain-ID','k-grant':'UBI-Zuteilung',
  'k-fee':'Gasgebühr','free':'0,1 % Protokollgebühr — kein EVM-Gas','k-limit':'Registrierungen','k-limit-v':'Einmal pro Mensch · permanent · unveränderlich',
  'k-bio':'Gesicht','never-stored':'Fotos nach Sekunden verworfen — jeder Vergleichsdienst behält nur einen 64-Byte-Auszug',
  'k-proof':'Beweissystem','k-conf':'Bestätigung','k-conf-v':'Innerhalb von 1 Sekunde (1 Block)',
  'k-sybil':'Sybil-Schutz','k-sybil-v':'Beta: eine Identität pro Gesicht · Bescheinigung Pflicht · Schwelle noch nicht kalibriert',
  's-height':'Blockhöhe',
  's-humans':'Verifizierte Menschen',
  's-supply':'Gesamtmenge',
  's-uptime':'Laufzeit',
  'k-chain':'Chain-Name','k-symbol':'Symbol','k-btime':'Blockzeit',
  'k-cons':'Konsens','k-storage':'Speicher','k-dec':'Dezimalstellen',
  'btn-add-mm':'+ AEQUITAS-NETZWERK HINZUFÜGEN',
  'humans-title':'Verifizierte Menschen auf der Aequitas Chain',
  
  
  
  
  'reg-humans':'Registrierte Menschen','h-desc':'Jede Adresse unten ist ein registrierter Mensch, dem genau 1.000 AEQ gutgeschrieben wurden. Jede Registrierung hat eine Gesichtsprüfung gegen alle früheren Registrierungen durch unabhängige Dienste durchlaufen, belegt mit einem ZK-Beweis — seit dem Neustart am 30. September 2026 ohne Ausnahme. Das Register ist dauerhaft, unveränderlich und auf der Kette.',
  'no-humans':'Noch keine Menschen registriert.\n\nLaden Sie die Aequitas Android App herunter und seien Sie der erste Mensch auf der Chain!',
  'reg-stats':'Registrierungsstatistiken','total-humans':'Gesamtmenschen',
  'idx-title':'Aequitas-Index — Echtzeit-Wirtschaftsgleichheits-Score',
  'idx-desc':'Der Aequitas-Index wird aus dem <strong style="color:var(--teal)">Gini-Koeffizienten</strong> abgeleitet — dem internationalen Standard zur Messung wirtschaftlicher Ungleichheit, genutzt von Weltbank, OECD und UN. Er erfasst die vollständige Bilanzverteilung aller verifizierten Menschen gleichzeitig. <strong style="color:var(--neon)">0 = perfekte Gleichheit</strong> (jede Wallet hält gleich viel AEQ). <strong style="color:var(--red)">100 = totale Konzentration</strong> (eine Wallet hält alles). Bitcoin-Gini ≈ 0,85 (Index 85) · Südafrika (Weltrekord) ≈ 0,63 · Skandinavien ≈ 0,27 · Aequitas-Langzeitziel: Gini unter 0,30 (Index unter 30) — vergleichbar mit den gleichheitsstärksten Industrieländern, automatisch durchgesetzt durch den Vermögensobergrenze-Mechanismus.',
  'gini-what-title':'Was ist der Gini-Koeffizient?',
  'gini-what-text':'Entwickelt vom italienischen Statistiker Corrado Gini (1912). Misst die Vermögensverteilung durch Vergleich mit einer perfekt gleichen Verteilung — visualisiert als Lorenz-Kurve. Skala: 0 (alle halten gleich viel) bis 1 (eine Person hält alles). Genutzt von Weltbank, OECD, UN. Referenzwerte: Bitcoin ≈ 0,85 · Südafrika (Weltrekord) ≈ 0,63 · USA ≈ 0,41 · Deutschland ≈ 0,31 · Schweden ≈ 0,27 · Aequitas-Langzeitziel: Gini unter 0,30 — vergleichbar mit Skandinavien und Deutschland, durchgesetzt durch den Vermögensdeckel (Bootstrap: gleitender Deckel 5×→25× pro Mensch). Phase 3 (Reife) wird erst mit 1 Mio. Menschen und einem Gini unter 0,30 erreicht.',
  'gini-calc-title':'Wie wird der Aequitas-Index berechnet?',
  'gini-calc-text':'Alle AEQ-Guthaben verifizierter Menschen werden erfasst. Die Formel berechnet die mittlere absolute Differenz zwischen allen möglichen Paaren von Guthaben, normiert mit der Bevölkerung zum Quadrat (n²) und dem mittleren Guthaben (x̄). Ergebnis 0–1 mal 100 = Aequitas-Index. Der Knoten berechnet ihn aus den aktuellen Guthaben; nach jeder täglichen Grundeinkommens-Auszahlung wird ein Stand für den Verlaufsgraphen gespeichert.',
  'gini-why-title':'Warum Gini — und nicht eine einfachere Kennzahl?',
  'gini-why-text':'Ein einfaches Verhältnis „Reichste zu Ärmste“ lässt sich leicht austricksen: 10.000 Wallets könnten eine geringe Spanne zeigen, während 90 % der AEQ in 100 Händen liegen — der Gini erkennt das, ein Verhältnis nicht. Er erfasst die gesamte Verteilung über alle verifizierten Menschen in einer Zahl, die jeder nachrechnen kann. Er ist eine Messung, kein Stellhebel: Phasen und Vermögensdeckel richten sich nach der Zahl registrierter Menschen, und die Umverteilungsregeln stehen fest im Protokoll. Niemand kann den Messwert verändern.',
  'curr-idx':'Aktueller Index','bar-0':'0 — Perfekte Gleichheit','bar-100':'100 — Max. Ungleichheit','wcap-lbl':'Aktuelle Vermögensobergrenze:','wcap-mult':'Multiplikator:','wcap-avg':'Fair Share:',
  'gini':'Gini-Koeffizient','gini-desc':'0 = gleich · 1 = ungleich',
  'supply-desc':'Immer = Menschen × 1.000 AEQ',
  'phase':'Protokollphase','phase-desc':'Automatisch nach Menschenanzahl',
  'humans-desc':'Gesichtsgeprüfte Registrierungen',
  'pools-title':'Umverteilungspools',
  'pools-desc':'Überweisungsgebühren gehen zu 100 % ins UBI. Swap-Gebühren werden aufgeteilt: 40 % Validatoren / 30 % Liquiditätsgeber / 30 % UBI. Liegegeld, die Ausstiegsabgabe von 2 % und Überschüsse über der Grenze gehen zu 100 % ins UBI. Niemand kann aus einem Topf auszahlen, auch nicht mit dessen Schlüssel; nur das Protokoll verteilt, täglich.',
  'vel-pool':'Validatoren-Pool',
  'liq-pool':'Liquiditäts-Pool',
  'ubi-pool':'UBI-Pool',
  'phases-title':'Protokollphasen',
  'phases-desc':'Die Grenze für Menschen nutzt in Phase 0 einen Startmultiplikator: max(5, min(N, 25))× den fairen Anteil (1.000 AEQ pro Mensch). Bei 1–4 Menschen: 5× der faire Anteil. Jeder neue Mensch fügt 1× hinzu. Ab 25 Menschen: dauerhaft 25× = 25.000 AEQ. Alle Übergänge laufen automatisch nach Anzahl der Menschen. Die Grenze gilt nur für Menschen: Unternehmen haben keine feste Grenze und zahlen stattdessen Liegegeld; sonstige Adressen halten höchstens 1.000 AEQ.',
  'p0':'Bootstrap · &lt;100 Menschen · Vermögensobergrenze: max(5,min(N,25))× Durchschnitt · Gleitet 5×→25× bis zum 25. Menschen · Derzeit aktiv',
  'p1':'Wachstum · 100–10.000 Menschen · Vermögensobergrenze: 25× Fair Share = 25.000 AEQ',
  'p2':'Stabilität · 10.000–1M Menschen · Vermögensobergrenze: 25× Fair Share = 25.000 AEQ',
  'p3':'Reife · ab 1 Mio. Menschen und Gini unter 0,30 · Vermögensobergrenze: 25× Fair Share = 25.000 AEQ',
  'wealth-cap-explain':'Die Grenze für Menschen in Phase 0 (Start) ist max(5, min(N, 25))× der faire Anteil von 1.000 AEQ, wobei N = registrierte Menschen. 1–4 Menschen: 5×. Jeder neue Mensch fügt 1× hinzu. Ab 25 Menschen: dauerhaft 25× = 25.000 AEQ. Unternehmen haben keine feste Grenze (sie zahlen Liegegeld); sonstige Adressen halten höchstens 1.000 AEQ.',
  'demurrage-title':'Liegegeld: ein Anreiz zum Umlauf',
  'demurrage-desc':'Seit dem 26. September 2026 zahlt Geld, das ungenutzt liegt, eine kleine Abgabe, die von der Kontoart abhängt. Alltag und normales Sparen bleiben unberührt, und die Abgabe geht zu 100 % ins Grundeinkommen.',
  'dem-rate-k':'Sätze','dem-rate-v':'Menschen: 0,5 %/Monat über 5.000 AEQ · Unternehmen: 0,5 %/Monat über 1,5 Monatsumsätzen, 1 % über 3 Monatsumsätzen · Sonstige Adressen: 1 %/Monat',
  'dem-grace-k':'Freibeträge','dem-grace-v':'Menschen: 5.000 AEQ Erspartes · Unternehmen: 1,5 Monatsumsätze, mindestens 2.000 AEQ; im ersten halben Jahr nie mehr als ein Mensch (bis 25.000 AEQ), einmal je Mensch im Jahr',
  'dem-reset-k':'Umsatz','dem-reset-v':'Durchschnitt der letzten 90 Tage oder der letzten 12 Monate, wenn der höher ist (Saisonbetriebe). Einkäufe zählen bis 9.000 AEQ je Mensch und Quartal; zwischen Unternehmen zählt nur der Überschuss, Kreise bringen also nichts; Löhne, eigene Einzahlungen und Umtausch in AEQ zählen nicht',
  'dem-dest-k':'Verfallenes AEQ geht an','dem-dest-v':'Grundeinkommens-Topf (100%) — gleich verteilt an alle Menschen',
  'dem-warn-k':'Transparenz','dem-warn-v':'Die erwartete Abgabe pro Monat wird für jede Adresse angezeigt (/api/wirtschaft/konto); verrechnet wird einmal am Tag, vor der Ausschüttung des Grundeinkommens',
  'story-title':'Die Geschichte von Aequitas — Warum es das gibt',
  'nodes-title':'Aktive Nodes — Aktuelle Netzwerktopologie',
  'nodes-desc':'Das Aequitas-Netzwerk betreibt derzeit mehrere geografisch verteilte Nodes (aktuelle Anzahl oben). Alle nehmen an Blockproduktion, Statussynchronisation und API-Bereitstellung teil. Sie kommunizieren per libp2p und synchronisieren Blockzustände via HTTP. Das Netzwerk ist für zusätzliche Nodes ausgelegt — jeder Betreiber kann beitreten.',
  'run-node-title':'Eigenen Node betreiben — Das Netzwerk sichern',
  'run-node-desc':'Jeder registrierte Mensch kann einen Aequitas-Knoten betreiben — kein Einsatz, kein Krypto-Wissen, ein Befehl. Der Knoten führt die ganze Kette und prüft jeden Block selbst nach. Mit sich verbunden wird er mit einer Bestätigung in der App; der private Schlüssel Ihrer Wallet kommt nie auf den Server. <strong style="color:var(--text)">Ein Mensch, ein Validator:</strong> Ein Knoten, dessen Betreiber kein registrierter Mensch ist, wird abgewiesen. Blockproduzenten nimmt der Betreiber heute noch von Hand auf, bis jeder Knoten jeden Wert eines Blocks selbst nachrechnet. Sie erhalten täglich einen Anteil am Validators-Pool (40 % aller Swap-Gebühren), gewichtet nur nach den Minuten des Tages, in denen ihr Knoten dabei war.',
  'bootstrap-title':'Neuen Node verbinden','bootstrap-desc':'Für einen eigenen Aequitas-Node ist kein Einstiegspunkt zu konfigurieren — die Validator-Adressen sind fest eingebaut. Ihr Node registriert sich automatisch, synchronisiert den vollständigen Chain-Zustand und nimmt an der Blockproduktion teil. PRIMARY_NODE_URL nur setzen, wenn Sie bewusst einen bestimmten Einstiegspunkt festlegen wollen.',
  'tech-title':'Technische Spezifikationen','mm-config':'MetaMask-Konfiguration',
  'k-lang':'Sprache','k-src':'Quellcode','evm-yes':'Ja — JSON-RPC /rpc · MetaMask-kompatibel',
  'proto-label':'Aequitas V8 Protokoll — Technische Dokumentation',
  'ca-title':'Contract- & Netzwerk-Adressen','ca-text':'Chain: Aequitas Chain (Chain ID: <span class="aeq-cid-voll">—</span>)<br>RPC: __RPC__<br><br>BioVerifier (Groth16 On-Chain-Verifier): 0xc369D27b49DE017d113Bbcb9A1884a9e745B6BE2<br>AequitasV8 (Haupt-Contract): 0x20D271028f32577FCd07b4583A8e0E4eBBdB4F78',
  'ca-desc':'AequitasV8 führt das Register der Menschen: jeden Nullifier und jedes Commitment genau einmal, und wer ein registrierter Mensch ist. Außerdem zeigt es Wallets die Kontostände (ERC-20-Ansicht). Alles andere — Kontostände, Grundeinkommen, Vermögensgrenze, Abgaben, Gebühren — bucht die Kette selbst (Go L1): Eine Überweisung an den Vertrag wird vor der EVM abgefangen und dort gebucht, in unter einer Sekunde, ohne EVM-Gas, mit 0,1 % Gebühr.<br><br>Eine Registrierung braucht dreierlei: einen Groth16-Zero-Knowledge-Beweis, der auf dem Handy entsteht, die unterschriebenen Bescheinigungen der Gesichtsprüfung und die eigene Unterschrift des Menschen (EIP-712) über genau diesen Beweis, dieses Netz und eine Frist. Der BioVerifier-Vertrag prüft den Beweis in etwa 10 ms auf der Kette, und die Kette weist jeden Nullifier ab, den sie schon kennt — ohne je einen Namen, eine Identität oder biometrische Daten zu erfahren.<br><br>Was hier neu ist: Das Register hat keinen Eigentümer, keine Admin-Funktion und keinen Upgrade-Pfad, und der Code, der es ausführt, ist offen und aus diesem Repository nachbaubar. Vertrauen braucht es weiterhin für den Betrieb der Knoten selbst — und der ehrliche Weg, das zu verringern, sind mehr unabhängige Validatoren und Verifier, nicht ein stärkerer Satz an dieser Stelle.',
  'h-what':'Was ist ein verifizierter Mensch?','h-what-t':'Ein verifizierter Mensch ist eine Wallet-Adresse, für die nachgewiesen ist, dass sie zu jemandem gehört, dessen Gesicht nicht bereits registriert ist. Unabhängige Vergleichsdienste müssen mehrheitlich zustimmen, und auf die Kette gelangt nur ein Groth16-ZK-Beweis — kein Bild und keine Vorlage. <strong style="color:var(--gold)">Bis zum 23.08.2026 wurde damit ein Gerät verifiziert, nicht ein Mensch; das ist nicht mehr so.</strong>',
  'h-zkp':'Zero-Knowledge-Proof-System','h-zkp-t':'Aequitas nutzt Groth16 auf BN128 — dieselbe Kurve wie Ethereum und Zcash. Beweis: ~200 Byte. Prüfung: ~10 ms. commitment = Poseidon(bioHash, wallet, deviceSalt), nullifier = Poseidon(bioHash). Der Nullifier stammt vom Gesicht, nicht vom Telefon: ein zweites Gerät hilft demselben Menschen nicht zu einer zweiten Anmeldung, und ein verlorenes Telefon kostet die Registrierung nicht. Poseidon statt Multiplikation, weil der Nullifier der früheren Schaltung umkehrbar war — jeder hätte daraus den bioHash zurückrechnen können.',
  'h-sybil':'Sybil-Resistenz — Aktueller Stand','h-sybil-t':'Der Proof-Server weist eine Registrierung ohne die unterschriebene Bescheinigung der Vergleichsdienste (derzeit einer) ab — dasselbe Gesicht kann also nicht zweimal registriert werden, auch nicht über verschiedene Geräte, was ein Geräteschlüssel nie konnte. Seit dem Neustart am 30. September 2026 hat jedes Konto im Netz diese Prüfung durchlaufen. Benannte Grenze: Die Vergleichsschwelle ist nicht an echten Aufnahmen kalibriert: Die Kryptographie ist exakt, die Biometrie darunter ist eine Messung, deren Fehlerrate nicht beziffert ist. Lebendigkeit: Verbindlich ist heute nur die Blickaufgabe; Farbblitze, Puls und Parallaxe werden gemessen und entscheiden, sobald sie kalibriert sind.',
  'h-global':'Globale finanzielle Inklusion','h-global-t':'Kein Bankkonto, keine Kreditkarte, keine Vorerfahrung mit Kryptowährungen nötig. Nur ein Android-Smartphone mit Kamera. Aequitas ist so entworfen, dass es für jeden Menschen auf der Erde zugänglich ist.',
  'h-bio-hw':'Identitätsverifikation — Roadmap','h-bio-hw-t':'Heute (Beta): eine Gesichtsprüfung durch unabhängige Vergleichsdienste, deren Mehrheit zustimmen muss (seit dem 3. Okt. 2026 läuft nur einer, deshalb höchstens 25 neue Registrierungen je Tag, bis ein zweiter läuft), und ein Proof-Server, der Registrierungen ohne ihre signierten Bescheinigungen abweist. Gespeichert wird nur ein 64-Byte-Auszug, nie das Foto oder ein ganzes Template. Die Schwelle ist noch nicht an echten Aufnahmen kalibriert — dafür braucht es etwa 1000 Impostor-Paare, bevor irgendeine Zahl genannt wird. Geplant: diese Kalibrierung, verbindliche Lebendigkeit aus den Signalen, die schon gemessen werden (Farbblitze, Puls, Parallaxe), ein gestaffelter Zuschuss bei unsicheren Aufnahmen und eine Duplikatprüfung, bei der kein Dienst auch nur den ganzen Auszug hält. Langfristig setzt Aequitas auf den Iris-Scan, um wirklich 1 Mensch = 1 Registrierung zu gewährleisten. Wie das zuverlässig und datenschutzfreundlich umgesetzt werden kann, daran wird derzeit gearbeitet; Hardware und Zeitplan stehen noch nicht fest.',
  'poa-title':'1. LEBENSNACHWEIS — Inaktive Guthaben-Rückgewinnung','poa-text':'<p>Was passiert mit AEQ wenn Menschen sterben oder dauerhaft handlungsunfähig werden? Bei Bitcoin und den meisten Kryptowährungen bedeuten verlorene Wallets dauerhaft verlorene Menge. Aequitas löst dies durch ein mehrstufiges Inaktivitäts-Rückgewinnungssystem: Wenn eine Wallet über einen längeren Zeitraum keine Aktivität zeigt, wird ihr Guthaben schrittweise über den UBI-Pool zur Gemeinschaft zurückgeführt.</p>',
  'poa-box':'Jahr 0–2: Normale Nutzung — keine Einschränkungen<br>Jahr 2: Warnung 1 — Guardian kann im Namen antworten<br>Jahr 2 + 60 Tage: Warnung 2 — steigende Dringlichkeit<br>Jahr 2 + 120 Tage: Warnung 3 — letzte Benachrichtigung<br>Jahr 2 + 180 Tage (insgesamt 2,5 Jahre, Tag 910): AEQ in persönliches TREUHANDKONTO verschoben (noch rückgewinnbar)<br>Jahr 4 (Tag ~1460): Bei weiter Inaktivität — Treuhand an UBI-Pool freigegeben',
  'guard-text':'<p>Was wenn jemand hospitalisiert, inhaftiert oder anderweitig monatelang nicht in der Lage ist auf sein Gerät zuzugreifen? Das Guardian-System erlaubt einer vertrauenswürdigen Person — einem anderen verifizierten Menschen — zu bestätigen dass der Wallet-Inhaber noch lebt, wodurch verhindert wird dass sein AEQ ins Treuhandkonto verschoben wird. Der Guardian hat strikt null finanziellen Zugang: Er kann nur eine einzige Funktion aufrufen die den Inaktivitätstimer zurücksetzt. Er kann unter keinen Umständen Gelder verschieben, ausgeben oder darauf zugreifen.</p>',
  'guard-box':'1 Guardian pro Mensch · muss ein verifizierter Mensch auf Aequitas sein<br>Guardian kann NUR confirmAlive() aufrufen — null Transaktionsrechte<br>Guardian KANN KEINE Gelder verschieben, AEQ übertragen oder auf die Wallet zugreifen<br>Maximal 3 Schutzbefohlene pro Guardian (verhindert Zentralisierung des Vertrauens)<br>7-Tage-Zeitsperre bei Guardian-Zuweisung (verhindert erzwungene Zuweisung)<br>Keine zirkulären Guardian-Beziehungen erlaubt',
  'dem-title':'3. LIEGEGELD: Schutz gegen Horten',
  'dem-box':'Menschen: 0,5 %/Monat nur auf den Teil über 5.000 AEQ; Alltag und Sparen bleiben unberührt<br>Unternehmen: bis 1,5 Monatsumsätze frei (mindestens 2.000 AEQ), dann 0,5 %/Monat, über 3 Monatsumsätzen 1 %/Monat<br>Sonstige Adressen: 1 %/Monat, höchstens 250 AEQ<br>Täglich verrechnet, 100 % ins Grundeinkommen (nicht vernichtet)',
  'dem-text':'<p>Historische Vorbilder: Das Wörgl-Experiment (Österreich, 1932) nutzte Schwundgeld und senkte die Arbeitslosigkeit in einem Jahr um 25 %. Der Chiemgauer (Deutschland, 2003) läuft seit über 20 Jahren erfolgreich mit einem ähnlichen Mechanismus.</p><p>Diese Regeln gelten seit dem 26. September 2026 und unverändert im Netz, das am 30. September 2026 neu gestartet ist.</p>',
  'cap-title':'4. VERMÖGENSOBERGRENZE — Mathematische Fairness-Durchsetzung','cap-box':'Grenze für Menschen: max(5,min(N,25))× der faire Anteil (1.000 AEQ)<br>1–4 Menschen: 5× · +1× pro Mensch · ab 25: dauerhaft 25×<br>Überschuss wird sofort umverteilt · Unternehmen: keine feste Grenze, dafür Liegegeld · Sonstige Adressen: höchstens 250 AEQ',
  'ubi-title':'5. UNIVERSELLES GRUNDEINKOMMEN — Tägliche Umverteilung','ubi-box':'Quellen: Überweisungsgebühren (100 %) · Swap-Gebühren (30 %) · Liegegeld · Ausstiegsabgabe (2 %) · Überschuss über der Grenze · Inaktivitäts-Treuhand<br><br>Täglich: Der UBI-Topf wird zu gleichen Teilen an alle registrierten Menschen verteilt. Danach steht er auf null und füllt sich laufend neu.',
  'inf-title':'6. KEINE ALGORITHMISCHE INFLATION — Feste Mengenformel','inf-box':'Die EINZIGE Regel, die neues AEQ schafft: ein neuer verifizierter Mensch registriert sich.<br><br>Gesamtmenge = Verifizierte Menschen × 1.000 AEQ<br><br>Ehrlich, während der Beta: Diese Regel wendet der Knoten an, der Blöcke erzeugt – heute ein einziger Knoten des Betreibers, mit einem einzigen Vergleichsdienst. Andere Knoten können noch nicht selbst prüfen, ob eine Registrierung die Gesichtsprüfung bestanden hat. Bis diese Prüfung Teil des Konsenses ist, könnte der Betreiber AEQ erzeugen. Eine Gründer-Zuteilung gab es nicht.',
  'btn-download-app':'AEQUITAS APP HERUNTERLADEN',
  'swap-title':'🔄 Tausche AEQ ↔ tUSD',
  'swap-sub':'Tauschen Sie AEQ gegen tUSD (ein simulierter Test-Dollar) über den nativen Liquiditäts-Pool. 0,1% Gebühr für Swaps; gewöhnliche AEQ-Transfers tragen ebenfalls 0,1 % Protokollgebühr (kein EVM-Gas).',
  'swap-priv-bar':'🔒 0,1% Swap-Gebühr · AEQ-Transfers 0,1 % Protokollgebühr (kein EVM-Gas) · tUSD Testwährung ohne realen Wert',
  'swap-your-aeq':'Dein AEQ','swap-your-tusd':'Dein tUSD',
  'swap-fee-est':'Protokollgebühr (0,1%)','swap-details-hdr':'Swap-Details',
  'swap-out-lbl':'Du erhältst (ca.)','swap-impact-lbl':'Preisauswirkung','swap-rate-lbl':'Wechselkurs',
  'swap-btn-go':'🔄 TAUSCHEN',
  'swap-log-hint':'// Wallet verbinden um zu tauschen...',
  'swap-no-liquidity':'Noch kein tUSD?','swap-faucet-desc':'Registrierte Menschen können einmalig Test-tUSD beanspruchen',
  'swap-btn-faucet':'💧 TEST-tUSD BEANSPRUCHEN',
  'swap-addliq-title':'Liquidität bereitstellen','swap-addliq-desc':'Zahlen Sie als Erste oder Erster ein — Ihr Verhältnis legt den Startpreis fest.',
  'swap-btn-addliq':'💧 LIQUIDITÄT HINZUFÜGEN',
  'swap-lp-title':'Deine LP-Position','swap-lp-share':'Pool-Anteil','swap-lp-withdrawable':'Auszahlbar',
  'swap-lp-pct-label':'% Ihrer Position','swap-lp-youget':'Sie erhalten','swap-btn-removeliq':'🔥 LIQUIDITÄT ENTFERNEN',
  'swap-pool-title':'AEQ / tUSD — Pool-Status',
  'swap-pool-aeq':'AEQ-Reserve','swap-pool-tusd':'tUSD-Reserve','swap-pool-price':'Spot-Preis',
  'swap-depth-lbl':'Pool-Zusammensetzung',
  'amm-title':'x × y = k — Konstantprodukt-AMM',
  'amm-text':'Wenn Sie AEQ gegen tUSD tauschen, wächst die AEQ-Reserve und die tUSD-Reserve schrumpft — ihr Produkt bleibt immer gleich k. Jeder Swap bewegt den Preis. Größere Swaps relativ zur Pool-Größe führen zu größerer Preisauswirkung. Die 0,1% Gebühr wird vor Anwendung der Formel abgezogen — so verdient der Pool an jedem Trade.',
  'swap-fee-bps':'Swap-Gebühr',
  'swap-pools-addr-title':'Tokenomics-Pool-Adressen',
  'swap-validators':'Validatoren (40%)','swap-lps':'Liquiditätsanbieter (30%)','swap-ubi':'UBI-Pool (30%)','swap-treasury':'Schatzkammer (0%)',
  'ubi-hero-title':'UNIVERSELLES GRUNDEINKOMMEN — UBI-POOL',
  'ubi-hero-sub':'Akkumuliert — nächste Ausschüttung gleichmäßig an alle verifizierten Menschen in:',
  'ubi-hero-sub-empty':'Topf leer seit der letzten Ausschüttung um 20:00. Er füllt sich aus Überweisungsgebühren, Swap-Gebühren (30 % von 0,1 %), Liegegeld, Ausstiegsabgabe und Überschüssen über der Grenze.',
  'ubi-time-bar-lbl':'Zeit bis zur täglichen Auszahlung (20:00 Berlin)',
  'ubi-bal-lbl':'aktuelles Pool-Guthaben',
  'ubi-hero-desc':'Gleichmäßig unter allen verifizierten Menschen aufgeteilt · alle 24h ausgezahlt · Pool setzt auf null zurück · kein Mindestguthaben nötig',
  'ubi-how-fills':'Wie der UBI-Pool sich füllt',
  'ubi-src-swap':'Swap-Gebühren','ubi-src-swap-d':'Jeder AEQ↔tUSD-Swap trägt 30% seiner 0,1% Gebühr bei. Mehr Handelsaktivität = schnelleres Auffüllen.',
  'ubi-src-dem':'Liegegeld','ubi-src-dem-d':'Menschen über 5.000 AEQ (0,5 %/Monat), Unternehmen über 1,5 Monatsumsätzen (0,5–1 %/Monat) und sonstige Adressen (1 %/Monat). Täglich verrechnet, 100 % gehen ins UBI. Ab 26. Sept. 2026.',
  'ubi-src-cap':'Vermögensobergrenze-Überschuss','ubi-src-cap-d':'Bei Menschen über dem Deckel (25× der faire Anteil = 25.000 AEQ; niedriger, solange weniger als 25 Menschen registriert sind: 1.000 AEQ je Mensch, mindestens 5.000) wird der Überschuss sofort umverteilt. 100 % fließen ins Grundeinkommen. Unternehmen haben keinen festen Deckel.',
  'pools4-header':'Die drei Umverteilungs-Pools',
  'vel-pool-desc':'40 % der Swap-Gebühren → jeder verifizierte Mensch, der einen Validator betreibt, bekommt den gleichen Anteil – gewichtet nur nach den Minuten, die sein Knoten an dem Tag online war.',
  'liq-pool-desc':'30 % der Swap-Gebühren → Anbieter von AEQ/tUSD-Liquidität, anteilig nach ihrem LP-Anteil. Tiefere Liquidität = geringere Preisauswirkung für alle.',
  'ubi-pool-desc':'100 % der Überweisungsgebühren + 30 % der Swap-Gebühren + 100 % von Liegegeld, Ausstiegsabgabe und Überschuss über der Grenze → alle 24 Stunden zu gleichen Teilen an alle verifizierten Menschen.',
  'ubi-see-above':'siehe Countdown oben','ubi-timer-above':'⏰ Countdown oben angezeigt',
  'usp-headline':'Zum ersten Mal in der Geschichte — alle starten gleich',
  'usp-sub':'Ein Android-Smartphone genügt. Kein Bankkonto, keine Kreditkarte, keine Vorkenntnisse, keine Investition.',
  'usp-c1-title':'0,1 % Gebühr · kein EVM-Gas','usp-c1-desc':'Kein ETH/MATIC-Gas zur Registrierung. Transfers: 0,1 % Protokollgebühr (live vom Node) — nicht „kostenlos für immer“.',
  'usp-c2-title':'1.000 AEQ für jeden Menschen','usp-c2-desc':'Millionär oder Subsistenzlandwirt — jeder erhält exakt 1.000 AEQ. Nicht mehr, nicht weniger. Der gleiche Start für alle, im Code festgelegt.',
  'usp-c3-title':'Für alle zugänglich','usp-c3-desc':'Kein Bankkonto, keine Kreditkarte, kein Ausweis, keine zusätzliche Hardware — nur die Kamera, die Ihr Android-Telefon ohnehin hat.',
  'usp-c4-title':'Täglich UBI empfangen','usp-c4-desc':'Nach der Registrierung nehmen Sie automatisch an der täglichen Grundeinkommensrunde teil, ohne etwas zu tun. Verteilt wird, was Gebühren und Vermögensgrenze in den gemeinsamen Topf gebracht haben — an ruhigen Tagen kann das wenig oder nichts sein.',
  'v7-intro-title':'Was ist AequitasV8?',
  'v7-intro-text':'AequitasV8 hat genau zwei Aufgaben: das Register der Menschen und die ERC-20-Ansicht der Kontostände für Wallets. Jede Registrierung trägt die eigene Unterschrift des Menschen (EIP-712), gebunden an dieses Netz, diesen Beweis und eine Frist — eine Unterschrift von vor dem Neustart am 30. September 2026 gilt hier nicht. Kein Eigentümer, keine Admin-Funktion, kein Upgrade. Kontostände, Grundeinkommen und Gebühren bucht die Kette selbst (Go L1), Überweisungen ebenso (kein EVM-Gas, 0,1 % Gebühr).',
  'swap-sell-label':'Verkaufen','swap-receive-label':'Erhalten',
  'guard-title':'🛡 Guardian-System','guard-my-lbl':'Mein Guardian','guard-none':'Keiner',
  'guard-set-lbl':'Guardian festlegen / ändern','guard-set-hint':'Muss ein registrierter Aequitas-Mensch sein · 7-Tage-Zeitsperre · Guardian kann nur Ihre Lebendigkeit bestätigen, nicht auf Guthaben zugreifen · Max. 3 Schützlinge pro Guardian',
  'guard-confirm-lbl':'Lebendig bestätigen (Als Guardian)','guard-confirm-hint':'Falls Ihr Schützling keinen Zugang zu seiner Wallet hat, bestätigen Sie seine Lebendigkeit, um zu verhindern, dass Gelder nach 910 Tagen Inaktivität ins Escrow überführt werden.','guard-recover-btn':'🔓 AUS ESCROW ZURÜCKFORDERN',
  'faq-title':'❓ FAQ','faq-q1':'Sind meine biometrischen Daten sicher?','faq-a1':'Ihr Gesicht wird aufgenommen und an die unabhängigen Vergleichsdienste (derzeit einer) geschickt — nur so lässt sich „ein Mensch, ein Konto“ überhaupt prüfen. Foto und vollständige Gesichtsbeschreibung werden nach Sekunden verworfen, nicht gespeichert. Was bleibt, ist ein 64-Byte-Auszug (512 Ja/Nein-Werte): Aus ihm lässt sich das Gesicht nicht rekonstruieren, er erkennt aber einen Wiederkehrer, deshalb gilt er als biometrisches Datum. Eine ehrliche Grenze, genannt statt versteckt: Jeder Dienst hält den ganzen Auszug. Ein geteilter Modus, in dem kein einzelner Dienst ihn ganz hat, ist gebaut und getestet, aber noch nicht die verbindliche Prüfung.',
  'faq-q1b':'Beweist die Registrierung, dass ich ein einzigartiger echter Mensch bin?','faq-a1b':'Besser, als ein Geräteschlüssel es je konnte, und noch nicht als Zahl belegbar. Unabhängige Vergleichsdienste vergleichen das Gesicht, deren Mehrheit zustimmen muss (seit dem 3. Okt. 2026 läuft nur einer, mit höchstens 25 neuen Registrierungen je Tag), und der Proof-Server weist eine Registrierung ohne ihre signierten Bescheinigungen ab — derselbe Mensch auf einem zweiten Telefon wird also erkannt, was ein Geräteschlüssel nie konnte. Seit dem Neustart am 30. September 2026 gilt das für jedes Konto. Benannte Grenze: Die Fehlerrate steht nicht fest: Die Schwelle ist nicht an echten Aufnahmen kalibriert, dafür braucht es etwa 1.000 Impostor-Paare. Lebendigkeit: Verbindlich ist heute nur die Blick-Aufgabe; stärkere Signale werden gemessen und kalibriert. Langfristig setzt Aequitas auf den Iris-Scan, um wirklich 1 Mensch = 1 Registrierung zu gewährleisten. Wie das zuverlässig und datenschutzfreundlich umgesetzt werden kann, daran wird derzeit gearbeitet; Hardware und Zeitplan stehen noch nicht fest.',
  'faq-q2':'Kann ich mich später mit einer anderen Wallet registrieren?','faq-a2':'Nicht neu registrieren, aber umziehen. Eine Registrierung gehört zu genau einer Wallet: Der Nullifier aus Ihrem Gesicht wird nur einmal verbraucht. Verlieren Sie Ihre Wallet, holen Sie Ihr Menschsein in der App mit Ihrem Gesicht auf eine neue Wallet („Konto zurückholen“): mit Wiederherstellungscode sofort, sonst nach 14 Tagen, in denen die alte Wallet widersprechen kann. Das Guthaben bleibt bei der alten Wallet, und es gibt kein zweites Startgeld.',
  'faq-q3':'Was passiert, wenn ich mein Handy verliere?','faq-a3':'Ihre AEQ hängen an Ihrem privaten Schlüssel, nicht am Handy: Mit Ihrer Seed-Phrase erreichen Sie Ihr Wallet auf jedem Gerät. Ist auch die Seed-Phrase weg, holen Sie Ihr Menschsein mit Ihrem Gesicht auf eine neue Wallet: mit dem Wiederherstellungscode sofort (die App bietet ihn gleich nach der Registrierung an; genau einer je Wallet, nicht änderbar), sonst nach 14 Tagen. Das Guthaben der alten Wallet ist dann allerdings verloren.',
  'path-title':'Wählen Sie Ihren Weg','path-human-title':'Ich bin ein Mensch','path-human-desc':'Ich möchte mich registrieren, 1.000 AEQ erhalten und dem Grundeinkommensnetzwerk beitreten.','path-human-steps':'1. Aequitas Android App herunterladen<br>2. In der App die kurze Live-Gesichtsprüfung machen<br>3. MetaMask verbinden<br>4. 1.000 AEQ erhalten, sobald die Prüfung bestanden ist',
  'path-node-title':'Ich bin ein Node-Betreiber','path-node-desc':'Ich möchte einen vollständigen Node betreiben, an der Blockproduktion teilnehmen und aus dem 40%-Validator-Pool verdienen.','path-node-steps':'1. In der App als Mensch registrieren (erforderlich)<br>2. Einen kleinen Linux-Server mieten<br>3. Einen Befehl einfügen — er fragt nur nach Ihrer Wallet-Adresse<br>4. Die Anfrage in der App bestätigen (Tab Knoten)<br>5. Nach der Aufnahme als Blockproduzent: täglich ein Anteil am Validator-Pool',
  'path-dev-title':'Ich bin ein Entwickler','path-dev-desc':'Ich möchte auf Aequitas aufbauen, die API integrieren oder zum Protokoll beitragen.','path-dev-steps':'1. EVM-kompatibler JSON-RPC<br>2. Chain ID: <span class="aeq-cid">—</span> · RPC: /rpc<br>3. OpenAPI: /api/* Endpunkte<br>4. Metriken: /metrics (Prometheus)',
  'story-flow-title':'AEQ Token-Flussdiagramm','story-topo-title':'Netzwerktopologie — Aktueller Zustand',
  'swap-price-title':'AEQ / tUSD — Live-Preis','swap-price-desc':'Echtzeit-Preis aus Pool-Reserven (x·y=k). Aktualisiert alle 8 Sekunden mit neuen Pool-Daten.','swap-price-empty':'Noch keine Pool-Daten — Liquidität hinzufügen, um das Preisdiagramm zu sehen.',
  'k-zkp':'ZKP-System','k-hash':'Hash-System','k-sybil-prot':'Sybil-Schutz',
  
  
  's-validators':'Aktive Validatoren',
  'expl-heading':'Block-Explorer'},
es:{
  'g-full-guide':'📘 Guía completa (GitHub, en alemán)',
  'g-need-t':'Lo que necesita',
  'g-ssh-t':'Paso 1 — Conéctese a su servidor',
  'g-ssh-d':'Alquile un servidor con Ubuntu 22.04 o 24.04 en cualquier proveedor; la dirección IP y la contraseña llegan por correo. En Windows abra “PowerShell”, en Mac “Terminal”, escriba la línea de abajo con la IP de su servidor e introduzca la contraseña. Al escribir la contraseña no aparece nada: es normal.',
  'g-paste-t':'Paso 2 — Pegue tres líneas',
  'g-check-t':'¿Funciona?',
  'g-update-t':'Actualizar',
  'g-safe-t':'Guarde una copia de un archivo',
  'g-help-t':'Si algo falla',
  'ng-kopf':'Un comando · sin conocimientos de cripto · unos 20 minutos, casi todo espera',
  'ng-need-d':'<strong style="color:var(--text)">Un servidor Linux alquilado (VPS)</strong> con Ubuntu 22.04 o 24.04, una dirección IPv4 pública y los puertos 8080 y 4001 abiertos. <strong style="color:var(--text)">Hardware mínimo, sin excepciones:</strong> 4 núcleos de CPU de generación actual, 8 GB de RAM, 40 GB libres en un SSD NVMe. Cuesta unos 10–15 € al mes en la mayoría de los proveedores. <strong style="color:var(--text)">La app Aequitas</strong> en su teléfono, con el registro hecho. Nada más: ni dominio, ni MetaMask, ni clave privada que copiar. Su monedero, su lista de palabras y su clave privada nunca van al servidor, solo su dirección.<br><br><strong style="color:var(--text)">El hardware demasiado débil se rechaza automáticamente.</strong> Ocurre en tres puntos, sin que decida ninguna persona: (1) Antes de instalar, el script comprueba núcleos, memoria y espacio libre y se detiene si algo está por debajo del mínimo. (2) Tras arrancar, el nodo se mide a sí mismo. Necesita al menos 20.000 comprobaciones de firma por segundo y como máximo 5 ms por commit de base de datos; si no, el script lo detiene. (3) Al darse de alta, la red mide el servidor otra vez con su propia prueba de cálculo. Un servidor que no la supera queda rechazado como validador y el nodo se detiene. El motivo: un validador demasiado lento retrasa cada bloque para todos.',
  'ng-s2-d':'Copie las tres líneas, péguelas en la ventana y pulse Enter. La primera instala Docker, la segunda descarga Aequitas, la tercera lo configura todo. El script pide <strong style="color:var(--text)">su dirección de monedero</strong> de la app (en “Recibir”, empieza por 0x) y le deja confirmar la dirección IP del servidor. Después muestra la lista de productores de bloques que ha leído de la red. Compárela con el campo <code style="color:var(--teal)">produzenten</code> en <code style="color:var(--teal)">aequitas.digital/api/status</code> y confirme con y. Luego construye y arranca el nodo por sí solo; la primera vez tarda unos 10 minutos.',
  'ng-s3-t':'Paso 3 — Confirme en la app',
  'ng-s3-d':'Al final aparece en la ventana un número de control de seis cifras. En la app abra la pestaña <strong style="color:var(--text)">Nodo</strong>: allí aparece la solicitud de su servidor con un número. Solo si coincide exactamente, pulse <strong style="color:var(--text)">Confirmar</strong>. Su wallet pide hasta dos firmas: una vincula el nodo a usted, la otra lo inscribe en el registro de validadores de la cadena. Ninguna cuesta nada ni mueve dinero. La app comprueba que la solicitud se generó para su wallet y que el nodo tiene de verdad la clave que muestra; una solicitud ajena o alterada se rechaza antes de firmar. El script detecta la confirmación por sí solo y reinicia el nodo. Nada que copiar, nada que escribir.',
  'ng-s4-t':'Paso 4 — Admisión como productor de bloques',
  'ng-s4-d':'Su nodo funciona ahora como observador completo: guarda toda la cadena y comprueba cada bloque por sí mismo. Los productores de bloques aún los admite el operador a mano: mientras no todos los nodos recalculen cada valor de un bloque, un productor malicioso podría crear dinero. Envíe la dirección de firma de su nodo (el script la muestra) al grupo de Telegram enlazado en la portada. Cuando esa comprobación esté completa, la admisión desaparece y toda persona registrada con un nodo pasa a ser productora automáticamente.',
  'ng-check-d':'Ambos números deberían coincidir, con unos pocos bloques de diferencia. Para ver el registro: <code style="color:var(--teal)">docker compose logs -f node</code> — Ctrl+C solo cierra la vista, el nodo sigue funcionando.',
  'ng-update-d':'El nodo vuelve solo tras un reinicio y recupera lo que se perdió.',
  'ng-safe-d':'El archivo .env contiene las claves de su nodo. Cópielo a su propio ordenador (la línea de abajo, ejecutada allí). Si se pierde, el nodo recibe una identidad nueva: hay que vincularlo y admitirlo de nuevo. ¿Cambia de servidor? Llévese el .env antiguo y todo sigue igual.',
  'ng-help-d':'<strong style="color:var(--text)">“not a registered human”</strong>: regístrese primero en la app. <strong style="color:var(--text)">“No confirmation from the app”</strong>: ejecute de nuevo <code style="color:var(--teal)">bash einrichten.sh</code> y vuelva a confirmar en la app, en Nodo. <strong style="color:var(--text)">App: “generado para otra wallet”</strong>: introdujo otra dirección en la instalación; vuelva a instalar con la dirección que muestra la app. <strong style="color:var(--text)">La altura se queda atrás</strong>: abra los puertos 8080 y 4001 en el cortafuegos del proveedor. ¿Sigue sin funcionar? Pregunte en el grupo de Telegram; nunca envíe una clave privada ni el archivo .env.',
  'vg-kopf':'Un comando · una pregunta · unos 20 minutos, casi todo la descarga',
  'vg-need-d':'<strong style="color:var(--text)">Un servidor Linux alquilado (VPS)</strong> con Ubuntu 22.04 o 24.04, una dirección IPv4 pública y los puertos 80 y 443 abiertos. <strong style="color:var(--text)">Hardware mínimo:</strong> 2 núcleos de CPU, 4 GB de RAM, 40 GB libres en un SSD. El programa con sus modelos faciales ocupa por sí solo unos 5 GB. <strong style="color:var(--text)">El hardware demasiado débil se rechaza automáticamente:</strong> antes de instalar, el script comprueba núcleos, memoria y espacio y se detiene si algo está por debajo del mínimo. Un servicio de comparación demasiado lento haría esperar cada registro. <strong style="color:var(--text)">Sin dominio propio:</strong> el script usa la dirección https://&lt;su-IP-con-guiones&gt;.sslip.io, y el servidor obtiene su certificado HTTPS por sí mismo. <strong style="color:var(--text)">Registrado en la app Aequitas.</strong> En el servidor solo está la dirección de su monedero. Un verificador y un validador pueden compartir servidor; entonces debería tener al menos 10 núcleos, 20 GB de RAM y 100 GB de SSD.',
  'vg-s2-d':'Copie las tres líneas, péguelas en la ventana y pulse Intro. El script solo pide una cosa: <strong style="color:var(--text)">su dirección de wallet</strong> de la app (en “Recibir”, empieza por 0x). Genera <strong style="color:var(--text)">todas las claves en su propio servidor</strong>: nunca acepte claves de otra persona, ni siquiera de nosotros; dos verificadores con el mismo secreto cuentan como uno. Obtiene de la red la lista de coordinadores reconocidos, descarga el programa (unos 5 GB la primera vez), lo inicia y configura HTTPS.',
  'vg-s3-t':'Paso 3 — Aprobar la clave y solicitar ser verificador (en la app)',
  'vg-s3-d':'Al final el script muestra la dirección de su verificador. Abra la app: <strong style="color:var(--text)">pestaña Nodo → tarjeta «Verificador» → «Aprobar clave»</strong>, introduzca la dirección de su verificador (https://…), toque «Obtener prueba» y apruebe con su cartera. Después abra el <strong style="color:var(--text)">registro de verificadores</strong> y toque «Solicitar». En cuanto dos tercios de los verificadores estén de acuerdo, queda admitido: desde entonces su verificador se anuncia solo en la red y se usa automáticamente. Nadie tiene que introducir nada a mano. Si su servidor cae, deja de usarse solo a los 30 minutos.',
  'vg-check-d':'<code style="color:var(--teal)">"status":"ok"</code> y <code style="color:var(--teal)">"sketch_seed_configured":true</code> significan: funciona, con su propia proyección. Para ver el registro: <code style="color:var(--teal)">docker compose logs -f verifier</code>.',
  'vg-update-d':'La versión del programa está fijada en el script para que todos los verificadores comprueben igual; una versión nueva llega con el repositorio.',
  'vg-safe-d':'El archivo .env contiene las claves de su verificador. Cópielo a su propio ordenador (la línea de abajo, ejecutada allí). Si se pierde, su verificador es uno nuevo: claves nuevas, nueva admisión. El script arranca en <strong style="color:var(--text)">modo de prueba</strong> (ALLOW_REAL_BIOMETRIC_DATA=false), como todos los verificadores hoy; el funcionamiento real requiere una decisión aparte y la autorización legal.',
  'vg-help-d':'<strong style="color:var(--text)">“Este servidor es demasiado débil”</strong>: está por debajo del hardware mínimo indicado arriba. Use un servidor más grande. <strong style="color:var(--text)">“imagen no disponible”</strong>: la descarga se interrumpió o GitHub no estuvo accesible un momento. Ejecute <code style="color:var(--teal)">bash einrichten.sh</code> de nuevo. <strong style="color:var(--text)">“El puerto 80 está ocupado”</strong>: ya hay un servidor web en marcha. Use un servidor aparte. <strong style="color:var(--text)">“HTTPS aún no accesible”</strong>: abra los puertos 80 y 443 en el cortafuegos del proveedor y ejecute de nuevo <code style="color:var(--teal)">bash einrichten.sh</code>. <strong style="color:var(--text)">“lista de coordinadores ilegible”</strong>: la red no estuvo accesible un momento. Inténtelo más tarde. Nunca envíe a nadie una clave privada ni el archivo .env.',
  'ubi-src-exit':'Gravamen de salida','ubi-src-exit-d':'2 % al cambiar AEQ a una stablecoin. Lo que usted mismo ingresó vuelve libre; las personas cambian además 3.000 AEQ al mes sin gravamen. El 100 % va a la renta básica. Desde el 26 sept. 2026.',  'ubi-src-tx':'Comisiones de transferencia','ubi-src-tx-d':'Cada transferencia de AEQ paga un 0,1 % adicional. Las personas gastan sus primeros 1.000 AEQ al mes sin comisión; las empresas no pagan nada por los salarios. La comisión completa va aquí.','pool-badge-v':'40 % del swap','pool-badge-l':'30 % del swap','pool-badge-u':'toda la redistribución','pool-next':'⏰ Próximo:','treasury-retired':'La antigua tesorería está retirada desde el 24/09/2026: no recibe nada y nadie puede pagar desde ella. Saldo restante:','x-flow-1':'● Transferencia → 100 % UBI','x-flow-2':'● Dinero parado, salida, límite → 100 % UBI','x-flow-3':'● Swap → 30 % UBI','x-flow-4':'40 % validadores · 30 % LP',
  'x-consensus-ghostdag-knightdag':'◆ Consenso: GHOSTDAG + KNIGHTDAG',
  'x-contract-code':'Código del contrato',
  
  'x-network-consensus':'→ Red / consenso',
  'x-node-decentralization-roadmap':'Hoja de ruta de descentralización de nodos',
  'x-open-source-chain-logic':'Lógica de la cadena en código abierto',
  'x-phase-0-now':'Fase 0 (ahora):',
  'x-phase-1-100-humans':'Fase 1 (más de 100 personas):',
  'x-phase-2-10-000-humans':'Fase 2 (más de 10.000 personas):',
  'x-phase-3-1m-humans-gini':'Fase 3 (más de 1 M de personas y Gini &lt; 0,30):',
  'nr-intro':'Desde el reinicio del 30 de septiembre de 2026 un validador produce los bloques; el segundo está en pausa por ahora. Solo personas registradas pueden operar nodos validadores; es un requisito de seguridad. Los pasos siguientes son objetivos ligados a las fases del protocolo: el protocolo fija la fase automáticamente, pero aún no impone un número mínimo de nodos.',
  'nr-0':'Un servidor produce los bloques, con su propia base de datos y su propio servidor de pruebas; el segundo está en pausa por ahora. Confianza a través de código abierto. Cualquier persona registrada puede operar un nodo que comprueba cada bloque por sí mismo: un comando, sin participación. Los nuevos productores de bloques se admiten a mano hasta que cada nodo recalcule cada valor por sí mismo.',
  'nr-1':'Más operadores de nodo independientes; cada uno recibe una parte del fondo de validadores (40 % de las comisiones de intercambio).',
  'nr-2':'Objetivo: al menos 10 operadores de nodo independientes.',
  'nr-3':'Objetivo: un BlockDAG totalmente descentralizado; ningún operador puede censurar ni detener la cadena.',
  'nr-outro':'La guía paso a paso está en Red → Operar un nodo: un comando en un servidor alquilado y luego confirmar una vez en la app. Los productores de bloques ganan del fondo de validadores: cuantos más nodos, más resistente es la red.',
  'x-protocol-mechanisms':'Mecanismos del protocolo',
  'x-what-happens-to-aeq-when':'¿Qué pasa con los AEQ cuando alguien muere o queda permanentemente incapacitado? En Bitcoin y la mayoría de criptomonedas, un monedero perdido significa oferta perdida para siempre — se estima que millones de BTC son inaccesibles de forma definitiva. Aequitas lo resuelve con una recuperación por inactividad en varias etapas: si un monedero no muestra actividad durante un periodo largo, su saldo vuelve poco a poco a la comunidad a través del fondo de renta básica, para que la oferta realmente en circulación siga teniendo sentido.',
  'x-what-if-someone-is-hospitalized':'¿Y si alguien está hospitalizado, encarcelado o sin acceso a su dispositivo durante meses? La persona de confianza — otra persona verificada — puede confirmar que la titular sigue viva, evitando que sus AEQ pasen a depósito. Esa persona no tiene absolutamente ningún acceso financiero: solo puede llamar a una única función que reinicia el reloj de inactividad. En ninguna circunstancia puede mover, gastar ni consultar fondos.',
  'bv-desc':'Un validador garantiza que las <strong style="color:var(--text)">cuentas cuadren</strong>. No garantiza aquello sobre lo que descansa todo lo demás: que <strong style="color:var(--text)">nadie se registre dos veces</strong>. Sin eso, «una persona, una renta» es solo un lema: el libro mayor sería perfectamente correcto y completamente inútil. Hoy esa promesa se sostiene sobre muy pocas máquinas, y cada una que usted añada la hace más difícil de romper. Los dos papeles que la sostienen —el <strong style="color:var(--text)">verificador</strong>, que decide si un rostro ya está inscrito, y el <strong style="color:var(--text)">coordinador</strong>, que reúne esas decisiones— son tareas distintas. Hoy los coordinadores los opera el operador de la red; esta guía instala un verificador, con un solo comando.',
  'bv-honest-d':'Esta parte está en beta y los límites son reales. La comparación conjunta consume material criptográfico de un solo uso, y una entrega cubre por ahora unas pocas decenas de registros antes de necesitar más: la vía confidencial se demuestra primero a pequeña escala, no en millones. El trabajo crece además con el número de personas inscritas. Publicamos estas cifras en lugar de redondearlas: un sistema que pide su rostro no tiene derecho a ser vago sobre lo que puede y lo que todavía no.',
  'bv-honest-t':'Dónde está esto hoy — sin rodeos',
  'bv-status-d':'Cualquier persona registrada puede instalar hoy un verificador con el comando de abajo; genera todas las claves en su propio servidor. Los nuevos verificadores los admite en la comprobación <strong style="color:var(--text)">el operador, a mano</strong> (hallazgo de auditoría K2, 30/09/2026): si cada clave autorregistrada contara al instante, una persona con suficientes claves podría formar sola un quórum entero. El operador comprueba que detrás de cada verificador haya una persona registrada y que esta opere solo uno. Hasta la admisión, su verificador funciona pero no recibe solicitudes.',
  'bv-status-t':'Estado: abierto — un comando, admisión por el operador',
  'bv-title':'Con un validador no basta, y esta es la razón',
  'bv-what-d':'Un rostro nunca le llega como imagen: la imagen se descarta tras la comprobación y su máquina guarda solo un extracto de 64 bytes (512 valores sí/no) — suficiente para reconocer a quien vuelve, insuficiente para reconstruir un rostro. Existe un modo repartido en el que su máquina guardaría solo una parte aditiva de ese extracto — por sí sola indistinguible del ruido, comparada conjuntamente con su comité para que nadie sepa más que la respuesta. Está construido y probado, pero <strong style="color:var(--text)">aún no está activo</strong>, porque su umbral nunca se ha calibrado. Hasta entonces cada verificador guarda el extracto completo, y preferimos decirlo antes que insinuar una protección que usted aún no da.',
  'bv-what-t':'Qué tendría usted — y qué no vería nunca',
  'bv-why-d':'Un registro solo se acepta cuando <strong style="color:var(--text)">varios verificadores distintos</strong> lo han atestiguado. Una clave robada no basta: un atacante necesita un comité entero. Y como <strong style="color:var(--neon)">una persona solo puede tener una clave de validador</strong>, comprar un comité significa ser esas tantas personas. Con 100 verificadores, quien controle 10 tiene menos de una posibilidad entre 1.000 de poseer un comité completo de tres. Cada persona que se suma reduce ese número. Este es el único lugar donde el número de participantes <em>es</em> la seguridad. <strong style="color:var(--text)">Este cálculo supone una persona por clave de verificador.</strong> Para la producción de bloques la cadena lo exige; en las claves de verificador lo comprueba el operador al admitirlas; la cadena todavía no. Hasta entonces, la cifra de arriba es un límite superior de la seguridad, no una medición.',
  'bv-why-t':'Por qué cada verificador adicional hace la red más difícil de corromper',
  'x-0-1-split-40-30':'0,1 % · reparto 40/30/30',
  'x-0-8211-100-humans-sliding':'0 &#8211; 100 personas. Tope de riqueza móvil 5x &#8594; 25x. Fase de cimientos.',
  'x-0-8211-2-years':'0 &#8211; 2 años',
  'x-0-perfect-equality':'0 = igualdad perfecta',
  'x-1-000-aeq-minted':'+1.000 AEQ emitidos',
  'x-1-000-aeq-per-human':'1.000 AEQ por persona',
  'x-10-000-8211-1m-humans':'10.000 &#8211; 1 M de personas. Objetivo: al menos 10 operadores de nodo independientes.',
  'x-100-8211-10-000-humans':'100 &#8211; 10.000 personas. Tope 25×. Objetivo: más operadores de nodo independientes.',
  'x-100-maximum-concentration':'100 = concentración máxima',
  'x-1m-humans-global-ubi-at':'Más de 1 M de personas y Gini por debajo de 0,30: deben cumplirse ambas. Renta básica mundial a gran escala.',
  
  
  
  'x-active-validators':'Validadores activos',
  'x-add-aequitas-chain-to-metamask':'Añada la cadena Aequitas a MetaMask para ver su saldo AEQ, enviar transacciones e interactuar con el contrato V8 desde el navegador o el monedero móvil.',
  'x-admin-keys-or-governance-votes':'claves de administración o votaciones de gobernanza',
  'x-aeq-activity':'ACTIVIDAD AEQ',
  'x-aeq-reserve-tusd-reserve-k':'AEQ_reserve × tUSD_reserve = k (constant)',
  'x-aequitas-blockdag-nothing-wasted':'BlockDAG de Aequitas — nada se desperdicia',
  'x-aequitas-chain':'Aequitas Chain',
  'x-aequitas-chain-blockdag':'Cadena Aequitas (BlockDAG)',
  'x-aequitas-implements-this-mathematically-ever':'Aequitas lo implementa matemáticamente. Cada humano verificado recibe exactamente 1.000 AEQ — multimillonario o agricultor de subsistencia, sin excepciones. Reglas fijas — la tasa sobre dinero inmóvil, el tope de riqueza y la renta básica diaria — impiden que la desigualdad se acumule sin límite. El coeficiente de Gini se calcula a partir de los saldos actuales y cualquiera puede comprobarlo.',
  'x-aequitas-index-g-100':'Aequitas Index = G × 100',
  'x-aequitas-now':'Aequitas Now',
  'x-aequitas-proof-of-humanity-chain':'Aequitas — cadena de prueba de humanidad',
  'x-android-apk-direct-download':'APK de Android · descarga directa',
  'x-architecture':'Arquitectura',
  'x-automatic-on-chain':'automático, en la cadena',
  'x-bitcoin-gini':'Bitcoin Gini',
  'x-blockdag-directed-acyclic-graph':'BlockDAG (grafo acíclico dirigido)',
  
  'x-blockdag-proof-of-humanity':'BlockDAG + prueba de humanidad',
  'x-blue-score':'«puntuación azul»',
  'x-both-blocks-are-kept-ghostdag':'Se conservan ambos bloques — GHOSTDAG incorpora el bloque simultáneo y lo cuenta en el orden canónico.',
  'x-canonical-winner':'ganador canónico',
  'x-comparable-to-the-usa-0':'Comparable con EE. UU. (~0,41) o Francia (~0,32). Dentro del rango de la mayoría de las economías desarrolladas.',
  'x-confirm-ward-is-alive':'✓ CONFIRMAR QUE LA PERSONA VIVE',
  'x-core-technology':'Tecnología central',
  'x-daily-ubi-returns-to-all':'la renta básica diaria vuelve a todas las personas verificadas',
  'x-demurrage-0-5-mo':'Tasa sobre dinero inmóvil (0,5–1 %/mes)',
  
  'x-diagonal-line-perfect-equality':'diagonal = igualdad perfecta',
  'x-disconnect-wallet':'⊘ DESCONECTAR MONEDERO',
  'x-distinct-proposers-recent-blocks':'Proponentes distintos, bloques recientes',
  'x-distribution':'📈 Distribución',
  'x-elliptic-curve':'Curva elíptica',
  'x-entire-distribution':'distribución completa',
  'x-evm-compatible':'Compatible con EVM',
  'x-fill-ghostdag-verdict-thin-ring':'Relleno = veredicto GHOSTDAG · anillo fino = proponente · una columna por altura. Pasa el ratón por un bloque para ver detalles.',
  'co-power-t':'Lo que un coordinador puede hacer — y lo que no',
  'co-power-d':'<strong style="color:var(--text)">No puede inventar a una persona</strong>. Ningún bio_hash existe hasta que varios verificadores distintos lo han certificado, y el coordinador no tiene ninguna de sus claves. Lo que sí puede es vincular un bio_hash <strong style="color:var(--text)">existente</strong> a una cartera, de modo que uno deshonesto podría desviar una asignación a la dirección que quisiera. Es un poder real, crece con cada coordinador añadido, y quien decida si confiar debería conocer la diferencia.',
  'x-ghostdag-2018-one-true-order':'GHOSTDAG (2018) — un orden único a partir de un grafo enmarañado',
  'x-ghostdag-knightdag':'GHOSTDAG + KnightDAG',
  'x-gini-coefficient':'Coeficiente de Gini',
  'x-gini-coefficient-0-1':'Coeficiente de Gini (0–1)',
  'x-gini-index-history':'Histórico del índice de Gini',
  'x-gini-target-scandinavian-level':'Objetivo Gini (nivel escandinavo)',
  'x-github-open-source':'GitHub — Open Source',
  'x-go-1-24-chain-node':'Go 1.24 (chain) · Node.js (proof server)',
  'x-groth16-bn128':'Groth16 / BN128',
  'x-groth16-snarkjs-circom':'Groth16 / snarkjs / circom',
  'x-groth16-zkp-zero-knowledge':'ZKP Groth16 (conocimiento cero)',
  'x-guardian-system-8212-human-failsafe':'Persona de confianza &#8212; salvaguarda humana para monederos perdidos',
  'x-hash-wallet':'Hash / monedero',
  'x-healthier-than-most-nations-on':'Más sano que la mayoría de los países. Comparable con Escandinavia (~0,27) y Alemania (~0,31).',
  'x-higher-than-most-european-nations':'Más alto que en la mayoría de los países europeos — comparable con Brasil (~0,53). Las reglas no cambian con el índice; la tasa sobre dinero inmóvil y el tope de riqueza actúan de forma continua.',
  'x-honest-limitation':'Limitación reconocida:',
  'x-why-sybil-resistance':'¿Por qué resistencia Sybil?','x-how-it-works':'Cómo funciona',
  'x-how-to-read-this-chart':'Cómo leer este gráfico:',
  'x-https-aequitas-digital-rpc':'https://aequitas.digital/rpc',
  'x-humans-could-register':'personas podrían registrarse',
  'x-imagine-a-world-where-every':'«Imagina un mundo en el que cada persona de la Tierra &#8212; sin importar dónde nació, qué idioma habla o cuánto dinero tenían sus padres &#8212; recibe una renta diaria garantizada simplemente por ser humana. No como caridad. Como un derecho matemático, aplicado por un código que ningún gobierno ni empresa puede anular.»',
  'x-inactive-escrow':'Depósito por inactividad',
  'x-inactivity-timeline':'Cronología de inactividad',
  'x-ip4-84-247-160-213':'/ip4/84.247.160.213/tcp/4001/p2p/12D3KooWFQyUpthkkVAii4ayMX4wpFGjDaGJxkNQXRBrmC2kx1gc',
  'x-bio-hash-random':'valor aleatorio, emitido tras la verificación facial (no derivado del rostro)',
  'x-key-protections':'Protecciones esenciales:',
  'x-knightdag-2026-aequitas-s-own':'◆ KNIGHTDAG (2026) — la evolución propia de Aequitas más allá de un GHOSTDAG de K fija',
  'x-knightdag-secured':'· asegurado por KnightDAG',
  'x-libp2p-bootstrap-addresses':'LIBP2P BOOTSTRAP ADDRESSES',
  'x-libp2p-go-implementation':'libp2p (Go implementation)',
  'x-like-scandinavia-0-27':'Como Escandinavia (~0,27)',
  'x-liquidity-pool-30':'Fondo de liquidez (30 %)',
  'x-loading-blocks':'Cargando bloques…',
  'x-seite-neueste':"Más recientes",
  'x-seite-neuer':"← Más nuevos",
  'x-seite-aelter':"Más antiguos →",
  'x-seite-gehe':"Ir a la altura",
  'x-pq-stempel':'Sello resistente a la computación cuántica: el productor firmó además este bloque con ML-DSA-65 (cada 60 bloques). Cada nodo lo comprueba.',
  'x-qg-titel':"Dinero cuántico descentralizado",
  'x-qg-k-status':"Estado",
  'x-qg-k-saetze':"Conjuntos de parámetros (habilitados por ⅔ de los verificadores)",
  'x-qg-k-noten':"Billetes registrados",
  'x-qg-k-gedeckt':"Respaldo en el fondo",
  'x-qg-k-topf':"Dirección del fondo (no existe clave)",
  'x-qg-hinweis':"Cualquiera puede acuñar un billete cuántico; la cadena lo registra una sola vez, con respaldo en AEQ, y cada receptor lo comprueba por sí mismo. Un conjunto de parámetros solo lo habilitan ⅔ de los verificadores cuando el hardware cuántico conserve los billetes más tiempo del que dura un pago; en los chips reales de hoy un billete vive unos 20 µs. Hasta entonces Aequitas se protege con firmas poscuánticas.",
  'x-qg-aktiv':"activo en la red principal",
  'x-qg-ab':"activo en la red principal desde",
  'x-qg-wartet':"Aún no hay ningún conjunto de parámetros habilitado; los billetes solo pueden registrarse después",
  'x-loading-topology':'Cargando topología…',
  'x-loading-transactions':'Cargando transacciones…',
  'x-lorenz-curve':'Lorenz Curve',
  'x-lorenz-curve-aeq-distribution-across':'Curva de Lorenz — distribución de AEQ entre las personas',
  
  'x-metamask-mobile-if-aeq-balance':'📱 MetaMask Mobile: si el saldo AEQ muestra 0 tras el registro, ve a Ajustes → Redes → elimina la cadena Aequitas → vuelve a añadirla desde esta web',
  'x-metamask-mobile-if-aeq-shows':'📱 MetaMask Mobile: si AEQ muestra 0 tras añadirla, elimine la red y vuelva a añadirla con el botón de arriba.',
  'x-money-exists-because-people-exist':'El dinero existe porque existen las personas. Por tanto, cada persona debería tener una parte igual, por el mero hecho de ser humana.',
  'x-money-exists-because-people-exist-2':'«El dinero existe porque existen las personas. Ni más ni menos.»',
  'x-most-unequal-currency-ever':'La moneda más desigual jamás vista',
  'x-multi-validator-network':'Red con varios validadores',
  'x-n-lt-10-not-yet':'⚠ N&lt;10: aún no significativo',
  'x-no-snapshots-yet-first-one':'Aún no hay registros — el primero se guardará tras el próximo reparto.',
  'x-no-stake-blockchain':'Blockchain sin participación en juego',
  'x-one-human-one-wallet-1':'Una persona = un monedero = 1.000 AEQ',
  'x-p2p-protocol':'Protocolo P2P',
  'x-paid-out-daily':'pagado a diario',
  'x-permanent-on-chain':'Permanente · en la cadena',
  'x-phase-roadmap-8212-the-path':'Hoja de ruta por fases &#8212; el camino hacia la escala mundial',
  'x-phase-transitions-are-automatic-8212':'El protocolo fija la fase automáticamente: de la 0 a la 2 según el número de personas, la 3 solo con 1 M de personas y un Gini por debajo de 0,30. Sin votación de gobernanza, sin clave de administrador. La fase es un estado: el límite de riqueza y la tasa por dinero inactivo no dependen de ella, y ningún código impone todavía los objetivos de nodos.',
  'x-postgresql-persistent':'PostgreSQL (persistente)',
  'x-protocol-v7':'📜 Protocol V8',
  'x-provide-aeq-tusd-liquidity-to':'Aporte liquidez AEQ / tUSD para ganar el 30 % de todas las comisiones de intercambio, repartidas a diario.',
  'x-recorded-after-each-ubi-distribution':'Se registra tras cada reparto de renta básica. Muestra cómo evoluciona la igualdad a medida que crece la red. Cuanto más bajo, mejor — el objetivo es un Gini por debajo de 0,30.',
  'x-redistribution':'REDISTRIBUCIÓN',
  'x-run-a-node':'⚙️ Ejecutar un nodo',
  'x-run-a-verifier':'⚙️ Ejecutar un verificador',
  'x-set-guardian':'🛡 DESIGNAR PERSONA DE CONFIANZA',
  'x-swap-fees-0-1':'Comisiones de transferencia y swap (0,1 %)',
  'x-sybil-resistance-8212-current-state':'Resistencia Sybil &#8212; el estado actual, con franqueza',
  'x-the-4-redistribution-mechanisms':'Los 3 fondos de redistribución',
  'x-the-core-innovation':'La idea central',
  'x-the-matching-threshold-has-not':'El umbral de coincidencia aún no se ha calibrado con capturas reales',
  'x-the-vision-8212-a-global':'La visión &#8212; un protocolo mundial de renta básica',
  'x-the-year-is-2009-satoshi':'Corre el año 2009. Satoshi Nakamoto publica Bitcoin. Por primera vez, el valor puede pasar entre dos personas sin un banco. Una revolución auténtica. Pero casi de inmediato algo se tuerce.',
  'x-this-is-not-a-0815':'Esto no es una blockchain corriente de un bloque cada vez. Aequitas ejecuta un BlockDAG real, ordenado por GHOSTDAG — y desde 2026 asegurado por KnightDAG, su propia evolución adaptativa. De este mecanismo dependen en última instancia cada saldo, cada pago y cada tope de riqueza, para que exista una única historia acordada.',
  
  'x-traditional-blockchain-wasted-work':'Blockchain tradicional — trabajo desperdiciado',
  'x-trusted-verified-human':'persona verificada y de confianza',
  'x-two-validators-produce-at-once':'Dos validadores producen a la vez → uno gana, el otro se descarta — trabajo perdido, y limita la velocidad a la que la red puede avanzar con seguridad.',
  'x-ubi-pool-20':'Fondo de renta básica',
  'x-validators-pool-40':'Fondo de validadores (40 %)',
  'x-view-source-on-github':'🐙 Ver el código en GitHub',
  'x-wealth-cap-multiplier-bootstrap-slider':'Multiplicador del tope de riqueza — deslizador de arranque',
  'x-wealth-cap-overflow':'Excedente del tope de riqueza',
  'x-wealth-distribution-analysis':'Análisis de la distribución de la riqueza',
  'x-what-happens-when-someone-is':'¿Qué ocurre si alguien es hospitalizado, encarcelado o fallece? En la mayoría de sistemas cripto, un monedero perdido lo está para siempre. Aequitas cuenta con una recuperación por inactividad en tres capas.',
  'x-what-is-a-guardian':'¿Qué es una persona de confianza?',
  'x-what-is-and-is-not':'Qué es privado y qué no lo es:',
  'x-what-would-a-cryptocurrency-look':'«¿Cómo sería una criptomoneda diseñada desde el principio para ser justa con todo ser humano?»',
  'x-why-a-normal-blockchain-isn':'Por qué no basta con una blockchain normal',
  'x-worse-than-any-country-on':'Peor que cualquier país del mundo (récord de Sudáfrica: ~0,63). Se acerca a Bitcoin (~0,85). Con pocos humanos registrados esto ocurre rápido; las reglas siguen siendo las mismas.',
  'x-year-2-180d':'Año 2 +180 d',
  'x-zk-device-key-proof':'Prueba ZK de la clave del dispositivo',
  'swap-price-flat':'Sin operaciones en este periodo — el precio no se ha movido. El gráfico funciona; el mercado está tranquilo.',
  'logo-sub':'PRUEBA DE HUMANIDAD','phase0-badge':'Beta · verificación facial','nav-register':'Registrarse','foot-launched':'Reiniciada desde cero el 15/11/2026','foot-phase':'Beta','foot-quote':'El dinero existe porque existen las personas. Nada más, nada menos.',
  'nav-home':'Inicio','nav-why':'Por qué Aequitas','nav-biz':'Para empresas','nav-how':'Cómo funciona','nav-join':'Participar','nav-trans':'Transparencia','nav-explorer':'Explorador','nav-equality':'Igualdad','nav-network':'Red','nav-exchange':'Cambio',
  'reg-title':'🔐 Regístrate como Humano Verificado',
  'reg-disclaimer':'Beta: cada registro necesita la atestación firmada de un servicio de comparación independiente — un segundo móvil no da al mismo rostro una segunda cuenta. Desde el 3 de octubre de 2026 solo funciona un servicio de comparación (el segundo servidor se apagó); hasta que vuelva a funcionar un segundo, se aceptan como máximo 25 registros nuevos al día. Desde el reinicio del 30 de septiembre de 2026 esto vale para cada cuenta de la red. Lo que aún no es cierto: las tasas de error no están calibradas (para eso hacen falta ~1.000 pares de impostores). Vivacidad: hoy solo la tarea de la mirada es vinculante; los destellos de color, el pulso y el paralaje se miden, pero aún no deciden. Lea «una persona, una cuenta» como «comprobado, con límites declarados», no como «imposible de eludir». A largo plazo, Aequitas recurrirá al escaneo del iris para garantizar de verdad una persona, un registro. Cómo implantarlo de forma fiable y respetuosa con la privacidad es lo que se está trabajando ahora; el hardware y los plazos aún no están decididos.',
  'reg-disc-sum':'Aviso beta: lo que ya se cumple y lo que aún no (abrir)',
  'beta-why':'<strong>Para qué sirve la beta:</strong> comprueba si una persona puede ser reconocida de nuevo sin que nadie guarde su imagen ni una plantilla facial completa. La foto y la descripción facial completa se borran en pocos segundos; cada servicio de comparación guarda solo un extracto de 64 bytes (512 valores sí/no), del que no se puede reconstruir el rostro, pero que reconoce un segundo registro de la misma persona. Es la base para el escaneo de iris, que debe funcionar con el mismo principio. <strong>Situación actual:</strong> cada servicio aún guarda el extracto completo; repartirlo para que ningún servicio lo tenga entero está construido y probado, pero aún no activo, y las tasas de error aún no están calibradas.',
  'reg-sub':'Únase a la red Aequitas y reciba su asignación inicial de 1.000 AEQ. El registro es único y permanente. Está en beta: verificado, con límites declarados; vea el aviso beta más abajo.',
  'app-title':'REGISTRO SOLO VÍA APP ANDROID',
  'app-text':'El registro solo se hace en la app de Android: una breve captura del rostro, comprobada por un servicio de comparación independiente (de momento uno; normalmente al menos dos). Después se <strong style="color:var(--gold)">acreditan automáticamente 1.000 AEQ</strong>. Qué se guarda y qué no: paso 1 y el aviso beta de abajo.',
  's1t':'Conectar','s1d':'La app graba su rostro y una breve secuencia de vida (parpadeo, una mirada hacia un lado al azar, destellos de color) y los envía a los servicios de comparación (de momento uno, véase el aviso beta). Comparan el rostro con todos los registrados con rostro. La foto se descarta en segundos; solo se guarda un extracto de 64 bytes.',
  's2t':'Probar','s2d':'Una prueba ZK Groth16 vincula su bio_hash a un compromiso (Poseidon de bio_hash, cartera y una sal) sin revelarlo. El servidor de pruebas solo la emite con la vinculación de la cartera y la atestación firmada de los servicios de comparación (de momento uno), y el nullifier solo puede gastarse una vez: el mismo rostro no cuenta dos veces.',
  's3t':'Recibir','s3d':'Registro confirmado en el BlockDAG de Aequitas en 1 segundo · 1.000 AEQ acreditados instantáneamente · su identidad queda permanentemente registrada',
  'priv-bar':'🔒 Beta · Verificación facial por un servicio de comparación independiente (de momento uno) · Atestación firmada obligatoria · ZKP Groth16 · Solo se guarda un extracto de 64 bytes',
  'conn-wallet':'WALLET CONECTADA','proof-recv':'⚡ PRUEBA ZK RECIBIDA','proof-hint':'Conecte su wallet para registrarse',
  'btn-conn':'🦊 CONECTAR METAMASK','btn-reg':'🔐 REGISTRAR ON-CHAIN','reg-apk-note':'El registro requiere la app con verificación facial (app.apk de este sitio; use la versión actual para que un rechazo muestre su código de reclamación).',
  'btn-wc':'🔗 CONECTAR WALLETCONNECT',
  'reg-log-hint':'// La app le registra por sí misma. Los botones de arriba solo hacen falta si llegó aquí mediante un enlace con una prueba ya generada.',
  'reg-details':'Detalles del Registro','k-network':'Red','k-chainid':'ID de Cadena','k-grant':'Subsidio UBI',
  'k-fee':'Tarifa de Gas','free':'0,1% comisión de protocolo — sin gas EVM','k-limit':'Registros','k-limit-v':'Una vez por persona · permanente · inmutable',
  'k-bio':'Rostro','never-stored':'Fotos descartadas en segundos — cada servicio de comparación guarda solo un extracto de 64 bytes',
  'k-proof':'Sistema de Prueba','k-conf':'Confirmación','k-conf-v':'En 1 segundo (1 bloque)',
  'k-sybil':'Protección Sybil','k-sybil-v':'Una identidad por persona · ligada al rostro, umbral aún sin calibrar',
  's-height':'Altura de Bloque',
  's-humans':'Humanos Verificados',
  's-supply':'Suministro Total',
  's-uptime':'Tiempo Activo',
  'k-chain':'Nombre de Cadena','k-symbol':'Símbolo','k-btime':'Tiempo de Bloque',
  'k-cons':'Consenso','k-storage':'Almacenamiento','k-dec':'Decimales',
  'btn-add-mm':'+ AGREGAR RED AEQUITAS',
  'humans-title':'Humanos Verificados en Aequitas Chain',
  
  
  
  
  'reg-humans':'Humanos Registrados','h-desc':'Cada dirección de abajo es una persona registrada a la que se abonaron exactamente 1.000 AEQ. Cada registro pasó una comprobación facial frente a todos los registros anteriores por servicios independientes, demostrada con una prueba ZK — desde el reinicio del 30 de septiembre de 2026 sin excepción. El registro es permanente, inmutable y está en la cadena.',
  'no-humans':'No hay humanos registrados aún.\n\n¡Descargue la App Android Aequitas y sea el primero!',
  'reg-stats':'Estadísticas del Registro','total-humans':'Total de Humanos',
  'idx-title':'Índice Aequitas — Puntuación de Igualdad Económica en Tiempo Real',
  'idx-desc':'El Índice Aequitas mide la desigualdad económica de todos los humanos verificados en tiempo real. Se calcula desde el coeficiente Gini de la distribución de saldos on-chain. 0 = igualdad perfecta. 100 = desigualdad máxima.',
  'gini-what-title':'¿Qué es el Coeficiente de Gini?','gini-what-text':'Desarrollado por el estadístico italiano Corrado Gini (1912). Mide la distribución de la riqueza comparando los saldos reales con una línea base hipotéticamente igualitaria — visualizado como la curva de Lorenz. Escala: 0 (todos tienen lo mismo) a 1 (una persona lo tiene todo). Usado por el Banco Mundial, la OCDE y la ONU para comparar países. Valores de referencia: Bitcoin ≈ 0,85 · Sudáfrica (récord mundial) ≈ 0,63 · EE.UU. ≈ 0,41 · Alemania ≈ 0,31 · Escandinavia ≈ 0,27 · Objetivo a largo plazo de Aequitas: Gini por debajo de 0,30 — comparable a los países escandinavos, impuesto por el límite de riqueza. La fase 3 (madurez) solo se alcanza con 1 M de personas y un Gini por debajo de 0,30.',
  'gini-calc-title':'¿Cómo se calcula el Índice Aequitas?','gini-calc-text':'Se recogen todos los saldos de AEQ de los humanos verificados. La fórmula calcula la diferencia absoluta media entre todos los pares posibles de saldos, normalizada por la población al cuadrado (n²) y el saldo medio (x̄). Resultado 0–1 multiplicado por 100 = Índice Aequitas. El nodo lo calcula a partir de los saldos actuales; tras cada pago diario de la renta básica se guarda un registro para el gráfico histórico.',
  'gini-why-title':'¿Por qué Gini — y no una métrica más simple?','gini-why-text':'Una simple relación entre el más rico y el más pobre es fácil de manipular: 10.000 carteras podrían mostrar poca dispersión mientras el 90 % de los AEQ está en 100 manos — el Gini lo detecta, una relación no. Recoge toda la distribución entre todos los humanos verificados en un número que cualquiera puede recalcular. Es una medición, no una palanca de control: las fases y el tope de riqueza dependen del número de humanos registrados, y las reglas de redistribución están fijadas en el protocolo. Nadie puede alterar la lectura.',
  'curr-idx':'Índice Actual','bar-0':'0 — Igualdad Perfecta','bar-100':'100 — Máx. Desigualdad','wcap-lbl':'Límite de Riqueza Actual:','wcap-mult':'Multiplicador:','wcap-avg':'Parte justa:',
  'gini':'Coeficiente Gini','gini-desc':'0 = igual · 1 = desigual',
  'supply-desc':'Siempre = Humanos × 1,000 AEQ',
  'phase':'Fase del Protocolo','phase-desc':'Avanza automáticamente por recuento humano',
  'humans-desc':'Registros verificados por rostro',
  'pools-title':'Pools de Redistribución',
  'pools-desc':'Las comisiones de transferencia van 100 % al UBI. Las comisiones de swap se reparten 40 % validadores / 30 % proveedores de liquidez / 30 % UBI. El gravamen por dinero parado, el gravamen de salida del 2 % y el excedente sobre el límite van 100 % al UBI. Nadie puede pagar desde un fondo, ni siquiera con su clave; solo el protocolo reparte, a diario.',
  'vel-pool':'Pool Validadores','vel-pool-desc':'40 % de las comisiones de swap → cada humano verificado que opera un validador recibe la misma parte, ponderada solo por los minutos que su nodo estuvo en línea ese día.',
  'liq-pool':'Pool Liquidez','liq-pool-desc':'30 % de las comisiones de swap → proveedores de liquidez AEQ/tUSD, en proporción a su participación LP. Más liquidez = menor impacto en el precio para todos.',
  'ubi-pool':'Pool UBI','ubi-pool-desc':'100 % de las comisiones de transferencia + 30 % de las de swap + 100 % del gravamen por dinero parado, del de salida y del excedente → repartido por igual entre todas las personas verificadas cada 24 horas.',
  'phases-title':'Fases del Protocolo',
  'phases-desc':'El límite para personas usa en la Fase 0 un multiplicador de arranque: max(5, min(N, 25))× la parte justa (1.000 AEQ por persona). Con 1–4 personas: 5×. Cada nueva persona suma 1×. Desde 25 personas: fijo en 25× = 25.000 AEQ para siempre. Todas las transiciones se activan automáticamente según el número de personas. El límite solo vale para personas: las empresas no tienen límite fijo y pagan en su lugar el gravamen por dinero parado; otras direcciones tienen como máximo 1.000 AEQ.',
  'p0':'Bootstrap · &lt;100 humanos · Límite de Riqueza: max(5,min(N,25))× promedio · Deslizamiento 5×→25× hasta el 25.º humano · Actualmente activo',
  'p1':'Crecimiento · 100–10,000 humanos · Límite de Riqueza: 25× la parte justa = 25.000 AEQ',
  'p2':'Estabilidad · 10,000–1M humanos · Límite de Riqueza: 25× la parte justa = 25.000 AEQ',
  'p3':'Madurez · más de 1 M de personas y Gini por debajo de 0,30 · Límite de Riqueza: 25× la parte justa = 25.000 AEQ',
  'wealth-cap-explain':'El límite para personas en la Fase 0 (arranque) es max(5, min(N, 25))× la parte justa de 1.000 AEQ, donde N = personas registradas. 1–4 personas: 5×. Cada nueva persona suma 1×. Desde 25: 25× = 25.000 AEQ para siempre. Las empresas no tienen límite fijo (pagan el gravamen por dinero parado); otras direcciones tienen como máximo 1.000 AEQ.',
  'btn-download-app':'DESCARGAR APP AEQUITAS',
  'swap-title':'🔄 Intercambiar AEQ ↔ tUSD','swap-sub':'Intercambie AEQ por tUSD (un dólar de prueba simulado) a través del pool de liquidez nativo. Los intercambios pagan una comisión del 0,1%; las transferencias ordinarias de AEQ también pagan un 0,1% de comisión de protocolo, que va íntegramente a la renta básica (sin gas EVM).',
  'swap-priv-bar':'🔒 0,1% comisión de swap · Transferencias AEQ 0,1% protocolo (sin gas EVM) · tUSD moneda de prueba',
  'swap-your-aeq':'Su AEQ','swap-your-tusd':'Su tUSD',
  'swap-fee-est':'Comisión de protocolo (0,1%)','swap-details-hdr':'Detalles del Swap',
  'swap-out-lbl':'Recibe (est.)','swap-impact-lbl':'Impacto en precio','swap-rate-lbl':'Tipo de cambio',
  'swap-depth-lbl':'Composición del Pool','amm-title':'x × y = k — AMM de Producto Constante',
  'amm-text':'Cuando intercambias AEQ por tUSD, la reserva de AEQ crece y la de tUSD decrece — su producto siempre permanece igual a k. Swaps más grandes causan mayor impacto en precio. La comisión del 0,1% se descuenta antes de aplicar la fórmula.',
  'swap-btn-go':'🔄 INTERCAMBIAR',
  'swap-log-hint':'// Conecte su wallet para intercambiar...',
  'swap-no-liquidity':'¿Sin tUSD todavía?','swap-faucet-desc':'Los humanos registrados pueden reclamar tUSD de prueba una vez','swap-btn-faucet':'💧 RECLAMAR tUSD DE PRUEBA',
  'swap-addliq-title':'Proporcionar Liquidez','swap-addliq-desc':'Sea el primero en depositar — su proporción establece el precio inicial.','swap-btn-addliq':'💧 AGREGAR LIQUIDEZ',
  'swap-lp-title':'Su posición LP','swap-lp-share':'Participación del Pool','swap-lp-withdrawable':'Retirable',
  'swap-lp-pct-label':'% de su posición','swap-lp-youget':'Recibirás','swap-btn-removeliq':'🔥 RETIRAR LIQUIDEZ',
  'swap-pool-title':'AEQ / tUSD — Estado del Pool',
  'swap-pool-aeq':'Reserva AEQ','swap-pool-tusd':'Reserva tUSD','swap-pool-price':'Precio Spot',
  'swap-fee-bps':'Comisión de Swap',
  'swap-pools-addr-title':'Direcciones de Pools Tokenomics',
  'swap-validators':'Validadores (40%)','swap-lps':'Proveedores de Liquidez (30%)','swap-ubi':'Pool UBI (30%)','swap-treasury':'Tesorería (0%)',
  'ubi-hero-title':'RENTA BÁSICA UNIVERSAL — POOL UBI',
  'ubi-hero-sub':'Acumulando — próximo pago distribuido por igual a todos los humanos verificados en:',
  'ubi-hero-sub-empty':'Fondo vacío desde el último pago de las 20:00. Se llena con comisiones de transferencia, comisiones de swap (30 % del 0,1 %), el gravamen por dinero parado, el gravamen de salida y el excedente sobre el límite.',
  'ubi-time-bar-lbl':'Tiempo hasta el pago diario (20:00, hora de Berlín)',
  'ubi-bal-lbl':'saldo actual del pool','ubi-hero-desc':'Dividido por igual entre todos · pagado cada 24h · el pool se reinicia a cero · sin saldo mínimo requerido',
  'ubi-how-fills':'Cómo se llena el Pool UBI',
  'ubi-src-swap':'Comisiones de Swap','ubi-src-swap-d':'Cada swap AEQ↔tUSD contribuye el 30% de su comisión de 0,1%. Más actividad = llenado más rápido.',
  'ubi-src-dem':'Gravamen por dinero parado','ubi-src-dem-d':'Personas por encima de 5.000 AEQ (0,5 %/mes), empresas por encima de 1,5 meses de facturación (0,5–1 %/mes) y otras direcciones (1 %/mes). Se liquida a diario, el 100 % va a la renta básica. Desde el 26 sept. 2026.',
  'ubi-src-cap':'Desbordamiento del Límite','ubi-src-cap-d':'A las personas por encima del tope (25× la parte justa = 25.000 AEQ; menos mientras haya menos de 25 humanos registrados: 1.000 AEQ por humano, al menos 5.000) se les redistribuye el exceso al instante. El 100 % va a la renta básica. Las empresas no tienen tope fijo.',
  'pools4-header':'LOS TRES POOLS DE REDISTRIBUCIÓN',
  'ubi-see-above':'ver countdown arriba','ubi-timer-above':'⏰ countdown mostrado arriba',
  'usp-headline':'Por primera vez en la historia — todos empiezan igual',
  'usp-sub':'Si tiene un smartphone Android, cumple los requisitos. Sin banco, sin conocimientos cripto, sin inversión.',
  'usp-c1-title':'0,1 % de comisión · sin gas EVM','usp-c1-desc':'Registrarse no cuesta gas de ETH/MATIC. Las transferencias pagan una comisión de protocolo del 0,1 % (en vivo desde el nodo), no «gratis para siempre».',
  'usp-c2-title':'1.000 AEQ para cada humano','usp-c2-desc':'Multimillonario o agricultor de subsistencia: todos reciben exactamente 1.000 AEQ. Ni más ni menos. El mismo comienzo para todos, fijado en el código.',
  'usp-c3-title':'Accesible para todos','usp-c3-desc':'Sin cuenta bancaria, sin tarjeta de crédito, sin documento de identidad, sin hardware adicional — solo la cámara que ya tiene su teléfono Android.',
  'usp-c4-title':'UBI diario para siempre','usp-c4-desc':'Tras registrarse participa automáticamente en la ronda diaria de renta básica, sin hacer nada. Se reparte lo que las comisiones y el límite de patrimonio han aportado al fondo común; en días tranquilos puede ser poco o nada.',
  'v7-intro-title':'¿Qué es AequitasV8?',
  'v7-intro-text':'AequitasV8 tiene exactamente dos tareas: el registro de las personas y la vista ERC-20 de los saldos para las carteras. Cada registro lleva la firma propia de la persona (EIP-712), ligada a esta red, a esta prueba y a un plazo — una firma anterior al reinicio del 30 de septiembre de 2026 no vale aquí. Sin propietario, sin función de administración, sin actualización. Saldos, renta básica y comisiones los contabiliza la propia cadena (Go L1), también las transferencias (sin gas EVM, comisión del 0,1 %).',
  'demurrage-title':'Gravamen por dinero parado: un incentivo para circular',
  'demurrage-desc':'Desde el 26 de septiembre de 2026, el dinero parado paga un pequeño gravamen que depende del tipo de cuenta. La vida diaria y el ahorro normal no se tocan, y el gravamen va 100 % a la renta básica.',
  'dem-rate-k':'Tasas','dem-rate-v':'Personas: 0,5 %/mes por encima de 5.000 AEQ · Empresas: 0,5 %/mes por encima de 1,5 meses de facturación, 1 % por encima de 3 meses · Otras direcciones: 1 %/mes',
  'dem-grace-k':'Importes libres','dem-grace-v':'Personas: 5.000 AEQ de ahorros · Empresas: 1,5 meses de facturación, mínimo 2.000 AEQ; en los primeros seis meses nunca más que una persona (hasta 25.000 AEQ), una vez por persona al año',
  'dem-reset-k':'Facturación','dem-reset-v':'Media de los últimos 90 días, o de los últimos 12 meses si es mayor (negocios de temporada). Las compras cuentan hasta 9.000 AEQ por persona y trimestre; entre empresas solo cuenta el excedente, así que los círculos no suman nada; salarios, ingresos propios y cambio a AEQ no cuentan',
  'dem-dest-k':'AEQ decaído va a','dem-dest-v':'Pool de UBI (100%) — repartido por igual entre todas las personas',
  'dem-warn-k':'Transparencia','dem-warn-v':'El gravamen esperado por mes se muestra para cada dirección (/api/wirtschaft/konto); se liquida una vez al día, antes de pagar la renta básica',
  'story-title':'La Historia de Aequitas',
  'nodes-title':'Nodos Activos — Topología Actual de la Red',
  'nodes-desc':'La red Aequitas opera actualmente en múltiples nodos distribuidos geográficamente (número actual arriba). Todos participan en la producción de bloques, sincronización de estado y servicio de API. Se comunican peer-to-peer via libp2p y sincronizan el estado de bloques via HTTP. La red está diseñada para soportar nodos adicionales.',
  'run-node-title':'Ejecute su propio nodo — ayude a asegurar la red',
  'run-node-desc':'Cualquier persona registrada puede operar un nodo de Aequitas: sin participación, sin saber de cripto, con un solo comando. El nodo guarda toda la cadena y comprueba cada bloque por sí mismo. Lo vincula a usted con una confirmación en la app; la clave privada de su wallet nunca va al servidor. <strong style="color:var(--text)">Una persona, un validador:</strong> se rechaza un nodo cuyo operador no sea una persona registrada. Hoy el operador admite a mano a los productores de bloques, hasta que cada nodo recalcule por sí mismo cada valor de un bloque. Reciben a diario una parte del fondo de validadores (40 % de todas las comisiones de swap), ponderada solo por los minutos del día en que su nodo participó.',
  'bootstrap-title':'Conectar un Nuevo Nodo','bootstrap-desc':'Para ejecutar su propio nodo no necesita configurar ningún punto de entrada — las direcciones de validador vienen integradas. Su nodo se registra solo y sincroniza automáticamente el estado completo de la cadena. Establezca PRIMARY_NODE_URL solo si quiere fijar deliberadamente un punto de entrada concreto.',
  'tech-title':'Especificaciones Técnicas','mm-config':'Configuración MetaMask',
  'k-lang':'Idioma','k-src':'Código Fuente','evm-yes':'Sí — JSON-RPC /rpc · Compatible con MetaMask',
  'proto-label':'Protocolo Aequitas V8 — Documentación Técnica',
  'ca-title':'Contratos y Direcciones de Red','ca-text':'Cadena: Aequitas Chain (ID: <span class="aeq-cid-voll">—</span>)<br>RPC: __RPC__<br><br>BioVerifier (verificador Groth16 on-chain): 0xc369D27b49DE017d113Bbcb9A1884a9e745B6BE2<br>AequitasV8 (contrato principal): 0x20D271028f32577FCd07b4583A8e0E4eBBdB4F78',
  'ca-desc':'AequitasV8 lleva el registro de las personas: cada nullifier y cada commitment exactamente una vez, y quién es una persona registrada. Además muestra los saldos a las carteras (vista ERC-20). Todo lo demás — saldos, renta básica, límite de riqueza, gravámenes, comisiones — lo contabiliza la propia cadena (Go L1): una transferencia al contrato se intercepta antes de la EVM y se contabiliza allí, en menos de un segundo, sin gas EVM, con una comisión del 0,1 %.<br><br>Un registro necesita tres cosas: una prueba de conocimiento cero Groth16 creada en el móvil, las atestaciones firmadas de la comprobación facial y la firma propia de la persona (EIP-712) sobre exactamente esta prueba, esta red y un plazo. El contrato BioVerifier comprueba la prueba en la cadena en unos 10 ms, y la cadena rechaza cualquier nullifier que ya conozca — sin conocer nunca un nombre, una identidad ni datos biométricos.<br><br>Lo nuevo aquí: el registro no tiene propietario, ni función de administración, ni vía de actualización, y el código que lo ejecuta es abierto y reproducible desde este repositorio. Lo que aún requiere confianza es el funcionamiento de los propios nodos, y la forma honesta de reducirla son más validadores y verificadores independientes, no una frase más fuerte aquí.',
  'h-what':'¿Qué es un Humano Verificado?','h-what-t':'Un Humano Verificado es una dirección wallet para la que se ha demostrado que pertenece a alguien cuyo rostro no está ya registrado. Servicios de comparación independientes deben coincidir por quórum, y a la cadena solo llega una prueba ZK Groth16 — ninguna imagen y ninguna plantilla. <strong style="color:var(--gold)">Hasta el 23-08-2026 esto verificaba un dispositivo y no una persona; ya no es así.</strong>',
  'h-zkp':'Sistema de Prueba ZK','h-zkp-t':'Aequitas usa Groth16 en BN128 — la misma curva que Ethereum y Zcash. Prueba: ~200 bytes. Verificación: ~10 ms. commitment = Poseidon(bioHash, wallet, deviceSalt), nullifier = Poseidon(bioHash). El nulificador procede del rostro, no del teléfono: un segundo dispositivo no permite a la misma persona registrarse otra vez, y perder el teléfono no cuesta el registro. Se usa Poseidon en lugar de una multiplicación porque el nulificador del circuito anterior era invertible: cualquiera podía recuperar el bioHash a partir de él.',
  'h-sybil':'Resistencia Sybil — Estado Actual','h-sybil-t':'El servidor de pruebas rechaza un registro sin la atestación firmada de los servicios de comparación (de momento uno) — así el mismo rostro no puede registrarse dos veces, tampoco desde distintos dispositivos, algo que una clave de dispositivo nunca pudo. Desde el reinicio del 30 de septiembre de 2026 todas las cuentas de la red han pasado esta comprobación. Límite nombrado: el umbral de comparación no está calibrado con capturas reales: la criptografía es exacta, la biometría que hay debajo es una medición cuya tasa de error no se ha cuantificado. Prueba de vida: hoy solo la tarea de la mirada es vinculante; destellos de color, pulso y paralaje se miden y decidirán cuando estén calibrados.',
  'h-global':'Inclusión Financiera Global','h-global-t':'Sin cuenta bancaria, sin tarjeta de crédito, sin experiencia previa en criptomonedas. Solo un smartphone Android con cámara. Aequitas está diseñado para ser accesible a todas las personas del planeta.',
  'h-bio-hw':'Hoja de Ruta de Verificación de Identidad','h-bio-hw-t':'Hoy (beta): una verificación facial por servicios de comparación independientes cuya mayoría debe estar de acuerdo (desde el 3 de octubre de 2026 solo funciona uno, así que se aceptan como máximo 25 registros nuevos al día hasta que funcione un segundo), y un servidor de pruebas que rechaza los registros sin su atestación firmada. Solo se guarda un extracto de 64 bytes, nunca la foto ni una plantilla completa. El umbral aún no se ha calibrado con capturas reales: para ello hacen falta unos 1.000 pares de impostores antes de citar cualquier cifra. Previsto: esa calibración, una vivacidad vinculante a partir de las señales que ya se miden (destellos de color, pulso, paralaje), una ayuda escalonada para capturas dudosas y una comprobación de duplicados en la que ningún servicio tenga siquiera el extracto completo. A largo plazo, Aequitas recurrirá al escaneo del iris para garantizar de verdad una persona, un registro. Cómo implantarlo de forma fiable y respetuosa con la privacidad es lo que se está trabajando ahora; el hardware y los plazos aún no están decididos.',
  'poa-title':'1. PRUEBA DE VIDA — Recuperación de Saldos Inactivos','poa-text':'<p>¿Qué pasa con AEQ cuando las personas mueren o quedan permanentemente incapacitadas? En Bitcoin, las wallets perdidas significan suministro perdido permanentemente. Aequitas soluciona esto mediante un sistema de recuperación por inactividad de múltiples etapas: si una wallet no muestra actividad durante un período prolongado, su saldo se devuelve gradualmente a la comunidad a través del pool UBI.</p>',
  'poa-box':'Año 0–2: Uso normal — sin restricciones<br>Año 2: Aviso 1 — el Guardian puede responder en nombre<br>Año 2+60d: Aviso 2 — urgencia creciente<br>Año 2+120d: Aviso 3 — aviso final<br>Año 2+180d: AEQ movido a CUSTODIA personal (aún recuperable)<br>Año 4: Si aún inactivo — CUSTODIA liberada al Pool UBI',
  'guard-text':'<p>¿Y si alguien está hospitalizado, encarcelado o de algún modo incapaz de acceder a su dispositivo por meses? El sistema Guardian permite a una persona de confianza — otro humano verificado — confirmar que el propietario de la wallet sigue vivo. El Guardian tiene estrictamente cero acceso financiero: solo puede llamar una función que reinicia el temporizador de inactividad.</p>',
  'guard-box':'1 Guardian por humano · debe ser un humano verificado en Aequitas<br>Guardian SOLO puede llamar confirmAlive() — cero derechos de transacción<br>Guardian NO PUEDE mover fondos, transferir AEQ ni acceder a la wallet<br>Máximo 3 tutelados por Guardian (evita centralización de confianza)<br>Bloqueo de 7 días en asignación de Guardian (evita asignación forzada)<br>No se permiten relaciones Guardian circulares',
  'dem-title':'3. GRAVAMEN POR DINERO PARADO: mecanismo contra el acaparamiento',
  'dem-box':'Personas: 0,5 %/mes solo sobre la parte por encima de 5.000 AEQ; la vida diaria y el ahorro quedan intactos<br>Empresas: hasta 1,5 meses de facturación libre (mínimo 2.000 AEQ), luego 0,5 %/mes, por encima de 3 meses 1 %/mes<br>Otras direcciones: 1 %/mes, máximo 250 AEQ<br>Se liquida a diario, 100 % a la renta básica (no se quema)',
  'dem-text':'<p>Precedente histórico: el experimento de Wörgl (Austria, 1932) usó una moneda con oxidación y redujo el desempleo un 25 % en un año. El Chiemgauer (Alemania, 2003) funciona con éxito desde hace más de 20 años con un mecanismo similar.</p><p>Estas reglas rigen desde el 26 de septiembre de 2026 y se aplican sin cambios en la red reiniciada el 30 de septiembre de 2026.</p>',
  'cap-title':'4. LÍMITE DE RIQUEZA — Aplicación de Justicia Matemática','cap-box':'Límite para personas: max(5,min(N,25))× la parte justa (1.000 AEQ)<br>1–4 personas: 5× · +1× por persona · desde 25: 25× para siempre<br>El excedente se redistribuye al instante · Empresas: sin límite fijo, gravamen por dinero parado · Otras direcciones: como máximo 250 AEQ',
  'ubi-title':'5. RENTA BÁSICA UNIVERSAL — Redistribución Diaria','ubi-box':'Fuentes: comisiones de transferencia (100 %) · comisiones de swap (30 %) · gravamen por dinero parado · gravamen de salida (2 %) · excedente sobre el límite · depósito por inactividad<br><br>A diario: el fondo UBI se reparte por igual entre todas las personas registradas. Tras cada reparto queda en cero y se vuelve a llenar.',
  'inf-title':'6. SIN INFLACIÓN ALGORÍTMICA — Fórmula de Suministro Fijo','inf-box':'La ÚNICA regla que crea AEQ nuevo: se registra un nuevo humano verificado.<br><br>Suministro Total = Humanos Verificados × 1.000 AEQ<br><br>Con honestidad, durante la beta: esta regla la aplica el nodo que produce los bloques, y hoy es un único nodo del operador, con un único servicio de comparación. Los demás nodos aún no pueden comprobar por sí mismos que un registro pasó la verificación facial. Hasta que esa comprobación forme parte del consenso, el operador podría crear AEQ. No hubo asignación para fundadores.',
  'swap-sell-label':'Vender','swap-receive-label':'Recibir',
  'guard-title':'🛡 Sistema Guardian','guard-my-lbl':'Mi Guardian','guard-none':'Ninguno',
  'guard-set-lbl':'Establecer / Cambiar Guardian','guard-set-hint':'Debe ser un humano registrado en Aequitas · Bloqueo de 7 días · El Guardian solo puede confirmar su vitalidad, no acceder a fondos · Máximo 3 protegidos por Guardian',
  'guard-confirm-lbl':'Confirmar Vivo (Como Guardian)','guard-confirm-hint':'Si su protegido no puede acceder a su wallet, confirme su vitalidad para evitar que sus fondos vayan al escrow después de 910 días de inactividad.','guard-recover-btn':'🔓 RECUPERAR DEL ESCROW',
  'faq-title':'❓ Preguntas Frecuentes','faq-q1':'¿Están seguros mis datos biométricos?','faq-a1':'Su rostro se captura y se envía a los servicios de comparación independientes (de momento uno): es la única forma de comprobar «una persona, una cuenta». La foto y la descripción completa del rostro se descartan en segundos; no se guardan. Lo que se guarda es un extracto de 64 bytes (512 valores sí/no): no permite reconstruir el rostro, pero reconoce a una persona que vuelve, por eso se trata como dato biométrico. Un límite honesto, dicho y no escondido: cada servicio guarda el extracto completo. Un modo dividido en el que ningún servicio lo tiene entero está construido y probado, pero aún no es la comprobación vinculante.',
  'faq-q1b':'¿El registro demuestra que soy una persona real y única?','faq-a1b':'Mejor de lo que jamás pudo una clave de dispositivo, y aún no demostrable como cifra. El rostro lo comparan servicios de comparación independientes cuya mayoría debe estar de acuerdo (desde el 3 de octubre de 2026 solo funciona uno, con un máximo de 25 registros nuevos al día), y el servidor de pruebas rechaza un registro sin su atestación firmada: así se detecta a la misma persona en un segundo móvil, algo que una clave de dispositivo nunca pudo. Desde el reinicio del 30 de septiembre de 2026 esto vale para cada cuenta. Límite declarado: la tasa de error no está establecida, porque el umbral no se ha calibrado con capturas reales, para lo que hacen falta unos 1.000 pares de impostores. Vivacidad: hoy solo la tarea de la mirada es vinculante; las señales más fuertes se miden y se están calibrando. A largo plazo, Aequitas recurrirá al escaneo del iris para garantizar de verdad una persona, un registro. Cómo implantarlo de forma fiable y respetuosa con la privacidad es lo que se está trabajando ahora; el hardware y los plazos aún no están decididos.',
  'faq-q2':'¿Puedo registrarme con una wallet diferente más adelante?','faq-a2':'No puede registrarse de nuevo, pero sí trasladarse. Un registro pertenece a exactamente una cartera: el nullifier derivado de su rostro se gasta una sola vez. Si pierde su cartera, traslada su condición de persona a una cartera nueva en la app con su rostro («Recuperar cuenta»): de inmediato con su código de recuperación; si no, tras 14 días en los que la cartera antigua puede oponerse. El saldo se queda en la cartera antigua y no hay un segundo bono inicial.',
  'faq-q3':'¿Qué pasa si pierdo mi teléfono?','faq-a3':'Sus AEQ están ligados a su clave privada, no a su teléfono: con su frase semilla accede a su cartera desde cualquier dispositivo. Si también ha perdido la frase semilla, traslada su condición de persona a una cartera nueva con su rostro: de inmediato con el código de recuperación (la app lo ofrece justo después del registro; uno solo por cartera, no se puede cambiar), si no, tras 14 días. El saldo de la cartera antigua, eso sí, se pierde.',
  'path-title':'Elija su camino','path-human-title':'Soy un Humano','path-human-desc':'Quiero registrarme, recibir 1.000 AEQ y unirme a la red de ingreso básico.','path-human-steps':'1. Descargue la app Aequitas para Android<br>2. Haga la breve verificación facial en vivo en la app<br>3. Conecte MetaMask<br>4. Reciba 1.000 AEQ en cuanto se supere la verificación',
  'path-node-title':'Soy un Operador de Nodo','path-node-desc':'Quiero ejecutar un nodo completo, participar en la producción de bloques y ganar del pool de validadores del 40%.','path-node-steps':'1. Regístrese como persona en la app (obligatorio)<br>2. Alquile un pequeño servidor Linux<br>3. Pegue un comando: solo pide su dirección de wallet<br>4. Confirme la solicitud en la app (pestaña Nodo)<br>5. Una vez admitido como productor de bloques: una parte diaria del fondo de validadores',
  'path-dev-title':'Soy un Desarrollador','path-dev-desc':'Quiero construir sobre Aequitas, integrar la API o contribuir al protocolo.','path-dev-steps':'1. JSON-RPC compatible con EVM<br>2. Chain ID: <span class="aeq-cid">—</span> · RPC: /rpc<br>3. OpenAPI: /api/* endpoints<br>4. Métricas: /metrics (Prometheus)',
  'story-flow-title':'Diagrama de Flujo del Token AEQ','story-topo-title':'Topología de Red — Estado Actual',
  'swap-price-title':'AEQ / tUSD — Precio en Vivo','swap-price-desc':'Precio en tiempo real derivado de las reservas del pool (x·y=k). Se actualiza cada 8 segundos con nuevos datos del pool.','swap-price-empty':'Sin datos del pool aún — añade liquidez para ver el gráfico de precios.',
  'k-zkp':'Sistema ZKP','k-hash':'Sistema Hash','k-sybil-prot':'Protección Sybil',
  
  
  's-validators':'Validadores Activos',
  'expl-heading':'Explorador de Bloques'},
ru:{
  'g-full-guide':'📘 Полное руководство (GitHub, на немецком)',
  'g-need-t':'Что понадобится',
  'g-ssh-t':'Шаг 1 — Подключитесь к серверу',
  'g-ssh-d':'Арендуйте сервер с Ubuntu 22.04 или 24.04 у любого провайдера; IP-адрес и пароль придут по почте. В Windows откройте «PowerShell», на Mac — «Terminal», введите строку ниже с IP-адресом вашего сервера и затем пароль. При вводе пароля ничего не отображается — это нормально.',
  'g-paste-t':'Шаг 2 — Вставьте три строки',
  'g-check-t':'Работает ли он?',
  'g-update-t':'Обновление',
  'g-safe-t':'Сохраните один файл',
  'g-help-t':'Если что-то не получается',
  'ng-kopf':'Одна команда · знания о криптовалютах не нужны · около 20 минут, в основном ожидание',
  'ng-need-d':'<strong style="color:var(--text)">Арендованный Linux-сервер (VPS)</strong> с Ubuntu 22.04 или 24.04, публичным IPv4-адресом и открытыми портами 8080 и 4001. <strong style="color:var(--text)">Минимальное оборудование, без исключений:</strong> 4 ядер процессора текущего поколения, 8 ГБ оперативной памяти, 40 ГБ свободного места на NVMe-SSD. У большинства провайдеров это около 10–15 € в месяц. <strong style="color:var(--text)">Приложение Aequitas</strong> на телефоне, с завершённой регистрацией. Больше ничего: ни домена, ни MetaMask, ни приватного ключа для копирования. Ваш кошелёк, его список слов и приватный ключ никогда не попадают на сервер, только его адрес.<br><br><strong style="color:var(--text)">Слишком слабое оборудование отклоняется автоматически.</strong> Это происходит в трёх местах, без решения человека: (1) Перед установкой скрипт проверяет ядра, память и свободное место и останавливается, если что-то ниже минимума. (2) После запуска узел измеряет себя сам. Нужно не меньше 20 000 проверок подписи в секунду и не больше 5 мс на коммит базы данных, иначе скрипт его останавливает. (3) При регистрации сеть ещё раз измеряет сервер собственным вычислительным тестом. Сервер, не прошедший его, отклоняется как валидатор, а узел останавливается. Причина: слишком медленный валидатор задерживает каждый блок для всех.',
  'ng-s2-d':'Скопируйте три строки, вставьте их в окно и нажмите Enter. Первая устанавливает Docker, вторая загружает Aequitas, третья всё настраивает. Скрипт спрашивает <strong style="color:var(--text)">адрес вашего кошелька</strong> из приложения (в разделе «Получить», начинается с 0x) и даёт подтвердить IP-адрес сервера. Затем он показывает список производителей блоков, прочитанный из сети. Сравните его с полем <code style="color:var(--teal)">produzenten</code> на <code style="color:var(--teal)">aequitas.digital/api/status</code> и подтвердите вводом y. После этого он сам собирает и запускает узел; в первый раз это занимает около 10 минут.',
  'ng-s3-t':'Шаг 3 — Подтвердите в приложении',
  'ng-s3-d':'В конце в окне появится шестизначное контрольное число. В приложении откройте вкладку <strong style="color:var(--text)">Нода</strong>: там появится запрос вашего сервера с числом. Только если оно совпадает в точности, нажмите <strong style="color:var(--text)">Подтвердить</strong>. Кошелёк попросит до двух подписей: одна привязывает узел к вам, другая вносит его в реестр валидаторов в цепочке. Обе ничего не стоят и не перемещают деньги. Приложение проверяет, что запрос создан для вашего кошелька и что у узла действительно есть показанный ключ, — чужой или изменённый запрос отклоняется до подписи. Скрипт сам замечает подтверждение и перезапускает узел. Ничего не нужно копировать и вводить.',
  'ng-s4-t':'Шаг 4 — Приём в производители блоков',
  'ng-s4-d':'Теперь ваш узел работает как полноценный наблюдатель: он хранит всю цепочку и сам проверяет каждый блок. Производителей блоков оператор пока принимает вручную — пока не каждый узел сам пересчитывает каждое значение блока, злонамеренный производитель мог бы создавать деньги. Отправьте адрес подписи вашего узла (скрипт его показывает) в группу Telegram, ссылка на которую есть на главной странице. Как только эта проверка будет полной, приём отпадёт, и каждый зарегистрированный человек с узлом станет производителем автоматически.',
  'ng-check-d':'Оба числа должны совпадать с точностью до нескольких блоков. Посмотреть журнал: <code style="color:var(--teal)">docker compose logs -f node</code> — Ctrl+C закрывает только просмотр, узел продолжает работать.',
  'ng-update-d':'После перезапуска узел сам возвращается и догоняет пропущенное.',
  'ng-safe-d':'Файл .env содержит ключи вашего узла. Скопируйте его на свой компьютер (строка ниже, выполняется там). Если он потеряется, узел получит новую личность: придётся заново привязать его и пройти приём. Переезжаете на новый сервер? Возьмите старый .env с собой — и всё останется как было.',
  'ng-help-d':'<strong style="color:var(--text)">«not a registered human»</strong> — сначала зарегистрируйтесь в приложении. <strong style="color:var(--text)">«No confirmation from the app»</strong> — снова запустите <code style="color:var(--teal)">bash einrichten.sh</code> и снова подтвердите в приложении во вкладке «Нода». <strong style="color:var(--text)">Приложение: «создан для другого кошелька»</strong> — при установке введён другой адрес; установите заново с адресом из приложения. <strong style="color:var(--text)">Высота отстаёт</strong> — откройте порты 8080 и 4001 в файрволе провайдера. Не помогло? Спросите в группе Telegram — никогда не отправляйте закрытый ключ или файл .env.',
  'vg-kopf':'Одна команда · один вопрос · около 20 минут, в основном загрузка',
  'vg-need-d':'<strong style="color:var(--text)">Арендованный Linux-сервер (VPS)</strong> с Ubuntu 22.04 или 24.04, публичным IPv4-адресом и открытыми портами 80 и 443. <strong style="color:var(--text)">Минимальное оборудование:</strong> 2 ядра процессора, 4 ГБ оперативной памяти, 40 ГБ свободного места на SSD. Программа с моделями лиц сама по себе занимает около 5 ГБ. <strong style="color:var(--text)">Слишком слабое оборудование отклоняется автоматически:</strong> перед установкой скрипт проверяет ядра, память и место и останавливается, если что-то ниже минимума. Слишком медленная служба сравнения заставляла бы ждать каждую регистрацию. <strong style="color:var(--text)">Свой домен не нужен:</strong> скрипт использует адрес https://&lt;ваш-IP-через-дефисы&gt;.sslip.io, а сертификат HTTPS сервер получает сам. <strong style="color:var(--text)">Регистрация в приложении Aequitas.</strong> На сервер попадает только адрес вашего кошелька. Верификатор и валидатор могут делить один сервер; тогда у него должно быть не меньше 10 ядер, 20 ГБ памяти и 100 ГБ SSD.',
  'vg-s2-d':'Скопируйте три строки, вставьте их в окно и нажмите Enter. Скрипт спрашивает только одно: <strong style="color:var(--text)">адрес вашего кошелька</strong> из приложения (в разделе «Получить», начинается с 0x). Он создаёт <strong style="color:var(--text)">все ключи на вашем собственном сервере</strong> — никогда не берите ключи у других, даже у нас: два верификатора с одним секретом считаются одним. Он получает из сети список признанных координаторов, загружает программу (в первый раз около 5 ГБ), запускает её и настраивает HTTPS.',
  'vg-s3-t':'Шаг 3 — Подтвердите ключ и подайте заявку в проверяющие (в приложении)',
  'vg-s3-d':'В конце скрипт покажет адрес вашего верификатора. Откройте приложение: <strong style="color:var(--text)">вкладка «Узел» → карточка «Проверяющий» → «Подтвердить ключ»</strong>, введите адрес верификатора (https://…), нажмите «Получить доказательство» и подтвердите кошельком. Затем откройте <strong style="color:var(--text)">реестр проверяющих</strong> и нажмите «Подать заявку». Как только согласятся две трети проверяющих, вы приняты — с этого момента ваш верификатор сам сообщает о себе сети и используется автоматически. Никому не нужно ничего вносить вручную. Если сервер упадёт, через 30 минут он сам перестанет использоваться.',
  'vg-check-d':'<code style="color:var(--teal)">"status":"ok"</code> и <code style="color:var(--teal)">"sketch_seed_configured":true</code> означают: работает, с вашей собственной проекцией. Журнал: <code style="color:var(--teal)">docker compose logs -f verifier</code>.',
  'vg-update-d':'Версия программы зафиксирована в скрипте, чтобы все верификаторы проверяли одинаково; новая версия приходит вместе с репозиторием.',
  'vg-safe-d':'Файл .env содержит ключи вашего верификатора. Скопируйте его на свой компьютер (строка ниже, выполняется там). Если он потеряется, ваш верификатор станет новым: новые ключи, новый приём. Скрипт запускается в <strong style="color:var(--text)">тестовом режиме</strong> (ALLOW_REAL_BIOMETRIC_DATA=false), как и все верификаторы сегодня; для реальной работы нужно отдельное решение и юридическое одобрение.',
  'vg-help-d':'<strong style="color:var(--text)">«Этот сервер слишком слаб»</strong>: он ниже минимального оборудования, указанного выше. Возьмите сервер мощнее. <strong style="color:var(--text)">«образ недоступен»</strong>: загрузка прервалась или GitHub был ненадолго недоступен. Снова запустите <code style="color:var(--teal)">bash einrichten.sh</code>. <strong style="color:var(--text)">«Порт 80 занят»</strong>: там уже работает веб-сервер. Возьмите отдельный сервер. <strong style="color:var(--text)">«HTTPS пока недоступен»</strong>: откройте порты 80 и 443 в файрволе провайдера, затем снова <code style="color:var(--teal)">bash einrichten.sh</code>. <strong style="color:var(--text)">«список координаторов не читается»</strong>: сеть была ненадолго недоступна. Попробуйте позже. Никогда никому не отправляйте приватный ключ или файл .env.',
  'ubi-src-exit':'Сбор за выход','ubi-src-exit-d':'2 % при обмене AEQ на стейблкоин. То, что вы внесли сами, возвращается бесплатно; люди дополнительно обменивают 3 000 AEQ в месяц без сбора. 100 % идёт в базовый доход. С 26 сент. 2026.',  'ubi-src-tx':'Комиссии за переводы','ubi-src-tx-d':'Каждый перевод AEQ платит 0,1 % сверху. Люди тратят первые 1 000 AEQ в месяц без комиссии; бизнес ничего не платит с зарплат. Вся комиссия идёт сюда.','pool-badge-v':'40% комиссий свопа','pool-badge-l':'30% комиссий свопа','pool-badge-u':'всё перераспределение','pool-next':'⏰ Далее:','treasury-retired':'Бывшее казначейство выведено из работы с 24.09.2026: оно ничего не получает, и никто не может из него платить. Остаток:','x-flow-1':'● Переводы → 100% UBI','x-flow-2':'● Лежащие деньги, выход, предел → 100 % UBI','x-flow-3':'● Своп → 30% UBI','x-flow-4':'40% валидаторам · 30% LP',
  'x-consensus-ghostdag-knightdag':'◆ Консенсус: GHOSTDAG + KNIGHTDAG',
  'x-contract-code':'Код контракта',
  
  'x-network-consensus':'→ Сеть / консенсус',
  'x-node-decentralization-roadmap':'План децентрализации узлов',
  'x-open-source-chain-logic':'Открытый код логики сети',
  'x-phase-0-now':'Этап 0 (сейчас):',
  'x-phase-1-100-humans':'Этап 1 (от 100 человек):',
  'x-phase-2-10-000-humans':'Этап 2 (от 10 000 человек):',
  'x-phase-3-1m-humans-gini':'Этап 3 (от 1 млн человек и Джини ниже 0,30):',
  'nr-intro':'С перезапуска 30 сентября 2026 года блоки производит один валидатор; второй пока приостановлен. Узлы-валидаторы могут вести только зарегистрированные люди — это требование безопасности. Шаги ниже — цели, привязанные к фазам протокола: протокол определяет фазу автоматически, но пока не требует минимального числа узлов.',
  'nr-0':'Блоки производит один сервер со своей базой данных и своим сервером доказательств; второй пока приостановлен. Доверие через открытый код. Любой зарегистрированный человек может вести узел, который сам проверяет каждый блок, — одна команда, без залога. Новых производителей блоков принимают вручную, пока каждый узел не будет сам пересчитывать каждое значение.',
  'nr-1':'Больше независимых операторов узлов; каждый получает долю пула валидаторов (40 % комиссий за обмен).',
  'nr-2':'Цель: не менее 10 независимых операторов узлов.',
  'nr-3':'Цель: полностью децентрализованный BlockDAG — ни один оператор не может цензурировать или остановить цепь.',
  'nr-outro':'Пошаговое руководство — в разделе Сеть → Запустить узел: одна команда на арендованном сервере, затем одно подтверждение в приложении. Производители блоков получают долю из пула валидаторов — чем больше узлов, тем устойчивее сеть.',
  'x-protocol-mechanisms':'Механизмы протокола',
  'x-what-happens-to-aeq-when':'Что происходит с AEQ, когда человек умирает или навсегда теряет дееспособность? В Bitcoin и большинстве криптовалют утраченный кошелёк означает навсегда утраченное предложение — по оценкам, миллионы BTC недоступны безвозвратно. Aequitas решает это многоступенчатым восстановлением при бездействии: если кошелёк долго не проявляет активности, его баланс постепенно возвращается сообществу через фонд базового дохода, чтобы реально обращающееся предложение сохраняло смысл.',
  'x-what-if-someone-is-hospitalized':'А если человек в больнице, в заключении или месяцами не имеет доступа к устройству? Доверенное лицо — другой подтверждённый человек — может подтвердить, что владелец кошелька жив, и тем самым не дать его AEQ уйти на депонирование. Финансового доступа у него нет вовсе: он может вызвать лишь одну функцию, обнуляющую счётчик бездействия. Ни при каких обстоятельствах он не может переводить, тратить или просматривать средства.',
  'bv-desc':'Валидатор обеспечивает, что <strong style="color:var(--text)">цифры сходятся</strong>. Он не обеспечивает того единственного, на чём держится всё остальное: что <strong style="color:var(--text)">никто не регистрируется дважды</strong>. Без этого «один человек — один доход» лишь лозунг: реестр был бы совершенно верным и совершенно бесполезным. Сегодня это обещание держится на очень немногих машинах, и каждая добавленная делает его труднее сломать. Две роли, которые его несут, — <strong style="color:var(--text)">верификатор</strong>, решающий, зарегистрировано ли уже это лицо, и <strong style="color:var(--text)">координатор</strong>, собирающий эти решения, — это разные задачи. Координаторы сегодня ведёт оператор сети; это руководство настраивает верификатор одной командой.',
  'bv-honest-d':'Эта часть в бете, и ограничения настоящие. Совместное сравнение расходует одноразовый криптографический материал, и одной поставки пока хватает на несколько десятков регистраций — то есть конфиденциальный путь сперва доказывает себя в малом, а не на миллионах. Работа растёт и с числом зарегистрированных. Мы публикуем эти цифры, а не округляем их: система, которая просит ваше лицо, не вправе быть расплывчатой в том, что она умеет и чего пока нет.',
  'bv-honest-t':'Как обстоит дело сегодня — без прикрас',
  'bv-status-d':'Любой зарегистрированный может уже сегодня установить верификатор командой ниже; все ключи создаются на вашем собственном сервере. Новых верификаторов в проверку принимает <strong style="color:var(--text)">оператор вручную</strong> (находка аудита K2, 30.09.2026): если бы каждый самостоятельно внесённый ключ засчитывался сразу, один человек с достаточным числом ключей мог бы один составить весь кворум. Оператор проверяет, что за каждым верификатором стоит зарегистрированный человек и что он ведёт только один. До приёма ваш верификатор работает, но запросов не получает.',
  'bv-status-t':'Статус: открыто — одна команда, приём оператором',
  'bv-title':'Одного валидатора мало — и вот почему',
  'bv-what-d':'Лицо никогда не приходит к вам как изображение: снимок удаляется после проверки, а ваша машина хранит только 64-байтовый отпечаток (512 значений «да/нет») — достаточно, чтобы узнать вернувшегося, недостаточно, чтобы восстановить лицо. Есть разделённый режим, в котором ваша машина хранила бы лишь аддитивную долю этого отпечатка — сама по себе неотличимую от шума, сравниваемую совместно с вашим комитетом так, что никто не узнаёт больше ответа. Он создан и протестирован, но <strong style="color:var(--text)">ещё не включён</strong>, потому что его порог так и не откалиброван. До тех пор каждый верификатор хранит отпечаток целиком, и мы лучше скажем это прямо, чем намекнём на защиту, которой вы пока не даёте.',
  'bv-what-t':'Что бы вы хранили — и чего никогда не увидели бы',
  'bv-why-d':'Регистрация принимается лишь после того, как её засвидетельствовали <strong style="color:var(--text)">несколько разных верификаторов</strong>. Одного украденного ключа недостаточно — нападающему нужен целый комитет. А поскольку <strong style="color:var(--neon)">один человек может держать ровно один ключ валидатора</strong>, купить комитет — значит быть столькими людьми. При 100 верификаторах у того, кто контролирует 10, шанс владеть полным комитетом из трёх — меньше одного к 1000. Каждый присоединившийся уменьшает это число. Это единственное место, где количество участников <em>и есть</em> безопасность. <strong style="color:var(--text)">Этот расчёт предполагает одного человека на ключ верификатора.</strong> Для производства блоков цепочка это обеспечивает; ключи верификатора проверяет оператор при приёме, цепочка — пока нет. До тех пор число выше — верхняя граница безопасности, а не её измерение.',
  'bv-why-t':'Почему каждый новый верификатор делает сеть труднее для подрыва',
  'x-0-1-split-40-30':'0,1 % · распределение 40/30/30',
  'x-0-8211-100-humans-sliding':'0 &#8211; 100 человек. Скользящий потолок богатства 5x &#8594; 25x. Этап становления.',
  'x-0-8211-2-years':'0 &#8211; 2 года',
  'x-0-perfect-equality':'0 = полное равенство',
  'x-1-000-aeq-minted':'+1 000 AEQ выпущено',
  'x-1-000-aeq-per-human':'1 000 AEQ на человека',
  'x-10-000-8211-1m-humans':'10 000 &#8211; 1 млн человек. Цель: не менее 10 независимых операторов узлов.',
  'x-100-8211-10-000-humans':'100 &#8211; 10 000 человек. Потолок 25×. Цель: больше независимых операторов узлов.',
  'x-100-maximum-concentration':'100 = предельная концентрация',
  'x-1m-humans-global-ubi-at':'От 1 млн человек и Джини ниже 0,30 — нужны оба условия. Всемирный базовый доход в большом масштабе.',
  
  
  
  'x-active-validators':'Активные валидаторы',
  'x-add-aequitas-chain-to-metamask':'Добавьте сеть Aequitas в MetaMask, чтобы видеть баланс AEQ, отправлять переводы и работать с контрактом V8 прямо из браузера или мобильного кошелька.',
  'x-admin-keys-or-governance-votes':'административные ключи или голосования',
  'x-aeq-activity':'АКТИВНОСТЬ AEQ',
  'x-aeq-reserve-tusd-reserve-k':'AEQ_reserve × tUSD_reserve = k (constant)',
  'x-aequitas-blockdag-nothing-wasted':'BlockDAG Aequitas — ничего не пропадает зря',
  'x-aequitas-chain':'Aequitas Chain',
  'x-aequitas-chain-blockdag':'Сеть Aequitas (BlockDAG)',
  'x-aequitas-implements-this-mathematically-ever':'Aequitas реализует это математически. Каждый верифицированный человек получает ровно 1 000 AEQ — миллиардер или фермер, без исключений. Фиксированные правила — сбор с простаивающих денег, лимит богатства и ежедневный базовый доход — не дают неравенству накапливаться бесконечно. Коэффициент Джини вычисляется по текущим балансам, и его может проверить каждый.',
  'x-aequitas-index-g-100':'Aequitas Index = G × 100',
  'x-aequitas-now':'Aequitas Now',
  'x-aequitas-proof-of-humanity-chain':'Aequitas — сеть доказательства человечности',
  'x-android-apk-direct-download':'APK для Android · прямая загрузка',
  'x-architecture':'Устройство',
  'x-automatic-on-chain':'автоматически, в сети',
  'x-bitcoin-gini':'Bitcoin Gini',
  'x-blockdag-directed-acyclic-graph':'BlockDAG (направленный ациклический граф)',
  
  'x-blockdag-proof-of-humanity':'BlockDAG + доказательство человечности',
  'x-blue-score':'«синий счёт»',
  'x-both-blocks-are-kept-ghostdag':'Оба блока сохраняются — GHOSTDAG включает одновременный и продолжает учитывать его в каноническом порядке.',
  'x-canonical-winner':'канонический победитель',
  'x-comparable-to-the-usa-0':'Сравнимо с США (~0,41) или Францией (~0,32). В пределах большинства развитых экономик.',
  'x-confirm-ward-is-alive':'✓ ПОДТВЕРДИТЬ, ЧТО ЧЕЛОВЕК ЖИВ',
  'x-core-technology':'Основа',
  'x-daily-ubi-returns-to-all':'ежедневный базовый доход возвращается всем подтверждённым людям',
  'x-demurrage-0-5-mo':'Сбор с простаивающих денег (0,5–1 %/мес.)',
  
  'x-diagonal-line-perfect-equality':'диагональ = полное равенство',
  'x-disconnect-wallet':'⊘ ОТКЛЮЧИТЬ КОШЕЛЁК',
  'x-distinct-proposers-recent-blocks':'Разные создатели, недавние блоки',
  'x-distribution':'📈 Распределение',
  'x-elliptic-curve':'Эллиптическая кривая',
  'x-entire-distribution':'всё распределение',
  'x-evm-compatible':'Совместимо с EVM',
  'x-fill-ghostdag-verdict-thin-ring':'Заливка = вердикт GHOSTDAG · тонкое кольцо = создатель · один столбец на высоту. Наведите курсор на блок для подробностей.',
  'co-power-t':'Что координатор может — и чего не может',
  'co-power-d':'Он <strong style="color:var(--text)">не может выдумать человека</strong>. Никакой bio_hash не существует, пока его не засвидетельствовали несколько разных верификаторов, а их ключей у координатора нет. Что он может — привязать <strong style="color:var(--text)">существующий</strong> bio_hash к кошельку: нечестный мог бы перенаправить начисление на выбранный им адрес. Это настоящее полномочие, оно растёт с каждым новым координатором, и тот, кто решает вопрос доверия, должен понимать разницу.',
  'x-ghostdag-2018-one-true-order':'GHOSTDAG (2018) — единый верный порядок из запутанного графа',
  'x-ghostdag-knightdag':'GHOSTDAG + KnightDAG',
  'x-gini-coefficient':'Коэффициент Джини',
  'x-gini-coefficient-0-1':'Коэффициент Джини (0–1)',
  'x-gini-index-history':'История индекса Джини',
  'x-gini-target-scandinavian-level':'Цель по Джини (скандинавский уровень)',
  'x-github-open-source':'GitHub — Open Source',
  'x-go-1-24-chain-node':'Go 1.24 (chain) · Node.js (proof server)',
  'x-groth16-bn128':'Groth16 / BN128',
  'x-groth16-snarkjs-circom':'Groth16 / snarkjs / circom',
  'x-groth16-zkp-zero-knowledge':'Groth16 ZKP (нулевое разглашение)',
  'x-guardian-system-8212-human-failsafe':'Доверенное лицо &#8212; человеческая подстраховка для утраченных кошельков',
  'x-hash-wallet':'Хеш / кошелёк',
  'x-healthier-than-most-nations-on':'Здоровее, чем в большинстве стран мира. Сравнимо со Скандинавией (~0,27) и Германией (~0,31).',
  'x-higher-than-most-european-nations':'Выше, чем в большинстве европейских стран, — сравнимо с Бразилией (~0,53). Правила не меняются вместе с индексом; сбор с простаивающих денег и лимит богатства действуют постоянно.',
  'x-honest-limitation':'Признанное ограничение:',
  'x-why-sybil-resistance':'Зачем защита от Sybil?','x-how-it-works':'Как это работает',
  'x-how-to-read-this-chart':'Как читать этот график:',
  'x-https-aequitas-digital-rpc':'https://aequitas.digital/rpc',
  'x-humans-could-register':'человек могли бы зарегистрироваться',
  'x-imagine-a-world-where-every':'«Представьте мир, где каждый человек на Земле &#8212; независимо от того, где он родился, на каком языке говорит и сколько денег было у его родителей &#8212; получает гарантированный ежедневный доход просто потому, что он человек. Не как подаяние. Как математическое право, соблюдаемое кодом, который не может отменить ни правительство, ни корпорация.»',
  'x-inactive-escrow':'Депонирование при бездействии',
  'x-inactivity-timeline':'Сроки бездействия',
  'x-ip4-84-247-160-213':'/ip4/84.247.160.213/tcp/4001/p2p/12D3KooWFQyUpthkkVAii4ayMX4wpFGjDaGJxkNQXRBrmC2kx1gc',
  'x-bio-hash-random':'случайное значение, выдаётся после проверки лица (не выводится из лица)',
  'x-key-protections':'Основные меры защиты:',
  'x-knightdag-2026-aequitas-s-own':'◆ KNIGHTDAG (2026) — собственное развитие Aequitas за пределы GHOSTDAG с фиксированным K',
  'x-knightdag-secured':'· защищено KnightDAG',
  'x-libp2p-bootstrap-addresses':'LIBP2P BOOTSTRAP ADDRESSES',
  'x-libp2p-go-implementation':'libp2p (Go implementation)',
  'x-like-scandinavia-0-27':'Как в Скандинавии (~0,27)',
  'x-liquidity-pool-30':'Пул ликвидности (30 %)',
  'x-loading-blocks':'Загрузка блоков…',
  'x-seite-neueste':"Новейшие",
  'x-seite-neuer':"← Новее",
  'x-seite-aelter':"Старее →",
  'x-seite-gehe':"К высоте",
  'x-pq-stempel':'Квантово-стойкий штамп: создатель дополнительно подписал этот блок ML-DSA-65 (каждый 60-й блок). Каждый узел его проверяет.',
  'x-qg-titel':"Децентрализованные квантовые деньги",
  'x-qg-k-status':"Статус",
  'x-qg-k-saetze':"Наборы параметров (включаются ⅔ проверяющих)",
  'x-qg-k-noten':"Зарегистрированные купюры",
  'x-qg-k-gedeckt':"Обеспечение в пуле",
  'x-qg-k-topf':"Адрес пула (ключа не существует)",
  'x-qg-hinweis':"Любой может выпустить квантовую купюру; цепочка регистрирует её один раз с обеспечением в AEQ, и каждый получатель проверяет её сам. Набор параметров включают только ⅔ проверяющих, когда квантовое оборудование сможет хранить купюры дольше, чем длится платёж, — на сегодняшних реальных чипах купюра живёт около 20 мкс. До тех пор Aequitas защищается постквантовыми подписями.",
  'x-qg-aktiv':"активно в основной сети",
  'x-qg-ab':"активно в основной сети с",
  'x-qg-wartet':"Пока ни один набор параметров не включён — купюры можно регистрировать только после этого",
  'x-loading-topology':'Загрузка топологии…',
  'x-loading-transactions':'Загрузка переводов…',
  'x-lorenz-curve':'Lorenz Curve',
  'x-lorenz-curve-aeq-distribution-across':'Кривая Лоренца — распределение AEQ между людьми',
  
  'x-metamask-mobile-if-aeq-balance':'📱 MetaMask Mobile: если после регистрации баланс AEQ показывает 0, откройте Настройки → Сети → удалите сеть Aequitas → добавьте её заново через этот сайт',
  'x-metamask-mobile-if-aeq-shows':'📱 MetaMask Mobile: если после добавления AEQ показывает 0, удалите сеть и добавьте её снова кнопкой выше.',
  'x-money-exists-because-people-exist':'Деньги существуют потому, что существуют люди. Значит, каждый человек должен иметь равную долю — уже потому, что он человек.',
  'x-money-exists-because-people-exist-2':'«Деньги существуют потому, что существуют люди. Не больше и не меньше.»',
  'x-most-unequal-currency-ever':'Самая неравная валюта в истории',
  'x-multi-validator-network':'Сеть из нескольких валидаторов',
  'x-n-lt-10-not-yet':'⚠ N&lt;10: пока незначимо',
  'x-no-snapshots-yet-first-one':'Записей пока нет — первая сохранится после следующего распределения.',
  'x-no-stake-blockchain':'Блокчейн без залога',
  'x-one-human-one-wallet-1':'Один человек = один кошелёк = 1 000 AEQ',
  'x-p2p-protocol':'Протокол P2P',
  'x-paid-out-daily':'выплачивается ежедневно',
  'x-permanent-on-chain':'Постоянно · в сети',
  'x-phase-roadmap-8212-the-path':'План по этапам &#8212; путь к мировому масштабу',
  'x-phase-transitions-are-automatic-8212':'Протокол определяет фазу автоматически: фазы 0–2 по числу людей, фаза 3 — только при 1 млн человек и Джини ниже 0,30. Без голосования, без ключа администратора. Фаза — это статус: потолок богатства и сбор за простаивающие деньги от неё не зависят, а цели по узлам пока не обеспечиваются кодом.',
  'x-postgresql-persistent':'PostgreSQL (постоянное хранение)',
  'x-protocol-v7':'📜 Protocol V8',
  'x-provide-aeq-tusd-liquidity-to':'Внесите ликвидность AEQ / tUSD и получайте 30 % всех комиссий за обмен, распределяемых ежедневно.',
  'x-recorded-after-each-ubi-distribution':'Записывается после каждого распределения базового дохода. Показывает, как меняется равенство по мере роста сети. Чем ниже, тем лучше — цель: Джини ниже 0,30.',
  'x-redistribution':'ПЕРЕРАСПРЕДЕЛЕНИЕ',
  'x-run-a-node':'⚙️ Запустить узел',
  'x-run-a-verifier':'⚙️ Запустить верификатор',
  'x-set-guardian':'🛡 НАЗНАЧИТЬ ДОВЕРЕННОЕ ЛИЦО',
  'x-swap-fees-0-1':'Комиссии переводов и свопа (0,1%)',
  'x-sybil-resistance-8212-current-state':'Защита от Sybil &#8212; как обстоит дело на самом деле',
  'x-the-4-redistribution-mechanisms':'Три фонда перераспределения',
  'x-the-core-innovation':'Главная мысль',
  'x-the-matching-threshold-has-not':'Порог совпадения ещё не откалиброван на реальных снимках',
  'x-the-vision-8212-a-global':'Замысел &#8212; всемирный протокол базового дохода',
  'x-the-year-is-2009-satoshi':'Идёт 2009 год. Сатоши Накамото выпускает Bitcoin. Впервые ценность может перейти от одного человека к другому без банка. Настоящая революция. Но почти сразу что-то идёт не так.',
  'x-this-is-not-a-0815':'Это не рядовой блокчейн, выдающий по одному блоку за раз. Aequitas работает на настоящем BlockDAG, упорядоченном GHOSTDAG — а с 2026 года защищённом KnightDAG, собственным адаптивным развитием. Именно от этого механизма в конечном счёте зависят каждый баланс, каждая выплата и каждый потолок богатства, чтобы существовала одна согласованная история.',
  
  'x-traditional-blockchain-wasted-work':'Обычный блокчейн — потраченная впустую работа',
  'x-trusted-verified-human':'проверенный человек, которому доверяют',
  'x-two-validators-produce-at-once':'Два валидатора создают блок одновременно → один побеждает, другой отбрасывается — работа потеряна, и это ограничивает скорость, с которой сеть может безопасно работать.',
  'x-ubi-pool-20':'Фонд базового дохода',
  'x-validators-pool-40':'Фонд валидаторов (40 %)',
  'x-view-source-on-github':'🐙 Посмотреть код на GitHub',
  'x-wealth-cap-multiplier-bootstrap-slider':'Множитель потолка богатства — ползунок на этапе становления',
  'x-wealth-cap-overflow':'Превышение потолка богатства',
  'x-wealth-distribution-analysis':'Разбор распределения богатства',
  'x-what-happens-when-someone-is':'Что происходит, если человек попал в больницу, в заключение или умер? В большинстве криптосистем утраченный кошелёк утрачен навсегда. В Aequitas есть трёхслойное восстановление при бездействии.',
  'x-what-is-a-guardian':'Кто такое доверенное лицо?',
  'x-what-is-and-is-not':'Что является личным, а что нет:',
  'x-what-would-a-cryptocurrency-look':'«Как выглядела бы криптовалюта, задуманная с самого начала быть справедливой к каждому человеку?»',
  'x-why-a-normal-blockchain-isn':'Почему обычного блокчейна недостаточно',
  'x-worse-than-any-country-on':'Хуже, чем в любой стране мира (рекорд ЮАР: ~0,63). Приближается к Bitcoin (~0,85). При малом числе зарегистрированных людей это происходит быстро; правила остаются прежними.',
  'x-year-2-180d':'2-й год +180 дн.',
  'x-zk-device-key-proof':'ZK-доказательство ключа устройства',
  'swap-price-flat':'За этот период сделок не было — цена не менялась. График работает, просто рынок спокоен.',
  'logo-sub':'ДОКАЗАТЕЛЬСТВО ЧЕЛОВЕЧНОСТИ','phase0-badge':'Бета · проверка лица','nav-register':'Регистрация','foot-launched':'Перезапущена с нуля 15.11.2026','foot-phase':'Бета','foot-quote':'Деньги существуют, потому что существуют люди. Не больше и не меньше.',
  'nav-home':'Главная','nav-why':'Зачем Aequitas','nav-biz':'Для бизнеса','nav-how':'Как это работает','nav-join':'Участвовать','nav-trans':'Прозрачность','nav-explorer':'Обозреватель','nav-equality':'Равенство','nav-network':'Сеть','nav-exchange':'Обмен',
  'reg-title':'🔐 Зарегистрируйтесь как Верифицированный Человек',
  'reg-disclaimer':'Бета: каждой регистрации нужно подписанное подтверждение независимой службы сравнения — второй телефон не даёт тому же лицу второй счёт. С 3 октября 2026 года работает только одна служба сравнения (второй сервер отключён); пока снова не заработает вторая, принимается не более 25 новых регистраций в день. С перезапуска 30 сентября 2026 года это касается каждого счёта в сети. Что пока не так: частота ошибок не откалибрована (для этого нужно ~1 000 пар самозванцев). Живость: сегодня обязательна только задача со взглядом; цветовые вспышки, пульс и параллакс измеряются, но пока не решают. Понимайте «один человек — один счёт» как «проверено, с названными ограничениями», а не как «невозможно обойти». В долгосрочной перспективе Aequitas будет опираться на сканирование радужки, чтобы по-настоящему гарантировать: один человек — одна регистрация. Как реализовать это надёжно и с защитой приватности, сейчас прорабатывается; оборудование и сроки ещё не определены.',
  'reg-disc-sum':'Оговорка бета-версии: что уже действует, а что ещё нет (раскрыть)',
  'beta-why':'<strong>Зачем нужна бета-версия:</strong> она проверяет, можно ли узнать человека повторно так, чтобы никто не хранил ни его изображение, ни полный шаблон лица. Фото и полное описание лица удаляются через несколько секунд; каждая служба сравнения хранит только 64-байтовый отпечаток (512 значений «да/нет»). Восстановить по нему лицо нельзя, но он распознаёт повторную регистрацию того же человека. Это основа для сканирования радужной оболочки, которое должно работать по тому же принципу. <strong>Состояние сегодня:</strong> каждая служба пока хранит отпечаток целиком; разделение, при котором ни одна служба не имеет его полностью, создано и протестировано, но ещё не включено; частота ошибок ещё не откалибрована.',
  'reg-sub':'Присоединяйтесь к сети Aequitas и получите стартовое начисление 1 000 AEQ. Регистрация однократная и постоянная. Это бета-версия: проверено, с названными ограничениями — см. оговорку ниже.',
  'app-title':'РЕГИСТРАЦИЯ ТОЛЬКО ЧЕРЕЗ ANDROID-ПРИЛОЖЕНИЕ',
  'app-text':'Регистрация проходит только в приложении для Android: короткая съёмка лица, которую проверяет независимая служба сравнения (сейчас одна; обычно не менее двух). После этого <strong style="color:var(--gold)">1 000 AEQ зачисляются автоматически</strong>. Что хранится, а что нет: шаг 1 и бета-уведомление ниже.',
  's1t':'Подключить','s1d':'Приложение снимает ваше лицо и короткую проверку живости (моргание, взгляд в случайную сторону, цветовые вспышки) и отправляет их службам сравнения (сейчас одна, см. бета-уведомление). Они сравнивают лицо со всеми, кто зарегистрирован с лицом. Фото удаляется через несколько секунд; хранится только 64-байтовый отпечаток.',
  's2t':'Доказать','s2d':'Доказательство Groth16 ZK связывает ваш bio_hash с обязательством (Poseidon от bio_hash, кошелька и соли), не раскрывая его. Сервер доказательств выдаёт его только с привязкой кошелька и подписанным подтверждением служб сравнения (сейчас одна), а nullifier можно потратить лишь один раз — одно и то же лицо не учитывается дважды.',
  's3t':'Получить','s3d':'Регистрация подтверждена на BlockDAG Aequitas за 1 секунду · 1 000 AEQ зачислены мгновенно · личность навсегда записана как верифицированный человек',
  'priv-bar':'🔒 Бета · Проверка лица независимой службой сравнения (сейчас одна) · Обязательно подписанное подтверждение · Groth16 ZKP · Хранится только 64-байтовый отпечаток',
  'conn-wallet':'ПОДКЛЮЧЁННЫЙ КОШЕЛЁК','proof-recv':'⚡ ZK-ДОКАЗАТЕЛЬСТВО ПОЛУЧЕНО','proof-hint':'Подключите кошелёк для регистрации',
  'btn-conn':'🦊 ПОДКЛЮЧИТЬ METAMASK','btn-reg':'🔐 ЗАРЕГИСТРИРОВАТЬ ОН-ЧЕЙН','reg-apk-note':'Для регистрации нужно приложение с проверкой лица (app.apk с этого сайта; используйте текущую версию, чтобы при отказе был виден код для возражения).',
  'btn-wc':'🔗 ПОДКЛЮЧИТЬ WALLETCONNECT',
  'reg-log-hint':'// Приложение регистрирует вас само. Кнопки выше нужны, только если вы пришли сюда по ссылке с готовым доказательством.',
  'reg-details':'Детали Регистрации','k-network':'Сеть','k-chainid':'ID Цепи','k-grant':'Субсидия UBI',
  'k-fee':'Комиссия Gas','free':'0,1% протокольная комиссия — без EVM-газа','k-limit':'Регистрации','k-limit-v':'Один раз на человека · навсегда · неизменно',
  'k-bio':'Лицо','never-stored':'Фото удаляются через секунды — каждая служба сравнения хранит только 64-байтовый отпечаток',
  'k-proof':'Система Доказательств','k-conf':'Подтверждение','k-conf-v':'В течение 1 секунды (1 блок)',
  'k-sybil':'Защита от Сибилл','k-sybil-v':'Одна личность на человека · привязка к лицу, порог ещё не откалиброван',
  's-height':'Высота Блока',
  's-humans':'Верифицированные Люди',
  's-supply':'Общий Объём',
  's-uptime':'Время Работы',
  'k-chain':'Имя Цепи','k-symbol':'Символ','k-btime':'Время Блока',
  'k-cons':'Консенсус','k-storage':'Хранилище','k-dec':'Десятичные',
  'btn-add-mm':'+ ДОБАВИТЬ СЕТЬ AEQUITAS',
  'humans-title':'Верифицированные Люди в Aequitas Chain',
  'h-what':'Что такое Верифицированный Человек?','h-what-t':'Верифицированный Человек — это адрес кошелька, для которого доказано, что он принадлежит человеку, чьё лицо ещё не зарегистрировано. Независимые службы сравнения должны согласиться кворумом, а в цепочку попадает только доказательство Groth16 — ни изображения, ни шаблона. <strong style="color:var(--gold)">До 23.08.2026 это подтверждало устройство, а не человека; больше это не так.</strong>',
  'h-zkp':'Система ZK-Доказательств','h-zkp-t':'Aequitas использует Groth16 на BN128 — та же кривая, что у Ethereum и Zcash. Доказательство: ~200 байт. Проверка: ~10 мс. commitment = Poseidon(bioHash, wallet, deviceSalt), nullifier = Poseidon(bioHash). Нулификатор происходит от лица, а не от телефона: второе устройство не даёт тому же человеку зарегистрироваться снова, а потеря телефона не стоит регистрации. Poseidon вместо умножения потому, что нулификатор прежней схемы был обратим — из него можно было восстановить bioHash.',
  'h-sybil':'Устойчивость к Sybil — Текущее Состояние','h-sybil-t':'Сервер доказательств отклоняет регистрацию без подписанного подтверждения служб сравнения (сейчас одна) — поэтому одно и то же лицо нельзя зарегистрировать дважды, даже с разных устройств, чего ключ устройства никогда не мог обеспечить. С перезапуска 30 сентября 2026 года каждый аккаунт в сети прошёл эту проверку. Названное ограничение: порог сравнения не откалиброван на реальных снимках: криптография точна, но биометрия под ней — это измерение, частота ошибок которого не определена. Проверка живости: сегодня обязательно только задание со взглядом; цветовые вспышки, пульс и параллакс измеряются и начнут решать после калибровки.',
  'h-global':'Глобальная Финансовая Инклюзия','h-global-t':'Не нужны ни банковский счёт, ни кредитная карта, ни опыт с криптовалютами. Достаточно Android-смартфона с камерой. Aequitas задуман так, чтобы быть доступным каждому человеку на Земле.',
  'h-bio-hw':'Дорожная Карта Верификации Личности','h-bio-hw-t':'Сегодня (бета): проверка лица независимыми службами сравнения, большинство которых должно согласиться (с 3 октября 2026 года работает только одна, поэтому до запуска второй принимается не более 25 новых регистраций в день), и сервер доказательств, отклоняющий регистрации без их подписанного подтверждения. Хранится только 64-байтовый отпечаток — никогда не фото и не полный шаблон. Порог ещё не откалиброван на реальных снимках: для этого нужно около 1 000 пар самозванцев, прежде чем называть какие-либо цифры. Запланировано: эта калибровка, обязательная проверка живости по уже измеряемым сигналам (цветовые вспышки, пульс, параллакс), поэтапная выплата при сомнительных снимках и проверка дубликатов, при которой ни одна служба не хранит даже полный отпечаток. В долгосрочной перспективе Aequitas будет опираться на сканирование радужки, чтобы по-настоящему гарантировать: один человек — одна регистрация. Как реализовать это надёжно и с защитой приватности, сейчас прорабатывается; оборудование и сроки ещё не определены.',
  'reg-humans':'Зарегистрированные Люди','h-desc':'Каждый адрес ниже — зарегистрированный человек, которому зачислено ровно 1000 AEQ. Каждая регистрация прошла проверку лица по всем более ранним регистрациям независимыми службами, подтверждённую ZK-доказательством, — с перезапуска 30 сентября 2026 года без исключений. Реестр постоянен, неизменяем и находится в цепочке.',
  'no-humans':'Люди ещё не зарегистрированы.\n\nСкачайте Android-приложение Aequitas и будьте первым!',
  'reg-stats':'Статистика Реестра','total-humans':'Всего Людей',
  'idx-title':'Индекс Aequitas — Оценка Экономического Равенства в Реальном Времени',
  'idx-desc':'Индекс Aequitas измеряет экономическое неравенство всех верифицированных людей в реальном времени. Рассчитывается из коэффициента Джини распределения балансов он-чейн. 0 = идеальное равенство. 100 = максимальное неравенство.',
  'curr-idx':'Текущий Индекс','bar-0':'0 — Идеальное Равенство','bar-100':'100 — Макс. Неравенство','wcap-lbl':'Текущий Потолок Богатства:','wcap-mult':'Множитель:','wcap-avg':'Справедливая доля:',
  'gini':'Коэффициент Джини','gini-desc':'0 = равно · 1 = неравно',
  'supply-desc':'Всегда = Люди × 1 000 AEQ',
  'phase':'Фаза Протокола','phase-desc':'Автоматически по количеству людей',
  'humans-desc':'Регистрации с проверкой лица',
  'pools-title':'Пулы Перераспределения',
  'pools-desc':'Комиссии за переводы идут на 100 % в UBI. Комиссии свопа делятся: 40 % валидаторам / 30 % поставщикам ликвидности / 30 % UBI. Сбор за лежащие деньги, сбор за выход 2 % и превышение предела идут на 100 % в UBI. Никто не может платить из пула, даже имея его ключ; распределяет только протокол, ежедневно.',
  'vel-pool':'Пул Валидаторов','vel-pool-desc':'40% комиссий свопа → каждый верифицированный человек, запускающий валидатор, получает равную долю, взвешенную только по минутам работы его узла в этот день.',
  'liq-pool':'Пул Ликвидности','liq-pool-desc':'30% комиссий свопа → поставщикам ликвидности AEQ/tUSD пропорционально их доле LP. Больше ликвидности = меньше влияние на цену для всех.',
  'ubi-pool':'Пул UBI','ubi-pool-desc':'100 % комиссий за переводы + 30 % комиссий свопа + 100 % сбора за лежащие деньги, сбора за выход и превышения предела → каждые 24 часа поровну всем проверенным людям.',
  'phases-title':'Фазы Протокола',
  'p0':'Bootstrap · &lt;100 людей · Лимит богатства: max(5,min(N,25))× средний · Скользит 5×→25× до 25-го человека · Сейчас активен',
  'p1':'Рост · 100–10 000 людей · Лимит богатства: 25× справедливой доли = 25 000 AEQ',
  'p2':'Стабильность · 10 000–1М людей · Лимит богатства: 25× справедливой доли = 25 000 AEQ',
  'p3':'Зрелость · от 1 млн человек и Джини ниже 0,30 · Лимит богатства: 25× справедливой доли = 25 000 AEQ',
  'demurrage-title':'Сбор за лежащие деньги: стимул к обороту',
  'demurrage-desc':'С 26 сентября 2026 года деньги, которые лежат без движения, облагаются небольшим сбором, зависящим от типа счёта. Повседневная жизнь и обычные сбережения не затрагиваются, а сбор на 100 % идёт в базовый доход.',
  'dem-rate-k':'Ставки','dem-rate-v':'Люди: 0,5 %/мес. сверх 5 000 AEQ · Бизнес: 0,5 %/мес. сверх 1,5 месячного оборота, 1 % сверх 3 месячных оборотов · Прочие адреса: 1 %/мес.',
  'dem-grace-k':'Бесплатные суммы','dem-grace-v':'Люди: 5 000 AEQ сбережений · Бизнес: 1,5 месячного оборота, не меньше 2 000 AEQ; первые полгода никогда больше, чем человек (до 25 000 AEQ), раз в год на человека',
  'dem-reset-k':'Оборот','dem-reset-v':'Среднее за последние 90 дней или за 12 месяцев, если оно выше (сезонный бизнес). Покупки учитываются до 9 000 AEQ на человека в квартал; между компаниями — только превышение, поэтому круги ничего не дают; зарплаты, собственные взносы и обмен в AEQ не учитываются',
  'dem-dest-k':'Распавшийся AEQ идёт в','dem-dest-v':'Пул UBI (100%) — поровну всем людям',
  'dem-warn-k':'Прозрачность','dem-warn-v':'Ожидаемый сбор в месяц показывается для каждого адреса (/api/wirtschaft/konto); расчёт раз в день, перед выплатой базового дохода',
  'story-title':'История Aequitas — Почему это существует',
  'nodes-title':'Активные Ноды — Текущая Топология Сети','nodes-desc':'Сеть Aequitas работает на нескольких географически распределённых нодах (текущее число выше). Все они участвуют в производстве блоков и синхронизации. Сеть рассчитана на дополнительные ноды.',
  'run-node-title':'Запустите Свою Ноду — Помогите Защитить Сеть',
  'run-node-desc':'Любой зарегистрированный человек может вести узел Aequitas — без залога, без знаний о криптовалютах, одной командой. Узел хранит всю цепочку и сам проверяет каждый блок. Вы привязываете его к себе одним подтверждением в приложении; закрытый ключ вашего кошелька никогда не попадает на сервер. <strong style="color:var(--text)">Один человек — один валидатор:</strong> узел, оператор которого не является зарегистрированным человеком, отклоняется. Производителей блоков сегодня оператор принимает вручную — пока каждый узел не будет сам пересчитывать каждое значение блока. Они ежедневно получают долю пула валидаторов (40 % всех комиссий за обмен), взвешенную только по минутам дня, в которые их узел участвовал.',
  'bootstrap-title':'Подключить Новую Ноду','bootstrap-desc':'Настраивать точку входа не нужно — адреса валидаторов встроены. Нода регистрируется сама, автоматически синхронизируется и начинает производство блоков. PRIMARY_NODE_URL — только если вы намеренно хотите закрепить конкретную точку входа.',
  'tech-title':'Технические Характеристики','mm-config':'Конфигурация MetaMask',
  'k-lang':'Язык','k-src':'Исходный Код','evm-yes':'Да — JSON-RPC /rpc · Совместимо с MetaMask',
  'proto-label':'Протокол Aequitas V8 — Техническая Документация',
  'ca-title':'Адреса Контрактов','ca-text':'Цепь: Aequitas Chain (ID: <span class="aeq-cid-voll">—</span>)<br>RPC: __RPC__<br><br>BioVerifier: 0xc369D27b49DE017d113Bbcb9A1884a9e745B6BE2<br>AequitasV8: 0x20D271028f32577FCd07b4583A8e0E4eBBdB4F78',
  'ca-desc':'AequitasV8 ведёт реестр людей: каждый nullifier и каждый commitment ровно один раз и кто является зарегистрированным человеком. Кроме того, он показывает кошелькам балансы (ERC-20-представление). Всё остальное — балансы, базовый доход, предел богатства, сборы, комиссии — учитывает сама цепочка (Go L1): перевод на контракт перехватывается до EVM и учитывается там, меньше чем за секунду, без газа EVM, с комиссией 0,1 %.<br><br>Для регистрации нужно три вещи: доказательство с нулевым разглашением Groth16, созданное на телефоне, подписанные подтверждения проверки лица и собственная подпись человека (EIP-712) именно под этим доказательством, этой сетью и сроком. Контракт BioVerifier проверяет доказательство в цепочке примерно за 10 мс, а цепочка отклоняет любой уже известный ей nullifier — никогда не узнавая ни имени, ни личности, ни биометрических данных.<br><br>Новое здесь: у реестра нет владельца, нет функций администратора и нет пути обновления, а код, который его исполняет, открыт и воспроизводим из этого репозитория. Доверие по-прежнему требуется к работе самих узлов, и честный способ его уменьшить — больше независимых валидаторов и верификаторов, а не более громкая фраза здесь.',
  'poa-title':'1. ДОКАЗАТЕЛЬСТВО ЖИЗНИ — Восстановление Неактивных Балансов','poa-text':'<p>Что происходит с AEQ когда люди умирают или становятся недееспособными? В Bitcoin потерянные кошельки означают навсегда потерянный объём. Aequitas решает это через многоуровневую систему: если кошелёк не проявляет активности в течение длительного периода, его баланс постепенно возвращается сообществу через пул UBI.</p>',
  'poa-box':'Год 0–2: Обычное использование — без ограничений<br>Год 2: Предупреждение 1 — Guardian может ответить от имени<br>Год 2+60д: Предупреждение 2 — нарастающая срочность<br>Год 2+120д: Предупреждение 3 — последнее уведомление<br>Год 2+180д: AEQ перемещён в личный ЭСКРОУ (ещё восстановимо)<br>Год 4: При сохранении бездействия — ЭСКРОУ в Пул UBI',
  'guard-text':'<p>Что если кто-то госпитализирован или иначе не может получить доступ к устройству месяцами? Система Guardian позволяет доверенному лицу — другому верифицированному человеку — подтвердить что владелец кошелька жив. Guardian имеет строго нулевой финансовый доступ: он может только сбросить таймер бездействия.</p>',
  'guard-box':'1 Guardian на человека · должен быть верифицированным человеком в Aequitas<br>Guardian может ТОЛЬКО вызывать confirmAlive() — ноль прав транзакций<br>Guardian НЕ МОЖЕТ перемещать средства, переводить AEQ или получать доступ к кошельку<br>Максимум 3 подопечных · Блокировка 7 дней при назначении · Без круговых отношений',
  'dem-title':'3. СБОР ЗА ЛЕЖАЩИЕ ДЕНЬГИ: защита от накопительства',
  'dem-box':'Люди: 0,5 %/мес. только на часть сверх 5 000 AEQ; повседневная жизнь и сбережения не затрагиваются<br>Бизнес: до 1,5 месячного оборота бесплатно (не меньше 2 000 AEQ), затем 0,5 %/мес., сверх 3 месячных оборотов 1 %/мес.<br>Прочие адреса: 1 %/мес., не более 250 AEQ<br>Рассчитывается ежедневно, 100 % в базовый доход (не сжигается)',
  'dem-text':'<p>Исторический пример: эксперимент в Вёргле (Австрия, 1932) использовал деньги с демерреджем и за год снизил безработицу на 25 %. Кимгауэр (Германия, 2003) успешно работает более 20 лет по похожему принципу.</p><p>Эти правила действуют с 26 сентября 2026 года и без изменений применяются в сети, перезапущенной 30 сентября 2026 года.</p>',
  'cap-title':'4. ЛИМИТ БОГАТСТВА — Математическое Обеспечение Справедливости','cap-box':'Предел для людей: max(5,min(N,25))× справедливая доля (1 000 AEQ)<br>1–4 человека: 5× · +1× на человека · с 25: навсегда 25×<br>Превышение сразу перераспределяется · Компании: без фиксированного предела, вместо него сбор за лежащие деньги · Иные адреса: не более 250 AEQ',
  'ubi-title':'5. УНИВЕРСАЛЬНЫЙ БАЗОВЫЙ ДОХОД — Ежедневное Перераспределение','ubi-box':'Источники: комиссии за переводы (100 %) · комиссии свопа (30 %) · сбор за лежащие деньги · сбор за выход (2 %) · превышение предела · доверительное хранение неактивных<br><br>Ежедневно: пул UBI делится поровну между всеми зарегистрированными людьми. После каждого распределения он обнуляется и снова наполняется.',
  'inf-title':'6. НИКАКОЙ АЛГОРИТМИЧЕСКОЙ ИНФЛЯЦИИ — Фиксированная Формула','inf-box':'ЕДИНСТВЕННОЕ правило, создающее новый AEQ: регистрируется новый верифицированный человек.<br><br>Общий Объём = Верифицированные Люди × 1 000 AEQ<br><br>Честно, во время беты: это правило применяет узел, производящий блоки, и сегодня это один узел оператора с одним сервисом сравнения. Другие узлы пока не могут сами проверить, что регистрация прошла проверку лица. Пока эта проверка не стала частью консенсуса, оператор мог бы создавать AEQ. Выделения основателям не было.',
  'phases-desc':'Предел для людей в Фазе 0 использует стартовый множитель: max(5, min(N, 25))× справедливая доля (1 000 AEQ на человека). При 1–4 людях: 5×. Каждый новый человек добавляет 1×. С 25 людей: навсегда 25× = 25 000 AEQ. Все переходы происходят автоматически по числу людей. Предел действует только для людей: у компаний нет фиксированного предела, вместо него они платят сбор за лежащие деньги; иные адреса держат не более 1 000 AEQ.',
  'p0':'Bootstrap · &lt;100 людей · Лимит богатства: max(5,min(N,25))× средний · Скользит 5×→25× до 25-го человека · Сейчас активен',
  'p1':'Рост · 100–10 000 людей · Лимит богатства: 25× справедливой доли = 25 000 AEQ',
  'p2':'Стабильность · 10 000–1M людей · Лимит богатства: 25× (планируемое снижение: 10×)',
  
  'wealth-cap-explain':'Предел для людей в Фазе 0 (старт) равен max(5, min(N, 25))× справедливой доле 1 000 AEQ, где N — число зарегистрированных людей. 1–4 человека: 5×. Каждый новый добавляет 1×. С 25: навсегда 25× = 25 000 AEQ. У компаний нет фиксированного предела (они платят сбор за лежащие деньги); иные адреса держат не более 1 000 AEQ.',
  'btn-download-app':'СКАЧАТЬ ПРИЛОЖЕНИЕ AEQUITAS',
  'swap-title':'🔄 Обмен AEQ ↔ tUSD','swap-sub':'Обменивайте AEQ на tUSD (симулированный тестовый доллар) через нативный пул ликвидности. За свопы взимается комиссия 0,1%; обычные переводы AEQ также платят протокольную комиссию 0,1%, которая целиком идёт в базовый доход (без EVM-газа).',
  'swap-priv-bar':'🔒 0,1% комиссия свопа · Переводы AEQ: 0,1% протокольная (без EVM-газа) · tUSD тестовая валюта',
  'swap-your-aeq':'Ваш AEQ','swap-your-tusd':'Ваш tUSD',
  'swap-fee-est':'Комиссия протокола (0,1%)','swap-details-hdr':'Детали Свопа',
  'swap-out-lbl':'Вы получите (прим.)','swap-impact-lbl':'Влияние на цену','swap-rate-lbl':'Обменный курс',
  'swap-depth-lbl':'Состав Пула','amm-title':'x × y = k — AMM с Постоянным Произведением',
  'amm-text':'Когда вы обмениваете AEQ на tUSD, резерв AEQ растёт, а резерв tUSD уменьшается — их произведение всегда равно k. Более крупные свопы вызывают большее влияние на цену. Комиссия 0,1% вычитается до применения формулы.',
  'swap-btn-go':'🔄 ОБМЕНЯТЬ',
  'swap-log-hint':'// Подключите кошелёк для обмена...',
  'swap-no-liquidity':'Нет tUSD?','swap-faucet-desc':'Зарегистрированные люди могут получить тестовый tUSD один раз','swap-btn-faucet':'💧 ПОЛУЧИТЬ ТЕСТОВЫЙ tUSD',
  'swap-addliq-title':'Предоставить Ликвидность','swap-addliq-desc':'Будьте первым кто внесёт — ваше соотношение устанавливает начальную цену.','swap-btn-addliq':'💧 ДОБАВИТЬ ЛИКВИДНОСТЬ',
  'swap-lp-title':'Ваша LP-Позиция','swap-lp-share':'Доля в Пуле','swap-lp-withdrawable':'Доступно к выводу',
  'swap-lp-pct-label':'% вашей позиции','swap-lp-youget':'Вы получите','swap-btn-removeliq':'🔥 ВЫВЕСТИ ЛИКВИДНОСТЬ',
  'swap-pool-title':'AEQ / tUSD — Статус Пула',
  'swap-pool-aeq':'Резерв AEQ','swap-pool-tusd':'Резерв tUSD','swap-pool-price':'Спотовая Цена',
  'swap-fee-bps':'Комиссия Свопа',
  'swap-pools-addr-title':'Адреса Пулов Токеномики',
  'swap-validators':'Валидаторы (40%)','swap-lps':'Провайдеры Ликвидности (30%)','swap-ubi':'Пул UBI (30%)','swap-treasury':'Казначейство (0%)',
  'ubi-hero-title':'УНИВЕРСАЛЬНЫЙ БАЗОВЫЙ ДОХОД — ПУЛ UBI',
  'ubi-hero-sub':'Накапливается — следующая выплата поровну всем верифицированным людям через:',
  'ubi-hero-sub-empty':'Пул пуст после последней выплаты в 20:00. Он наполняется из комиссий за переводы, комиссий свопа (30 % от 0,1 %), сбора за лежащие деньги, сбора за выход и превышения предела.',
  'ubi-time-bar-lbl':'Время до ежедневной выплаты (20:00 по Берлину)',
  'ubi-bal-lbl':'текущий баланс пула','ubi-hero-desc':'Делится поровну между всеми · выплачивается каждые 24ч · пул обнуляется после выплаты · минимальный баланс не требуется',
  'ubi-how-fills':'Как заполняется Пул UBI',
  'ubi-src-swap':'Комиссии Свопов','ubi-src-swap-d':'Каждый своп AEQ↔tUSD вносит 30% своей комиссии 0,1%. Больше торговли = быстрее заполнение.',
  'ubi-src-dem':'Сбор за лежащие деньги','ubi-src-dem-d':'Люди сверх 5 000 AEQ (0,5 %/мес.), бизнес сверх 1,5 месячного оборота (0,5–1 %/мес.) и прочие адреса (1 %/мес.). Рассчитывается ежедневно, 100 % идёт в базовый доход. С 26 сент. 2026.',
  'ubi-src-cap':'Превышение Лимита Богатства','ubi-src-cap-d':'У людей выше лимита (25× справедливая доля = 25 000 AEQ; ниже, пока зарегистрировано меньше 25 человек: 1 000 AEQ на человека, минимум 5 000) излишек сразу перераспределяется. 100 % идёт в базовый доход. У компаний нет фиксированного лимита.',
  'pools4-header':'ТРИ ПУЛА ПЕРЕРАСПРЕДЕЛЕНИЯ',
  'ubi-see-above':'см. обратный отсчёт выше','ubi-timer-above':'⏰ обратный отсчёт показан выше',
  'usp-headline':'Впервые в истории — все начинают на равных',
  'usp-sub':'Если у вас есть Android-смартфон — вы квалифицируетесь. Без банка, без знаний крипто, без инвестиций.',
  'usp-c1-title':'Комиссия 0,1 % · без газа EVM','usp-c1-desc':'Для регистрации не нужен газ ETH/MATIC. За переводы взимается протокольная комиссия 0,1 % (данные с узла), а не «бесплатно навсегда».',
  'usp-c2-title':'1 000 AEQ для каждого человека','usp-c2-desc':'Миллиардер или фермер, живущий натуральным хозяйством, — каждый получает ровно 1 000 AEQ. Не больше и не меньше. Одинаковый старт для всех, закреплённый в коде.',
  'usp-c3-title':'Доступно для всех','usp-c3-desc':'Без банковского счёта, без кредитной карты, без удостоверения личности, без дополнительного оборудования — только камера, которая уже есть в вашем Android-телефоне.',
  'usp-c4-title':'Ежедневный UBI навсегда','usp-c4-desc':'После регистрации вы автоматически участвуете в ежедневном распределении базового дохода, без каких-либо действий. Распределяется то, что комиссии и предел состояния внесли в общий фонд, — в спокойные дни это может быть мало или ничего.',
  'v7-intro-title':'Что такое AequitasV8?',
  'v7-intro-text':'У AequitasV8 ровно две задачи: реестр людей и ERC-20-представление балансов для кошельков. Каждая регистрация несёт собственную подпись человека (EIP-712), привязанную к этой сети, этому доказательству и сроку, — подпись, сделанная до перезапуска 30 сентября 2026 года, здесь недействительна. Нет владельца, нет функций администратора, нет обновлений. Балансы, базовый доход и комиссии учитывает сама цепочка (Go L1), переводы тоже (без газа EVM, комиссия 0,1 %).',
  'swap-sell-label':'Продать','swap-receive-label':'Получить',
  'gini-what-title':'Что такое коэффициент Джини?','gini-what-text':'Разработан итальянским статистиком Коррадо Джини (1912). Измеряет распределение богатства, сравнивая фактические балансы с гипотетически равным базовым уровнем. Шкала: 0 (у всех одинаково) до 1 (у одного всё). Используется Всемирным банком, ОЭСР, ООН для сравнения стран. Справочные значения: Bitcoin ≈ 0,85 · ЮАР (мировой рекорд) ≈ 0,63 · США ≈ 0,41 · Германия ≈ 0,31 · Скандинавия ≈ 0,27 · Долгосрочная цель Aequitas: Джини ниже 0,30. Фаза 3 (зрелость) наступает только при 1 млн человек и Джини ниже 0,30.','gini-calc-title':'Как рассчитывается Индекс Aequitas','gini-calc-text':'Собираются все балансы AEQ верифицированных людей. Формула вычисляет среднюю абсолютную разницу между всеми возможными парами балансов, нормированную на квадрат численности (n²) и средний баланс (x̄). Результат 0–1, умноженный на 100, = индекс Aequitas. Узел вычисляет его по текущим балансам; после каждой ежедневной выплаты базового дохода сохраняется снимок для графика истории.','gini-why-title':'Почему Gini','gini-why-text':'Простое соотношение «самый богатый к самому бедному» легко обмануть: 10 000 кошельков могут показывать небольшой разброс, а 90 % AEQ при этом находятся в 100 руках — Джини это видит, соотношение нет. Он охватывает всё распределение среди верифицированных людей одним числом, которое может пересчитать каждый. Это измерение, а не рычаг управления: фазы и лимит богатства зависят от числа зарегистрированных людей, а правила перераспределения закреплены в протоколе. Никто не может изменить показание.',
  'guard-title':'🛡 Система Хранителя','guard-my-lbl':'Мой Хранитель','guard-none':'Нет',
  'guard-set-lbl':'Установить / Изменить Хранителя','guard-set-hint':'Должен быть зарегистрированным человеком Aequitas · Блокировка на 7 дней · Хранитель может только подтвердить вашу активность, не имея доступа к средствам · Макс. 3 подопечных на хранителя',
  'guard-confirm-lbl':'Подтвердить Активность (Как Хранитель)','guard-confirm-hint':'Если ваш подопечный не может получить доступ к кошельку, подтвердите его активность, чтобы предотвратить перевод средств на эскроу после 910 дней бездействия.','guard-recover-btn':'🔓 ВЕРНУТЬ ИЗ ЭСКРОУ',
  'faq-title':'❓ Вопросы и Ответы','faq-q1':'Мои биометрические данные в безопасности?','faq-a1':'Ваше лицо снимается и отправляется двум независимым службам сравнения — только так вообще можно проверить «один человек — один счёт». Фото и полное описание лица удаляются через секунды и не хранятся. Остаётся 64-байтовый отпечаток (512 значений «да/нет»): восстановить по нему лицо нельзя, но он узнаёт вернувшегося, поэтому считается биометрическими данными. Одно честное ограничение, названное, а не скрытое: каждая служба хранит отпечаток целиком. Разделённый режим, в котором ни одна служба не имеет его полностью, создан и протестирован, но пока не является обязательной проверкой.',
  'faq-q1b':'Доказывает ли регистрация, что я уникальный реальный человек?','faq-a1b':'Лучше, чем когда-либо мог ключ устройства, и пока не доказуемо числом. Лицо сравнивают независимые службы сравнения, большинство которых должно согласиться (с 3 октября 2026 года работает только одна, не более 25 новых регистраций в день), а сервер доказательств отклоняет регистрацию без их подписанного подтверждения — так тот же человек на втором телефоне будет распознан, чего ключ устройства никогда не мог. С перезапуска 30 сентября 2026 года это касается каждого счёта. Названное ограничение: частота ошибок не установлена — порог не откалиброван на реальных снимках, для этого нужно около 1 000 пар самозванцев. Живость: сегодня обязательна только задача со взглядом; более сильные сигналы измеряются и калибруются. В долгосрочной перспективе Aequitas будет опираться на сканирование радужки, чтобы по-настоящему гарантировать: один человек — одна регистрация. Как реализовать это надёжно и с защитой приватности, сейчас прорабатывается; оборудование и сроки ещё не определены.',
  'faq-q2':'Могу ли я зарегистрироваться с другим кошельком позже?','faq-a2':'Зарегистрироваться заново нельзя, но можно переехать. Регистрация принадлежит ровно одному кошельку: nullifier из вашего лица расходуется один раз. Если вы потеряли кошелёк, перенесите своё «человечество» на новый кошелёк в приложении с помощью лица («Вернуть аккаунт»): с кодом восстановления — сразу, иначе через 14 дней, в течение которых старый кошелёк может возразить. Баланс остаётся на старом кошельке, второго стартового бонуса нет.',
  'faq-q3':'Что произойдёт, если я потеряю телефон?','faq-a3':'Ваши AEQ привязаны к приватному ключу, а не к телефону: с seed-фразой вы откроете кошелёк на любом устройстве. Если потеряна и seed-фраза, перенесите своё «человечество» на новый кошелёк с помощью лица: с кодом восстановления — сразу (приложение предлагает его сразу после регистрации; ровно один на кошелёк, изменить нельзя), иначе через 14 дней. Баланс старого кошелька при этом будет утрачен.',
  'path-title':'Выберите Свой Путь','path-human-title':'Я Человек','path-human-desc':'Хочу зарегистрироваться, получить 1 000 AEQ и присоединиться к сети базового дохода.','path-human-steps':'1. Скачайте Android-приложение Aequitas<br>2. Пройдите в приложении короткую живую проверку лица<br>3. Подключите MetaMask<br>4. Получите 1 000 AEQ после успешной проверки',
  'path-node-title':'Я Оператор Ноды','path-node-desc':'Хочу запустить полную ноду, участвовать в производстве блоков и зарабатывать из 40%-ного пула валидаторов.','path-node-steps':'1. Зарегистрируйтесь как человек в приложении (обязательно)<br>2. Арендуйте небольшой Linux-сервер<br>3. Вставьте одну команду — она спросит только адрес кошелька<br>4. Подтвердите запрос в приложении (вкладка «Нода»)<br>5. После приёма в производители блоков: ежедневная доля пула валидаторов',
  'path-dev-title':'Я Разработчик','path-dev-desc':'Хочу создавать на базе Aequitas, интегрировать API или вносить вклад в протокол.','path-dev-steps':'1. EVM-совместимый JSON-RPC<br>2. Chain ID: <span class="aeq-cid">—</span> · RPC: /rpc<br>3. OpenAPI: /api/* эндпоинты<br>4. Метрики: /metrics (Prometheus)',
  'story-flow-title':'Схема движения токена AEQ','story-topo-title':'Топология Сети — Текущее Состояние',
  'swap-price-title':'AEQ / tUSD — Живая Цена','swap-price-desc':'Цена в реальном времени из резервов пула (x·y=k). Обновляется каждые 8 секунд с новыми данными пула.','swap-price-empty':'Данных пула ещё нет — добавьте ликвидность для просмотра графика цены.',
  'k-zkp':'ZKP-Система','k-hash':'Хеш-Система','k-sybil-prot':'Защита от Sybil',
  
  
  's-validators':'Активные валидаторы',
  'expl-heading':'Обозреватель блоков'},
zh:{
  'g-full-guide':'📘 完整指南（GitHub，德语）',
  'g-need-t':'你需要什么',
  'g-ssh-t':'第 1 步——连接到你的服务器',
  'g-ssh-d':'在任意服务商处租一台装有 Ubuntu 22.04 或 24.04 的服务器；IP 地址和密码会通过电子邮件发送。Windows 上打开“PowerShell”，Mac 上打开“终端”，输入下面这行（换成你服务器的 IP 地址），再输入密码。输入密码时屏幕上不会显示任何内容——这是正常的。',
  'g-paste-t':'第 2 步——粘贴三行命令',
  'g-check-t':'它在运行吗？',
  'g-update-t':'更新',
  'g-safe-t':'备份一个文件',
  'g-help-t':'如果出了问题',
  'ng-kopf':'一条命令 · 无需加密货币知识 · 约 20 分钟，大部分是等待',
  'ng-need-d':'<strong style="color:var(--text)">一台租用的 Linux 服务器（VPS）</strong>，装有 Ubuntu 22.04 或 24.04，有公网 IPv4 地址，并开放 8080 和 4001 端口。<strong style="color:var(--text)">最低硬件，没有例外：</strong>4 个当代 CPU 核心、8 GB 内存、NVMe 固态硬盘上 40 GB 可用空间。在大多数服务商处每月约 10–15 欧元。<strong style="color:var(--text)">手机上的 Aequitas 应用</strong>，并已完成注册。仅此而已：不需要域名，不需要 MetaMask，也不需要复制私钥。你的钱包、助记词和私钥永远不会放到服务器上，只放它的地址。<br><br><strong style="color:var(--text)">硬件太弱会被自动拒绝。</strong>这在三处进行，无需任何人决定：(1) 安装前，脚本检查核心数、内存和可用空间，任何一项低于最低要求就停止。(2) 启动后，节点自行测量。它需要每秒至少 20,000 次签名验证、每次数据库提交最多 5 毫秒，否则脚本会停止它。(3) 注册时，网络会用自己的计算测试再测一次服务器。未通过的服务器会被拒绝作为验证者，节点也会被停止。原因：太慢的验证者会拖慢每个区块，影响所有人。',
  'ng-s2-d':'复制这三行，粘贴到窗口中并按回车。第一行安装 Docker，第二行获取 Aequitas，第三行完成全部设置。脚本会询问应用中的<strong style="color:var(--text)">钱包地址</strong>（在“接收”下，以 0x 开头），并让你确认服务器的 IP 地址。随后它会显示从网络读取的区块生产者列表。请将其与 <code style="color:var(--teal)">aequitas.digital/api/status</code> 中的 <code style="color:var(--teal)">produzenten</code> 字段对比，并输入 y 确认。之后它会自行构建并启动节点；第一次大约需要 10 分钟。',
  'ng-s3-t':'第 3 步——在应用中确认',
  'ng-s3-d':'最后窗口中会出现一个六位校验数字。在应用中打开 <strong style="color:var(--text)">节点</strong> 标签：你的服务器的请求会带着一个数字出现在那里。只有数字完全相同时，才点击 <strong style="color:var(--text)">确认</strong>。钱包最多会请求两次签名——一次把节点绑定到你，另一次把它登记到链上的验证者登记中。两者都不花钱，也不转移任何资金。应用会检查该请求是为你的钱包生成的，并且节点确实持有它所显示的密钥——陌生或被篡改的请求会在你签名之前被拒绝。脚本会自行察觉确认并重启节点。无需复制，无需输入。',
  'ng-s4-t':'第 4 步——被接纳为区块生产者',
  'ng-s4-d':'你的节点现在作为完整观察者运行：保存整条链并自行检查每个区块。区块生产者目前仍由运营者人工接纳——只要不是每个节点都自行重算区块的每个数值，恶意生产者就可能凭空造钱。把你节点的签名地址（脚本会显示）发到首页链接的 Telegram 群组。一旦这项检查完备，接纳环节就会取消，每位拥有节点的已注册者都会自动成为生产者。',
  'ng-check-d':'两个数字应当相同，最多相差几个区块。查看日志：<code style="color:var(--teal)">docker compose logs -f node</code>——Ctrl+C 只关闭显示，节点继续运行。',
  'ng-update-d':'节点重启后会自行恢复，并补上错过的内容。',
  'ng-safe-d':'.env 文件保存着你节点的密钥。把它复制到你自己的电脑上（下面这行，在你的电脑上运行）。如果丢失，节点会获得新身份：需要重新绑定并重新被接纳。迁移到新服务器？带上旧的 .env，一切照旧。',
  'ng-help-d':'<strong style="color:var(--text)">“not a registered human”</strong>——先在应用中完成注册。<strong style="color:var(--text)">“No confirmation from the app”</strong>——重新运行 <code style="color:var(--teal)">bash einrichten.sh</code> 并在应用的“节点”标签中再次确认。<strong style="color:var(--text)">应用提示“为另一个钱包生成”</strong>——设置时输入了别的地址；请用应用中显示的地址重新设置。<strong style="color:var(--text)">区块高度落后</strong>——在服务商防火墙中开放 8080 和 4001 端口。仍然不行？在 Telegram 群组中提问——切勿发送私钥或 .env 文件。',
  'vg-kopf':'一条命令 · 一个问题 · 约 20 分钟，大部分是下载',
  'vg-need-d':'<strong style="color:var(--text)">一台租用的 Linux 服务器（VPS）</strong>，装有 Ubuntu 22.04 或 24.04，有公网 IPv4 地址，并开放 80 和 443 端口。<strong style="color:var(--text)">最低硬件：</strong>2 个 CPU 核心、4 GB 内存、固态硬盘上 40 GB 可用空间。仅程序及其人脸模型就约 5 GB。<strong style="color:var(--text)">硬件太弱会被自动拒绝：</strong>安装前，脚本检查核心数、内存和空间，任何一项低于最低要求就停止。太慢的比对服务会让每一次注册都等待。<strong style="color:var(--text)">不需要自己的域名：</strong>脚本使用地址 https://&lt;用连字符的你的IP&gt;.sslip.io，服务器会自行获取 HTTPS 证书。<strong style="color:var(--text)">需在 Aequitas 应用中注册。</strong>服务器上只放你钱包的地址。验证者和验证节点可以共用一台服务器；此时它应至少有 10 个核心、20 GB 内存和 100 GB 固态硬盘。',
  'vg-s2-d':'复制这三行，粘贴到窗口中并按回车。脚本只询问一件事：<strong style="color:var(--text)">你在应用中的钱包地址</strong>（在“接收”下，以 0x 开头）。它会<strong style="color:var(--text)">在你自己的服务器上生成所有密钥</strong>——永远不要使用别人给的密钥，包括我们给的：两个共用同一秘密的验证者只算一个。它会从网络获取公认协调器的名单，下载程序（第一次约 5 GB），启动它并配置 HTTPS。',
  'vg-s3-t':'第 3 步——批准密钥并申请成为验证者（在应用中）',
  'vg-s3-d':'最后脚本会显示你验证者的地址。打开应用：<strong style="color:var(--text)">节点标签 →「验证者」卡片 →「批准密钥」</strong>，输入验证者地址（https://…），点「获取证明」，再用钱包批准。然后打开<strong style="color:var(--text)">验证者登记册</strong>，点「申请」。一旦三分之二的验证者同意，你就被接纳——此后你的验证者会自行向网络登记并被自动使用。无需任何人手动录入。若服务器宕机，30 分钟后会自动不再使用。',
  'vg-check-d':'<code style="color:var(--teal)">"status":"ok"</code> 和 <code style="color:var(--teal)">"sketch_seed_configured":true</code> 表示：正在运行，并使用你自己的投影。查看日志：<code style="color:var(--teal)">docker compose logs -f verifier</code>。',
  'vg-update-d':'程序版本固定写在脚本中，这样所有验证者的检查方式都相同；新版本随代码仓库一起发布。',
  'vg-safe-d':'.env 文件保存着你验证者的密钥。把它复制到你自己的电脑上（下面这行，在你的电脑上运行）。如果丢失，你的验证者就成了一个新的：新密钥，重新接纳。脚本以<strong style="color:var(--text)">测试模式</strong>启动（ALLOW_REAL_BIOMETRIC_DATA=false），和目前所有验证者一样；正式运行需要单独的决定和法律上的许可。',
  'vg-help-d':'<strong style="color:var(--text)">“此服务器太弱”</strong>：低于上面的最低硬件。请换一台更强的服务器。<strong style="color:var(--text)">“镜像不可用”</strong>：下载中断，或 GitHub 暂时无法访问。请再次运行 <code style="color:var(--teal)">bash einrichten.sh</code>。<strong style="color:var(--text)">“端口 80 已被占用”</strong>：那里已在运行一个网页服务器。请使用单独的服务器。<strong style="color:var(--text)">“HTTPS 暂不可达”</strong>：在服务商的防火墙中开放 80 和 443 端口，然后再次运行 <code style="color:var(--teal)">bash einrichten.sh</code>。<strong style="color:var(--text)">“协调者列表无法读取”</strong>：网络暂时无法访问。请稍后再试。切勿把私钥或 .env 文件发给任何人。',
  'ubi-src-exit':'退出费','ubi-src-exit-d':'将 AEQ 兑换为稳定币时收取 2%。您自己存入的部分可免费换回；个人另可每月免费兑换 3,000 AEQ。100% 进入基本收入。自 2026 年 9 月 26 日起。',  'ubi-src-tx':'转账手续费','ubi-src-tx-d':'每笔 AEQ 转账额外支付 0.1%。个人每月前 1,000 AEQ 的支出免手续费；企业发工资不收费。全部手续费进入这里。','pool-badge-v':'兑换费 40%','pool-badge-l':'兑换费 30%','pool-badge-u':'全部再分配','pool-next':'⏰ 下次：','treasury-retired':'原国库自 2026年9月24日起已停用：不再接收任何资金，任何人都无法从中支出。剩余余额：','x-flow-1':'● 转账费 → 100% UBI','x-flow-2':'● 闲置资金、退出、上限 → 100% UBI','x-flow-3':'● 兑换费 → 30% UBI','x-flow-4':'40% 验证者 · 30% LP',
  'x-consensus-ghostdag-knightdag':'◆ 共识：GHOSTDAG + KNIGHTDAG',
  'x-contract-code':'合约代码',
  
  'x-network-consensus':'→ 网络 / 共识',
  'x-node-decentralization-roadmap':'节点去中心化路线图',
  'x-open-source-chain-logic':'开源的链上逻辑',
  'x-phase-0-now':'第 0 阶段（现在）：',
  'x-phase-1-100-humans':'第 1 阶段（100 人以上）：',
  'x-phase-2-10-000-humans':'第 2 阶段（1 万人以上）：',
  'x-phase-3-1m-humans-gini':'第 3 阶段（100 万人以上且基尼系数低于 0.30）：',
  'nr-intro':'自 2026 年 9 月 30 日重启以来，由一个验证者生产区块；第二个暂时暂停。只有已注册的人类才能运行验证节点——这是安全要求。以下步骤是与协议阶段挂钩的目标：协议自动确定阶段，但尚未强制要求最低节点数量。',
  'nr-0':'一台服务器生产区块，拥有自己的数据库和证明服务器；第二台暂时暂停。信任来自代码透明。任何已注册的人都可以运行一个自行检查每个区块的节点——一条命令，无需质押。在每个节点都能自行重算每个数值之前，新的区块生产者由人工接纳。',
  'nr-1':'更多独立的节点运营者；每人获得验证者池的一份（兑换手续费的 40%）。',
  'nr-2':'目标：至少 10 个独立的节点运营者。',
  'nr-3':'目标：完全去中心化的 BlockDAG——任何单一运营者都无法审查或停止链。',
  'nr-outro':'分步指南位于 网络 → 运行节点：在租用的服务器上执行一条命令，然后在应用中确认一次。区块生产者从验证者池中获得收益——节点越多，网络越稳健。',
  'x-protocol-mechanisms':'协议机制',
  'x-what-happens-to-aeq-when':'当人去世或永久失能时，AEQ 会怎样？在比特币和多数加密货币中，丢失的钱包意味着供给永久消失 —— 据估计有数百万枚 BTC 永远无法取回。Aequitas 通过多级不活跃恢复机制解决这一问题：若某个钱包长期没有任何动静，其余额会经由基本收入池逐步回到社群，使真正流通的供给保持意义。',
  'x-what-if-someone-is-hospitalized':'如果有人住院、入狱，或数月无法使用自己的设备呢？受托人机制允许另一位已验证的真人确认钱包持有者仍然在世，从而避免其 AEQ 被转入托管。这位受托人完全没有任何资金权限：他只能调用一个函数，用来重置不活跃计时。在任何情况下都无法转移、花费或查看资金。',
  'bv-desc':'验证节点保证<strong style="color:var(--text)">账目对得上</strong>。它并不保证其他一切所依赖的那一件事：<strong style="color:var(--text)">没有人注册两次</strong>。没有这一条，“一人一份收入”只是一句口号——账本完全正确，却完全没有价值。今天这个承诺只落在极少数机器上，你每加入一台，它就更难被攻破。承担它的两个角色——判断某张脸是否已登记的<strong style="color:var(--text)">验证者</strong>，以及汇总这些判断的<strong style="color:var(--text)">协调器</strong>——是两项不同的工作。协调器目前由网络运营者运行；本指南用一条命令装好一个验证者。',
  'bv-honest-d':'这一部分仍在测试阶段，限制是真实存在的。联合比对会消耗一次性的密码学材料，目前一次供给大约只够几十次注册，之后就需要补充 —— 也就是说，这条保密路径先在小规模上自证，而不是在数百万人上。工作量还会随登记人数增长。我们如实公布这些数字而不去取整：一个要求你交出面容的系统，没有资格在"能做什么、还不能做什么"上含糊其辞。',
  'bv-honest-t':'今天的实际情况 —— 直说',
  'bv-status-d':'任何已注册的人今天都可以用下面的命令搭建一个验证者；所有密钥都在你自己的服务器上生成。新验证者由<strong style="color:var(--text)">运营者人工</strong>接纳进检查（审计发现 K2，2026-09-30）：如果每个自行登记的密钥立即生效，一个拥有足够多密钥的人就能独自凑成整个法定人数。运营者会核实每个验证者背后都有一位已注册的人，且此人只运行一个。在被接纳之前，你的验证者会运行，但不会收到请求。',
  'bv-status-t':'状态：开放——一条命令，由运营者接纳',
  'bv-title':'只运行验证节点还不够 —— 原因在此',
  'bv-what-d':'人脸从不会以图像形式发送给你：图像在核验后即被丢弃，你的机器只存储一份 64 字节的摘要（512 个是/否值）——足以识别回来的人，却不足以还原一张脸。另有一种拆分模式，你的机器只持有该摘要的一个加法分片——单独看与噪声无异，与委员会共同比对，任何人得到的都不会超过答案本身。它已构建并测试，但<strong style="color:var(--text)">尚未启用</strong>，因为其阈值从未校准。在此之前，每个验证者都持有完整摘要——我们宁愿直说，也不暗示一种你尚未提供的保护。',
  'bv-what-t':'你会持有什么 —— 以及你永远看不到什么',
  'bv-why-d':'一次注册只有在<strong style="color:var(--text)">多位不同验证者</strong>共同作证后才被接受。因此一把被盗的密钥并不够 —— 攻击者需要整个委员会。而由于<strong style="color:var(--neon)">一个人只能持有一把验证者密钥</strong>，买下一个委员会就意味着要成为那么多个人。在 100 位验证者中，控制其中 10 位的人拥有一个完整三人委员会的概率低于千分之一。每多一个人加入，这个数字就更小。这是参与者数量<em>本身即是</em>安全性的唯一之处。 <strong style="color:var(--text)">这个算法假设每个验证员密钥对应一个人。</strong>对区块生产，链会强制这一点；对验证员密钥，目前由运营者在接纳时检查，链上还不会。在此之前，上面的数字是安全性的上限，而不是对它的度量。',
  'bv-why-t':'为什么每多一位验证者，网络就更难被腐蚀',
  'x-0-1-split-40-30':'0.1 % · 按 40/30/30 分配',
  'x-0-8211-100-humans-sliding':'0 &#8211; 100 人。财富上限从 5 倍滑动至 &#8594; 25 倍。奠基阶段。',
  'x-0-8211-2-years':'0 &#8211; 2 年',
  'x-0-perfect-equality':'0 = 完全平等',
  'x-1-000-aeq-minted':'+1,000 AEQ 已铸造',
  'x-1-000-aeq-per-human':'每人 1,000 AEQ',
  'x-10-000-8211-1m-humans':'1 万 &#8211; 100 万人。目标：至少 10 个独立的节点运营者。',
  'x-100-8211-10-000-humans':'100 &#8211; 1 万人。上限 25 倍。目标：更多独立的节点运营者。',
  'x-100-maximum-concentration':'100 = 集中度最高',
  'x-1m-humans-global-ubi-at':'100 万人以上且基尼系数低于 0.30——两者须同时满足。大规模的全球基本收入。',
  
  
  
  'x-active-validators':'活跃验证者',
  'x-add-aequitas-chain-to-metamask':'把 Aequitas 链添加到 MetaMask，即可查看 AEQ 余额、发送交易，并直接从浏览器或手机钱包与 V8 合约交互。',
  'x-admin-keys-or-governance-votes':'管理员密钥或治理投票',
  'x-aeq-activity':'AEQ 活动',
  'x-aeq-reserve-tusd-reserve-k':'AEQ_reserve × tUSD_reserve = k (constant)',
  'x-aequitas-blockdag-nothing-wasted':'Aequitas BlockDAG —— 没有一分力气白费',
  'x-aequitas-chain':'Aequitas Chain',
  'x-aequitas-chain-blockdag':'Aequitas 链（BlockDAG）',
  'x-aequitas-implements-this-mathematically-ever':'Aequitas 以数学方式实现这一点。每个已验证真人都恰好获得 1,000 AEQ——亿万富翁或自给农民，无一例外。固定的规则——闲置资金费、财富上限和每日基本收入——防止不平等无限累积。基尼系数根据实时余额计算，任何人都可以核查。',
  'x-aequitas-index-g-100':'Aequitas Index = G × 100',
  'x-aequitas-now':'Aequitas Now',
  'x-aequitas-proof-of-humanity-chain':'Aequitas —— 人性证明链',
  'x-android-apk-direct-download':'Android APK · 直接下载',
  'x-architecture':'架构',
  'x-automatic-on-chain':'链上自动执行',
  'x-bitcoin-gini':'Bitcoin Gini',
  'x-blockdag-directed-acyclic-graph':'BlockDAG（有向无环图）',
  
  'x-blockdag-proof-of-humanity':'BlockDAG + 人性证明',
  'x-blue-score':'「蓝色分数」',
  'x-both-blocks-are-kept-ghostdag':'两个区块都保留 —— GHOSTDAG 会把同时产生的那个并入，并仍计入规范顺序。',
  'x-canonical-winner':'规范胜出者',
  'x-comparable-to-the-usa-0':'与美国（~0.41）或法国（~0.32）相当。处于大多数发达经济体的范围内。',
  'x-confirm-ward-is-alive':'✓ 确认此人仍在世',
  'x-core-technology':'核心技术',
  'x-daily-ubi-returns-to-all':'每日基本收入回到所有已验证的人手中',
  'x-demurrage-0-5-mo':'闲置资金费（0.5–1%/月）',
  
  'x-diagonal-line-perfect-equality':'对角线 = 完全平等',
  'x-disconnect-wallet':'⊘ 断开钱包',
  'x-distinct-proposers-recent-blocks':'不同的出块者，最近的区块',
  'x-distribution':'📈 分配',
  'x-elliptic-curve':'椭圆曲线',
  'x-entire-distribution':'整体分布',
  'x-evm-compatible':'兼容 EVM',
  'x-fill-ghostdag-verdict-thin-ring':'填充 = GHOSTDAG 裁定 · 细环 = 出块者 · 每个高度一列。将鼠标移到区块上可看详情。',
  'co-power-t':'协调器能做什么 —— 不能做什么',
  'co-power-d':'它<strong style="color:var(--text)">无法凭空造出一个人</strong>。在多个不同的验证者作证之前，bio_hash 根本不存在，而协调器不持有他们任何一把密钥。它能做的是把一个<strong style="color:var(--text)">已存在的</strong> bio_hash 绑定到某个钱包——因此不诚实的协调器可以把分配转移到自己选定的地址。这是一项真实的权力，随着每增加一个协调器而增长，任何权衡是否信任的人都应当明白这个区别。',
  'x-ghostdag-2018-one-true-order':'GHOSTDAG（2018）—— 从纠缠的图中得出唯一确定的顺序',
  'x-ghostdag-knightdag':'GHOSTDAG + KnightDAG',
  'x-gini-coefficient':'基尼系数',
  'x-gini-coefficient-0-1':'基尼系数（0–1）',
  'x-gini-index-history':'基尼指数历史',
  'x-gini-target-scandinavian-level':'基尼目标（北欧水平）',
  'x-github-open-source':'GitHub — Open Source',
  'x-go-1-24-chain-node':'Go 1.24 (chain) · Node.js (proof server)',
  'x-groth16-bn128':'Groth16 / BN128',
  'x-groth16-snarkjs-circom':'Groth16 / snarkjs / circom',
  'x-groth16-zkp-zero-knowledge':'Groth16 ZKP（零知识）',
  'x-guardian-system-8212-human-failsafe':'受托人 —— 为丢失钱包设立的人工保障',
  'x-hash-wallet':'哈希 / 钱包',
  'x-healthier-than-most-nations-on':'比世界上大多数国家更健康。与斯堪的纳维亚（~0.27）和德国（~0.31）相当。',
  'x-higher-than-most-european-nations':'高于大多数欧洲国家——与巴西（~0.53）相当。规则不随指数变化；闲置资金费和财富上限持续起作用。',
  'x-honest-limitation':'坦承的局限：',
  'x-why-sybil-resistance':'为何需要抗女巫？','x-how-it-works':'运作方式',
  'x-how-to-read-this-chart':'如何看懂这张图：',
  'x-https-aequitas-digital-rpc':'https://aequitas.digital/rpc',
  'x-humans-could-register':'人可以注册',
  'x-imagine-a-world-where-every':'「设想这样一个世界：地球上的每个人 —— 无论出生在哪里、说什么语言、父母有多少钱 —— 都仅仅因为身为人类而获得一份有保障的日收入。不是施舍，而是一项数学权利，由任何政府或企业都无法推翻的代码来执行。」',
  'x-inactive-escrow':'不活跃托管',
  'x-inactivity-timeline':'不活跃时间线',
  'x-ip4-84-247-160-213':'/ip4/84.247.160.213/tcp/4001/p2p/12D3KooWFQyUpthkkVAii4ayMX4wpFGjDaGJxkNQXRBrmC2kx1gc',
  'x-bio-hash-random':'随机值，在人脸核验后签发（并非由人脸推导）',
  'x-key-protections':'主要保护措施：',
  'x-knightdag-2026-aequitas-s-own':'◆ KNIGHTDAG（2026）—— Aequitas 自行发展、超越固定 K 值 GHOSTDAG 的版本',
  'x-knightdag-secured':'· 由 KnightDAG 保障',
  'x-libp2p-bootstrap-addresses':'LIBP2P BOOTSTRAP ADDRESSES',
  'x-libp2p-go-implementation':'libp2p (Go implementation)',
  'x-like-scandinavia-0-27':'相当于北欧（约 0.27）',
  'x-liquidity-pool-30':'流动性池（30 %）',
  'x-loading-blocks':'正在加载区块…',
  'x-seite-neueste':"最新",
  'x-seite-neuer':"← 较新",
  'x-seite-aelter':"较旧 →",
  'x-seite-gehe':"跳到高度",
  'x-pq-stempel':'抗量子印章：出块者还用 ML-DSA-65 签署了此区块（每 60 个区块一次）。每个节点都会验证。',
  'x-qg-titel':"去中心化量子货币",
  'x-qg-k-status':"状态",
  'x-qg-k-saetze':"参数集（由 ⅔ 验证者启用）",
  'x-qg-k-noten':"已登记的钞票",
  'x-qg-k-gedeckt':"资金池中的担保",
  'x-qg-k-topf':"资金池地址（不存在私钥）",
  'x-qg-hinweis':"任何人都可以铸造量子钞票；链只登记一次，并以 AEQ 作担保，每个收款人都会自行验证。只有当量子硬件保存钞票的时间长于一次支付所需时间时，参数集才会由 ⅔ 的验证者启用——在当今真实芯片上，一张钞票只能存活约 20 微秒。在此之前，Aequitas 以后量子签名保护自身。",
  'x-qg-aktiv':"已在主网启用",
  'x-qg-ab':"主网启用时间",
  'x-qg-wartet':"尚未启用任何参数集——之后才能登记钞票",
  'x-loading-topology':'正在加载网络结构…',
  'x-loading-transactions':'正在加载交易…',
  'x-lorenz-curve':'Lorenz Curve',
  'x-lorenz-curve-aeq-distribution-across':'洛伦兹曲线 —— AEQ 在人群中的分布',
  
  'x-metamask-mobile-if-aeq-balance':'📱 MetaMask 手机版：若注册后 AEQ 余额显示为 0，请前往 设置 → 网络 → 删除 Aequitas 链 → 通过本网站重新添加',
  'x-metamask-mobile-if-aeq-shows':'📱 MetaMask 手机版：若添加后 AEQ 显示为 0，请删除该网络并用上方按钮重新添加。',
  'x-money-exists-because-people-exist':'钱之所以存在，是因为人存在。因此，每个人都应仅仅因为身为人类而拥有平等的一份。',
  'x-money-exists-because-people-exist-2':'「钱之所以存在，是因为人存在。不多，也不少。」',
  'x-most-unequal-currency-ever':'有史以来最不平等的货币',
  'x-multi-validator-network':'多验证者网络',
  'x-n-lt-10-not-yet':'⚠ N&lt;10：尚不具统计意义',
  'x-no-snapshots-yet-first-one':'尚无记录 —— 第一条将在下次发放后保存。',
  'x-no-stake-blockchain':'无质押区块链',
  'x-one-human-one-wallet-1':'一个人 = 一个钱包 = 1,000 AEQ',
  'x-p2p-protocol':'P2P 协议',
  'x-paid-out-daily':'每日发放',
  'x-permanent-on-chain':'永久 · 链上',
  'x-phase-roadmap-8212-the-path':'阶段路线图 —— 通往全球规模之路',
  'x-phase-transitions-are-automatic-8212':'协议自动确定阶段——第 0 至 2 阶段取决于人数，第 3 阶段须达到 100 万人且基尼系数低于 0.30。无需治理投票，没有管理员密钥。阶段只是一个状态：财富上限和闲置资金费不取决于它，节点目标目前也没有代码强制执行。',
  'x-postgresql-persistent':'PostgreSQL（持久化）',
  'x-protocol-v7':'📜 Protocol V8',
  'x-provide-aeq-tusd-liquidity-to':'提供 AEQ / tUSD 流动性，即可获得全部兑换手续费的 30 %，每日发放。',
  'x-recorded-after-each-ubi-distribution':'每次基本收入发放后记录一次。显示网络成长时平等程度如何变化。数值越低越好 —— 目标是基尼低于 0.30。',
  'x-redistribution':'再分配',
  'x-run-a-node':'⚙️ 运行节点',
  'x-run-a-verifier':'⚙️ 运行验证者',
  'x-set-guardian':'🛡 设定受托人',
  'x-swap-fees-0-1':'转账和兑换手续费（0.1%）',
  'x-sybil-resistance-8212-current-state':'女巫攻击防护 —— 如实说明现状',
  'x-the-4-redistribution-mechanisms':'三个再分配资金池',
  'x-the-core-innovation':'核心构想',
  'x-the-matching-threshold-has-not':'比对阈值尚未用真实采集样本校准',
  'x-the-vision-8212-a-global':'愿景 —— 一个全球基本收入协议',
  'x-the-year-is-2009-satoshi':'那是 2009 年。中本聪发布了比特币。价值第一次能够在任意两人之间流转，而无需银行。一场真正的革命。但几乎立刻，有些事情出了偏差。',
  'x-this-is-not-a-0815':'这不是一条一次只出一个块的普通区块链。Aequitas 运行的是真正的 BlockDAG，由 GHOSTDAG 排序 —— 并自 2026 年起由 KnightDAG 保障，那是 Aequitas 自行发展的自适应版本。每一笔余额、每一次发放、每一次财富上限执行，最终都依赖这套机制来得到唯一且公认的历史。',
  
  'x-traditional-blockchain-wasted-work':'传统区块链 —— 白费的工作',
  'x-trusted-verified-human':'可信的已验证真人',
  'x-two-validators-produce-at-once':'两个验证者同时出块 → 一个胜出，一个被丢弃 —— 白费的工作，而且限制了网络能够安全达到的速度。',
  'x-ubi-pool-20':'基本收入池',
  'x-validators-pool-40':'验证者池（40 %）',
  'x-view-source-on-github':'🐙 在 GitHub 查看源码',
  'x-wealth-cap-multiplier-bootstrap-slider':'财富上限倍数 —— 起步阶段滑杆',
  'x-wealth-cap-overflow':'超出财富上限的部分',
  'x-wealth-distribution-analysis':'财富分布分析',
  'x-what-happens-when-someone-is':'如果有人住院、入狱或去世，会怎样？在多数加密系统中，钱包一旦丢失便永远丢失。Aequitas 设有三层不活跃恢复机制。',
  'x-what-is-a-guardian':'什么是受托人？',
  'x-what-is-and-is-not':'哪些是私密的，哪些不是：',
  'x-what-would-a-cryptocurrency-look':'「如果一种加密货币从最初就以对每个人公平为原则来设计，它会是什么样子？」',
  'x-why-a-normal-blockchain-isn':'为什么普通区块链不够用',
  'x-worse-than-any-country-on':'比世界上任何国家都差（南非纪录：~0.63）。接近比特币（~0.85）。注册人数很少时这很容易出现；规则保持不变。',
  'x-year-2-180d':'第 2 年 +180 天',
  'x-zk-device-key-proof':'设备密钥的 ZK 证明',
  'swap-price-flat':'此时间段内没有成交 —— 价格没有变动。图表是正常的，只是市场很安静。',
  'logo-sub':'人类证明','phase0-badge':'Beta · 人脸核验','nav-register':'注册','foot-launched':'2026 年 11 月 15 日从零重启','foot-phase':'Beta','foot-quote':'金钱之所以存在，是因为人存在。不多，也不少。',
  'nav-home':'首页','nav-why':'为什么是 Aequitas','nav-biz':'企业','nav-how':'运作方式','nav-join':'加入','nav-trans':'透明','nav-explorer':'浏览器','nav-equality':'平等','nav-network':'网络','nav-exchange':'兑换',
  'reg-title':'🔐 注册成为经过验证的人类',
  'reg-disclaimer':'Beta：每次注册都需要一个独立比对服务的签名证明——换一部手机不会让同一张脸获得第二个账户。自 2026 年 10 月 3 日起只有一个比对服务在运行（第二台服务器已关闭）；在第二个服务重新运行之前，每天最多接受 25 个新注册。自 2026 年 9 月 30 日重启以来，这适用于网络中的每个账户。尚未成立的是：错误率尚未校准（需要约 1,000 组冒名配对）。活体检测：目前只有视线任务具有约束力；颜色闪光、脉搏和视差会被测量，但尚不参与决定。请将「一人一账户」理解为「已核验、并明示限制」，而非「无法绕过」。从长远看，Aequitas 将依靠虹膜扫描来真正保证一人一次注册。如何可靠且保护隐私地实现这一点，目前正在研究中；硬件和时间表尚未确定。',
  'reg-disc-sum':'Beta 声明：哪些已经成立，哪些尚未成立（展开）',
  'beta-why':'<strong>Beta 的目的：</strong>检验能否在无人保留照片或完整人脸模板的情况下再次识别同一个人。照片和完整的人脸描述在几秒内删除；每个比对服务只保留一份 64 字节的摘要（512 个是/否值）。无法从中还原人脸，但它能识别同一个人的第二次注册。这是虹膜扫描的基础，虹膜扫描也将按同样的原理工作。<strong>目前状态：</strong>每个服务仍持有完整的摘要；将其拆分、使任何服务都不持有完整摘要的方案已构建并测试，但尚未启用；错误率尚未校准。',
  'reg-sub':'加入 Aequitas 网络，领取 1,000 AEQ 起步发放。注册一次性且永久。目前处于 Beta：已核验，并明示限制——见下方的 Beta 声明。',
  'app-title':'仅通过安卓应用注册',
  'app-text':'注册只在 Android 应用中进行：一次简短的人脸采集，由独立比对服务核验（目前为一个；正常情况下至少两个）。之后<strong style="color:var(--gold)">自动到账 1,000 AEQ</strong>。保存什么、不保存什么：见第 1 步和下方的 Beta 说明。',
  's1t':'连接','s1d':'应用会采集您的面部和一段简短的活体序列（眨眼、随机看向一侧、彩色闪光），并发送给比对服务（目前为一个，见 Beta 说明）。它们将这张脸与所有已用人脸注册的人进行比对。照片会在几秒内丢弃；只保留 64 字节的摘要。',
  's2t':'证明','s2d':'Groth16 零知识证明将您的 bio_hash 绑定到一个承诺（bio_hash、钱包和盐的 Poseidon 哈希）中，而不泄露它。证明服务器只有在钱包绑定和比对服务（目前为一个）的签名证明齐全时才会签发，且 nullifier 只能使用一次——同一张脸不会被计算两次。',
  's3t':'领取','s3d':'在 Aequitas BlockDAG 上约 1 秒内确认注册 · 立即记入 1,000 AEQ · 身份永久记录为经过验证的人类',
  'priv-bar':'🔒 Beta · 由独立比对服务进行人脸核验（目前为一个）· 必须有签名证明 · Groth16 零知识证明 · 只保留 64 字节摘要',
  'conn-wallet':'已连接钱包','proof-recv':'⚡ 已收到ZK证明','proof-hint':'连接钱包以注册',
  'btn-conn':'🦊 连接 METAMASK','btn-reg':'🔐 链上注册','reg-apk-note':'注册需要带人脸核验的应用（本站 app.apk；请使用最新版本，这样被拒绝时会显示申诉编号）。',
  'btn-wc':'🔗 连接 WALLETCONNECT',
  'reg-log-hint':'// 应用会自行为你完成注册。只有当你通过带有已生成证明的链接来到这里时，才需要上面的按钮。',
  'reg-details':'注册详情','k-network':'网络','k-chainid':'链ID','k-grant':'UBI补贴',
  'k-fee':'Gas费','free':'0.1% 协议费 — 无 EVM Gas','k-limit':'注册','k-limit-v':'每人一次 · 永久 · 不可更改',
  'k-bio':'面部','never-stored':'照片几秒内丢弃——每个比对服务只保留 64 字节摘要',
  'k-proof':'证明系统','k-conf':'确认','k-conf-v':'1秒内（1个区块）',
  'k-sybil':'女巫攻击防护','k-sybil-v':'每人一个身份 · 与面部绑定，阈值尚未校准',
  's-height':'区块高度',
  's-humans':'已验证人类',
  's-supply':'总供应量',
  's-uptime':'运行时间',
  'k-chain':'链名称','k-symbol':'符号','k-btime':'区块时间',
  'k-cons':'共识','k-storage':'存储','k-dec':'小数位',
  'btn-add-mm':'+ 添加AEQUITAS网络',
  'humans-title':'Aequitas链上的已验证人类',
  'h-what':'什么是已验证人类？','h-what-t':'已验证人类是指经证明属于某位其面部尚未注册者的钱包地址。独立的比对服务必须达成法定多数一致，且只有 Groth16 零知识证明会上链 — 不含任何图像或模板。<strong style="color:var(--gold)">在 2026-08-23 之前，这验证的是一台设备而非一个人；现已不同。</strong>',
  'h-zkp':'零知识证明系统','h-zkp-t':'Aequitas 在 BN128 上使用 Groth16 —— 与以太坊和 Zcash 相同的曲线。证明约 200 字节，验证约 10 毫秒。commitment = Poseidon(bioHash, wallet, deviceSalt)，nullifier = Poseidon(bioHash)。作废标识来自面部而非手机：换一台设备并不能让同一个人再注册一次，丢失手机也不会失去注册。之所以用 Poseidon 而非乘法，是因为早先电路的作废标识可逆——任何人都能由它反推出 bioHash。',
  'h-sybil':'女巫攻击抵御——当前状态','h-sybil-t':'证明服务器会拒绝没有比对服务（目前为一个）签名证明的注册——因此同一张脸无法注册两次，跨设备也不行，这是设备密钥从未做到的。自 2026 年 9 月 30 日重启以来，网络中的每个账户都通过了这项检查。明确的局限：比对阈值尚未用真实采集数据校准：密码学是精确的，但其下的生物识别是一种测量，其错误率尚未量化。活体检测：目前只有注视任务具有约束力；颜色闪光、脉搏和视差会被测量，校准后才会参与决定。',
  'h-global':'全球金融包容','h-global-t':'无需银行账户、无需信用卡、无需任何加密货币经验。只要一部带摄像头的安卓智能手机。Aequitas 的设计目标是让地球上的每个人都能使用。',
  'h-bio-hw':'身份验证路线图','h-bio-hw-t':'目前（Beta）：由独立比对服务进行人脸核验，须其多数同意（自 2026 年 10 月 3 日起只有一个在运行，因此在第二个运行之前每天最多接受 25 个新注册），证明服务器会拒绝没有其签名证明的注册。只保存 64 字节的摘要，绝不保存照片或完整模板。阈值尚未用真实采集数据校准——在给出任何数字之前，需要约 1,000 组冒名配对。计划中：完成该校准；利用已在测量的信号（颜色闪光、脉搏、视差）实现有约束力的活体检测；对不确定的采集采用分阶段发放；以及一种任何服务都不持有完整摘要的重复检查。从长远看，Aequitas 将依靠虹膜扫描来真正保证一人一次注册。如何可靠且保护隐私地实现这一点，目前正在研究中；硬件和时间表尚未确定。',
  'reg-humans':'已注册人类','h-desc':'下面的每个地址都是一位已注册的人，恰好获得 1000 AEQ。每次注册都经过独立服务针对所有先前注册的人脸检查，并以 ZK 证明为证——自 2026 年 9 月 30 日重启以来无一例外。登记册是永久的、不可更改的，并记录在链上。',
  'no-humans':'尚未注册人类。\n\n下载Aequitas安卓应用，成为链上第一个人类！',
  'reg-stats':'注册统计','total-humans':'总人数',
  'idx-title':'Aequitas指数——实时经济平等评分',
  'idx-desc':'Aequitas指数实时衡量所有经过验证的人类的经济不平等。从链上余额分布的基尼系数导出。0 = 完全平等。100 = 最大不平等。',
  'curr-idx':'当前指数','bar-0':'0 — 完全平等','bar-100':'100 — 最大不平等','wcap-lbl':'当前财富上限：','wcap-mult':'倍数：','wcap-avg':'公平份额：',
  'gini':'基尼系数','gini-desc':'0 = 平等 · 1 = 不平等',
  'supply-desc':'始终 = 人类 × 1,000 AEQ',
  'phase':'协议阶段','phase-desc':'按人类数量自动推进',
  'humans-desc':'经面部核验的注册',
  'pools-title':'再分配池',
  'pools-desc':'转账手续费 100% 进入 UBI。兑换手续费分配为 40% 验证者 / 30% 流动性提供者 / 30% UBI。闲置资金费、2% 退出费和超出上限的部分 100% 进入 UBI。任何人都不能从资金池中支出，即使拥有其密钥也不行；只有协议每天进行分配。',
  'vel-pool':'验证者池','vel-pool-desc':'40% 的兑换手续费 → 每位运行验证节点的已验证真人获得相同份额，仅按其节点当天在线分钟数加权。',
  'liq-pool':'流动性池','liq-pool-desc':'30% 的兑换手续费 → AEQ/tUSD 流动性提供者，按其 LP 份额分配。流动性越深，所有人的价格影响越小。',
  'ubi-pool':'UBI池','ubi-pool-desc':'100% 转账手续费 + 30% 兑换手续费 + 100% 闲置资金费、退出费和超出上限部分 → 每 24 小时平均分配给所有已验证的个人。',
  'phases-title':'协议阶段',
  'p0':'启动 · &lt;100人类 · 财富上限：50×平均余额 · 当前活跃',
  'p1':'增长 · 100–10,000人类 · 财富上限：20×公平份额（每人 1,000 AEQ）',
  'p2':'稳定 · 10,000–100万人类 · 财富上限：10×平均余额',
  'p3':'成熟期 · 100 万人以上且基尼系数低于 0.30 · 财富上限：25×公平份额 = 25,000 AEQ',
  'demurrage-title':'闲置资金费：促进流通的激励',
  'demurrage-desc':'自 2026 年 9 月 26 日起，闲置的钱需缴纳一笔视账户类型而定的小额征费。日常生活和正常储蓄不受影响，征费 100% 进入基本收入。',
  'dem-rate-k':'费率','dem-rate-v':'个人：超过 5,000 AEQ 的部分每月 0.5% · 企业：超过 1.5 个月营业额的部分每月 0.5%，超过 3 个月营业额的部分 1% · 其他地址：每月 1%',
  'dem-grace-k':'免征额','dem-grace-v':'个人：5,000 AEQ 储蓄 · 企业：1.5 个月营业额，至少 2,000 AEQ；头六个月绝不超过个人（至 25,000 AEQ），每人每年一次',
  'dem-reset-k':'营业额','dem-reset-v':'最近 90 天的平均值，若最近 12 个月更高则取后者（季节性企业）。个人消费每人每季度最多计入 9,000 AEQ；企业之间只计净额，兜圈毫无作用；工资、自有资金注入和兑换成 AEQ 不计入',
  'dem-dest-k':'衰减的AEQ去往','dem-dest-v':'UBI池（100%）— 平均分给所有人',
  'dem-warn-k':'透明度','dem-warn-v':'每个地址都会显示预计每月费用（/api/wirtschaft/konto）；每天结算一次，在发放基本收入之前',
  'story-title':'Aequitas的故事——为何而生',
  'nodes-title':'活跃节点 — 当前网络拓扑','nodes-desc':'Aequitas网络目前在多个地理分布的节点上运行（当前数量见上方）。所有节点均参与区块生产、状态同步和API服务。通过libp2p点对点通信，通过HTTP同步区块状态。网络设计支持更多节点——任何运营商均可加入。',
  
  'run-node-title':'运行您自己的节点 — 帮助保护网络',
  'run-node-desc':'每位已注册的人都可以运行 Aequitas 节点——无需质押、无需加密货币知识，一条命令即可。节点保存整条链并自行检查每个区块。你在应用中确认一次即可把它与自己绑定；钱包私钥永远不会放到服务器上。<strong style="color:var(--text)">一人一个验证者：</strong>运营者不是已注册人类的节点会被拒绝。在每个节点都能自行重算区块的每个数值之前，区块生产者目前由运营者人工接纳。他们每天获得验证者池（全部兑换手续费的 40%）的一份，仅按其节点当天参与的分钟数加权。',
  'bootstrap-title':'运行自己的节点','bootstrap-desc':'任何人都可以通过运行节点加入Aequitas网络。下载节点指南获取分步说明。',
  'tech-title':'技术规格','mm-config':'MetaMask配置',
  'k-lang':'语言','k-src':'源代码','evm-yes':'是 — JSON-RPC /rpc · MetaMask兼容',
  'proto-label':'Aequitas V8协议——技术文档',
  'ca-title':'合约地址','ca-text':'链：Aequitas Chain（链ID：<span class="aeq-cid-voll">—</span>）<br>RPC：__RPC__<br><br>BioVerifier：0xc369D27b49DE017d113Bbcb9A1884a9e745B6BE2<br>AequitasV8：0x20D271028f32577FCd07b4583A8e0E4eBBdB4F78',
  'ca-desc':'AequitasV8 维护人的登记册：每个 nullifier 和每个 commitment 只出现一次，以及谁是已注册的人。它还向钱包显示余额（ERC-20 视图）。其余一切——余额、基本收入、财富上限、征费、手续费——都由链本身记账（Go L1）：发往合约的转账在进入 EVM 之前被拦截并在链上记账，不到一秒，无 EVM gas，手续费 0.1%。<br><br>一次注册需要三样东西：在手机上生成的 Groth16 零知识证明、人脸检查的签名证明，以及本人对正是这份证明、这个网络和一个期限的签名（EIP-712）。BioVerifier 合约在链上约 10 毫秒内验证该证明，链会拒绝任何它已见过的 nullifier——且从不获知姓名、身份或生物特征数据。<br><br>这里的新意在于：登记册没有所有者、没有管理员功能、没有升级途径，执行它的代码是开源的，可从本仓库复现。仍需信任的是节点本身的运行，而减少这种信任的诚实办法是更多独立的验证节点和核验节点，而不是在这里写一句更强硬的话。',
  'poa-title':'1. 生存证明 — 非活跃余额恢复','poa-text':'<p>当人们死亡或永久失去行为能力时AEQ会怎样？在比特币中，丢失的钱包意味着永久丢失的供应量。Aequitas通过多阶段非活跃恢复系统解决这个问题：如果一个钱包长时间没有活动，其余额会逐渐通过UBI池返回社区。</p>',
  'poa-box':'第0–2年：正常使用 — 无限制<br>第2年：警告1 — 监护人可以代表回应<br>第2年+60天：警告2 — 紧迫性增加<br>第2年+120天：警告3 — 最终通知<br>第2年+180天：AEQ移至个人托管（仍可恢复）<br>第4年：如果仍不活跃 — 托管释放至UBI池',
  'guard-text':'<p>如果有人住院或因其他原因数月无法访问其设备怎么办？监护人系统允许可信任的人——另一个经过验证的人类——确认钱包所有者仍然活着。监护人拥有严格为零的财务访问权限：只能调用重置非活跃计时器的单一函数。在任何情况下都不能移动、花费或访问资金。</p>',
  'guard-box':'每人1个监护人 · 必须是Aequitas上的经过验证的人类<br>监护人只能调用confirmAlive() — 零交易权限<br>监护人不能移动资金、转移AEQ或访问钱包<br>每个监护人最多3名受监护人 · 分配7天时间锁 · 不允许循环关系',
  'dem-title':'3. 闲置资金费：反囤积机制',
  'dem-box':'个人：只对超过 5,000 AEQ 的部分每月收 0.5%；日常生活和储蓄不受影响<br>企业：1.5 个月营业额以内免费（至少 2,000 AEQ），之后每月 0.5%，超过 3 个月营业额的部分每月 1%<br>其他地址：每月 1%，最多 250 AEQ<br>每日结算，100% 进入基本收入（不销毁）',
  'dem-text':'<p>历史先例：沃尔格尔实验（奥地利，1932 年）使用带滞期费的货币，一年内将失业率降低了 25%。基姆高尔币（德国，2003 年）采用类似机制成功运行了 20 多年。</p><p>这些规则自 2026 年 9 月 26 日起生效，并在 2026 年 9 月 30 日重启的网络中原样适用。</p>',
  'cap-title':'4. 财富上限 — 数学公平执行','cap-box':'个人上限：max(5,min(N,25))× 公平份额（1,000 AEQ）<br>1–4 人：5× · 每人 +1× · 25 人起：永久 25×<br>超出部分立即再分配 · 企业：无固定上限，改缴闲置资金费 · 其他地址：最多 250 AEQ',
  'ubi-title':'5. 普遍基本收入 — 每日再分配','ubi-box':'来源：转账手续费（100%）· 兑换手续费（30%）· 闲置资金费 · 退出费（2%）· 超出上限部分 · 不活跃托管<br><br>每日：UBI 池平均分配给所有已注册的个人。每次分配后归零并持续重新累积。',
  'inf-title':'6. 无算法通胀 — 固定供应公式','inf-box':'创建新 AEQ 的唯一规则：一个新的经过验证的人注册。<br><br>总供应量 = 经过验证的人 × 1,000 AEQ<br><br>坦白说，在测试阶段：这条规则由出块节点执行，而目前只有运营者的一个节点和一个比对服务。其他节点还无法自行核实某次注册是否通过了人脸检查。在这项检查成为共识的一部分之前，运营者有能力创造 AEQ。没有创始人分配。',
  'phases-desc':'个人上限在第 0 阶段使用启动乘数：max(5, min(N, 25))× 公平份额（每人 1,000 AEQ）。1–4 人时：5×。每新增一人增加 1×。达到 25 人后：永久为 25× = 25,000 AEQ。所有过渡均按人数自动触发。上限仅适用于个人：企业没有固定上限，改为缴纳闲置资金费；其他地址最多持有 1,000 AEQ。',
  'p0':'引导期 · 不足100人 · 上限：max(5,min(N,25))×平均 · 滑动5×→25×直至25人 · 当前激活',
  'p1':'增长期 · 100–10,000人 · 财富上限：25×公平份额 = 25,000 AEQ',
  'p2':'稳定期 · 10,000–1M人 · 财富上限：25×公平份额 = 25,000 AEQ',
  
  'wealth-cap-explain':'第 0 阶段（启动）个人上限为 max(5, min(N, 25))× 1,000 AEQ 的公平份额，N = 已注册人数。1–4 人：5×。每新增一人增加 1×。25 人起：永久 25× = 25,000 AEQ。企业没有固定上限（缴纳闲置资金费）；其他地址最多持有 1,000 AEQ。',
  'btn-download-app':'下载 AEQUITAS 应用',
  'swap-title':'🔄 兑换 AEQ ↔ tUSD','swap-sub':'通过原生流动性池将AEQ兑换为tUSD（模拟测试美元）。兑换收取0.1%手续费；普通AEQ转账同样支付0.1%协议费，全部进入基本收入（无EVM Gas）。',
  'swap-priv-bar':'🔒 0.1%兑换费 · AEQ转账另收0.1%协议费（无EVM Gas） · tUSD测试货币',
  'swap-your-aeq':'你的 AEQ','swap-your-tusd':'你的 tUSD',
  'swap-fee-est':'协议手续费 (0.1%)','swap-details-hdr':'兑换详情',
  'swap-out-lbl':'你获得（估算）','swap-impact-lbl':'价格影响','swap-rate-lbl':'汇率',
  'swap-depth-lbl':'池子构成','amm-title':'x × y = k — 恒定乘积 AMM',
  'amm-text':'当你用AEQ兑换tUSD时，AEQ储备增加，tUSD储备减少——它们的乘积始终等于k。更大的兑换造成更大的价格影响。0.1%手续费在应用公式前从输入中扣除。',
  'swap-btn-go':'🔄 兑换',
  'swap-log-hint':'// 连接钱包以兑换...',
  'swap-no-liquidity':'还没有 tUSD？','swap-faucet-desc':'已注册的人类可以申领一次测试 tUSD','swap-btn-faucet':'💧 申领测试 tUSD',
  'swap-addliq-title':'提供流动性','swap-addliq-desc':'成为第一个存款者 — 你的比例设定起始价格。','swap-btn-addliq':'💧 添加流动性',
  'swap-lp-title':'你的 LP 仓位','swap-lp-share':'池子份额','swap-lp-withdrawable':'可提取',
  'swap-lp-pct-label':'% 你的仓位','swap-lp-youget':'你将收到','swap-btn-removeliq':'🔥 移除流动性',
  'swap-pool-title':'AEQ / tUSD — 池子状态',
  'swap-pool-aeq':'AEQ 储备','swap-pool-tusd':'tUSD 储备','swap-pool-price':'现货价格',
  'swap-fee-bps':'兑换手续费',
  'swap-pools-addr-title':'代币经济池地址',
  'swap-validators':'验证者 (40%)','swap-lps':'流动性提供者 (30%)','swap-ubi':'UBI 池 (30%)','swap-treasury':'国库 (0%)',
  'ubi-hero-title':'普遍基本收入 — UBI 池',
  'ubi-hero-sub':'累积中 — 下次平等分配给所有验证人类：',
  'ubi-hero-sub-empty':'自上次 20:00 发放后资金池为空。它由转账手续费、兑换手续费（0.1% 的 30%）、闲置资金费、退出费和超出上限的部分填充。',
  'ubi-time-bar-lbl':'距每日发放还有（柏林时间 20:00）',
  'ubi-bal-lbl':'当前池余额','ubi-hero-desc':'在所有验证人类中平等分配 · 每24小时支付 · 支付后池归零 · 无最低余额要求',
  'ubi-how-fills':'UBI 池如何填充',
  'ubi-src-swap':'兑换手续费','ubi-src-swap-d':'每次AEQ↔tUSD兑换贡献其0.1%手续费的30%。更多交易 = 更快填充。',
  'ubi-src-dem':'闲置资金费','ubi-src-dem-d':'超过 5,000 AEQ 的个人（每月 0.5%）、超过 1.5 个月营业额的企业（每月 0.5–1%）和其他地址（每月 1%）。每日结算，100% 进入基本收入。自 2026 年 9 月 26 日起。',
  'ubi-src-cap':'财富上限溢出','ubi-src-cap-d':'个人超出上限（公平份额的 25 倍 = 25,000 AEQ；注册人数少于 25 人时更低：每人 1,000 AEQ，至少 5,000）的部分会立即再分配。100% 流入基本收入。企业没有固定上限。',
  'pools4-header':'三个再分配资金池',
  'ubi-see-above':'见上方倒计时','ubi-timer-above':'⏰ 倒计时显示在上方',
  'usp-headline':'历史上首次 — 所有人在平等条件下起步',
  'usp-sub':'只需拥有一部Android智能手机即可参与。无需银行账户，无需加密货币知识，无需任何投资。',
  'usp-c1-title':'0.1% 手续费 · 无 EVM Gas','usp-c1-desc':'注册无需 ETH/MATIC Gas。转账收取 0.1% 协议手续费（节点实时数据），而不是“永久免费”。',
  'usp-c2-title':'每人1,000 AEQ','usp-c2-desc':'亿万富翁还是自给农民——每个人都正好获得 1,000 AEQ。不多也不少。所有人起点相同，写在代码里。',
  'usp-c3-title':'人人可参与','usp-c3-desc':'无需银行账户、无需信用卡、无需身份证件、无需额外硬件 — 只要你的安卓手机自带的摄像头。',
  'usp-c4-title':'永久每日UBI','usp-c4-desc':'注册后，您会自动参加每日的基本收入分配，无需任何操作。分配的是手续费和财富上限汇入公共资金池的金额——交易清淡的日子里可能很少或为零。',
  'v7-intro-title':'什么是 AequitasV8？',
  'v7-intro-text':'AequitasV8 只有两项任务：人的登记册，以及供钱包使用的 ERC-20 余额视图。每次注册都带有本人的签名（EIP-712），绑定到本网络、本证明和一个期限——2026 年 9 月 30 日重启之前的签名在此无效。没有所有者，没有管理员功能，没有升级。余额、基本收入和费用由链本身记账（Go L1），转账也一样（无 EVM gas，0.1% 手续费）。',
  'swap-sell-label':'卖出','swap-receive-label':'接收',
  'gini-what-title':'什么是基尼系数？','gini-what-text':'由意大利统计学家科拉多·基尼于1912年提出。通过将实际余额与假设的完全平等基线进行比较来衡量财富分配。范围：0（人人均等）到1（一人独占）。世界银行、经合组织、联合国用于比较各国。参考值：比特币≈0.85 · 南非（世界纪录）≈0.63 · 美国≈0.41 · 德国≈0.31 · 北欧≈0.27 · Aequitas长期目标：基尼系数低于0.30。第 3 阶段（成熟期）须达到 100 万人且基尼系数低于 0.30 才会开始。','gini-calc-title':'如何计算Aequitas指数','gini-calc-text':'收集所有已验证真人的 AEQ 余额。公式计算所有可能余额对之间的平均绝对差，并以人口平方（n²）和平均余额（x̄）归一化。结果 0–1 乘以 100 = Aequitas 指数。节点根据实时余额计算；每次每日基本收入发放后都会保存一个快照，用于历史图表。','gini-why-title':'为什么选择基尼系数','gini-why-text':'简单的“最富与最穷之比”很容易被操纵：10,000 个钱包可能显示差距很小，而 90% 的 AEQ 却集中在 100 人手中——基尼系数能发现这一点，比值却不能。它用一个任何人都能复算的数字概括全部已验证真人的分布。它是测量值，而不是调节杠杆：阶段和财富上限取决于注册人数，再分配规则固定在协议中。任何人都无法改动读数。',
  'guard-title':'🛡 守护者系统','guard-my-lbl':'我的守护者','guard-none':'无',
  'guard-set-lbl':'设置 / 更改守护者','guard-set-hint':'必须是已注册的Aequitas人类 · 7天时间锁 · 守护者只能确认您的活跃状态，不能访问资金 · 每位守护者最多3名被保护者',
  'guard-confirm-lbl':'确认存活（作为守护者）','guard-confirm-hint':'如果您的被保护者无法访问其钱包，请确认其活跃状态，以防止其资金在910天不活跃后转入托管。','guard-recover-btn':'🔓 从托管中恢复',
  'faq-title':'❓ 常见问题','faq-q1':'我的生物特征数据安全吗？','faq-a1':'您的面部会被采集并发送给独立比对服务（目前为一个）——这是能够核验「一人一账户」的唯一方式。照片和完整的面部描述会在几秒内丢弃，不会保存。保留的是一份 64 字节的摘要（512 个是/否值）：无法从中还原人脸，但它能认出再次注册的人，因此按生物识别数据对待。一个如实说明而非隐瞒的局限：每个服务都持有完整的摘要。让任何单个服务都不持有完整摘要的拆分模式已构建并测试，但还不是具有约束力的检查。',
  'faq-q1b':'注册能证明我是独特的真实人类吗？','faq-a1b':'比设备密钥所能做到的更好，但还无法用数字证明。人脸由独立比对服务进行比对，须其多数同意（自 2026 年 10 月 3 日起只有一个在运行，每天最多 25 个新注册），证明服务器会拒绝没有其签名证明的注册——因此同一个人换一部手机也会被识别出来，这是设备密钥从未做到的。自 2026 年 9 月 30 日重启以来，这适用于每个账户。明确的局限：错误率尚未确定——阈值未用真实采集数据校准，这需要约 1,000 组冒名配对。活体检测：目前只有视线任务具有约束力；更强的信号正在测量和校准。从长远看，Aequitas 将依靠虹膜扫描来真正保证一人一次注册。如何可靠且保护隐私地实现这一点，目前正在研究中；硬件和时间表尚未确定。',
  'faq-q2':'我以后可以用不同的钱包注册吗？','faq-a2':'不能重新注册，但可以迁移。一次注册只属于一个钱包：由您的面部生成的 nullifier 只能使用一次。如果您丢失了钱包，可以在应用中凭面部把身份迁移到新钱包（“找回账户”）：有恢复码则立即完成，否则需等待 14 天，期间旧钱包可以提出异议。余额留在旧钱包，也不会再次发放启动金。',
  'faq-q3':'如果我丢失手机会怎样？','faq-a3':'您的 AEQ 与私钥绑定，而不是与手机绑定：凭助记词可在任何设备上访问钱包。如果助记词也丢失了，可以凭面部把身份迁移到新钱包：有恢复码则立即完成（应用会在注册后立即提供；每个钱包只有一个，无法更改），否则需 14 天。不过旧钱包中的余额将无法取回。',
  'path-title':'选择您的路径','path-human-title':'我是人类','path-human-desc':'我想注册、获得1,000 AEQ并加入基本收入网络。','path-human-steps':'1. 下载 Aequitas 安卓应用<br>2. 在应用中完成简短的实时人脸检查<br>3. 连接 MetaMask<br>4. 检查通过后获得 1,000 AEQ',
  'path-node-title':'我是节点运营商','path-node-desc':'我想运行完整节点，参与区块生产，并从40%验证者池中获利。','path-node-steps':'1. 在应用中注册为人类（必需）<br>2. 租一台小型 Linux 服务器<br>3. 粘贴一条命令——它只询问你的钱包地址<br>4. 在应用中确认请求（“节点”标签）<br>5. 被接纳为区块生产者后：每天获得验证者池的一份',
  'path-dev-title':'我是开发者','path-dev-desc':'我想在Aequitas上构建，集成API，或为协议做贡献。','path-dev-steps':'1. EVM兼容JSON-RPC<br>2. 链ID: <span class="aeq-cid">—</span> · RPC: /rpc<br>3. OpenAPI: /api/* 端点<br>4. 指标: /metrics (Prometheus)',
  'story-flow-title':'AEQ代币流向图','story-topo-title':'网络拓扑——当前状态',
  'swap-price-title':'AEQ / tUSD — 实时价格','swap-price-desc':'从池储备（x·y=k）实时派生的价格。每8秒更新一次。','swap-price-empty':'暂无池数据——添加流动性以查看价格图表。',
  'k-zkp':'ZKP系统','k-hash':'哈希系统','k-sybil-prot':'女巫攻击防护',
  
  
  's-validators':'活跃验证者',
  'expl-heading':'区块浏览器'},
id:{
  'g-full-guide':'📘 Panduan lengkap (GitHub, bahasa Jerman)',
  'g-need-t':'Yang Anda perlukan',
  'g-ssh-t':'Langkah 1 — Hubungkan ke server Anda',
  'g-ssh-d':'Sewa server dengan Ubuntu 22.04 atau 24.04 di penyedia mana pun; alamat IP dan kata sandi dikirim lewat e-mail. Di Windows buka “PowerShell”, di Mac “Terminal”, ketik baris di bawah dengan alamat IP server Anda lalu masukkan kata sandi. Saat mengetik kata sandi tidak ada yang tampil — itu normal.',
  'g-paste-t':'Langkah 2 — Tempel tiga baris',
  'g-check-t':'Apakah sudah berjalan?',
  'g-update-t':'Memperbarui',
  'g-safe-t':'Cadangkan satu berkas',
  'g-help-t':'Jika ada yang tidak berhasil',
  'ng-kopf':'Satu perintah · tanpa pengetahuan kripto · sekitar 20 menit, sebagian besar menunggu',
  'ng-need-d':'<strong style="color:var(--text)">Server Linux sewaan (VPS)</strong> dengan Ubuntu 22.04 atau 24.04, alamat IPv4 publik, dan port 8080 serta 4001 terbuka. <strong style="color:var(--text)">Perangkat keras minimum, tanpa pengecualian:</strong> 4 inti CPU generasi terkini, RAM 8 GB, ruang kosong 40 GB pada SSD NVMe. Biayanya sekitar 10–15 € per bulan di kebanyakan penyedia. <strong style="color:var(--text)">Aplikasi Aequitas</strong> di ponsel Anda, dengan pendaftaran selesai. Itu saja: tanpa domain, tanpa MetaMask, tanpa kunci privat untuk disalin. Dompet Anda, daftar katanya, dan kunci privatnya tidak pernah masuk ke server, hanya alamatnya.<br><br><strong style="color:var(--text)">Perangkat keras yang terlalu lemah ditolak secara otomatis.</strong> Ini terjadi di tiga titik, tanpa keputusan manusia: (1) Sebelum instalasi, skrip memeriksa inti, memori, dan ruang kosong, lalu berhenti jika ada yang di bawah minimum. (2) Setelah berjalan, node mengukur dirinya sendiri. Dibutuhkan minimal 20.000 pemeriksaan tanda tangan per detik dan maksimal 5 ms per commit basis data; jika tidak, skrip menghentikannya. (3) Saat mendaftar, jaringan mengukur server sekali lagi dengan uji hitungnya sendiri. Server yang gagal ditolak sebagai validator, dan node dihentikan. Alasannya: validator yang terlalu lambat memperlambat setiap blok bagi semua orang.',
  'ng-s2-d':'Salin ketiga baris, tempel di jendela, lalu tekan Enter. Baris pertama memasang Docker, baris kedua mengambil Aequitas, baris ketiga menyiapkan semuanya. Skrip menanyakan <strong style="color:var(--text)">alamat dompet Anda</strong> dari aplikasi (di bawah “Terima”, diawali 0x) dan meminta Anda mengonfirmasi alamat IP server. Lalu skrip menampilkan daftar produsen blok yang dibacanya dari jaringan. Bandingkan dengan kolom <code style="color:var(--teal)">produzenten</code> di <code style="color:var(--teal)">aequitas.digital/api/status</code> dan konfirmasi dengan y. Setelah itu skrip membangun dan menjalankan node sendiri; pertama kali butuh sekitar 10 menit.',
  'ng-s3-t':'Langkah 3 — Konfirmasi di aplikasi',
  'ng-s3-d':'Di akhir, angka kontrol enam digit muncul di jendela. Di aplikasi buka tab <strong style="color:var(--text)">Node</strong>: permintaan server Anda muncul di sana dengan sebuah angka. Hanya jika angkanya sama persis, ketuk <strong style="color:var(--text)">Konfirmasi</strong>. Wallet Anda meminta hingga dua tanda tangan — satu mengikat node ke Anda, satu lagi mencatatnya di registri validator pada rantai. Keduanya gratis dan tidak memindahkan uang. Aplikasi memeriksa bahwa permintaan dibuat untuk wallet Anda dan bahwa node benar-benar memegang kunci yang ditampilkan — permintaan asing atau yang diubah ditolak sebelum Anda menandatangani. Skrip mendeteksi konfirmasi sendiri dan memulai ulang node. Tidak ada yang perlu disalin atau diketik.',
  'ng-s4-t':'Langkah 4 — Penerimaan sebagai produsen blok',
  'ng-s4-d':'Node Anda kini berjalan sebagai pengamat penuh: menyimpan seluruh rantai dan memeriksa setiap blok sendiri. Produsen blok masih diterima secara manual oleh operator — selama belum setiap node menghitung ulang setiap nilai blok sendiri, produsen jahat bisa menciptakan uang. Kirim alamat penandatanganan node Anda (ditampilkan skrip) ke grup Telegram yang ditautkan di halaman depan. Setelah pemeriksaan itu lengkap, penerimaan tidak diperlukan lagi dan setiap manusia terdaftar dengan node otomatis menjadi produsen.',
  'ng-check-d':'Kedua angka seharusnya sama, selisih beberapa blok saja. Melihat log: <code style="color:var(--teal)">docker compose logs -f node</code> — Ctrl+C hanya menutup tampilan, node tetap berjalan.',
  'ng-update-d':'Node kembali sendiri setelah dimulai ulang dan mengejar yang terlewat.',
  'ng-safe-d':'Berkas .env berisi kunci node Anda. Salin ke komputer Anda sendiri (baris di bawah, dijalankan di sana). Jika hilang, node mendapat identitas baru: hubungkan ulang dan minta diterima lagi. Pindah ke server baru? Bawa .env lama, maka semuanya tetap seperti semula.',
  'ng-help-d':'<strong style="color:var(--text)">“not a registered human”</strong> — daftar dulu di aplikasi. <strong style="color:var(--text)">“No confirmation from the app”</strong> — jalankan lagi <code style="color:var(--teal)">bash einrichten.sh</code> dan konfirmasi lagi di aplikasi, tab Node. <strong style="color:var(--text)">Aplikasi: “dibuat untuk wallet lain”</strong> — Anda memasukkan alamat lain saat penyiapan; siapkan ulang dengan alamat yang ditampilkan aplikasi. <strong style="color:var(--text)">Tinggi blok tertinggal</strong> — buka port 8080 dan 4001 di firewall penyedia. Masih buntu? Tanyakan di grup Telegram — jangan pernah mengirim kunci privat atau berkas .env.',
  'vg-kopf':'Satu perintah · satu pertanyaan · sekitar 20 menit, sebagian besar unduhan',
  'vg-need-d':'<strong style="color:var(--text)">Server Linux sewaan (VPS)</strong> dengan Ubuntu 22.04 atau 24.04, alamat IPv4 publik, dan port 80 serta 443 terbuka. <strong style="color:var(--text)">Perangkat keras minimum:</strong> 2 inti CPU, RAM 4 GB, ruang kosong 40 GB pada SSD. Program beserta model wajahnya saja sekitar 5 GB. <strong style="color:var(--text)">Perangkat keras yang terlalu lemah ditolak secara otomatis:</strong> sebelum instalasi, skrip memeriksa inti, memori, dan ruang, lalu berhenti jika ada yang di bawah minimum. Layanan pembanding yang terlalu lambat akan membuat setiap pendaftaran menunggu. <strong style="color:var(--text)">Tanpa domain sendiri:</strong> skrip memakai alamat https://&lt;IP-Anda-dengan-tanda-hubung&gt;.sslip.io, dan server mengambil sertifikat HTTPS-nya sendiri. <strong style="color:var(--text)">Terdaftar di aplikasi Aequitas.</strong> Hanya alamat dompet Anda yang masuk ke server. Verifier dan validator dapat berbagi satu server; server itu sebaiknya memiliki minimal 10 inti, RAM 20 GB, dan SSD 100 GB.',
  'vg-s2-d':'Salin ketiga baris, tempel ke jendela, lalu tekan Enter. Skrip hanya menanyakan satu hal: <strong style="color:var(--text)">alamat wallet Anda</strong> dari aplikasi (di “Terima”, diawali 0x). Ia membuat <strong style="color:var(--text)">semua kunci di server Anda sendiri</strong> — jangan pernah memakai kunci dari orang lain, termasuk dari kami: dua verifier dengan rahasia yang sama dihitung sebagai satu. Ia mengambil daftar koordinator yang diakui dari jaringan, mengunduh program (sekitar 5 GB pertama kali), menjalankannya, dan menyiapkan HTTPS.',
  'vg-s3-t':'Langkah 3 — Setujui kunci dan daftar sebagai verifikator (di aplikasi)',
  'vg-s3-d':'Di akhir, skrip menampilkan alamat verifier Anda. Buka aplikasi: <strong style="color:var(--text)">tab Node → kartu «Verifikator» → «Setujui kunci»</strong>, masukkan alamat verifier Anda (https://…), ketuk «Ambil bukti», lalu setujui dengan dompet Anda. Kemudian buka <strong style="color:var(--text)">registri verifikator</strong> dan ketuk «Daftar». Begitu dua pertiga verifikator setuju, Anda diterima — sejak itu verifier Anda mengumumkan dirinya sendiri ke jaringan dan dipakai otomatis. Tidak ada yang perlu dimasukkan secara manual. Jika server Anda mati, ia otomatis tidak dipakai lagi setelah 30 menit.',
  'vg-check-d':'<code style="color:var(--teal)">"status":"ok"</code> dan <code style="color:var(--teal)">"sketch_seed_configured":true</code> berarti: berjalan, dengan proyeksi Anda sendiri. Melihat log: <code style="color:var(--teal)">docker compose logs -f verifier</code>.',
  'vg-update-d':'Versi program ditetapkan di skrip agar setiap verifier memeriksa dengan cara yang sama; versi baru datang bersama repositori.',
  'vg-safe-d':'Berkas .env berisi kunci verifier Anda. Salin ke komputer Anda sendiri (baris di bawah, dijalankan di sana). Jika hilang, verifier Anda menjadi yang baru: kunci baru, penerimaan baru. Skrip dimulai dalam <strong style="color:var(--text)">mode uji</strong> (ALLOW_REAL_BIOMETRIC_DATA=false), seperti semua verifier saat ini; operasi nyata memerlukan keputusan tersendiri dan izin hukum.',
  'vg-help-d':'<strong style="color:var(--text)">“Server ini terlalu lemah”</strong>: berada di bawah perangkat keras minimum di atas. Gunakan server yang lebih besar. <strong style="color:var(--text)">“image tidak tersedia”</strong>: unduhan terputus, atau GitHub sebentar tidak dapat dijangkau. Jalankan lagi <code style="color:var(--teal)">bash einrichten.sh</code>. <strong style="color:var(--text)">“Port 80 sedang dipakai”</strong>: sudah ada server web yang berjalan. Gunakan server terpisah. <strong style="color:var(--text)">“HTTPS belum dapat dijangkau”</strong>: buka port 80 dan 443 di firewall penyedia, lalu jalankan lagi <code style="color:var(--teal)">bash einrichten.sh</code>. <strong style="color:var(--text)">“daftar koordinator tidak terbaca”</strong>: jaringan sebentar tidak dapat dijangkau. Coba lagi nanti. Jangan pernah mengirim kunci privat atau file .env kepada siapa pun.',
  'ubi-src-exit':'Pungutan keluar','ubi-src-exit-d':'2 % saat AEQ ditukar ke stablecoin. Yang Anda setorkan sendiri kembali bebas; orang juga menukar 3.000 AEQ per bulan tanpa pungutan. 100 % masuk ke pendapatan dasar. Mulai 26 Sep 2026.',  'ubi-src-tx':'Biaya transfer','ubi-src-tx-d':'Setiap transfer AEQ membayar 0,1% di atasnya. Orang membelanjakan 1.000 AEQ pertama per bulan tanpa biaya; usaha tidak membayar apa pun atas gaji. Seluruh biaya masuk ke sini.','pool-badge-v':'40% biaya swap','pool-badge-l':'30% biaya swap','pool-badge-u':'semua redistribusi','pool-next':'⏰ Berikutnya:','treasury-retired':'Bekas perbendaharaan dinonaktifkan sejak 24.09.2026: tidak menerima apa pun dan tidak ada yang bisa membayar darinya. Saldo tersisa:','x-flow-1':'● Transfer → 100% UBI','x-flow-2':'● Uang mengendap, keluar, batas → 100% UBI','x-flow-3':'● Swap → 30% UBI','x-flow-4':'40% validator · 30% LP',
  'x-consensus-ghostdag-knightdag':'◆ Konsensus: GHOSTDAG + KNIGHTDAG',
  'x-contract-code':'Kode kontrak',
  
  'x-network-consensus':'→ Jaringan / konsensus',
  'x-node-decentralization-roadmap':'Peta jalan desentralisasi node',
  'x-open-source-chain-logic':'Logika rantai sumber terbuka',
  'x-phase-0-now':'Tahap 0 (sekarang):',
  'x-phase-1-100-humans':'Tahap 1 (100+ orang):',
  'x-phase-2-10-000-humans':'Tahap 2 (10.000+ orang):',
  'x-phase-3-1m-humans-gini':'Tahap 3 (1 juta+ orang dan Gini &lt; 0,30):',
  'nr-intro':'Sejak restart 30 September 2026 satu validator memproduksi blok; yang kedua dijeda untuk sementara. Hanya manusia terdaftar yang dapat menjalankan node validator — ini persyaratan keamanan. Langkah di bawah adalah target yang terkait dengan fase protokol: protokol menetapkan fase secara otomatis, tetapi belum mewajibkan jumlah node minimum.',
  'nr-0':'Satu server memproduksi blok, dengan basis data dan server bukti sendiri; yang kedua dijeda untuk sementara. Kepercayaan melalui kode terbuka. Setiap manusia terdaftar dapat menjalankan node yang memeriksa setiap blok sendiri — satu perintah, tanpa stake. Produsen blok baru diterima secara manual sampai setiap node menghitung ulang setiap nilai sendiri.',
  'nr-1':'Lebih banyak operator node independen; masing-masing mendapat bagian dari pool validator (40% biaya tukar).',
  'nr-2':'Target: minimal 10 operator node independen.',
  'nr-3':'Target: BlockDAG yang sepenuhnya terdesentralisasi — tidak ada satu operator pun yang bisa menyensor atau menghentikan rantai.',
  'nr-outro':'Panduan langkah demi langkah ada di Jaringan → Jalankan Node: satu perintah di server sewaan, lalu konfirmasi sekali di aplikasi. Produsen blok mendapat bagian dari pool validator — semakin banyak node, semakin tangguh jaringan.',
  'x-protocol-mechanisms':'Mekanisme protokol',
  'x-what-happens-to-aeq-when':'Apa yang terjadi pada AEQ ketika seseorang meninggal atau menjadi tak berdaya secara permanen? Di Bitcoin dan kebanyakan mata uang kripto, dompet yang hilang berarti pasokan yang hilang selamanya — diperkirakan jutaan BTC tak terjangkau untuk selamanya. Aequitas mengatasinya dengan pemulihan ketidakaktifan bertahap: bila sebuah dompet tak menunjukkan aktivitas dalam waktu lama, saldonya berangsur kembali ke masyarakat lewat dana pendapatan dasar, sehingga pasokan yang benar-benar beredar tetap bermakna.',
  'x-what-if-someone-is-hospitalized':'Bagaimana bila seseorang dirawat di rumah sakit, dipenjara, atau berbulan-bulan tak bisa mengakses perangkatnya? Sistem orang kepercayaan memungkinkan orang terverifikasi lain memastikan bahwa pemilik dompet masih hidup, sehingga AEQ-nya tidak berpindah ke penitipan. Orang itu sama sekali tidak punya akses keuangan: ia hanya dapat memanggil satu fungsi yang mengatur ulang penghitung ketidakaktifan. Dalam keadaan apa pun ia tak dapat memindahkan, membelanjakan, atau mengakses dana.',
  'bv-desc':'Validator menjamin bahwa <strong style="color:var(--text)">angkanya cocok</strong>. Ia tidak menjamin satu hal yang menopang segalanya: bahwa <strong style="color:var(--text)">tak seorang pun mendaftar dua kali</strong>. Tanpa itu, “satu manusia, satu penghasilan” hanyalah slogan — buku besarnya benar sempurna dan sama sekali tak berharga. Hari ini janji itu bertumpu pada sangat sedikit mesin, dan setiap mesin yang Anda tambahkan membuatnya lebih sulit dipatahkan. Dua peran yang memikulnya — <strong style="color:var(--text)">verifier</strong> yang memutuskan apakah sebuah wajah sudah terdaftar, dan <strong style="color:var(--text)">koordinator</strong> yang mengumpulkan keputusan itu — adalah tugas terpisah. Koordinator saat ini dijalankan oleh operator jaringan; panduan ini menyiapkan sebuah verifier dengan satu perintah.',
  'bv-honest-d':'Bagian ini masih beta dan batasannya nyata. Perbandingan bersama memakai bahan kriptografis sekali pakai, dan satu pasokan saat ini menutup beberapa puluh pendaftaran sebelum perlu tambahan — jadi jalur rahasia ini membuktikan diri dulu dalam skala kecil, bukan jutaan. Bebannya juga tumbuh seiring jumlah orang yang terdaftar. Kami menerbitkan angka-angka ini alih-alih membulatkannya: sistem yang meminta wajah Anda tak berhak bersikap kabur tentang apa yang bisa dan belum bisa dilakukannya.',
  'bv-honest-t':'Di mana posisinya hari ini — terus terang',
  'bv-status-d':'Setiap orang terdaftar dapat menyiapkan verifier hari ini dengan perintah di bawah; semua kunci dibuat di server Anda sendiri. Verifier baru diterima ke dalam pemeriksaan <strong style="color:var(--text)">oleh operator secara manual</strong> (temuan audit K2, 30-09-2026): jika setiap kunci yang didaftarkan sendiri langsung dihitung, satu orang dengan cukup kunci dapat membentuk satu kuorum penuh sendirian. Operator memeriksa bahwa di balik setiap verifier ada manusia terdaftar dan bahwa ia hanya menjalankan satu. Sampai diterima, verifier Anda berjalan tetapi belum menerima permintaan.',
  'bv-status-t':'Status: terbuka — satu perintah, penerimaan oleh operator',
  'bv-title':'Menjalankan validator saja belum cukup — inilah alasannya',
  'bv-what-d':'Wajah tidak pernah dikirim kepada Anda sebagai gambar: gambar dibuang setelah pemeriksaan, dan mesin Anda hanya menyimpan cuplikan 64 byte (512 nilai ya/tidak) — cukup untuk mengenali orang yang kembali, tidak cukup untuk membangun ulang wajah. Ada mode terbagi di mana mesin Anda hanya memegang satu bagian aditif dari cuplikan itu — sendiri tak bisa dibedakan dari derau, dibandingkan bersama komite Anda sehingga tak seorang pun tahu lebih dari jawabannya. Mode itu sudah dibangun dan diuji tetapi <strong style="color:var(--text)">belum aktif</strong>, karena ambangnya belum pernah dikalibrasi. Sampai saat itu setiap verifier memegang cuplikan utuh, dan kami lebih suka mengatakannya daripada menyiratkan perlindungan yang belum Anda berikan.',
  'bv-what-t':'Apa yang akan Anda simpan — dan apa yang tak pernah Anda lihat',
  'bv-why-d':'Sebuah pendaftaran hanya diterima setelah <strong style="color:var(--text)">beberapa verifier yang berbeda</strong> menyaksikannya. Satu kunci curian tidak cukup — penyerang butuh satu komite penuh. Dan karena <strong style="color:var(--neon)">satu orang hanya boleh memegang satu kunci validator</strong>, membeli sebuah komite berarti menjadi sebanyak itu orang. Dengan 100 verifier, seseorang yang menguasai 10 punya peluang kurang dari 1 banding 1.000 untuk memiliki komite bertiga secara penuh. Setiap orang yang bergabung memperkecil angka itu. Inilah satu-satunya tempat di mana jumlah peserta <em>adalah</em> keamanannya. <strong style="color:var(--text)">Perhitungan ini mengandaikan satu manusia per kunci verifier.</strong> Untuk produksi blok rantai menegakkannya; untuk kunci verifier operator memeriksanya saat penerimaan, rantai belum. Sampai itu ada, angka di atas adalah batas atas keamanan, bukan pengukurannya.',
  'bv-why-t':'Mengapa setiap verifier tambahan membuat jaringan lebih sulit dirusak',
  'x-0-1-split-40-30':'0,1 % · pembagian 40/30/30',
  'x-0-8211-100-humans-sliding':'0 &#8211; 100 orang. Batas kekayaan bergeser 5x &#8594; 25x. Tahap fondasi.',
  'x-0-8211-2-years':'0 &#8211; 2 tahun',
  'x-0-perfect-equality':'0 = kesetaraan sempurna',
  'x-1-000-aeq-minted':'+1.000 AEQ diterbitkan',
  'x-1-000-aeq-per-human':'1.000 AEQ per orang',
  'x-10-000-8211-1m-humans':'10.000 &#8211; 1 juta orang. Target: minimal 10 operator node independen.',
  'x-100-8211-10-000-humans':'100 &#8211; 10.000 orang. Batas 25×. Target: lebih banyak operator node independen.',
  'x-100-maximum-concentration':'100 = pemusatan maksimum',
  'x-1m-humans-global-ubi-at':'1 juta+ orang dan Gini di bawah 0,30 — keduanya harus terpenuhi. Pendapatan dasar global berskala besar.',
  
  
  
  'x-active-validators':'Validator aktif',
  'x-add-aequitas-chain-to-metamask':'Tambahkan rantai Aequitas ke MetaMask untuk melihat saldo AEQ, mengirim transaksi, dan berinteraksi dengan kontrak V8 langsung dari peramban atau dompet ponsel Anda.',
  'x-admin-keys-or-governance-votes':'kunci admin atau pemungutan suara tata kelola',
  'x-aeq-activity':'AKTIVITAS AEQ',
  'x-aeq-reserve-tusd-reserve-k':'AEQ_reserve × tUSD_reserve = k (constant)',
  'x-aequitas-blockdag-nothing-wasted':'BlockDAG Aequitas — tidak ada yang terbuang',
  'x-aequitas-chain':'Aequitas Chain',
  'x-aequitas-chain-blockdag':'Rantai Aequitas (BlockDAG)',
  'x-aequitas-implements-this-mathematically-ever':'Aequitas menerapkannya secara matematis. Setiap manusia terverifikasi menerima tepat 1.000 AEQ — miliarder atau petani subsisten, tanpa pengecualian. Aturan tetap — pungutan uang menganggur, batas kekayaan, dan pendapatan dasar harian — mencegah ketimpangan menumpuk tanpa batas. Koefisien Gini dihitung dari saldo terkini dan bisa diperiksa siapa pun.',
  'x-aequitas-index-g-100':'Aequitas Index = G × 100',
  'x-aequitas-now':'Aequitas Now',
  'x-aequitas-proof-of-humanity-chain':'Aequitas — rantai bukti kemanusiaan',
  'x-android-apk-direct-download':'APK Android · unduhan langsung',
  'x-architecture':'Arsitektur',
  'x-automatic-on-chain':'otomatis, di rantai',
  'x-bitcoin-gini':'Bitcoin Gini',
  'x-blockdag-directed-acyclic-graph':'BlockDAG (graf berarah tanpa siklus)',
  
  'x-blockdag-proof-of-humanity':'BlockDAG + bukti kemanusiaan',
  'x-blue-score':'«skor biru»',
  'x-both-blocks-are-kept-ghostdag':'Kedua blok tetap disimpan — GHOSTDAG menyertakan yang bersamaan dan tetap menghitungnya dalam urutan kanonik.',
  'x-canonical-winner':'pemenang kanonik',
  'x-comparable-to-the-usa-0':'Sebanding dengan AS (~0,41) atau Prancis (~0,32). Dalam kisaran kebanyakan ekonomi maju.',
  'x-confirm-ward-is-alive':'✓ KONFIRMASI ORANG TERSEBUT MASIH HIDUP',
  'x-core-technology':'Teknologi inti',
  'x-daily-ubi-returns-to-all':'pendapatan dasar harian kembali ke semua orang terverifikasi',
  'x-demurrage-0-5-mo':'Pungutan uang menganggur (0,5–1%/bln)',
  
  'x-diagonal-line-perfect-equality':'garis diagonal = kesetaraan sempurna',
  'x-disconnect-wallet':'⊘ PUTUSKAN DOMPET',
  'x-distinct-proposers-recent-blocks':'Pengusul berbeda, blok terbaru',
  'x-distribution':'📈 Distribusi',
  'x-elliptic-curve':'Kurva eliptik',
  'x-entire-distribution':'seluruh distribusi',
  'x-evm-compatible':'Kompatibel dengan EVM',
  'x-fill-ghostdag-verdict-thin-ring':'Isian = putusan GHOSTDAG · cincin tipis = pengusul · satu kolom per ketinggian. Arahkan kursor ke blok untuk rinciannya.',
  'co-power-t':'Apa yang bisa dilakukan koordinator — dan apa yang tidak',
  'co-power-d':'Ia <strong style="color:var(--text)">tidak bisa menciptakan manusia</strong>. Tidak ada bio_hash sebelum beberapa verifier berbeda mengatestasinya, dan koordinator tidak memegang satu pun kunci mereka. Yang bisa ia lakukan adalah mengikat bio_hash yang <strong style="color:var(--text)">sudah ada</strong> ke sebuah dompet — sehingga yang tidak jujur dapat mengalihkan alokasi ke alamat pilihannya. Itu kuasa nyata, ia tumbuh dengan setiap koordinator tambahan, dan siapa pun yang menimbang kepercayaan perlu tahu bedanya.',
  'x-ghostdag-2018-one-true-order':'GHOSTDAG (2018) — satu urutan sah dari graf yang kusut',
  'x-ghostdag-knightdag':'GHOSTDAG + KnightDAG',
  'x-gini-coefficient':'Koefisien Gini',
  'x-gini-coefficient-0-1':'Koefisien Gini (0–1)',
  'x-gini-index-history':'Riwayat indeks Gini',
  'x-gini-target-scandinavian-level':'Target Gini (tingkat Skandinavia)',
  'x-github-open-source':'GitHub — Open Source',
  'x-go-1-24-chain-node':'Go 1.24 (chain) · Node.js (proof server)',
  'x-groth16-bn128':'Groth16 / BN128',
  'x-groth16-snarkjs-circom':'Groth16 / snarkjs / circom',
  'x-groth16-zkp-zero-knowledge':'ZKP Groth16 (tanpa pengetahuan)',
  'x-guardian-system-8212-human-failsafe':'Orang kepercayaan &#8212; pengaman manusiawi untuk dompet yang hilang',
  'x-hash-wallet':'Hash / dompet',
  'x-healthier-than-most-nations-on':'Lebih sehat daripada kebanyakan negara di dunia. Sebanding dengan Skandinavia (~0,27) dan Jerman (~0,31).',
  'x-higher-than-most-european-nations':'Lebih tinggi daripada kebanyakan negara Eropa — sebanding dengan Brasil (~0,53). Aturan tidak berubah mengikuti indeks; pungutan uang menganggur dan batas kekayaan bekerja terus-menerus.',
  'x-honest-limitation':'Keterbatasan yang diakui:',
  'x-why-sybil-resistance':'Mengapa resistensi Sybil?','x-how-it-works':'Cara kerjanya',
  'x-how-to-read-this-chart':'Cara membaca grafik ini:',
  'x-https-aequitas-digital-rpc':'https://aequitas.digital/rpc',
  'x-humans-could-register':'orang dapat mendaftar',
  'x-imagine-a-world-where-every':'«Bayangkan dunia tempat setiap orang di Bumi &#8212; tak peduli di mana ia lahir, bahasa apa yang ia gunakan, atau seberapa banyak uang orang tuanya &#8212; menerima pendapatan harian yang terjamin semata-mata karena ia manusia. Bukan sebagai sedekah. Sebagai hak matematis, ditegakkan oleh kode yang tak bisa dibatalkan pemerintah atau perusahaan mana pun.»',
  'x-inactive-escrow':'Penitipan karena ketidakaktifan',
  'x-inactivity-timeline':'Lini masa ketidakaktifan',
  'x-ip4-84-247-160-213':'/ip4/84.247.160.213/tcp/4001/p2p/12D3KooWFQyUpthkkVAii4ayMX4wpFGjDaGJxkNQXRBrmC2kx1gc',
  'x-bio-hash-random':'nilai acak, diterbitkan setelah pemeriksaan wajah (tidak diturunkan dari wajah)',
  'x-key-protections':'Perlindungan utama:',
  'x-knightdag-2026-aequitas-s-own':'◆ KNIGHTDAG (2026) — pengembangan Aequitas sendiri melampaui GHOSTDAG ber-K tetap',
  'x-knightdag-secured':'· diamankan KnightDAG',
  'x-libp2p-bootstrap-addresses':'LIBP2P BOOTSTRAP ADDRESSES',
  'x-libp2p-go-implementation':'libp2p (Go implementation)',
  'x-like-scandinavia-0-27':'Seperti Skandinavia (~0,27)',
  'x-liquidity-pool-30':'Kolam likuiditas (30 %)',
  'x-loading-blocks':'Memuat blok…',
  'x-seite-neueste':"Terbaru",
  'x-seite-neuer':"← Lebih baru",
  'x-seite-aelter':"Lebih lama →",
  'x-seite-gehe':"Ke tinggi",
  'x-pq-stempel':'Stempel tahan kuantum: produsen juga menandatangani blok ini dengan ML-DSA-65 (setiap blok ke-60). Setiap node memeriksanya.',
  'x-qg-titel':"Uang kuantum terdesentralisasi",
  'x-qg-k-status':"Status",
  'x-qg-k-saetze':"Set parameter (diaktifkan oleh ⅔ verifikator)",
  'x-qg-k-noten':"Uang kertas terdaftar",
  'x-qg-k-gedeckt':"Jaminan di kumpulan",
  'x-qg-k-topf':"Alamat kumpulan (tidak ada kunci)",
  'x-qg-hinweis':"Siapa pun dapat mencetak uang kertas kuantum; rantai mendaftarkannya sekali, dengan jaminan dalam AEQ, dan setiap penerima memeriksanya sendiri. Set parameter hanya diaktifkan oleh ⅔ verifikator setelah perangkat keras kuantum dapat menyimpan uang kertas lebih lama dari durasi pembayaran — pada chip nyata saat ini uang kertas bertahan sekitar 20 µs. Sampai saat itu Aequitas melindungi diri dengan tanda tangan pasca-kuantum.",
  'x-qg-aktiv':"aktif di jaringan utama",
  'x-qg-ab':"aktif di jaringan utama mulai",
  'x-qg-wartet':"Belum ada set parameter yang diaktifkan – uang kertas baru dapat didaftarkan setelah itu",
  'x-loading-topology':'Memuat topologi…',
  'x-loading-transactions':'Memuat transaksi…',
  'x-lorenz-curve':'Lorenz Curve',
  'x-lorenz-curve-aeq-distribution-across':'Kurva Lorenz — distribusi AEQ di antara orang-orang',
  
  'x-metamask-mobile-if-aeq-balance':'📱 MetaMask Mobile: jika saldo AEQ tampak 0 setelah pendaftaran, buka Pengaturan → Jaringan → hapus rantai Aequitas → tambahkan lagi lewat situs ini',
  'x-metamask-mobile-if-aeq-shows':'📱 MetaMask Mobile: jika AEQ tampak 0 setelah ditambahkan, hapus jaringannya dan tambahkan lagi dengan tombol di atas.',
  'x-money-exists-because-people-exist':'Uang ada karena manusia ada. Maka setiap orang seharusnya memiliki bagian yang sama, semata karena ia manusia.',
  'x-money-exists-because-people-exist-2':'«Uang ada karena manusia ada. Tidak lebih, tidak kurang.»',
  'x-most-unequal-currency-ever':'Mata uang paling timpang sepanjang masa',
  'x-multi-validator-network':'Jaringan dengan banyak validator',
  'x-n-lt-10-not-yet':'⚠ N&lt;10: belum bermakna',
  'x-no-snapshots-yet-first-one':'Belum ada catatan — yang pertama disimpan setelah pembagian berikutnya.',
  'x-no-stake-blockchain':'Blockchain tanpa jaminan',
  'x-one-human-one-wallet-1':'Satu orang = satu dompet = 1.000 AEQ',
  'x-p2p-protocol':'Protokol P2P',
  'x-paid-out-daily':'dibayarkan setiap hari',
  'x-permanent-on-chain':'Permanen · di rantai',
  'x-phase-roadmap-8212-the-path':'Peta jalan bertahap &#8212; jalan menuju skala global',
  'x-phase-transitions-are-automatic-8212':'Protokol menetapkan fase secara otomatis — fase 0 sampai 2 menurut jumlah manusia, fase 3 hanya bila ada 1 juta manusia dan Gini di bawah 0,30. Tanpa voting tata kelola, tanpa kunci admin. Fase hanyalah status: batas kekayaan dan pungutan uang menganggur tidak bergantung padanya, dan target node belum ditegakkan oleh kode.',
  'x-postgresql-persistent':'PostgreSQL (persisten)',
  'x-protocol-v7':'📜 Protocol V8',
  'x-provide-aeq-tusd-liquidity-to':'Sediakan likuiditas AEQ / tUSD untuk memperoleh 30 % dari seluruh biaya penukaran, dibagikan setiap hari.',
  'x-recorded-after-each-ubi-distribution':'Dicatat setelah setiap pembagian pendapatan dasar. Menunjukkan bagaimana kesetaraan berkembang seiring jaringan tumbuh. Makin rendah makin baik — targetnya Gini di bawah 0,30.',
  'x-redistribution':'REDISTRIBUSI',
  'x-run-a-node':'⚙️ Jalankan node',
  'x-run-a-verifier':'⚙️ Jalankan verifier',
  'x-set-guardian':'🛡 TETAPKAN ORANG KEPERCAYAAN',
  'x-swap-fees-0-1':'Biaya transfer & swap (0,1%)',
  'x-sybil-resistance-8212-current-state':'Ketahanan Sybil &#8212; keadaan sekarang, sejujurnya',
  'x-the-4-redistribution-mechanisms':'3 dana redistribusi',
  'x-the-core-innovation':'Gagasan intinya',
  'x-the-matching-threshold-has-not':'Ambang kecocokan belum dikalibrasi terhadap pengambilan gambar nyata',
  'x-the-vision-8212-a-global':'Visinya &#8212; protokol pendapatan dasar sedunia',
  'x-the-year-is-2009-satoshi':'Tahun 2009. Satoshi Nakamoto merilis Bitcoin. Untuk pertama kalinya nilai dapat berpindah antara dua orang tanpa bank. Sebuah revolusi sejati. Tetapi hampir seketika ada yang melenceng.',
  'x-this-is-not-a-0815':'Ini bukan blockchain biasa yang menghasilkan satu blok pada satu waktu. Aequitas menjalankan BlockDAG sungguhan, diurutkan oleh GHOSTDAG — dan sejak 2026 diamankan oleh KnightDAG, pengembangan adaptif miliknya sendiri. Pada mekanisme inilah setiap saldo, setiap pembayaran, dan setiap batas kekayaan akhirnya bergantung, agar ada satu riwayat yang disepakati.',
  
  'x-traditional-blockchain-wasted-work':'Blockchain tradisional — kerja yang terbuang',
  'x-trusted-verified-human':'orang terverifikasi yang tepercaya',
  'x-two-validators-produce-at-once':'Dua validator memproduksi bersamaan → satu menang, satu dibuang — kerja yang hilang, dan itu membatasi seberapa cepat jaringan dapat melaju dengan aman.',
  'x-ubi-pool-20':'Dana pendapatan dasar',
  'x-validators-pool-40':'Dana validator (40 %)',
  'x-view-source-on-github':'🐙 Lihat kode di GitHub',
  'x-wealth-cap-multiplier-bootstrap-slider':'Pengali batas kekayaan — penggeser tahap awal',
  'x-wealth-cap-overflow':'Kelebihan di atas batas kekayaan',
  'x-wealth-distribution-analysis':'Analisis distribusi kekayaan',
  'x-what-happens-when-someone-is':'Apa yang terjadi bila seseorang dirawat di rumah sakit, dipenjara, atau meninggal? Di sebagian besar sistem kripto, dompet yang hilang hilang selamanya. Aequitas punya pemulihan ketidakaktifan berlapis tiga.',
  'x-what-is-a-guardian':'Apa itu orang kepercayaan?',
  'x-what-is-and-is-not':'Apa yang bersifat pribadi dan apa yang tidak:',
  'x-what-would-a-cryptocurrency-look':'«Seperti apa mata uang kripto yang dirancang sejak awal agar adil bagi setiap manusia?»',
  'x-why-a-normal-blockchain-isn':'Mengapa blockchain biasa tidak cukup',
  'x-worse-than-any-country-on':'Lebih buruk daripada negara mana pun (rekor Afrika Selatan: ~0,63). Mendekati Bitcoin (~0,85). Dengan sedikit manusia terdaftar hal ini cepat terjadi; aturannya tetap sama.',
  'x-year-2-180d':'Tahun 2 +180 h',
  'x-zk-device-key-proof':'Bukti ZK kunci perangkat',
  'swap-price-flat':'Tidak ada transaksi pada periode ini — harga tidak bergerak. Grafiknya berfungsi; pasarnya yang sepi.',
  'logo-sub':'BUKTI KEMANUSIAAN','phase0-badge':'Beta · pemeriksaan wajah','nav-register':'Daftar','foot-launched':'Dimulai ulang dari nol pada 15 Nov 2026','foot-phase':'Beta','foot-quote':'Uang ada karena manusia ada. Tidak lebih, tidak kurang.',
  'nav-home':'Beranda','nav-why':'Mengapa Aequitas','nav-biz':'Untuk usaha','nav-how':'Cara kerja','nav-join':'Bergabung','nav-trans':'Transparansi','nav-explorer':'Explorer','nav-equality':'Kesetaraan','nav-network':'Jaringan','nav-exchange':'Tukar',
  'reg-title':'🔐 Daftar sebagai Manusia Terverifikasi',
  'reg-disclaimer':'Beta: setiap pendaftaran memerlukan atestasi bertanda tangan dari layanan pencocokan independen — ponsel kedua tidak memberi wajah yang sama akun kedua. Sejak 3 Oktober 2026 hanya satu layanan pencocokan yang berjalan (server kedua dimatikan); sampai layanan kedua berjalan lagi, paling banyak 25 pendaftaran baru per hari diterima. Sejak restart 30 September 2026 hal ini berlaku untuk setiap akun di jaringan. Yang belum benar: tingkat kesalahan belum dikalibrasi (untuk itu perlu ~1.000 pasangan penipu). Keaktifan: hari ini hanya tugas lirikan yang mengikat; kilatan warna, denyut, dan paralaks diukur tetapi belum menentukan. Bacalah “satu orang, satu akun” sebagai “diperiksa, dengan batasan yang disebutkan” — bukan sebagai “mustahil diakali”. Dalam jangka panjang, Aequitas akan mengandalkan pemindaian iris untuk benar-benar menjamin satu orang, satu pendaftaran. Cara menerapkannya secara andal dan menjaga privasi sedang dikerjakan sekarang; perangkat keras dan jadwalnya belum diputuskan.',
  'reg-disc-sum':'Peringatan beta: apa yang sudah berlaku dan apa yang belum (buka)',
  'beta-why':'<strong>Untuk apa beta ini:</strong> menguji apakah seseorang bisa dikenali kembali tanpa ada yang menyimpan fotonya atau templat wajah utuh. Foto dan deskripsi wajah lengkap dihapus dalam beberapa detik; setiap layanan pencocokan hanya menyimpan cuplikan 64 byte (512 nilai ya/tidak). Wajah tidak dapat direkonstruksi darinya, tetapi cuplikan itu mengenali pendaftaran kedua oleh orang yang sama. Ini fondasi untuk pemindaian iris, yang dirancang bekerja dengan prinsip yang sama. <strong>Keadaan saat ini:</strong> setiap layanan masih memegang cuplikan utuh; membaginya agar tidak ada layanan yang memegangnya utuh sudah dibangun dan diuji tetapi belum aktif, dan laju kesalahan belum dikalibrasi.',
  'reg-sub':'Bergabunglah dengan jaringan Aequitas dan terima hibah awal 1.000 AEQ. Pendaftaran sekali dan permanen. Ini masih beta: diperiksa, dengan batas yang disebutkan — lihat peringatan beta di bawah.',
  'app-title':'PENDAFTARAN HANYA MELALUI APLIKASI ANDROID',
  'app-text':'Pendaftaran hanya berlangsung di aplikasi Android: pengambilan wajah singkat, diperiksa oleh layanan pencocokan independen (saat ini satu; biasanya setidaknya dua). Setelah itu <strong style="color:var(--gold)">1.000 AEQ dikreditkan otomatis</strong>. Apa yang disimpan dan tidak: langkah 1 dan pemberitahuan beta di bawah.',
  's1t':'Hubungkan','s1d':'Aplikasi merekam wajah Anda dan urutan keaktifan singkat (berkedip, melirik ke sisi acak, kilatan warna) lalu mengirimkannya ke layanan pencocokan (saat ini satu, lihat pemberitahuan beta). Layanan itu membandingkan wajah dengan semua yang terdaftar dengan wajah. Foto dibuang dalam hitungan detik; hanya cuplikan 64 byte yang disimpan.',
  's2t':'Buktikan','s2d':'Bukti ZK Groth16 mengikat bio_hash Anda ke dalam sebuah komitmen (Poseidon dari bio_hash, dompet, dan salt) tanpa mengungkapkannya. Server bukti hanya menerbitkannya dengan pengikatan dompet dan atestasi bertanda tangan dari layanan pencocokan (saat ini satu), dan nullifier hanya bisa dipakai sekali — wajah yang sama tidak dihitung dua kali.',
  's3t':'Terima','s3d':'Pendaftaran dikonfirmasi di BlockDAG Aequitas dalam 1 detik · 1.000 AEQ dikreditkan seketika · identitas Anda dicatat permanen sebagai manusia terverifikasi',
  'priv-bar':'🔒 Beta · Pemeriksaan wajah oleh layanan pencocokan independen (saat ini satu) · Wajib atestasi bertanda tangan · ZKP Groth16 · Hanya cuplikan 64 byte yang disimpan',
  'conn-wallet':'DOMPET TERHUBUNG','proof-recv':'⚡ BUKTI ZK DITERIMA','proof-hint':'Hubungkan dompet untuk mendaftar',
  'btn-conn':'🦊 HUBUNGKAN METAMASK','btn-reg':'🔐 DAFTAR ON-CHAIN','reg-apk-note':'Pendaftaran memerlukan aplikasi dengan pemeriksaan wajah (app.apk dari situs ini; gunakan versi terbaru agar penolakan menampilkan kode keberatannya).',
  'btn-wc':'🔗 HUBUNGKAN WALLETCONNECT',
  'reg-log-hint':'// Aplikasi mendaftarkan Anda sendiri. Tombol di atas hanya diperlukan jika Anda tiba di sini lewat tautan berisi bukti yang sudah jadi.',
  'reg-details':'Detail Pendaftaran','k-network':'Jaringan','k-chainid':'ID Rantai','k-grant':'Hibah UBI',
  'k-fee':'Biaya Gas','free':'Biaya protokol 0,1% — tanpa gas EVM','k-limit':'Pendaftaran','k-limit-v':'Sekali per orang · permanen · tidak dapat diubah',
  'k-bio':'Wajah','never-stored':'Foto dibuang dalam hitungan detik — setiap layanan pencocokan hanya menyimpan cuplikan 64 byte',
  'k-proof':'Sistem Bukti','k-conf':'Konfirmasi','k-conf-v':'Dalam 1 detik (1 blok)',
  'k-sybil':'Perlindungan Sybil','k-sybil-v':'Satu identitas per orang · terikat wajah, ambang belum dikalibrasi',
  's-height':'Tinggi Blok',
  's-humans':'Manusia Terverifikasi',
  's-supply':'Total Pasokan',
  's-uptime':'Waktu Aktif',
  'k-chain':'Nama Rantai','k-symbol':'Simbol','k-btime':'Waktu Blok',
  'k-cons':'Konsensus','k-storage':'Penyimpanan','k-dec':'Desimal',
  'btn-add-mm':'+ TAMBAHKAN JARINGAN AEQUITAS',
  'humans-title':'Manusia Terverifikasi di Aequitas Chain',
  'h-what':'Apa itu Manusia Terverifikasi?','h-what-t':'Manusia Terverifikasi adalah alamat dompet yang terbukti milik seseorang yang wajahnya belum terdaftar. Layanan pencocokan independen harus sepakat secara kuorum, dan hanya bukti ZK Groth16 yang sampai ke rantai — tanpa gambar dan tanpa templat. <strong style="color:var(--gold)">Sampai 2026-08-23 ini memverifikasi satu perangkat, bukan satu orang; kini tidak lagi.</strong>',
  'h-zkp':'Sistem Bukti ZK','h-zkp-t':'Aequitas memakai Groth16 di BN128 — kurva yang sama dengan Ethereum dan Zcash. Bukti: ~200 byte. Verifikasi: ~10 ms. commitment = Poseidon(bioHash, wallet, deviceSalt), nullifier = Poseidon(bioHash). Nullifier berasal dari wajah, bukan dari ponsel: perangkat kedua tidak membuat orang yang sama bisa mendaftar lagi, dan kehilangan ponsel tidak menghilangkan pendaftaran Anda. Poseidon dipakai alih-alih perkalian karena nullifier sirkuit terdahulu dapat dibalik — siapa pun bisa memulihkan bioHash darinya.',
  'h-sybil':'Ketahanan Sybil — Kondisi Saat Ini','h-sybil-t':'Server bukti menolak pendaftaran tanpa pengesahan bertanda tangan dari layanan pencocokan (saat ini satu) — jadi wajah yang sama tidak bisa didaftarkan dua kali, juga lintas perangkat, sesuatu yang tak pernah bisa dilakukan kunci perangkat. Sejak restart 30 September 2026 setiap akun di jaringan telah melewati pemeriksaan ini. Batasan yang disebutkan: ambang pencocokan belum dikalibrasi dengan tangkapan nyata: kriptografinya tepat, biometri di bawahnya adalah pengukuran yang tingkat kesalahannya belum diukur. Liveness: hari ini hanya tugas tatapan yang mengikat; kilatan warna, denyut, dan paralaks diukur dan akan menentukan setelah dikalibrasi.',
  'h-global':'Inklusi Keuangan Global','h-global-t':'Tidak perlu rekening bank, kartu kredit, atau pengalaman kripto sebelumnya. Cukup ponsel Android dengan kamera. Aequitas dirancang agar dapat diakses setiap manusia di Bumi.',
  'h-bio-hw':'Peta Jalan Verifikasi Identitas','h-bio-hw-t':'Saat ini (Beta): pemeriksaan wajah oleh layanan pencocokan independen yang mayoritasnya harus setuju (sejak 3 Oktober 2026 hanya satu yang berjalan, sehingga paling banyak 25 pendaftaran baru per hari diterima sampai layanan kedua berjalan), dan server bukti yang menolak pendaftaran tanpa atestasi bertanda tangan dari layanan itu. Hanya cuplikan 64 byte yang disimpan, tidak pernah foto atau templat utuh. Ambang batas belum dikalibrasi dengan rekaman nyata — untuk itu perlu sekitar 1.000 pasangan penipu sebelum angka apa pun disebutkan. Direncanakan: kalibrasi itu, keaktifan yang mengikat dari sinyal yang sudah diukur (kilatan warna, denyut, paralaks), pemberian bertahap untuk rekaman yang meragukan, dan pemeriksaan duplikat di mana tidak ada layanan yang bahkan memegang cuplikan utuh. Dalam jangka panjang, Aequitas akan mengandalkan pemindaian iris untuk benar-benar menjamin satu orang, satu pendaftaran. Cara menerapkannya secara andal dan menjaga privasi sedang dikerjakan sekarang; perangkat keras dan jadwalnya belum diputuskan.',
  'reg-humans':'Manusia Terdaftar','h-desc':'Setiap alamat di bawah adalah manusia terdaftar yang dikreditkan tepat 1.000 AEQ. Setiap pendaftaran telah melalui pemeriksaan wajah terhadap semua pendaftaran sebelumnya oleh layanan independen, dibuktikan dengan bukti ZK — sejak restart 30 September 2026 tanpa kecuali. Register ini permanen, tidak dapat diubah, dan ada di chain.',
  'no-humans':'Belum ada manusia terdaftar.\n\nUnduh Aplikasi Android Aequitas dan jadilah yang pertama!',
  'reg-stats':'Statistik Registri','total-humans':'Total Manusia',
  'idx-title':'Indeks Aequitas — Skor Kesetaraan Ekonomi Real-Time',
  'idx-desc':'Indeks Aequitas mengukur ketidaksetaraan ekonomi semua manusia terverifikasi secara real-time. Diturunkan dari koefisien Gini distribusi saldo on-chain. 0 = kesetaraan sempurna. 100 = ketidaksetaraan maksimum.',
  'curr-idx':'Indeks Saat Ini','bar-0':'0 — Kesetaraan Sempurna','bar-100':'100 — Maks. Ketidaksetaraan','wcap-lbl':'Batas Kekayaan Saat Ini:','wcap-mult':'Pengganda:','wcap-avg':'Bagian adil:',
  'gini':'Koefisien Gini','gini-desc':'0 = setara · 1 = tidak setara',
  'supply-desc':'Selalu = Manusia × 1.000 AEQ',
  'phase':'Fase Protokol','phase-desc':'Otomatis berdasarkan jumlah manusia',
  'humans-desc':'Pendaftaran terverifikasi wajah',
  'pools-title':'Pool Redistribusi',
  'pools-desc':'Biaya transfer 100% masuk UBI. Biaya swap dibagi 40% validator / 30% penyedia likuiditas / 30% UBI. Pungutan uang mengendap, pungutan keluar 2% dan kelebihan di atas batas 100% masuk UBI. Tidak ada yang bisa membayar dari pool, bahkan dengan kuncinya; hanya protokol yang membagikan, setiap hari.',
  'vel-pool':'Pool Validator','vel-pool-desc':'40% biaya swap → setiap manusia terverifikasi yang menjalankan validator mendapat bagian yang sama, hanya ditimbang menurut menit node-nya online hari itu.',
  'liq-pool':'Pool Likuiditas','liq-pool-desc':'30% biaya swap → penyedia likuiditas AEQ/tUSD, sebanding dengan bagian LP mereka. Likuiditas lebih dalam = dampak harga lebih kecil bagi semua.',
  'ubi-pool':'Pool UBI','ubi-pool-desc':'100% biaya transfer + 30% biaya swap + 100% pungutan uang mengendap, pungutan keluar, dan kelebihan di atas batas → dibagi rata kepada semua manusia terverifikasi setiap 24 jam.',
  'phases-title':'Fase Protokol',
  'demurrage-title':'Pungutan uang mengendap: dorongan untuk berputar',
  'demurrage-desc':'Sejak 26 September 2026, uang yang menganggur dikenai pungutan kecil yang bergantung pada jenis akun. Kehidupan sehari-hari dan tabungan biasa tidak tersentuh, dan pungutan masuk 100% ke pendapatan dasar.',
  'dem-rate-k':'Tarif','dem-rate-v':'Orang: 0,5%/bulan di atas 5.000 AEQ · Usaha: 0,5%/bulan di atas 1,5 bulan omzet, 1% di atas 3 bulan omzet · Alamat lain: 1%/bulan',
  'dem-grace-k':'Jumlah bebas','dem-grace-v':'Orang: tabungan 5.000 AEQ · Usaha: 1,5 bulan omzet, minimal 2.000 AEQ; enam bulan pertama tidak pernah lebih dari seorang manusia (hingga 25.000 AEQ), sekali per orang setahun',
  'dem-reset-k':'Omzet','dem-reset-v':'Rata-rata 90 hari terakhir, atau 12 bulan terakhir bila lebih tinggi (usaha musiman). Pembelian dihitung hingga 9.000 AEQ per orang per kuartal; antarusaha hanya surplus yang dihitung, jadi putaran tidak menambah apa pun; upah, setoran sendiri, dan penukaran ke AEQ tidak dihitung',
  'dem-dest-k':'AEQ yang meluruh pergi ke','dem-dest-v':'Pool UBI (100%) — dibagi rata untuk semua manusia',
  'dem-warn-k':'Transparansi','dem-warn-v':'Perkiraan pungutan per bulan ditampilkan untuk setiap alamat (/api/wirtschaft/konto); diselesaikan sekali sehari, sebelum pendapatan dasar dibayarkan',
  'story-title':'Kisah Aequitas — Mengapa Ini Ada',
  'nodes-title':'Node Aktif — Topologi Jaringan Saat Ini','nodes-desc':'Jaringan Aequitas saat ini beroperasi pada beberapa node yang tersebar secara geografis (jumlah saat ini di atas). Semuanya berpartisipasi dalam produksi blok, sinkronisasi status, dan layanan API. Jaringan dirancang untuk mendukung node tambahan — operator mana pun dapat bergabung.',
  'run-node-title':'Jalankan Node Anda Sendiri — Bantu Amankan Jaringan',
  'run-node-desc':'Setiap manusia terdaftar dapat menjalankan node Aequitas — tanpa stake, tanpa pengetahuan kripto, satu perintah. Node menyimpan seluruh rantai dan memeriksa setiap blok sendiri. Anda menghubungkannya dengan diri Anda lewat satu konfirmasi di aplikasi; kunci privat wallet Anda tidak pernah masuk ke server. <strong style="color:var(--text)">Satu manusia, satu validator:</strong> node yang operatornya bukan manusia terdaftar ditolak. Produsen blok saat ini diterima secara manual oleh operator, sampai setiap node menghitung ulang setiap nilai blok sendiri. Mereka menerima bagian harian dari Validators Pool (40% dari semua biaya swap), ditimbang hanya menurut menit dalam sehari saat node mereka ikut serta.',
  'bootstrap-title':'Jalankan Node Anda Sendiri','bootstrap-desc':'Siapa pun dapat bergabung dengan jaringan Aequitas dengan menjalankan node. Unduh panduan node untuk instruksi langkah demi langkah.',
  'tech-title':'Spesifikasi Teknis','mm-config':'Konfigurasi MetaMask',
  'k-lang':'Bahasa','k-src':'Kode Sumber','evm-yes':'Ya — JSON-RPC /rpc · Kompatibel MetaMask',
  'proto-label':'Protokol Aequitas V8 — Dokumentasi Teknis',
  'ca-title':'Alamat Kontrak','ca-text':'Rantai: Aequitas Chain (ID: <span class="aeq-cid-voll">—</span>)<br>RPC: __RPC__<br><br>BioVerifier: 0xc369D27b49DE017d113Bbcb9A1884a9e745B6BE2<br>AequitasV8: 0x20D271028f32577FCd07b4583A8e0E4eBBdB4F78',
  'ca-desc':'AequitasV8 menyimpan register manusia: setiap nullifier dan setiap commitment tepat satu kali, serta siapa manusia yang terdaftar. Selain itu, ia menampilkan saldo ke dompet (tampilan ERC-20). Semua yang lain — saldo, pendapatan dasar, batas kekayaan, pungutan, biaya — dibukukan oleh chain sendiri (Go L1): transfer ke kontrak dicegat sebelum EVM dan dibukukan di sana, dalam kurang dari sedetik, tanpa gas EVM, biaya 0,1%.<br><br>Sebuah pendaftaran butuh tiga hal: bukti zero-knowledge Groth16 yang dibuat di ponsel, pengesahan bertanda tangan dari pemeriksaan wajah, dan tanda tangan orang itu sendiri (EIP-712) atas tepat bukti ini, jaringan ini, dan tenggat waktu. Kontrak BioVerifier memeriksa bukti di chain dalam sekitar 10 ms, dan chain menolak nullifier apa pun yang sudah dikenalnya — tanpa pernah mengetahui nama, identitas, atau data biometrik.<br><br>Yang baru di sini: register ini tidak punya pemilik, fungsi admin, maupun jalur upgrade, dan kode yang menjalankannya terbuka serta dapat dibangun ulang dari repositori ini. Yang masih memerlukan kepercayaan adalah operasi node itu sendiri, dan cara jujur menguranginya adalah lebih banyak validator dan verifier independen, bukan kalimat yang lebih keras di sini.',
  'poa-title':'1. BUKTI KEHIDUPAN — Pemulihan Saldo Tidak Aktif','poa-text':'<p>Apa yang terjadi dengan AEQ ketika orang meninggal atau menjadi tidak mampu secara permanen? Di Bitcoin, dompet yang hilang berarti pasokan yang hilang selamanya. Aequitas menyelesaikan ini melalui sistem pemulihan ketidakaktifan multi-tahap: jika dompet tidak menunjukkan aktivitas untuk jangka waktu yang lama, saldonya secara bertahap dikembalikan ke komunitas melalui pool UBI.</p>',
  'poa-box':'Tahun 0–2: Penggunaan normal — tanpa batasan<br>Tahun 2: Peringatan 1 — Guardian dapat merespons atas nama<br>Tahun 2+60h: Peringatan 2 — urgensi meningkat<br>Tahun 2+120h: Peringatan 3 — pemberitahuan terakhir<br>Tahun 2+180h: AEQ dipindahkan ke ESCROW pribadi (masih dapat dipulihkan)<br>Tahun 4: Jika masih tidak aktif — ESCROW dirilis ke Pool UBI',
  'guard-text':'<p>Bagaimana jika seseorang dirawat di rumah sakit atau tidak dapat mengakses perangkatnya selama berbulan-bulan? Sistem Guardian memungkinkan orang terpercaya — manusia terverifikasi lainnya — mengonfirmasi bahwa pemilik dompet masih hidup. Guardian memiliki nol akses keuangan: hanya dapat memanggil satu fungsi yang mereset timer ketidakaktifan. Tidak dapat memindahkan, membelanjakan, atau mengakses dana dalam keadaan apapun.</p>',
  'guard-box':'1 Guardian per manusia · harus manusia terverifikasi di Aequitas<br>Guardian HANYA dapat memanggil confirmAlive() — nol hak transaksi<br>Guardian TIDAK DAPAT memindahkan dana, mentransfer AEQ, atau mengakses dompet<br>Maksimal 3 wali per Guardian · Kunci waktu 7 hari · Tanpa hubungan melingkar',
  'dem-title':'3. PUNGUTAN UANG MENGENDAP: mekanisme anti-penimbunan',
  'dem-box':'Orang: 0,5%/bulan hanya atas bagian di atas 5.000 AEQ; kehidupan sehari-hari dan tabungan tetap utuh<br>Usaha: hingga 1,5 bulan omzet bebas (minimal 2.000 AEQ), lalu 0,5%/bulan, di atas 3 bulan omzet 1%/bulan<br>Alamat lain: 1%/bulan, paling banyak 250 AEQ<br>Diselesaikan setiap hari, 100% ke pendapatan dasar (tidak dibakar)',
  'dem-text':'<p>Preseden sejarah: eksperimen Wörgl (Austria, 1932) memakai mata uang demurrage dan menurunkan pengangguran 25% dalam setahun. Chiemgauer (Jerman, 2003) telah berjalan sukses lebih dari 20 tahun dengan mekanisme serupa.</p><p>Aturan ini berlaku sejak 26 September 2026 dan berlaku tanpa perubahan di jaringan yang dimulai ulang pada 30 September 2026.</p>',
  'cap-title':'4. BATAS KEKAYAAN — Penerapan Keadilan Matematis','cap-box':'Batas untuk manusia: max(5,min(N,25))× bagian adil (1.000 AEQ)<br>1–4 orang: 5× · +1× per orang · mulai 25: 25× selamanya<br>Kelebihan langsung didistribusikan ulang · Bisnis: tanpa batas tetap, membayar pungutan uang mengendap · Alamat lain: paling banyak 250 AEQ',
  'ubi-title':'5. PENDAPATAN DASAR UNIVERSAL — Redistribusi Harian','ubi-box':'Sumber: biaya transfer (100%) · biaya swap (30%) · pungutan uang mengendap · pungutan keluar (2%) · kelebihan di atas batas · escrow tidak aktif<br><br>Harian: pool UBI dibagi rata kepada semua manusia terdaftar. Setelah setiap pembagian pool kembali nol dan terisi lagi terus-menerus.',
  'inf-title':'6. TANPA INFLASI ALGORITMIK — Formula Pasokan Tetap','inf-box':'SATU-SATUNYA aturan yang menciptakan AEQ baru: manusia terverifikasi baru mendaftar.<br><br>Total Pasokan = Manusia Terverifikasi × 1.000 AEQ<br><br>Jujur, selama beta: aturan ini diterapkan oleh node yang membuat blok, dan saat ini itu satu node milik operator dengan satu layanan pencocokan. Node lain belum bisa memeriksa sendiri bahwa sebuah pendaftaran lolos pemeriksaan wajah. Sampai pemeriksaan itu menjadi bagian dari konsensus, operator bisa menciptakan AEQ. Tidak ada alokasi pendiri.',
  'phases-desc':'Batas untuk manusia pada Fase 0 memakai pengali awal: max(5, min(N, 25))× bagian adil (1.000 AEQ per orang). Dengan 1–4 orang: 5×. Setiap orang baru menambah 1×. Mulai 25 orang: tetap 25× = 25.000 AEQ selamanya. Semua transisi berjalan otomatis menurut jumlah manusia. Batas ini hanya berlaku bagi manusia: bisnis tidak punya batas tetap dan membayar pungutan uang mengendap; alamat lain paling banyak memegang 1.000 AEQ.',
  'p0':'Bootstrap · &lt;100 manusia · Batas Kekayaan: max(5,min(N,25))× rata-rata · Meluncur 5×→25× hingga manusia ke-25 · Saat ini aktif',
  'p1':'Pertumbuhan · 100–10.000 manusia · Batas Kekayaan: 25× bagian adil = 25.000 AEQ',
  'p2':'Stabilitas · 10.000–1M manusia · Batas Kekayaan: 25× bagian adil = 25.000 AEQ',
  'p3':'Kematangan · 1 juta+ orang dan Gini di bawah 0,30 · Batas Kekayaan: 25× bagian adil = 25.000 AEQ',
  'wealth-cap-explain':'Batas untuk manusia pada Fase 0 (awal) adalah max(5, min(N, 25))× bagian adil 1.000 AEQ, dengan N = manusia terdaftar. 1–4 orang: 5×. Setiap orang baru menambah 1×. Mulai 25: 25× = 25.000 AEQ selamanya. Bisnis tidak punya batas tetap (membayar pungutan uang mengendap); alamat lain paling banyak 1.000 AEQ.',
  'btn-download-app':'UNDUH APLIKASI AEQUITAS',
  'swap-title':'🔄 Tukar AEQ ↔ tUSD','swap-sub':'Tukarkan AEQ dengan tUSD (dolar uji simulasi) melalui pool likuiditas asli. Pertukaran dikenakan biaya 0,1%; transfer AEQ biasa juga membayar biaya protokol 0,1% yang seluruhnya masuk ke pendapatan dasar (tanpa gas EVM).',
  'swap-priv-bar':'🔒 0,1% biaya swap · Transfer AEQ 0,1% protokol (tanpa gas EVM) · tUSD mata uang uji',
  'swap-your-aeq':'AEQ Anda','swap-your-tusd':'tUSD Anda',
  'swap-fee-est':'Biaya protokol (0,1%)','swap-details-hdr':'Detail Pertukaran',
  'swap-out-lbl':'Anda terima (est.)','swap-impact-lbl':'Dampak harga','swap-rate-lbl':'Nilai tukar',
  'swap-depth-lbl':'Komposisi Pool','amm-title':'x × y = k — AMM Produk Konstan',
  'amm-text':'Saat Anda menukar AEQ dengan tUSD, cadangan AEQ bertambah dan cadangan tUSD berkurang — produknya selalu sama dengan k. Pertukaran lebih besar menyebabkan dampak harga lebih besar. Biaya 0,1% dipotong sebelum rumus diterapkan.',
  'swap-btn-go':'🔄 TUKAR',
  'swap-log-hint':'// Hubungkan dompet untuk menukar...',
  'swap-no-liquidity':'Belum punya tUSD?','swap-faucet-desc':'Manusia terdaftar dapat klaim tUSD uji sekali','swap-btn-faucet':'💧 KLAIM tUSD UJI',
  'swap-addliq-title':'Sediakan Likuiditas','swap-addliq-desc':'Jadilah yang pertama menyetor — rasio Anda menetapkan harga awal.','swap-btn-addliq':'💧 TAMBAH LIKUIDITAS',
  'swap-lp-title':'Posisi LP Anda','swap-lp-share':'Bagian Pool','swap-lp-withdrawable':'Dapat Ditarik',
  'swap-lp-pct-label':'% posisi Anda','swap-lp-youget':'Anda akan terima','swap-btn-removeliq':'🔥 HAPUS LIKUIDITAS',
  'swap-pool-title':'AEQ / tUSD — Status Pool',
  'swap-pool-aeq':'Cadangan AEQ','swap-pool-tusd':'Cadangan tUSD','swap-pool-price':'Harga Spot',
  'swap-fee-bps':'Biaya Swap',
  'swap-pools-addr-title':'Alamat Pool Tokenomik',
  'swap-validators':'Validator (40%)','swap-lps':'Penyedia Likuiditas (30%)','swap-ubi':'Pool UBI (30%)','swap-treasury':'Perbendaharaan (0%)',
  'ubi-hero-title':'PENDAPATAN DASAR UNIVERSAL — POOL UBI',
  'ubi-hero-sub':'Mengumpulkan — pembayaran berikutnya dibagikan merata ke semua manusia terverifikasi dalam:',
  'ubi-hero-sub-empty':'Pool kosong sejak pembayaran terakhir pukul 20:00. Pool terisi dari biaya transfer, biaya swap (30% dari 0,1%), pungutan uang mengendap, pungutan keluar, dan kelebihan di atas batas.',
  'ubi-time-bar-lbl':'Waktu hingga pembayaran harian (20.00 waktu Berlin)',
  'ubi-bal-lbl':'saldo pool saat ini','ubi-hero-desc':'Dibagi merata di antara semua · dibayar setiap 24j · pool direset ke nol · tidak perlu saldo minimum',
  'ubi-how-fills':'Bagaimana Pool UBI terisi',
  'ubi-src-swap':'Biaya Swap','ubi-src-swap-d':'Setiap swap AEQ↔tUSD berkontribusi 30% dari biaya 0,1%-nya. Lebih banyak trading = pengisian lebih cepat.',
  'ubi-src-dem':'Pungutan uang mengendap','ubi-src-dem-d':'Orang di atas 5.000 AEQ (0,5%/bulan), usaha di atas 1,5 bulan omzet (0,5–1%/bulan), dan alamat lain (1%/bulan). Diselesaikan setiap hari, 100% masuk ke pendapatan dasar. Mulai 26 Sep 2026.',
  'ubi-src-cap':'Overflow Batas Kekayaan','ubi-src-cap-d':'Orang di atas batas (25× bagian adil = 25.000 AEQ; lebih rendah selama kurang dari 25 manusia terdaftar: 1.000 AEQ per manusia, minimal 5.000) kelebihannya langsung diredistribusi. 100% masuk ke pendapatan dasar. Usaha tidak punya batas tetap.',
  'pools4-header':'TIGA POOL REDISTRIBUSI',
  'ubi-see-above':'lihat hitung mundur di atas','ubi-timer-above':'⏰ hitung mundur ditampilkan di atas',
  'usp-headline':'Untuk pertama kalinya dalam sejarah — semua memulai dengan setara',
  'usp-sub':'Jika Anda memiliki smartphone Android, Anda memenuhi syarat. Tanpa bank, tanpa pengetahuan kripto, tanpa investasi.',
  'usp-c1-title':'Biaya 0,1% · tanpa gas EVM','usp-c1-desc':'Tidak perlu gas ETH/MATIC untuk mendaftar. Transfer dikenai biaya protokol 0,1% (langsung dari node) — bukan “gratis selamanya”.',
  'usp-c2-title':'1.000 AEQ untuk setiap manusia','usp-c2-desc':'Miliarder atau petani subsisten — setiap orang mendapat tepat 1.000 AEQ. Tidak lebih, tidak kurang. Awal yang sama untuk semua, ditetapkan dalam kode.',
  'usp-c3-title':'Dapat diakses semua orang','usp-c3-desc':'Tanpa rekening bank, tanpa kartu kredit, tanpa kartu identitas, tanpa perangkat keras tambahan — cukup kamera yang sudah ada di ponsel Android Anda.',
  'usp-c4-title':'UBI harian selamanya','usp-c4-desc':'Setelah terdaftar, Anda otomatis ikut dalam putaran pendapatan dasar harian, tanpa tindakan apa pun. Yang dibagikan adalah apa yang dimasukkan biaya dan batas kekayaan ke dalam dana bersama — pada hari sepi bisa sedikit atau nol.',
  'v7-intro-title':'Apa itu AequitasV8?',
  'v7-intro-text':'AequitasV8 punya tepat dua tugas: register manusia dan tampilan saldo ERC-20 untuk dompet. Setiap pendaftaran membawa tanda tangan orang itu sendiri (EIP-712), terikat pada jaringan ini, bukti ini, dan tenggat waktu — tanda tangan dari sebelum restart 30 September 2026 tidak berlaku di sini. Tanpa pemilik, tanpa fungsi admin, tanpa upgrade. Saldo, pendapatan dasar, dan biaya dibukukan oleh chain sendiri (Go L1), begitu pula transfer (tanpa gas EVM, biaya 0,1%).',
  'swap-sell-label':'Jual','swap-receive-label':'Terima',
  'gini-what-title':'Apa itu Koefisien Gini?','gini-what-text':'Dikembangkan oleh ahli statistik Italia Corrado Gini (1912). Mengukur distribusi kekayaan dengan membandingkan saldo aktual dengan basis yang secara hipotetis sepenuhnya setara. Skala: 0 (semua sama) hingga 1 (satu orang menguasai semua). Digunakan oleh Bank Dunia, OECD, PBB untuk membandingkan negara. Nilai referensi: Bitcoin ≈ 0,85 · Afrika Selatan (rekor dunia) ≈ 0,63 · AS ≈ 0,41 · Jerman ≈ 0,31 · Skandinavia ≈ 0,27 · Target jangka panjang Aequitas: Gini di bawah 0,30. Fase 3 (kematangan) baru tercapai dengan 1 juta manusia dan Gini di bawah 0,30.','gini-calc-title':'Bagaimana Indeks Aequitas dihitung','gini-calc-text':'Semua saldo AEQ manusia terverifikasi dikumpulkan. Rumus menghitung selisih absolut rata-rata antara semua pasangan saldo yang mungkin, dinormalisasi dengan kuadrat populasi (n²) dan saldo rata-rata (x̄). Hasil 0–1 dikali 100 = Indeks Aequitas. Node menghitungnya dari saldo terkini; setelah setiap pembayaran pendapatan dasar harian, satu cuplikan disimpan untuk grafik riwayat.','gini-why-title':'Mengapa Gini','gini-why-text':'Rasio sederhana terkaya-vs-termiskin mudah dimanipulasi: 10.000 dompet bisa menunjukkan sebaran kecil sementara 90% AEQ ada di 100 tangan — Gini mendeteksinya, rasio tidak. Gini merangkum seluruh distribusi semua manusia terverifikasi dalam satu angka yang bisa dihitung ulang siapa pun. Ini adalah pengukuran, bukan tuas kendali: fase dan batas kekayaan mengikuti jumlah manusia terdaftar, dan aturan redistribusi ditetapkan dalam protokol. Tidak ada yang bisa mengubah hasil ukurnya.',
  'guard-title':'🛡 Sistem Guardian','guard-my-lbl':'Guardian Saya','guard-none':'Tidak Ada',
  'guard-set-lbl':'Tetapkan / Ubah Guardian','guard-set-hint':'Harus manusia Aequitas yang terdaftar · Kunci waktu 7 hari · Guardian hanya bisa mengkonfirmasi kelayakan hidup Anda, tidak mengakses dana · Maks. 3 wali per guardian',
  'guard-confirm-lbl':'Konfirmasi Masih Hidup (Sebagai Guardian)','guard-confirm-hint':'Jika wali Anda tidak dapat mengakses wallet mereka, konfirmasi kelayakan hidup mereka untuk mencegah dana mereka berpindah ke escrow setelah 910 hari tidak aktif.','guard-recover-btn':'🔓 PULIHKAN DARI ESCROW',
  'faq-title':'❓ Pertanyaan Umum','faq-q1':'Apakah data biometrik saya aman?','faq-a1':'Wajah Anda direkam dan dikirim ke layanan pencocokan independen (saat ini satu) — itulah satu-satunya cara “satu orang, satu akun” bisa diperiksa. Foto dan deskripsi wajah lengkap dibuang dalam hitungan detik; keduanya tidak disimpan. Yang disimpan adalah cuplikan 64 byte (512 nilai ya/tidak): wajah tidak bisa direkonstruksi darinya, tetapi cuplikan itu mengenali orang yang kembali, sehingga diperlakukan sebagai data biometrik. Satu batasan jujur, disebutkan dan tidak disembunyikan: setiap layanan menyimpan cuplikan utuh. Mode terpisah, di mana tidak ada satu layanan pun yang memegangnya utuh, sudah dibuat dan diuji, tetapi belum menjadi pemeriksaan yang mengikat.',
  'faq-q1b':'Apakah pendaftaran membuktikan saya orang unik yang nyata?','faq-a1b':'Lebih baik daripada yang pernah bisa dilakukan kunci perangkat, dan belum bisa dibuktikan sebagai angka. Wajah dibandingkan oleh layanan pencocokan independen yang mayoritasnya harus setuju (sejak 3 Oktober 2026 hanya satu yang berjalan, dengan paling banyak 25 pendaftaran baru per hari), dan server bukti menolak pendaftaran tanpa atestasi bertanda tangannya — jadi orang yang sama di ponsel kedua akan ketahuan, sesuatu yang tidak pernah bisa dilakukan kunci perangkat. Sejak restart 30 September 2026 hal ini berlaku untuk setiap akun. Batasan yang disebutkan: tingkat kesalahan belum ditetapkan — ambang batas belum dikalibrasi dengan rekaman nyata, yang membutuhkan sekitar 1.000 pasangan penipu. Keaktifan: hari ini hanya tugas lirikan yang mengikat; sinyal yang lebih kuat sedang diukur dan dikalibrasi. Dalam jangka panjang, Aequitas akan mengandalkan pemindaian iris untuk benar-benar menjamin satu orang, satu pendaftaran. Cara menerapkannya secara andal dan menjaga privasi sedang dikerjakan sekarang; perangkat keras dan jadwalnya belum diputuskan.',
  'faq-q2':'Bisakah saya mendaftar dengan wallet berbeda nanti?','faq-a2':'Tidak bisa mendaftar ulang, tetapi bisa pindah. Satu pendaftaran milik tepat satu dompet: nullifier dari wajah Anda hanya dipakai sekali. Jika dompet Anda hilang, pindahkan status manusia Anda ke dompet baru di aplikasi dengan wajah Anda (“Pulihkan akun”): langsung dengan kode pemulihan, jika tidak setelah 14 hari, selama itu dompet lama dapat menolak. Saldo tetap di dompet lama, dan tidak ada dana awal kedua.',
  'faq-q3':'Apa yang terjadi jika saya kehilangan ponsel?','faq-a3':'AEQ Anda terikat pada kunci privat, bukan pada ponsel: dengan frasa pemulihan Anda bisa membuka dompet di perangkat mana pun. Jika frasa pemulihan juga hilang, pindahkan status manusia Anda ke dompet baru dengan wajah Anda: langsung dengan kode pemulihan (aplikasi menawarkannya tepat setelah pendaftaran; tepat satu per dompet, tidak bisa diubah), jika tidak setelah 14 hari. Namun saldo dompet lama akan hilang.',
  'path-title':'Pilih Jalur Anda','path-human-title':'Saya adalah Manusia','path-human-desc':'Saya ingin mendaftar, menerima 1.000 AEQ, dan bergabung dengan jaringan penghasilan dasar.','path-human-steps':'1. Unduh aplikasi Android Aequitas<br>2. Lakukan pemeriksaan wajah langsung yang singkat di aplikasi<br>3. Hubungkan MetaMask<br>4. Terima 1.000 AEQ setelah pemeriksaan lolos',
  'path-node-title':'Saya adalah Operator Node','path-node-desc':'Saya ingin menjalankan node penuh, berpartisipasi dalam produksi blok, dan menghasilkan dari pool validator 40%.','path-node-steps':'1. Daftar sebagai manusia di aplikasi (wajib)<br>2. Sewa server Linux kecil<br>3. Tempel satu perintah — hanya menanyakan alamat wallet Anda<br>4. Konfirmasi permintaan di aplikasi (tab Node)<br>5. Setelah diterima sebagai produsen blok: bagian harian dari pool validator',
  'path-dev-title':'Saya adalah Pengembang','path-dev-desc':'Saya ingin membangun di Aequitas, mengintegrasikan API, atau berkontribusi pada protokol.','path-dev-steps':'1. JSON-RPC kompatibel EVM<br>2. Chain ID: <span class="aeq-cid">—</span> · RPC: /rpc<br>3. OpenAPI: /api/* endpoints<br>4. Metrik: /metrics (Prometheus)',
  'story-flow-title':'Diagram Aliran Token AEQ','story-topo-title':'Topologi Jaringan — Status Saat Ini',
  'swap-price-title':'AEQ / tUSD — Harga Live','swap-price-desc':'Harga real-time dari cadangan pool (x·y=k). Diperbarui setiap 8 detik dengan data pool terbaru.','swap-price-empty':'Belum ada data pool — tambahkan likuiditas untuk melihat grafik harga.',
  'k-zkp':'Sistem ZKP','k-hash':'Sistem Hash','k-sybil-prot':'Perlindungan Sybil',
  
  
  's-validators':'Validator Aktif',
  'expl-heading':'Penjelajah Blok'},
it:{
  'g-full-guide':'📘 Guida completa (GitHub, in tedesco)',
  'g-need-t':'Cosa ti serve',
  'g-ssh-t':'Passo 1 — Collegati al tuo server',
  'g-ssh-d':'Prendi in affitto un server con Ubuntu 22.04 o 24.04 presso un provider qualsiasi; indirizzo IP e password arrivano per e-mail. Su Windows apri “PowerShell”, su Mac “Terminale”, digita la riga qui sotto con l’indirizzo IP del tuo server e inserisci la password. Mentre scrivi la password non compare nulla: è normale.',
  'g-paste-t':'Passo 2 — Incolla tre righe',
  'g-check-t':'Funziona?',
  'g-update-t':'Aggiornare',
  'g-safe-t':'Fai il backup di un file',
  'g-help-t':'Se qualcosa non va',
  'ng-kopf':'Un comando · nessuna conoscenza di cripto · circa 20 minuti, quasi tutti di attesa',
  'ng-need-d':'<strong style="color:var(--text)">Un server Linux in affitto (VPS)</strong> con Ubuntu 22.04 o 24.04, un indirizzo IPv4 pubblico e le porte 8080 e 4001 aperte. <strong style="color:var(--text)">Hardware minimo, senza eccezioni:</strong> 4 core di CPU di generazione attuale, 8 GB di RAM, 40 GB liberi su un SSD NVMe. Costa circa 10–15 € al mese presso la maggior parte dei fornitori. <strong style="color:var(--text)">L’app Aequitas</strong> sul telefono, con la registrazione completata. Nient’altro: niente dominio, niente MetaMask, nessuna chiave privata da copiare. Il tuo wallet, la sua lista di parole e la sua chiave privata non vanno mai sul server, solo il suo indirizzo.<br><br><strong style="color:var(--text)">L’hardware troppo debole viene rifiutato automaticamente.</strong> Succede in tre punti, senza che decida una persona: (1) Prima dell’installazione lo script controlla core, memoria e spazio libero e si ferma se qualcosa è sotto il minimo. (2) Dopo l’avvio il nodo si misura da solo. Servono almeno 20.000 verifiche di firma al secondo e al massimo 5 ms per commit del database, altrimenti lo script lo ferma. (3) All’iscrizione la rete misura il server ancora una volta con una propria prova di calcolo. Un server che non la supera viene respinto come validatore e il nodo viene fermato. Il motivo: un validatore troppo lento rallenta ogni blocco per tutti.',
  'ng-s2-d':'Copia le tre righe, incollale nella finestra e premi Invio. La prima installa Docker, la seconda scarica Aequitas, la terza configura tutto. Lo script chiede <strong style="color:var(--text)">l’indirizzo del tuo wallet</strong> dall’app (sotto “Ricevi”, inizia con 0x) e ti fa confermare l’indirizzo IP del server. Poi mostra l’elenco dei produttori di blocchi che ha letto dalla rete. Confrontalo con il campo <code style="color:var(--teal)">produzenten</code> su <code style="color:var(--teal)">aequitas.digital/api/status</code> e conferma con y. Quindi costruisce e avvia il nodo da solo; la prima volta ci vogliono circa 10 minuti.',
  'ng-s3-t':'Passo 3 — Conferma nell’app',
  'ng-s3-d':'Alla fine nella finestra compare un numero di controllo di sei cifre. Nell’app apri la scheda <strong style="color:var(--text)">Nodo</strong>: lì compare la richiesta del tuo server con un numero. Solo se coincide esattamente, tocca <strong style="color:var(--text)">Conferma</strong>. Il wallet chiede fino a due firme: una collega il nodo a te, l’altra lo iscrive nel registro dei validatori sulla catena. Entrambe non costano nulla e non spostano denaro. L’app verifica che la richiesta sia stata creata per il tuo wallet e che il nodo possieda davvero la chiave mostrata: una richiesta estranea o alterata viene rifiutata prima della firma. Lo script nota la conferma da sé e riavvia il nodo. Niente da copiare, niente da digitare.',
  'ng-s4-t':'Passo 4 — Ammissione come produttore di blocchi',
  'ng-s4-d':'Il tuo nodo ora funziona come osservatore completo: conserva l’intera catena e controlla da sé ogni blocco. I produttori di blocchi vengono ancora ammessi a mano dall’operatore: finché non tutti i nodi ricalcolano ogni valore di un blocco, un produttore malevolo potrebbe creare denaro. Invia l’indirizzo di firma del tuo nodo (lo mostra lo script) al gruppo Telegram indicato nella pagina iniziale. Quando quel controllo sarà completo, l’ammissione cadrà e ogni persona registrata con un nodo diventerà produttore automaticamente.',
  'ng-check-d':'I due numeri dovrebbero coincidere, a parte qualche blocco. Per vedere il log: <code style="color:var(--teal)">docker compose logs -f node</code> — Ctrl+C chiude solo la visualizzazione, il nodo continua a girare.',
  'ng-update-d':'Dopo un riavvio il nodo torna da solo e recupera ciò che ha perso.',
  'ng-safe-d':'Il file .env contiene le chiavi del tuo nodo. Copialo sul tuo computer (la riga qui sotto, eseguita lì). Se va perso, il nodo riceve una nuova identità: va ricollegato e riammesso. Trasferimento su un nuovo server? Porta con te il vecchio .env e tutto resta com’era.',
  'ng-help-d':'<strong style="color:var(--text)">“not a registered human”</strong>: prima registrati nell’app. <strong style="color:var(--text)">“No confirmation from the app”</strong>: riavvia <code style="color:var(--teal)">bash einrichten.sh</code> e conferma di nuovo nell’app, scheda Nodo. <strong style="color:var(--text)">App: “creato per un altro wallet”</strong>: durante la configurazione hai inserito un altro indirizzo; riconfigura con l’indirizzo mostrato nell’app. <strong style="color:var(--text)">L’altezza resta indietro</strong>: apri le porte 8080 e 4001 nel firewall del provider. Ancora bloccato? Chiedi nel gruppo Telegram — non inviare mai una chiave privata o il file .env.',
  'vg-kopf':'Un comando · una domanda · circa 20 minuti, quasi tutti di download',
  'vg-need-d':'<strong style="color:var(--text)">Un server Linux in affitto (VPS)</strong> con Ubuntu 22.04 o 24.04, un indirizzo IPv4 pubblico e le porte 80 e 443 aperte. <strong style="color:var(--text)">Hardware minimo:</strong> 2 core di CPU, 4 GB di RAM, 40 GB liberi su un SSD. Il programma con i modelli del volto occupa da solo circa 5 GB. <strong style="color:var(--text)">L’hardware troppo debole viene rifiutato automaticamente:</strong> prima dell’installazione lo script controlla core, memoria e spazio e si ferma se qualcosa è sotto il minimo. Un servizio di confronto troppo lento farebbe aspettare ogni registrazione. <strong style="color:var(--text)">Nessun dominio proprio:</strong> lo script usa l’indirizzo https://&lt;tuo-IP-con-trattini&gt;.sslip.io, e il server ottiene da sé il certificato HTTPS. <strong style="color:var(--text)">Registrato nell’app Aequitas.</strong> Sul server va solo l’indirizzo del tuo wallet. Un verificatore e un validatore possono condividere un server; dovrebbe allora avere almeno 10 core, 20 GB di RAM e 100 GB di SSD.',
  'vg-s2-d':'Copia le tre righe, incollale nella finestra e premi Invio. Lo script chiede una sola cosa: <strong style="color:var(--text)">l’indirizzo del tuo wallet</strong> dall’app (sotto “Ricevi”, inizia con 0x). Genera <strong style="color:var(--text)">tutte le chiavi sul tuo server</strong>: non accettare mai chiavi da altri, nemmeno da noi; due verificatori con lo stesso segreto contano come uno. Scarica dalla rete l’elenco dei coordinatori riconosciuti, scarica il programma (circa 5 GB la prima volta), lo avvia e configura HTTPS.',
  'vg-s3-t':'Passo 3 — Approvare la chiave e candidarsi come verificatore (nell’app)',
  'vg-s3-d':'Alla fine lo script mostra l’indirizzo del tuo verificatore. Apri l’app: <strong style="color:var(--text)">scheda Nodo → scheda «Verificatore» → «Approva chiave»</strong>, inserisci l’indirizzo del verificatore (https://…), tocca «Recupera prova» e approva con il tuo wallet. Poi apri il <strong style="color:var(--text)">registro dei verificatori</strong> e tocca «Candidati». Appena due terzi dei verificatori approvano, sei ammesso: da quel momento il tuo verificatore si annuncia da solo alla rete e viene usato automaticamente. Nessuno deve inserire nulla a mano. Se il tuo server si ferma, smette da solo di essere usato dopo 30 minuti.',
  'vg-check-d':'<code style="color:var(--teal)">"status":"ok"</code> e <code style="color:var(--teal)">"sketch_seed_configured":true</code> significano: funziona, con la tua proiezione. Per il log: <code style="color:var(--teal)">docker compose logs -f verifier</code>.',
  'vg-update-d':'La versione del programma è fissata nello script, così tutti i verificatori controllano allo stesso modo; una nuova versione arriva con il repository.',
  'vg-safe-d':'Il file .env contiene le chiavi del tuo verificatore. Copialo sul tuo computer (la riga qui sotto, eseguita lì). Se va perso, il tuo verificatore è nuovo: nuove chiavi, nuova ammissione. Lo script parte in <strong style="color:var(--text)">modalità di prova</strong> (ALLOW_REAL_BIOMETRIC_DATA=false), come ogni verificatore oggi; il funzionamento reale richiede una decisione a parte e l’autorizzazione legale.',
  'vg-help-d':'<strong style="color:var(--text)">“Questo server è troppo debole”</strong>: è sotto l’hardware minimo indicato sopra. Usa un server più grande. <strong style="color:var(--text)">“immagine non disponibile”</strong>: il download si è interrotto, oppure GitHub non era raggiungibile per un momento. Avvia di nuovo <code style="color:var(--teal)">bash einrichten.sh</code>. <strong style="color:var(--text)">“La porta 80 è occupata”</strong>: lì gira già un server web. Usa un server separato. <strong style="color:var(--text)">“HTTPS non ancora raggiungibile”</strong>: apri le porte 80 e 443 nel firewall del fornitore, poi di nuovo <code style="color:var(--teal)">bash einrichten.sh</code>. <strong style="color:var(--text)">“elenco dei coordinatori illeggibile”</strong>: la rete non era raggiungibile per un momento. Riprova più tardi. Non inviare mai a nessuno una chiave privata o il file .env.',
  'ubi-src-exit':'Prelievo di uscita','ubi-src-exit-d':'2 % quando si cambiano AEQ in una stablecoin. Ciò che ha versato Lei stesso torna libero; le persone cambiano inoltre 3.000 AEQ al mese senza prelievo. Il 100 % va al reddito di base. Dal 1° ott 2026.',  'ubi-src-tx':'Commissioni di trasferimento','ubi-src-tx-d':'Ogni bonifico in AEQ paga lo 0,1 % in più. Le persone spendono i primi 1.000 AEQ al mese senza commissioni; le imprese non pagano nulla sugli stipendi. L’intera commissione va qui.','pool-badge-v':'40% dello swap','pool-badge-l':'30% dello swap','pool-badge-u':'tutta la redistribuzione','pool-next':'⏰ Prossimo:','treasury-retired':'L’ex tesoreria è dismessa dal 24/09/2026: non riceve nulla e nessuno può pagare da essa. Saldo residuo:','x-flow-1':'● Trasferimenti → 100% UBI','x-flow-2':'● Denaro fermo, uscita, limite → 100% UBI','x-flow-3':'● Swap → 30% UBI','x-flow-4':'40% validatori · 30% LP',
  'x-consensus-ghostdag-knightdag':'◆ Consenso: GHOSTDAG + KNIGHTDAG',
  'x-contract-code':'Codice del contratto',
  
  'x-network-consensus':'→ Rete / consenso',
  'x-node-decentralization-roadmap':'Percorso di decentralizzazione dei nodi',
  'x-open-source-chain-logic':'Logica della catena a sorgente aperta',
  'x-phase-0-now':'Fase 0 (ora):',
  'x-phase-1-100-humans':'Fase 1 (oltre 100 persone):',
  'x-phase-2-10-000-humans':'Fase 2 (oltre 10.000 persone):',
  'x-phase-3-1m-humans-gini':'Fase 3 (oltre 1 mln di persone e Gini &lt; 0,30):',
  'nr-intro':'Dal riavvio del 30 settembre 2026 un validatore produce i blocchi; il secondo è in pausa per ora. Solo persone registrate possono gestire nodi validatori: è un requisito di sicurezza. I passi seguenti sono obiettivi legati alle fasi del protocollo: il protocollo stabilisce la fase automaticamente, ma non impone ancora un numero minimo di nodi.',
  'nr-0':'Un server produce i blocchi, con il proprio database e il proprio server delle prove; il secondo è in pausa per ora. Fiducia grazie al codice aperto. Ogni persona registrata può gestire un nodo che controlla da sé ogni blocco: un comando, nessuno stake. I nuovi produttori di blocchi vengono ammessi a mano finché ogni nodo non ricalcola da sé ogni valore.',
  'nr-1':'Più operatori di nodo indipendenti; ognuno riceve una quota del fondo validatori (40% delle commissioni di scambio).',
  'nr-2':'Obiettivo: almeno 10 operatori di nodo indipendenti.',
  'nr-3':'Obiettivo: un BlockDAG del tutto decentralizzato; nessun singolo operatore può censurare o fermare la catena.',
  'nr-outro':'La guida passo passo è in Rete → Gestisci un nodo: un comando su un server in affitto, poi conferma una volta nell’app. I produttori di blocchi guadagnano dal pool dei validatori: più nodi, più la rete è resiliente.',
  'x-protocol-mechanisms':'Meccanismi del protocollo',
  'x-what-happens-to-aeq-when':'Che ne è degli AEQ quando una persona muore o diventa permanentemente incapace? In Bitcoin e nella maggior parte delle criptovalute un portafoglio perduto significa offerta perduta per sempre — si stima che milioni di BTC siano irraggiungibili in via definitiva. Aequitas lo risolve con un recupero per inattività a più stadi: se un portafoglio non mostra attività per un lungo periodo, il suo saldo torna gradualmente alla comunità attraverso il fondo del reddito di base, così che l’offerta realmente in circolazione conservi un senso.',
  'x-what-if-someone-is-hospitalized':'E se qualcuno è ricoverato, detenuto o non può accedere al proprio dispositivo per mesi? La persona di fiducia — un altro essere umano verificato — può confermare che la titolare è ancora in vita, impedendo che i suoi AEQ finiscano in deposito. Questa persona non ha alcun accesso finanziario: può chiamare una sola funzione, che azzera l’orologio dell’inattività. In nessun caso può spostare, spendere o consultare fondi.',
  'bv-desc':'Un validatore garantisce che <strong style="color:var(--text)">i conti tornino</strong>. Non garantisce l\'unica cosa su cui poggia tutto il resto: che <strong style="color:var(--text)">nessuno si registri due volte</strong>. Senza quello, «una persona, un reddito» è solo uno slogan: il registro sarebbe perfettamente corretto e completamente inutile. Oggi quella promessa poggia su pochissime macchine, e ognuna che Lei aggiunge la rende più difficile da spezzare. I due ruoli che la reggono — il <strong style="color:var(--text)">verificatore</strong>, che decide se un volto è già iscritto, e il <strong style="color:var(--text)">coordinatore</strong>, che raccoglie quelle decisioni — sono compiti distinti. Oggi i coordinatori li gestisce l\'operatore della rete; questa guida configura un verificatore con un solo comando.',
  'bv-honest-d':'Questa parte è in beta e i limiti sono reali. Il confronto congiunto consuma materiale crittografico monouso, e una fornitura copre per ora poche decine di registrazioni prima che ne serva altro: la via riservata si dimostra prima su piccola scala, non su milioni. Il lavoro cresce inoltre con il numero di persone iscritte. Pubblichiamo queste cifre invece di arrotondarle: un sistema che chiede il Suo volto non ha alcun diritto di restare vago su ciò che sa fare e ciò che ancora non sa.',
  'bv-honest-t':'A che punto siamo oggi — senza giri di parole',
  'bv-status-d':'Ogni persona registrata può configurare oggi un verificatore con il comando qui sotto; tutte le chiavi vengono generate sul tuo server. I nuovi verificatori vengono ammessi al controllo <strong style="color:var(--text)">dall’operatore, a mano</strong> (rilievo di audit K2, 30/09/2026): se ogni chiave autoregistrata contasse subito, una persona con abbastanza chiavi potrebbe formare da sola un intero quorum. L’operatore verifica che dietro ogni verificatore ci sia una persona registrata e che ne gestisca uno solo. Fino all’ammissione il tuo verificatore gira, ma non riceve richieste.',
  'bv-status-t':'Stato: aperto — un comando, ammissione da parte dell’operatore',
  'bv-title':'Un validatore da solo non basta, ed ecco perché',
  'bv-what-d':'Un volto non Le arriva mai come immagine: l\'immagine viene scartata dopo la verifica e la Sua macchina conserva solo un estratto di 64 byte (512 valori sì/no) — abbastanza per riconoscere chi ritorna, non abbastanza per ricostruire un volto. Esiste una modalità ripartita in cui la Sua macchina terrebbe solo una quota additiva di quell\'estratto — da sola indistinguibile dal rumore, confrontata insieme al Suo comitato così che nessuno sappia più della risposta. È costruita e testata ma <strong style="color:var(--text)">non ancora attiva</strong>, perché la sua soglia non è mai stata tarata. Fino ad allora ogni verificatore detiene l\'estratto intero, e preferiamo dirlo piuttosto che lasciar intendere una protezione che Lei non sta ancora dando.',
  'bv-what-t':'Che cosa avrebbe — e che cosa non vedrebbe mai',
  'bv-why-d':'Una registrazione viene accettata solo quando <strong style="color:var(--text)">più verificatori diversi</strong> l’hanno attestata. Una chiave rubata non basta: serve un intero comitato. E poiché <strong style="color:var(--neon)">una persona può detenere esattamente una chiave di validatore</strong>, comprare un comitato significa essere altrettante persone. Con 100 verificatori, chi ne controlla 10 ha meno di una possibilità su 1.000 di possedere un comitato completo di tre. Ogni persona che si unisce riduce quel numero. È l’unico punto in cui il numero dei partecipanti <em>è</em> la sicurezza. <strong style="color:var(--text)">Questo calcolo presuppone una persona per chiave di verificatore.</strong> Per la produzione di blocchi la catena lo impone; per le chiavi di verificatore lo controlla l\'operatore all\'ammissione, la catena non ancora. Fino ad allora il numero sopra è un limite superiore della sicurezza, non una misura.',
  'bv-why-t':'Perché ogni verificatore in più rende la rete più difficile da corrompere',
  'x-0-1-split-40-30':'0,1 % · ripartizione 40/30/30',
  'x-0-8211-100-humans-sliding':'0 &#8211; 100 persone. Tetto patrimoniale mobile 5x &#8594; 25x. Fase di costruzione.',
  'x-0-8211-2-years':'0 &#8211; 2 anni',
  'x-0-perfect-equality':'0 = uguaglianza perfetta',
  'x-1-000-aeq-minted':'+1.000 AEQ emessi',
  'x-1-000-aeq-per-human':'1.000 AEQ a persona',
  'x-10-000-8211-1m-humans':'10.000 &#8211; 1 mln di persone. Obiettivo: almeno 10 operatori di nodo indipendenti.',
  'x-100-8211-10-000-humans':'100 &#8211; 10.000 persone. Tetto 25×. Obiettivo: più operatori di nodo indipendenti.',
  'x-100-maximum-concentration':'100 = concentrazione massima',
  'x-1m-humans-global-ubi-at':'Oltre 1 mln di persone e Gini sotto 0,30: servono entrambe. Reddito di base mondiale su larga scala.',
  
  
  
  'x-active-validators':'Validatori attivi',
  'x-add-aequitas-chain-to-metamask':'Aggiunga la catena Aequitas a MetaMask per vedere il saldo AEQ, inviare transazioni e interagire con il contratto V8 dal browser o dal portafoglio mobile.',
  'x-admin-keys-or-governance-votes':'chiavi di amministrazione o voti di governance',
  'x-aeq-activity':'ATTIVITÀ AEQ',
  'x-aeq-reserve-tusd-reserve-k':'AEQ_reserve × tUSD_reserve = k (constant)',
  'x-aequitas-blockdag-nothing-wasted':'BlockDAG di Aequitas — nulla va sprecato',
  'x-aequitas-chain':'Aequitas Chain',
  'x-aequitas-chain-blockdag':'Catena Aequitas (BlockDAG)',
  'x-aequitas-implements-this-mathematically-ever':'Aequitas lo realizza in modo matematico. Ogni umano verificato riceve esattamente 1.000 AEQ — miliardario o agricoltore di sussistenza, senza eccezioni. Regole fisse — prelievo sul denaro inattivo, tetto di ricchezza e reddito di base giornaliero — impediscono che la disuguaglianza si accumuli senza limiti. Il coefficiente di Gini è calcolato dai saldi attuali e chiunque può verificarlo.',
  'x-aequitas-index-g-100':'Aequitas Index = G × 100',
  'x-aequitas-now':'Aequitas Now',
  'x-aequitas-proof-of-humanity-chain':'Aequitas — catena della prova di umanità',
  'x-android-apk-direct-download':'APK Android · download diretto',
  'x-architecture':'Architettura',
  'x-automatic-on-chain':'automatico, sulla catena',
  'x-bitcoin-gini':'Bitcoin Gini',
  'x-blockdag-directed-acyclic-graph':'BlockDAG (grafo aciclico orientato)',
  
  'x-blockdag-proof-of-humanity':'BlockDAG + prova di umanità',
  'x-blue-score':'«punteggio blu»',
  'x-both-blocks-are-kept-ghostdag':'Entrambi i blocchi restano — GHOSTDAG integra quello concorrente e continua a contarlo nell’ordine canonico.',
  'x-canonical-winner':'vincitore canonico',
  'x-comparable-to-the-usa-0':'Paragonabile agli USA (~0,41) o alla Francia (~0,32). Nell’intervallo della maggior parte delle economie sviluppate.',
  'x-confirm-ward-is-alive':'✓ CONFERMARE CHE LA PERSONA È IN VITA',
  'x-core-technology':'Tecnologia di base',
  'x-daily-ubi-returns-to-all':'il reddito di base quotidiano torna a tutte le persone verificate',
  'x-demurrage-0-5-mo':'Prelievo sul denaro inattivo (0,5–1 %/mese)',
  
  'x-diagonal-line-perfect-equality':'diagonale = uguaglianza perfetta',
  'x-disconnect-wallet':'⊘ SCOLLEGA IL PORTAFOGLIO',
  'x-distinct-proposers-recent-blocks':'Proponenti distinti, blocchi recenti',
  'x-distribution':'📈 Distribuzione',
  'x-elliptic-curve':'Curva ellittica',
  'x-entire-distribution':'intera distribuzione',
  'x-evm-compatible':'Compatibile con EVM',
  'x-fill-ghostdag-verdict-thin-ring':'Riempimento = verdetto GHOSTDAG · anello sottile = proponente · una colonna per altezza. Passa sopra un blocco per i dettagli.',
  'co-power-t':'Cosa può fare un coordinatore — e cosa no',
  'co-power-d':'<strong style="color:var(--text)">Non può inventare una persona</strong>. Nessun bio_hash esiste finché più verificatori diversi non l\'hanno attestato, e il coordinatore non possiede nessuna delle loro chiavi. Ciò che può fare è legare un bio_hash <strong style="color:var(--text)">esistente</strong> a un portafoglio: uno disonesto potrebbe quindi dirottare un\'assegnazione verso un indirizzo a sua scelta. È un potere reale, cresce con ogni coordinatore aggiunto, e chi valuta se fidarsi dovrebbe conoscere la differenza.',
  'x-ghostdag-2018-one-true-order':'GHOSTDAG (2018) — un ordine unico ricavato da un grafo intricato',
  'x-ghostdag-knightdag':'GHOSTDAG + KnightDAG',
  'x-gini-coefficient':'Coefficiente di Gini',
  'x-gini-coefficient-0-1':'Coefficiente di Gini (0–1)',
  'x-gini-index-history':'Storico dell’indice di Gini',
  'x-gini-target-scandinavian-level':'Obiettivo Gini (livello scandinavo)',
  'x-github-open-source':'GitHub — Open Source',
  'x-go-1-24-chain-node':'Go 1.24 (chain) · Node.js (proof server)',
  'x-groth16-bn128':'Groth16 / BN128',
  'x-groth16-snarkjs-circom':'Groth16 / snarkjs / circom',
  'x-groth16-zkp-zero-knowledge':'ZKP Groth16 (conoscenza zero)',
  'x-guardian-system-8212-human-failsafe':'Persona di fiducia &#8212; garanzia umana per i portafogli perduti',
  'x-hash-wallet':'Hash / portafoglio',
  'x-healthier-than-most-nations-on':'Più sano della maggior parte dei paesi al mondo. Paragonabile alla Scandinavia (~0,27) e alla Germania (~0,31).',
  'x-higher-than-most-european-nations':'Più alto della maggior parte dei paesi europei — paragonabile al Brasile (~0,53). Le regole non cambiano con l’indice; il prelievo sul denaro inattivo e il tetto di ricchezza agiscono di continuo.',
  'x-honest-limitation':'Limite dichiarato:',
  'x-why-sybil-resistance':'Perché resistenza Sybil?','x-how-it-works':'Come funziona',
  'x-how-to-read-this-chart':'Come leggere questo grafico:',
  'x-https-aequitas-digital-rpc':'https://aequitas.digital/rpc',
  'x-humans-could-register':'persone potrebbero registrarsi',
  'x-imagine-a-world-where-every':'«Immagina un mondo in cui ogni persona sulla Terra &#8212; a prescindere da dove è nata, che lingua parla o quanto denaro avevano i suoi genitori &#8212; riceve un reddito quotidiano garantito solo perché è un essere umano. Non come carità. Come un diritto matematico, applicato da un codice che nessun governo o azienda può scavalcare.»',
  'x-inactive-escrow':'Deposito per inattività',
  'x-inactivity-timeline':'Cronologia dell’inattività',
  'x-ip4-84-247-160-213':'/ip4/84.247.160.213/tcp/4001/p2p/12D3KooWFQyUpthkkVAii4ayMX4wpFGjDaGJxkNQXRBrmC2kx1gc',
  'x-bio-hash-random':'valore casuale, emesso dopo la verifica del volto (non derivato dal volto)',
  'x-key-protections':'Protezioni essenziali:',
  'x-knightdag-2026-aequitas-s-own':'◆ KNIGHTDAG (2026) — l’evoluzione propria di Aequitas oltre un GHOSTDAG a K fissa',
  'x-knightdag-secured':'· protetto da KnightDAG',
  'x-libp2p-bootstrap-addresses':'LIBP2P BOOTSTRAP ADDRESSES',
  'x-libp2p-go-implementation':'libp2p (Go implementation)',
  'x-like-scandinavia-0-27':'Come la Scandinavia (~0,27)',
  'x-liquidity-pool-30':'Fondo di liquidità (30 %)',
  'x-loading-blocks':'Caricamento dei blocchi…',
  'x-seite-neueste':"Più recenti",
  'x-seite-neuer':"← Più nuovi",
  'x-seite-aelter':"Più vecchi →",
  'x-seite-gehe':"Vai all'altezza",
  'x-pq-stempel':'Timbro a prova di quantistica: il produttore ha firmato questo blocco anche con ML-DSA-65 (ogni 60° blocco). Ogni nodo lo verifica.',
  'x-qg-titel':"Moneta quantistica decentralizzata",
  'x-qg-k-status':"Stato",
  'x-qg-k-saetze':"Set di parametri (abilitati da ⅔ dei verificatori)",
  'x-qg-k-noten':"Banconote registrate",
  'x-qg-k-gedeckt':"Copertura nel fondo",
  'x-qg-k-topf':"Indirizzo del fondo (non esiste chiave)",
  'x-qg-hinweis':"Chiunque può coniare una banconota quantistica; la catena la registra una sola volta, con copertura in AEQ, e ogni destinatario la verifica da sé. Un set di parametri viene abilitato solo da ⅔ dei verificatori quando l'hardware quantistico conserva le banconote più a lungo di quanto duri un pagamento: sui chip reali di oggi una banconota vive circa 20 µs. Fino ad allora Aequitas si protegge con firme post-quantistiche.",
  'x-qg-aktiv':"attivo sulla rete principale",
  'x-qg-ab':"attivo sulla rete principale dal",
  'x-qg-wartet':"Nessun set di parametri ancora abilitato: le banconote si possono registrare solo dopo",
  'x-loading-topology':'Caricamento della topologia…',
  'x-loading-transactions':'Caricamento delle transazioni…',
  'x-lorenz-curve':'Lorenz Curve',
  'x-lorenz-curve-aeq-distribution-across':'Curva di Lorenz — distribuzione degli AEQ tra le persone',
  
  'x-metamask-mobile-if-aeq-balance':'📱 MetaMask Mobile: se dopo la registrazione il saldo AEQ risulta 0, vai in Impostazioni → Reti → elimina la catena Aequitas → riaggiungila da questo sito',
  'x-metamask-mobile-if-aeq-shows':'📱 MetaMask Mobile: se dopo l’aggiunta AEQ risulta 0, elimini la rete e la riaggiunga con il pulsante qui sopra.',
  'x-money-exists-because-people-exist':'Il denaro esiste perché esistono le persone. Quindi ogni persona dovrebbe averne una quota uguale, per il solo fatto di essere umana.',
  'x-money-exists-because-people-exist-2':'«Il denaro esiste perché esistono le persone. Né più né meno.»',
  'x-most-unequal-currency-ever':'La valuta più diseguale di sempre',
  'x-multi-validator-network':'Rete con più validatori',
  'x-n-lt-10-not-yet':'⚠ N&lt;10: non ancora significativo',
  'x-no-snapshots-yet-first-one':'Ancora nessuna rilevazione — la prima verrà salvata dopo la prossima distribuzione.',
  'x-no-stake-blockchain':'Blockchain senza puntata',
  'x-one-human-one-wallet-1':'Una persona = un portafoglio = 1.000 AEQ',
  'x-p2p-protocol':'Protocollo P2P',
  'x-paid-out-daily':'erogato ogni giorno',
  'x-permanent-on-chain':'Permanente · sulla catena',
  'x-phase-roadmap-8212-the-path':'Tabella di marcia per fasi &#8212; la strada verso la scala mondiale',
  'x-phase-transitions-are-automatic-8212':'Il protocollo stabilisce la fase automaticamente: dalla 0 alla 2 in base al numero di persone, la 3 solo con 1 mln di persone e un Gini sotto 0,30. Nessun voto di governance, nessuna chiave di amministratore. La fase è uno stato: il tetto patrimoniale e il contributo sul denaro inattivo non dipendono da essa, e gli obiettivi sui nodi non sono ancora imposti dal codice.',
  'x-postgresql-persistent':'PostgreSQL (persistente)',
  'x-protocol-v7':'📜 Protocol V8',
  'x-provide-aeq-tusd-liquidity-to':'Fornisca liquidità AEQ / tUSD per guadagnare il 30 % di tutte le commissioni di scambio, distribuite ogni giorno.',
  'x-recorded-after-each-ubi-distribution':'Registrato dopo ogni distribuzione del reddito di base. Mostra come evolve l’uguaglianza mentre la rete cresce. Più basso è meglio — l’obiettivo è un Gini sotto 0,30.',
  'x-redistribution':'REDISTRIBUZIONE',
  'x-run-a-node':'⚙️ Gestisci un nodo',
  'x-run-a-verifier':'⚙️ Esegui un verificatore',
  'x-set-guardian':'🛡 DESIGNA UNA PERSONA DI FIDUCIA',
  'x-swap-fees-0-1':'Commissioni trasferimento e swap (0,1%)',
  'x-sybil-resistance-8212-current-state':'Resistenza Sybil &#8212; lo stato attuale, con franchezza',
  'x-the-4-redistribution-mechanisms':'I 3 fondi di redistribuzione',
  'x-the-core-innovation':'L’idea centrale',
  'x-the-matching-threshold-has-not':'La soglia di corrispondenza non è ancora stata tarata su acquisizioni reali',
  'x-the-vision-8212-a-global':'La visione &#8212; un protocollo mondiale di reddito di base',
  'x-the-year-is-2009-satoshi':'È il 2009. Satoshi Nakamoto pubblica Bitcoin. Per la prima volta il valore può passare tra due persone senza una banca. Una vera rivoluzione. Ma quasi subito qualcosa va storto.',
  'x-this-is-not-a-0815':'Non è una blockchain qualunque, con un blocco per volta. Aequitas fa girare un vero BlockDAG, ordinato da GHOSTDAG — e dal 2026 protetto da KnightDAG, la sua evoluzione adattiva. Da questo meccanismo dipendono in ultima istanza ogni saldo, ogni erogazione e ogni tetto patrimoniale, perché esista una storia unica e condivisa.',
  
  'x-traditional-blockchain-wasted-work':'Blockchain tradizionale — lavoro sprecato',
  'x-trusted-verified-human':'persona verificata e fidata',
  'x-two-validators-produce-at-once':'Due validatori producono insieme → uno vince, l’altro viene scartato — lavoro perso, e limita la velocità con cui la rete può procedere in sicurezza.',
  'x-ubi-pool-20':'Fondo reddito di base',
  'x-validators-pool-40':'Fondo dei validatori (40 %)',
  'x-view-source-on-github':'🐙 Vedi il codice su GitHub',
  'x-wealth-cap-multiplier-bootstrap-slider':'Moltiplicatore del tetto patrimoniale — cursore di avvio',
  'x-wealth-cap-overflow':'Eccedenza oltre il tetto patrimoniale',
  'x-wealth-distribution-analysis':'Analisi della distribuzione della ricchezza',
  'x-what-happens-when-someone-is':'Che succede se qualcuno finisce in ospedale, in carcere o muore? Nella maggior parte dei sistemi cripto un portafoglio perduto è perduto per sempre. Aequitas ha un recupero per inattività su tre livelli.',
  'x-what-is-a-guardian':'Che cos’è una persona di fiducia?',
  'x-what-is-and-is-not':'Che cosa è privato e che cosa no:',
  'x-what-would-a-cryptocurrency-look':'«Come sarebbe una criptovaluta progettata fin dall’inizio per essere giusta con ogni essere umano?»',
  'x-why-a-normal-blockchain-isn':'Perché una blockchain normale non basta',
  'x-worse-than-any-country-on':'Peggio di qualsiasi paese al mondo (record del Sudafrica: ~0,63). Si avvicina a Bitcoin (~0,85). Con pochi umani registrati succede in fretta; le regole restano le stesse.',
  'x-year-2-180d':'Anno 2 +180 g',
  'x-zk-device-key-proof':'Prova ZK della chiave del dispositivo',
  'swap-price-flat':'Nessuno scambio in questo periodo — il prezzo non si è mosso. Il grafico funziona; è il mercato a essere fermo.',
  'logo-sub':'PROVA DI UMANITÀ','phase0-badge':'Beta · verifica del volto','nav-register':'Registrarsi','foot-launched':'Ripartita da zero il 15/11/2026','foot-phase':'Beta','foot-quote':'Il denaro esiste perché esistono le persone. Niente di più, niente di meno.',
  'nav-home':'Home','nav-why':'Perché Aequitas','nav-biz':'Per le imprese','nav-how':'Come funziona','nav-join':'Partecipa','nav-trans':'Trasparenza','nav-explorer':'Explorer','nav-equality':'Uguaglianza','nav-network':'Rete','nav-exchange':'Cambio',
  'reg-title':'🔐 Registrati come Umano Verificato',
  'reg-disclaimer':'Beta: ogni registrazione richiede l’attestazione firmata di un servizio di confronto indipendente — un secondo telefono non dà allo stesso volto un secondo account. Dal 3 ottobre 2026 è attivo un solo servizio di confronto (il secondo server è stato spento); finché non tornerà attivo un secondo, si accettano al massimo 25 nuove registrazioni al giorno. Dal riavvio del 30 settembre 2026 questo vale per ogni account della rete. Ciò che non è ancora vero: i tassi di errore non sono calibrati (servono ~1.000 coppie di impostori). Vitalità: oggi è vincolante solo il compito dello sguardo; lampi di colore, polso e parallasse vengono misurati ma non decidono ancora. Leggi «una persona, un account» come «verificato, con limiti dichiarati», non come «impossibile da aggirare». Nel lungo periodo Aequitas si affiderà alla scansione dell’iride per garantire davvero una persona, una registrazione. Come realizzarla in modo affidabile e rispettoso della privacy è ciò su cui si lavora ora; hardware e tempi non sono ancora decisi.',
  'reg-disc-sum':'Avvertenza beta: cosa vale già e cosa non ancora (apri)',
  'beta-why':'<strong>A cosa serve la beta:</strong> verifica se una persona può essere riconosciuta di nuovo senza che nessuno conservi la sua immagine o un modello completo del volto. La foto e la descrizione completa del volto vengono cancellate in pochi secondi; ciascun servizio di confronto conserva solo un estratto di 64 byte (512 valori sì/no), da cui il volto non si può ricostruire, ma che riconosce una seconda registrazione della stessa persona. È la base per la scansione dell\'iride, che deve funzionare secondo lo stesso principio. <strong>Stato attuale:</strong> ogni servizio detiene ancora l\'estratto intero; suddividerlo in modo che nessun servizio lo abbia intero è costruito e testato ma non ancora attivo, e i tassi di errore non sono ancora tarati.',
  'reg-sub':'Entri nella rete Aequitas e riceva il Suo accredito iniziale di 1.000 AEQ. La registrazione è unica e permanente. È in beta: verificata, con limiti dichiarati — veda l\'avvertenza beta qui sotto.',
  'app-title':'REGISTRAZIONE SOLO VIA APP ANDROID',
  'app-text':'La registrazione avviene solo nell’app Android: una breve acquisizione del volto, verificata da un servizio di confronto indipendente (per ora uno; di norma almeno due). Poi <strong style="color:var(--gold)">vengono accreditati automaticamente 1.000 AEQ</strong>. Cosa viene conservato e cosa no: passo 1 e l’avviso beta qui sotto.',
  's1t':'Connettere','s1d':'L’app registra il tuo volto e una breve sequenza di vitalità (un battito di ciglia, uno sguardo verso un lato casuale, lampi di colore) e li invia ai servizi di confronto (per ora uno, vedi l’avviso beta). Confrontano il volto con tutti quelli registrati con un volto. La foto viene scartata in pochi secondi; resta solo un estratto di 64 byte.',
  's2t':'Prova','s2d':'Una prova ZK Groth16 lega il tuo bio_hash a un impegno (Poseidon di bio_hash, wallet e un sale) senza rivelarlo. Il server delle prove la rilascia solo con il vincolo del wallet e l’attestazione firmata dei servizi di confronto (per ora uno), e il nullifier si può spendere una sola volta: lo stesso volto non conta due volte.',
  's3t':'Ricevere','s3d':'Registrazione confermata su Aequitas BlockDAG entro 1 secondo · 1.000 AEQ accreditati istantaneamente · la Sua identità è registrata permanentemente come umano verificato',
  'priv-bar':'🔒 Beta · Verifica del volto da un servizio di confronto indipendente (per ora uno) · Attestazione firmata obbligatoria · ZKP Groth16 · Resta solo un estratto di 64 byte',
  'conn-wallet':'WALLET CONNESSO','proof-recv':'⚡ PROVA ZK RICEVUTA','proof-hint':'Connetta il wallet per registrarsi',
  'btn-conn':'🦊 CONNETTI METAMASK','btn-reg':'🔐 REGISTRA ON-CHAIN','reg-apk-note':'La registrazione richiede l\'app con verifica del volto (app.apk da questo sito; usi la versione attuale, così un rifiuto mostra il codice per l\'opposizione).',
  'btn-wc':'🔗 CONNETTI WALLETCONNECT',
  'reg-log-hint':'// L\'app La registra da sola. I pulsanti qui sopra servono solo se è arrivato qui tramite un link con una prova già pronta.',
  'reg-details':'Dettagli Registrazione','k-network':'Rete','k-chainid':'ID Catena','k-grant':'Sussidio UBI',
  'k-fee':'Commissione Gas','free':'0,1% commissione di protocollo — nessun gas EVM','k-limit':'Registrazioni','k-limit-v':'Una volta per persona · permanente · immutabile',
  'k-bio':'Volto','never-stored':'Foto scartate in pochi secondi — ogni servizio di confronto conserva solo un estratto di 64 byte',
  'k-proof':'Sistema di Prova','k-conf':'Conferma','k-conf-v':'Entro 1 secondo (1 blocco)',
  'k-sybil':'Protezione Sybil','k-sybil-v':'Un\'identità per persona · legata al volto, soglia non ancora calibrata',
  's-height':'Altezza Blocco',
  's-humans':'Umani Verificati',
  's-supply':'Offerta Totale',
  's-uptime':'Uptime',
  'k-chain':'Nome Catena','k-symbol':'Simbolo','k-btime':'Tempo Blocco',
  'k-cons':'Consenso','k-storage':'Archiviazione','k-dec':'Decimali',
  'btn-add-mm':'+ AGGIUNGI RETE AEQUITAS',
  'humans-title':'Umani Verificati su Aequitas Chain',
  'h-what':'Cos\'è un Umano Verificato?','h-what-t':'Un Umano Verificato è un indirizzo wallet per cui è dimostrato che appartiene a qualcuno il cui volto non è già registrato. Servizi di confronto indipendenti devono concordare per quorum e sulla catena arriva solo una prova ZK Groth16 — nessuna immagine e nessun modello. <strong style="color:var(--gold)">Fino al 23-08-2026 questo verificava un dispositivo e non una persona; ora non più.</strong>',
  'h-zkp':'Sistema di Prova a Conoscenza Zero','h-zkp-t':'Aequitas usa Groth16 su BN128 — la stessa curva di Ethereum e Zcash. Prova: ~200 byte. Verifica: ~10 ms. commitment = Poseidon(bioHash, wallet, deviceSalt), nullifier = Poseidon(bioHash). Il nullificatore deriva dal volto, non dal telefono: un secondo dispositivo non consente alla stessa persona di registrarsi di nuovo, e perdere il telefono non costa la registrazione. Si usa Poseidon anziché una moltiplicazione perché il nullificatore del circuito precedente era invertibile: chiunque poteva risalire al bioHash.',
  'h-sybil':'Resistenza Sybil — Stato Attuale','h-sybil-t':'Il server delle prove rifiuta una registrazione senza l’attestazione firmata dei servizi di confronto (per ora uno) — così lo stesso volto non può essere registrato due volte, nemmeno da dispositivi diversi, cosa che una chiave di dispositivo non ha mai potuto garantire. Dal riavvio del 30 settembre 2026 ogni account della rete ha superato questo controllo. Limite dichiarato: la soglia di confronto non è calibrata su acquisizioni reali: la crittografia è esatta, la biometria sottostante è una misura il cui tasso di errore non è stato quantificato. Prova di vita: oggi è vincolante solo il compito dello sguardo; lampi di colore, polso e parallasse vengono misurati e decideranno una volta calibrati.',
  'h-global':'Inclusione Finanziaria Globale','h-global-t':'Nessun conto bancario, nessuna carta di credito, nessuna esperienza pregressa con le criptovalute. Basta uno smartphone Android con fotocamera. Aequitas è pensato per essere accessibile a ogni essere umano sulla Terra.',
  'h-bio-hw':'Roadmap di Verifica dell\'Identità','h-bio-hw-t':'Oggi (beta): una verifica del volto da parte di servizi di confronto indipendenti la cui maggioranza deve concordare (dal 3 ottobre 2026 ne è attivo uno solo, quindi si accettano al massimo 25 nuove registrazioni al giorno finché non ne è attivo un secondo), e un server delle prove che rifiuta le registrazioni senza la loro attestazione firmata. Si conserva solo un estratto di 64 byte, mai la foto né un modello completo. La soglia non è ancora calibrata su acquisizioni reali: servono circa 1.000 coppie di impostori prima di citare qualunque numero. In programma: quella calibrazione, una vitalità vincolante dai segnali già misurati (lampi di colore, polso, parallasse), un contributo scaglionato per le acquisizioni incerte e un controllo dei duplicati in cui nessun servizio detenga nemmeno l’estratto intero. Nel lungo periodo Aequitas si affiderà alla scansione dell’iride per garantire davvero una persona, una registrazione. Come realizzarla in modo affidabile e rispettoso della privacy è ciò su cui si lavora ora; hardware e tempi non sono ancora decisi.',
  'reg-humans':'Umani Registrati','h-desc':'Ogni indirizzo qui sotto è una persona registrata a cui sono stati accreditati esattamente 1.000 AEQ. Ogni registrazione ha superato un controllo del volto rispetto a tutte le registrazioni precedenti da parte di servizi indipendenti, dimostrato con una prova ZK — dal riavvio del 30 settembre 2026 senza eccezioni. Il registro è permanente, immutabile e sulla catena.',
  'no-humans':'Nessun umano registrato ancora.\n\nScarichi l\'App Android Aequitas e sia il primo umano sulla chain!',
  'reg-stats':'Statistiche Registro','total-humans':'Totale Umani',
  'idx-title':'Indice Aequitas — Punteggio di Uguaglianza Economica in Tempo Reale',
  'idx-desc':'L\'Indice Aequitas misura la disuguaglianza economica tra tutti gli umani verificati in tempo reale. È derivato dal coefficiente Gini della distribuzione dei saldi on-chain. 0 = perfetta uguaglianza. 100 = massima disuguaglianza. Il protocollo attiva automaticamente i meccanismi di redistribuzione quando l\'indice sale.',
  'curr-idx':'Indice Attuale','bar-0':'0 — Perfetta Uguaglianza','bar-100':'100 — Massima Disuguaglianza','wcap-lbl':'Tetto Patrimoniale Attuale:','wcap-mult':'Moltiplicatore:','wcap-avg':'Quota equa:',
  'gini':'Coefficiente Gini','gini-desc':'0 = uguale · 1 = disuguale',
  'supply-desc':'Sempre = Umani × 1.000 AEQ',
  'phase':'Fase Protocollo','phase-desc':'Avanza automaticamente per numero di umani',
  'humans-desc':'Registrazioni verificate col volto',
  'pools-title':'Pool di Redistribuzione',
  'pools-desc':'Le commissioni di trasferimento vanno al 100% all’UBI. Le commissioni di swap sono ripartite 40% validatori / 30% fornitori di liquidità / 30% UBI. Il prelievo sul denaro fermo, il prelievo di uscita del 2% e l’eccedenza oltre il limite vanno al 100% all’UBI. Nessuno può pagare da un fondo, nemmeno con la sua chiave; solo il protocollo distribuisce, ogni giorno.',
  'vel-pool':'Pool Validatori','vel-pool-desc':'40% delle commissioni di swap → ogni umano verificato che gestisce un validatore riceve la stessa quota, ponderata solo sui minuti in cui il suo nodo è stato online quel giorno.',
  'liq-pool':'Pool Liquidità','liq-pool-desc':'30% delle commissioni di swap → fornitori di liquidità AEQ/tUSD, in proporzione alla loro quota LP. Più liquidità = minore impatto sul prezzo per tutti.',
  'ubi-pool':'Pool UBI','ubi-pool-desc':'100% delle commissioni di trasferimento + 30% delle commissioni di swap + 100% del prelievo sul denaro fermo, del prelievo di uscita e dell’eccedenza → diviso in parti uguali tra tutte le persone verificate ogni 24 ore.',
  'phases-title':'Fasi del Protocollo',
  'demurrage-title':'Prelievo sul denaro fermo: un incentivo a circolare',
  'demurrage-desc':'Dal 26 settembre 2026 il denaro fermo paga un piccolo prelievo che dipende dal tipo di conto. Vita quotidiana e normale risparmio restano intatti, e il prelievo va al 100 % al reddito di base.',
  'dem-rate-k':'Aliquote','dem-rate-v':'Persone: 0,5 %/mese oltre 5.000 AEQ · Imprese: 0,5 %/mese oltre 1,5 mesi di fatturato, 1 % oltre 3 mesi · Altri indirizzi: 1 %/mese',
  'dem-grace-k':'Importi liberi','dem-grace-v':'Persone: 5.000 AEQ di risparmi · Imprese: 1,5 mesi di fatturato, almeno 2.000 AEQ; nei primi sei mesi mai più di una persona (fino a 25.000 AEQ), una volta per persona all’anno',
  'dem-reset-k':'Fatturato','dem-reset-v':'Media degli ultimi 90 giorni, o degli ultimi 12 mesi se è più alta (attività stagionali). Gli acquisti contano fino a 9.000 AEQ per persona e trimestre; tra imprese conta solo l’eccedenza, quindi i giri non aggiungono nulla; salari, versamenti propri e cambio in AEQ non contano',
  'dem-dest-k':'AEQ decaduto va a','dem-dest-v':'Pool UBI (100%) — diviso in parti uguali tra tutte le persone',
  'dem-warn-k':'Trasparenza','dem-warn-v':'Il prelievo previsto al mese è mostrato per ogni indirizzo (/api/wirtschaft/konto); viene liquidato una volta al giorno, prima di pagare il reddito di base',
  'story-title':'La Storia di Aequitas — Perché Esiste',
  'nodes-title':'Node Attivi — Topologia Attuale della Rete',
  'nodes-desc':'La rete Aequitas opera attualmente su più node distribuiti geograficamente (numero attuale sopra). Tutti partecipano alla produzione di blocchi, sincronizzazione dello stato e servizio API. Comunicano peer-to-peer via libp2p e sincronizzano lo stato dei blocchi via HTTP. La rete è progettata per supportare node aggiuntivi.',
  'run-node-title':'Esegua il Suo nodo — contribuisca a proteggere la rete',
  'run-node-desc':'Ogni persona registrata può gestire un nodo Aequitas: niente stake, nessuna conoscenza di cripto, un solo comando. Il nodo conserva l’intera catena e controlla da sé ogni blocco. Lo colleghi a te con una conferma nell’app; la chiave privata del tuo wallet non va mai sul server. <strong style="color:var(--text)">Una persona, un validatore:</strong> un nodo il cui operatore non è una persona registrata viene rifiutato. Oggi i produttori di blocchi vengono ammessi a mano dall’operatore, finché ogni nodo non ricalcola da sé ogni valore di un blocco. Ricevono ogni giorno una quota del Validators Pool (40% di tutte le commissioni di swap), ponderata solo sui minuti della giornata in cui il loro nodo ha partecipato.',
  'bootstrap-title':'Connettere un Nuovo Node','bootstrap-desc':'Per eseguire il Suo nodo non occorre configurare alcun punto di ingresso — gli indirizzi dei validatori sono integrati. Il Suo nodo si registra da solo e si sincronizza automaticamente con lo stato completo della chain. Imposti PRIMARY_NODE_URL solo se vuole deliberatamente fissare un punto di ingresso specifico.',
  'tech-title':'Specifiche Tecniche','mm-config':'Configurazione MetaMask',
  'k-lang':'Lingua','k-src':'Codice Sorgente','evm-yes':'Sì — JSON-RPC /rpc · Compatibile MetaMask',
  'proto-label':'Protocollo Aequitas V8 — Documentazione Tecnica',
  'ca-title':'Indirizzi Contratto','ca-text':'Chain: Aequitas Chain (ID: <span class="aeq-cid-voll">—</span>)<br>RPC: __RPC__<br><br>BioVerifier: 0xc369D27b49DE017d113Bbcb9A1884a9e745B6BE2<br>AequitasV8 (Principale): 0x20D271028f32577FCd07b4583A8e0E4eBBdB4F78',
  'ca-desc':'AequitasV8 tiene il registro delle persone: ogni nullifier e ogni commitment esattamente una volta, e chi è una persona registrata. Inoltre mostra i saldi ai wallet (vista ERC-20). Tutto il resto — saldi, reddito di base, tetto alla ricchezza, prelievi, commissioni — lo contabilizza la catena stessa (Go L1): un trasferimento al contratto viene intercettato prima della EVM e contabilizzato lì, in meno di un secondo, senza gas EVM, con commissione dello 0,1 %.<br><br>Una registrazione richiede tre cose: una prova a conoscenza zero Groth16 creata sul telefono, le attestazioni firmate del controllo del volto e la firma della persona stessa (EIP-712) su esattamente questa prova, questa rete e una scadenza. Il contratto BioVerifier verifica la prova sulla catena in circa 10 ms, e la catena rifiuta qualsiasi nullifier già visto — senza mai conoscere un nome, un’identità o dati biometrici.<br><br>La novità qui: il registro non ha proprietario, né funzione di amministrazione, né percorso di aggiornamento, e il codice che lo esegue è aperto e riproducibile da questo repository. Ciò che richiede ancora fiducia è il funzionamento dei nodi stessi, e il modo onesto per ridurla sono più validatori e verificatori indipendenti, non una frase più forte qui.',
  'poa-title':'1. PROVA DI VITA — Recupero Saldi Inattivi','poa-text':'<p>Cosa succede all\'AEQ quando le persone muoiono o diventano permanentemente incapaci? In Bitcoin, i portafogli persi significano fornitura persa permanentemente. Aequitas risolve questo con un sistema di recupero dell\'inattività a più fasi: se un portafoglio non mostra attività per un periodo prolungato, il suo saldo viene gradualmente restituito alla comunità attraverso il pool UBI.</p>',
  'poa-box':'Anno 0–2: Uso normale — nessuna restrizione<br>Anno 2: Avviso 1 — il Guardian può rispondere a nome<br>Anno 2+60g: Avviso 2 — urgenza crescente<br>Anno 2+120g: Avviso 3 — avviso finale<br>Anno 2+180g: AEQ spostato in ESCROW personale (ancora recuperabile)<br>Anno 4: Se ancora inattivo — ESCROW rilasciato al Pool UBI',
  'guard-text':'<p>E se qualcuno è ricoverato in ospedale o non riesce ad accedere al proprio dispositivo per mesi? Il sistema Guardian permette a una persona di fiducia — un altro umano verificato — di confermare che il proprietario del portafoglio è ancora vivo. Il Guardian ha accesso finanziario strettamente nullo: può solo chiamare una singola funzione che reimposta il timer di inattività. Non può spostare, spendere o accedere ai fondi in nessuna circostanza.</p>',
  'guard-box':'1 Guardian per umano · deve essere un umano verificato su Aequitas<br>Il Guardian può SOLO chiamare confirmAlive() — zero diritti di transazione<br>Il Guardian NON PUÒ spostare fondi, trasferire AEQ o accedere al portafoglio<br>Massimo 3 tutelati per Guardian · Blocco di 7 giorni all\'assegnazione · Nessuna relazione circolare',
  'dem-title':'3. PRELIEVO SUL DENARO FERMO: meccanismo anti-accumulo',
  'dem-box':'Persone: 0,5 %/mese solo sulla parte oltre 5.000 AEQ; vita quotidiana e risparmio restano intatti<br>Imprese: fino a 1,5 mesi di fatturato gratis (almeno 2.000 AEQ), poi 0,5 %/mese, oltre 3 mesi di fatturato 1 %/mese<br>Altri indirizzi: 1 %/mese, al massimo 250 AEQ<br>Regolato ogni giorno, 100 % al reddito di base (non bruciato)',
  'dem-text':'<p>Precedente storico: l’esperimento di Wörgl (Austria, 1932) usò una moneta con demurrage e ridusse la disoccupazione del 25% in un anno. Il Chiemgauer (Germania, 2003) funziona con successo da oltre 20 anni con un meccanismo simile.</p><p>Queste regole valgono dal 26 settembre 2026 e si applicano invariate nella rete riavviata il 30 settembre 2026.</p>',
  'cap-title':'4. LIMITE DI RICCHEZZA — Applicazione dell\'Equità Matematica','cap-box':'Limite per le persone: max(5,min(N,25))× la giusta quota (1.000 AEQ)<br>1–4 persone: 5× · +1× per persona · da 25: 25× per sempre<br>Eccedenza ridistribuita subito · Imprese: nessun limite fisso, prelievo sul denaro fermo · Altri indirizzi: al massimo 250 AEQ',
  'ubi-title':'5. REDDITO UNIVERSALE DI BASE — Ridistribuzione Giornaliera','ubi-box':'Fonti: commissioni di trasferimento (100%) · commissioni di swap (30%) · prelievo sul denaro fermo · prelievo di uscita (2%) · eccedenza oltre il limite · deposito per inattività<br><br>Ogni giorno: il fondo UBI viene diviso in parti uguali tra tutte le persone registrate. Dopo ogni distribuzione torna a zero e si riempie di continuo.',
  'inf-title':'6. NESSUNA INFLAZIONE ALGORITMICA — Formula di Fornitura Fissa','inf-box':'L’UNICA regola che crea nuovo AEQ: si registra un nuovo umano verificato.<br><br>Offerta Totale = Umani Verificati × 1.000 AEQ<br><br>Onestamente, durante la beta: questa regola è applicata dal nodo che produce i blocchi, e oggi è un solo nodo dell’operatore, con un solo servizio di confronto. Gli altri nodi non possono ancora verificare da soli che una registrazione abbia superato il controllo del volto. Finché questo controllo non fa parte del consenso, l’operatore potrebbe creare AEQ. Nessuna allocazione ai fondatori.',
  'phases-desc':'Il limite per le persone usa nella Fase 0 un moltiplicatore di avvio: max(5, min(N, 25))× la giusta quota (1.000 AEQ per persona). Con 1–4 persone: 5×. Ogni nuova persona aggiunge 1×. Da 25 persone: fisso a 25× = 25.000 AEQ per sempre. Tutti i passaggi avvengono automaticamente in base al numero di persone. Il limite vale solo per le persone: le imprese non hanno un limite fisso e pagano invece il prelievo sul denaro fermo; gli altri indirizzi detengono al massimo 1.000 AEQ.',
  'p0':'Bootstrap · &lt;100 umani · Limite di Ricchezza: max(5,min(N,25))× media · Scorre 5×→25× fino al 25° umano · Attualmente attivo',
  'p1':'Crescita · 100–10.000 umani · Limite di Ricchezza: 25× la quota equa = 25.000 AEQ',
  'p2':'Stabilità · 10.000–1M umani · Limite di Ricchezza: 25× la quota equa = 25.000 AEQ',
  'p3':'Maturità · oltre 1 mln di persone e Gini sotto 0,30 · Limite di Ricchezza: 25× la quota equa = 25.000 AEQ',
  'wealth-cap-explain':'Il limite per le persone nella Fase 0 (avvio) è max(5, min(N, 25))× la giusta quota di 1.000 AEQ, dove N = persone registrate. 1–4 persone: 5×. Ogni nuova persona aggiunge 1×. Da 25: 25× = 25.000 AEQ per sempre. Le imprese non hanno un limite fisso (pagano il prelievo sul denaro fermo); gli altri indirizzi detengono al massimo 1.000 AEQ.',
  'btn-download-app':'SCARICA L\'APP AEQUITAS',
  'swap-title':'🔄 Scambia AEQ ↔ tUSD','swap-sub':'Scambi AEQ con tUSD (un dollaro di test simulato) attraverso il pool di liquidità nativo. Gli scambi pagano una commissione dello 0,1%; anche i normali trasferimenti AEQ pagano una commissione di protocollo dello 0,1%, che va interamente al reddito di base (nessun gas EVM).',
  'swap-priv-bar':'🔒 0,1% commissione swap · Transfer AEQ 0,1% protocollo (niente gas EVM) · tUSD valuta di test',
  'swap-your-aeq':'Il Suo AEQ','swap-your-tusd':'Il Suo tUSD',
  'swap-fee-est':'Commissione protocollo (0,1%)','swap-details-hdr':'Dettagli Scambio',
  'swap-out-lbl':'Riceve (stima)','swap-impact-lbl':'Impatto sul prezzo','swap-rate-lbl':'Tasso di cambio',
  'swap-depth-lbl':'Composizione del Pool','amm-title':'x × y = k — AMM a Prodotto Costante',
  'amm-text':'Quando scambi AEQ con tUSD, la riserva AEQ cresce e quella tUSD diminuisce — il loro prodotto rimane sempre uguale a k. Scambi più grandi causano un maggiore impatto sul prezzo. La commissione dello 0,1% viene detratta prima di applicare la formula.',
  'swap-btn-go':'🔄 SCAMBIA',
  'swap-log-hint':'// Colleghi il wallet per scambiare...',
  'swap-no-liquidity':'Nessun tUSD ancora?','swap-faucet-desc':'Gli umani registrati possono richiedere tUSD di test una volta','swap-btn-faucet':'💧 RICHIEDI tUSD DI TEST',
  'swap-addliq-title':'Fornire Liquidità','swap-addliq-desc':'Sia il primo a depositare — il Suo rapporto imposta il prezzo iniziale.','swap-btn-addliq':'💧 AGGIUNGI LIQUIDITÀ',
  'swap-lp-title':'La Sua posizione LP','swap-lp-share':'Quota del Pool','swap-lp-withdrawable':'Prelevabile',
  'swap-lp-pct-label':'% della Sua posizione','swap-lp-youget':'Riceverà','swap-btn-removeliq':'🔥 RIMUOVI LIQUIDITÀ',
  'swap-pool-title':'AEQ / tUSD — Stato del Pool',
  'swap-pool-aeq':'Riserva AEQ','swap-pool-tusd':'Riserva tUSD','swap-pool-price':'Prezzo Spot',
  'swap-fee-bps':'Commissione Swap',
  'swap-pools-addr-title':'Indirizzi Pool Tokenomics',
  'swap-validators':'Validatori (40%)','swap-lps':'Fornitori di Liquidità (30%)','swap-ubi':'Pool UBI (30%)','swap-treasury':'Tesoreria (0%)',
  'ubi-hero-title':'REDDITO UNIVERSALE DI BASE — POOL UBI',
  'ubi-hero-sub':'Accumulando — prossimo pagamento distribuito equamente a tutti gli umani verificati in:',
  'ubi-hero-sub-empty':'Fondo vuoto dall’ultimo pagamento delle 20:00. Si riempie con commissioni di trasferimento, commissioni di swap (30% dello 0,1%), prelievo sul denaro fermo, prelievo di uscita ed eccedenza oltre il limite.',
  'ubi-time-bar-lbl':'Tempo al pagamento giornaliero (20:00 ora di Berlino)',
  'ubi-bal-lbl':'saldo attuale del pool','ubi-hero-desc':'Diviso equamente tra tutti · pagato ogni 24h · il pool si azzera dopo ogni pagamento · nessun saldo minimo richiesto',
  'ubi-how-fills':'Come si riempie il Pool UBI',
  'ubi-src-swap':'Commissioni Swap','ubi-src-swap-d':'Ogni swap AEQ↔tUSD contribuisce il 30% della sua commissione dello 0,1%. Più trading = riempimento più rapido.',
  'ubi-src-dem':'Prelievo sul denaro fermo','ubi-src-dem-d':'Persone oltre 5.000 AEQ (0,5 %/mese), imprese oltre 1,5 mesi di fatturato (0,5–1 %/mese) e altri indirizzi (1 %/mese). Regolato ogni giorno, il 100 % va al reddito di base. Dal 26 sett. 2026.',
  'ubi-src-cap':'Overflow Limite di Ricchezza','ubi-src-cap-d':'Per le persone oltre il tetto (25× la quota equa = 25.000 AEQ; più basso finché sono registrati meno di 25 umani: 1.000 AEQ per umano, almeno 5.000) l’eccedenza viene ridistribuita subito. Il 100 % va al reddito di base. Le imprese non hanno un tetto fisso.',
  'pools4-header':'I TRE POOL DI REDISTRIBUZIONE',
  'ubi-see-above':'vedi conto alla rovescia sopra','ubi-timer-above':'⏰ conto alla rovescia mostrato sopra',
  'usp-headline':'Per la prima volta nella storia — tutti iniziano alla pari',
  'usp-sub':'Se possiede uno smartphone Android, ha i requisiti. Senza banca, senza conoscenze crypto, senza investimento.',
  'usp-c1-title':'Commissione 0,1% · niente gas EVM','usp-c1-desc':'Nessun gas ETH/MATIC per registrarsi. I trasferimenti pagano una commissione di protocollo dello 0,1% (in tempo reale dal nodo), non «gratis per sempre».',
  'usp-c2-title':'1.000 AEQ per ogni umano','usp-c2-desc':'Miliardario o agricoltore di sussistenza: ognuno riceve esattamente 1.000 AEQ. Né più né meno. Lo stesso inizio per tutti, fissato nel codice.',
  'usp-c3-title':'Accessibile a tutti','usp-c3-desc':'Nessun conto bancario, nessuna carta di credito, nessun documento, nessun hardware aggiuntivo — solo la fotocamera che il Suo telefono Android ha già.',
  'usp-c4-title':'UBI quotidiano per sempre','usp-c4-desc':'Una volta registrato, partecipa automaticamente al giro giornaliero del reddito di base, senza alcuna azione. Si distribuisce ciò che commissioni e tetto patrimoniale hanno versato nel fondo comune: nei giorni tranquilli può essere poco o nulla.',
  'v7-intro-title':'Cos\'è AequitasV8?',
  'v7-intro-text':'AequitasV8 ha esattamente due compiti: il registro delle persone e la vista ERC-20 dei saldi per i wallet. Ogni registrazione porta la firma della persona stessa (EIP-712), legata a questa rete, a questa prova e a una scadenza — una firma precedente al riavvio del 30 settembre 2026 qui non vale. Nessun proprietario, nessuna funzione di amministrazione, nessun aggiornamento. Saldi, reddito di base e commissioni li contabilizza la catena stessa (Go L1), anche i trasferimenti (niente gas EVM, commissione dello 0,1 %).',
  'swap-sell-label':'Vendi','swap-receive-label':'Riceve',
  'gini-what-title':'Cos e il Coefficiente di Gini?','gini-what-text':'Sviluppato dallo statistico italiano Corrado Gini (1912). Misura la distribuzione della ricchezza confrontando i saldi reali con una linea di base ipoteticamente perfettamente equa. Scala: 0 (tutti hanno lo stesso) a 1 (una persona ha tutto). Utilizzato da Banca Mondiale, OCSE, ONU per confrontare i paesi. Valori di riferimento: Bitcoin ≈ 0,85 · Sudafrica (record mondiale) ≈ 0,63 · USA ≈ 0,41 · Germania ≈ 0,31 · Scandinavia ≈ 0,27 · Obiettivo a lungo termine di Aequitas: Gini sotto 0,30. La fase 3 (maturità) si raggiunge solo con 1 mln di persone e un Gini sotto 0,30.','gini-calc-title':'Come si calcola l indice','gini-calc-text':'Vengono raccolti tutti i saldi AEQ degli umani verificati. La formula calcola la differenza assoluta media tra tutte le possibili coppie di saldi, normalizzata per la popolazione al quadrato (n²) e il saldo medio (x̄). Risultato 0–1 moltiplicato per 100 = Indice Aequitas. Il nodo lo calcola dai saldi attuali; dopo ogni pagamento giornaliero del reddito di base viene salvata un’istantanea per il grafico storico.','gini-why-title':'Perche Gini','gini-why-text':'Un semplice rapporto tra il più ricco e il più povero è facile da aggirare: 10.000 wallet potrebbero mostrare poca dispersione mentre il 90 % degli AEQ è in 100 mani — il Gini lo rileva, un rapporto no. Riassume l’intera distribuzione tra tutti gli umani verificati in un numero che chiunque può ricalcolare. È una misura, non una leva di controllo: le fasi e il tetto di ricchezza seguono il numero di umani registrati e le regole di redistribuzione sono fissate nel protocollo. Nessuno può modificare la lettura.',
  'guard-title':'🛡 Sistema Guardian','guard-my-lbl':'Il mio Guardian','guard-none':'Nessuno',
  'guard-set-lbl':'Impostare / cambiare Guardian','guard-set-hint':'Deve essere un umano registrato su Aequitas · Blocco temporale di 7 giorni · Il Guardian può solo confermare la Sua vitalità, non accedere ai fondi · Max 3 assistiti per Guardian',
  'guard-confirm-lbl':'Confermare in vita (come Guardian)','guard-confirm-hint':'Se il Suo assistito non riesce ad accedere al proprio wallet, confermi la sua vitalità per evitare che i fondi vengano trasferiti in escrow dopo 910 giorni di inattività.','guard-recover-btn':'🔓 RECUPERA DALL\'ESCROW',
  'faq-title':'❓ FAQ','faq-q1':'I miei dati biometrici sono al sicuro?','faq-a1':'Il tuo volto viene acquisito e inviato ai servizi di confronto indipendenti (per ora uno): è l’unico modo per verificare «una persona, un account». La foto e la descrizione completa del volto vengono scartate in pochi secondi; non vengono conservate. Resta un estratto di 64 byte (512 valori sì/no): il volto non si può ricostruire, ma riconosce una persona che torna, per questo è trattato come dato biometrico. Un limite onesto, dichiarato e non nascosto: ogni servizio conserva l’estratto intero. Una modalità divisa, in cui nessun singolo servizio lo ha intero, è costruita e testata, ma non è ancora la verifica vincolante.',
  'faq-q1b':'La registrazione dimostra che sono una persona reale e unica?','faq-a1b':'Meglio di quanto una chiave del dispositivo abbia mai potuto, e non ancora dimostrabile come numero. Il volto viene confrontato da servizi di confronto indipendenti la cui maggioranza deve concordare (dal 3 ottobre 2026 ne è attivo uno solo, con al massimo 25 nuove registrazioni al giorno), e il server delle prove rifiuta una registrazione senza la loro attestazione firmata: così la stessa persona su un secondo telefono viene scoperta, cosa che una chiave del dispositivo non ha mai potuto fare. Dal riavvio del 30 settembre 2026 questo vale per ogni account. Limite dichiarato: il tasso di errore non è stabilito, perché la soglia non è calibrata su acquisizioni reali, il che richiede circa 1.000 coppie di impostori. Vitalità: oggi è vincolante solo il compito dello sguardo; i segnali più forti vengono misurati e calibrati. Nel lungo periodo Aequitas si affiderà alla scansione dell’iride per garantire davvero una persona, una registrazione. Come realizzarla in modo affidabile e rispettoso della privacy è ciò su cui si lavora ora; hardware e tempi non sono ancora decisi.',
  'faq-q2':'Posso registrarmi con un wallet diverso in seguito?','faq-a2':'Non può registrarsi di nuovo, ma può trasferirsi. Una registrazione appartiene a un solo wallet: il nullifier ricavato dal Suo volto si usa una volta sola. Se perde il wallet, trasferisce la Sua umanità su un nuovo wallet nell\'app con il volto («Recupera account»): subito con il codice di recupero, altrimenti dopo 14 giorni, durante i quali il vecchio wallet può opporsi. Il saldo resta sul vecchio wallet e non c\'è un secondo contributo iniziale.',
  'faq-q3':'Cosa succede se perdo il telefono?','faq-a3':'I Suoi AEQ sono legati alla Sua chiave privata, non al telefono: con la seed phrase accede al wallet da qualsiasi dispositivo. Se ha perso anche la seed phrase, trasferisce la Sua umanità su un nuovo wallet con il volto: subito con il codice di recupero (l\'app lo offre subito dopo la registrazione; uno solo per wallet, non modificabile), altrimenti dopo 14 giorni. Il saldo del vecchio wallet però va perso.',
  'path-title':'Scelga il Suo percorso','path-human-title':'Sono un Umano','path-human-desc':'Voglio registrarmi, ricevere 1.000 AEQ e unirmi alla rete di reddito di base.','path-human-steps':'1. Scarichi l’app Android Aequitas<br>2. Faccia nell’app il breve controllo del volto dal vivo<br>3. Colleghi MetaMask<br>4. Riceva 1.000 AEQ appena il controllo è superato',
  'path-node-title':'Sono un Operatore di Node','path-node-desc':'Voglio eseguire un node completo, partecipare alla produzione di blocchi e guadagnare dal pool validatori del 40%.','path-node-steps':'1. Registrati come persona nell’app (obbligatorio)<br>2. Prendi in affitto un piccolo server Linux<br>3. Incolla un comando: chiede solo l’indirizzo del tuo wallet<br>4. Conferma la richiesta nell’app (scheda Nodo)<br>5. Una volta ammesso come produttore di blocchi: una quota giornaliera del pool dei validatori',
  'path-dev-title':'Sono uno Sviluppatore','path-dev-desc':'Voglio costruire su Aequitas, integrare l\'API o contribuire al protocollo.','path-dev-steps':'1. JSON-RPC compatibile EVM<br>2. Chain ID: <span class="aeq-cid">—</span> · RPC: /rpc<br>3. OpenAPI: /api/* endpoint<br>4. Metriche: /metrics (Prometheus)',
  'story-flow-title':'Diagramma di Flusso Token AEQ','story-topo-title':'Topologia di Rete — Stato Attuale',
  'swap-price-title':'AEQ / tUSD — Prezzo Live','swap-price-desc':'Prezzo in tempo reale derivato dalle riserve del pool (x·y=k). Si aggiorna ogni 8 secondi con nuovi dati.','swap-price-empty':'Nessun dato del pool ancora — aggiungi liquidità per vedere il grafico dei prezzi.',
  'k-zkp':'Sistema ZKP','k-hash':'Sistema Hash','k-sybil-prot':'Protezione Sybil',
  
  
  's-validators':'Validatori Attivi',
  'expl-heading':'Esplora blocchi'},
tr:{
  'g-full-guide':'📘 Ayrıntılı kılavuz (GitHub, Almanca)',
  'g-need-t':'Neye ihtiyacınız var',
  'g-ssh-t':'Adım 1 — Sunucunuza bağlanın',
  'g-ssh-d':'Herhangi bir sağlayıcıdan Ubuntu 22.04 veya 24.04 yüklü bir sunucu kiralayın; IP adresi ve parola e-postayla gelir. Windows’ta “PowerShell”, Mac’te “Terminal” açın, aşağıdaki satırı sunucunuzun IP adresiyle yazın ve parolayı girin. Parolayı yazarken ekranda bir şey görünmez — bu normaldir.',
  'g-paste-t':'Adım 2 — Üç satırı yapıştırın',
  'g-check-t':'Çalışıyor mu?',
  'g-update-t':'Güncelleme',
  'g-safe-t':'Bir dosyayı yedekleyin',
  'g-help-t':'Bir şey ters giderse',
  'ng-kopf':'Tek komut · kripto bilgisi gerekmez · yaklaşık 20 dakika, çoğu bekleme',
  'ng-need-d':'<strong style="color:var(--text)">Kiralık bir Linux sunucu (VPS)</strong>: Ubuntu 22.04 veya 24.04, genel bir IPv4 adresi ve açık 8080 ile 4001 bağlantı noktaları. <strong style="color:var(--text)">Asgari donanım, istisnasız:</strong> güncel nesil 4 CPU çekirdeği, 8 GB RAM, bir NVMe SSD üzerinde 40 GB boş alan. Çoğu sağlayıcıda ayda yaklaşık 10–15 € tutar. <strong style="color:var(--text)">Aequitas uygulaması</strong> telefonunuzda, kaydınız tamamlanmış olarak. Hepsi bu: alan adı yok, MetaMask yok, kopyalanacak özel anahtar yok. Cüzdanınız, kelime listesi ve özel anahtarı asla sunucuya gitmez, yalnızca adresi gider.<br><br><strong style="color:var(--text)">Fazla zayıf donanım otomatik olarak reddedilir.</strong> Bu, hiçbir insan karar vermeden üç noktada olur: (1) Betik kurulumdan önce çekirdekleri, belleği ve boş alanı kontrol eder ve biri asgarinin altındaysa durur. (2) Düğüm başladıktan sonra kendini ölçer. Saniyede en az 20.000 imza denetimi ve veritabanı commit\'i başına en fazla 5 ms gerekir; aksi halde betik onu durdurur. (3) Kayıt sırasında ağ, sunucuyu kendi hesaplama testiyle bir kez daha ölçer. Geçemeyen sunucu doğrulayıcı olarak reddedilir ve düğüm durdurulur. Nedeni: fazla yavaş bir doğrulayıcı herkes için her bloğu geciktirir.',
  'ng-s2-d':'Üç satırı kopyalayın, pencereye yapıştırın ve Enter\'a basın. Birincisi Docker\'ı kurar, ikincisi Aequitas\'ı indirir, üçüncüsü her şeyi kurar. Betik uygulamadaki <strong style="color:var(--text)">cüzdan adresinizi</strong> sorar (“Al” altında, 0x ile başlar) ve sunucunun IP adresini onaylamanızı ister. Ardından ağdan okuduğu blok üreticileri listesini gösterir. Bunu <code style="color:var(--teal)">aequitas.digital/api/status</code> adresindeki <code style="color:var(--teal)">produzenten</code> alanıyla karşılaştırın ve y ile onaylayın. Sonra düğümü kendisi derler ve başlatır; ilk seferinde yaklaşık 10 dakika sürer.',
  'ng-s3-t':'Adım 3 — Uygulamada onaylayın',
  'ng-s3-d':'Sonunda pencerede altı haneli bir kontrol sayısı görünür. Uygulamada <strong style="color:var(--text)">Node</strong> sekmesini açın: sunucunuzun isteği orada bir sayıyla görünür. Yalnızca sayı tam olarak aynıysa <strong style="color:var(--text)">Onayla</strong>’ya dokunun. Cüzdanınız en fazla iki imza ister — biri düğümü size bağlar, diğeri onu zincirdeki doğrulayıcı kaydına yazar. İkisi de ücretsizdir ve para hareket ettirmez. Uygulama, isteğin sizin cüzdanınız için üretildiğini ve düğümün gösterdiği anahtara gerçekten sahip olduğunu denetler — yabancı veya değiştirilmiş bir istek siz imzalamadan reddedilir. Betik onayı kendisi fark eder ve düğümü yeniden başlatır. Kopyalanacak ya da yazılacak bir şey yok.',
  'ng-s4-t':'Adım 4 — Blok üreticisi olarak kabul',
  'ng-s4-d':'Düğümünüz artık tam bir gözlemci olarak çalışıyor: tüm zinciri tutar ve her bloğu kendisi denetler. Blok üreticileri hâlâ operatör tarafından elle kabul edilir — her düğüm bir bloğun her değerini kendisi yeniden hesaplamadıkça kötü niyetli bir üretici para yaratabilirdi. Düğümünüzün imza adresini (betik gösterir) ana sayfadaki Telegram grubuna gönderin. Bu denetim tamamlandığında kabul adımı kalkar ve düğümü olan her kayıtlı insan otomatik olarak üretici olur.',
  'ng-check-d':'İki sayı, birkaç blok farkla aynı olmalıdır. Günlüğü izlemek için: <code style="color:var(--teal)">docker compose logs -f node</code> — Ctrl+C yalnızca görünümü kapatır, düğüm çalışmaya devam eder.',
  'ng-update-d':'Düğüm yeniden başlatmanın ardından kendiliğinden geri gelir ve kaçırdıklarını yakalar.',
  'ng-safe-d':'.env dosyası düğümünüzün anahtarlarını içerir. Onu kendi bilgisayarınıza kopyalayın (aşağıdaki satır, orada çalıştırılır). Kaybolursa düğüm yeni bir kimlik alır: yeniden bağlamanız ve yeniden kabul edilmeniz gerekir. Yeni bir sunucuya mı taşınıyorsunuz? Eski .env’i yanınıza alın, her şey olduğu gibi kalır.',
  'ng-help-d':'<strong style="color:var(--text)">“not a registered human”</strong> — önce uygulamada kaydolun. <strong style="color:var(--text)">“No confirmation from the app”</strong> — <code style="color:var(--teal)">bash einrichten.sh</code> komutunu yeniden çalıştırın ve uygulamada Node sekmesinde yeniden onaylayın. <strong style="color:var(--text)">Uygulama: “başka bir cüzdan için üretildi”</strong> — kurulumda başka bir adres girdiniz; uygulamada görünen adresle yeniden kurun. <strong style="color:var(--text)">Yükseklik geride kalıyor</strong> — sağlayıcınızın güvenlik duvarında 8080 ve 4001 portlarını açın. Hâlâ takıldınız mı? Telegram grubunda sorun — asla özel anahtar veya .env dosyası göndermeyin.',
  'vg-kopf':'Tek komut · tek soru · yaklaşık 20 dakika, çoğu indirme',
  'vg-need-d':'<strong style="color:var(--text)">Kiralık bir Linux sunucu (VPS)</strong>: Ubuntu 22.04 veya 24.04, genel bir IPv4 adresi ve açık 80 ile 443 bağlantı noktaları. <strong style="color:var(--text)">Asgari donanım:</strong> 2 CPU çekirdeği, 4 GB RAM, bir SSD üzerinde 40 GB boş alan. Yüz modelleriyle birlikte program tek başına yaklaşık 5 GB\'tır. <strong style="color:var(--text)">Fazla zayıf donanım otomatik olarak reddedilir:</strong> betik kurulumdan önce çekirdekleri, belleği ve alanı kontrol eder ve biri asgarinin altındaysa durur. Fazla yavaş bir karşılaştırma hizmeti her kaydı bekletirdi. <strong style="color:var(--text)">Kendi alan adınız gerekmez:</strong> betik https://&lt;tireli-IP-adresiniz&gt;.sslip.io adresini kullanır ve sunucu HTTPS sertifikasını kendisi alır. <strong style="color:var(--text)">Aequitas uygulamasında kayıtlı olmalısınız.</strong> Sunucuya yalnızca cüzdanınızın adresi gider. Bir doğrulayıcı ile bir validatör aynı sunucuyu paylaşabilir; o zaman en az 10 çekirdek, 20 GB RAM ve 100 GB SSD olmalıdır.',
  'vg-s2-d':'Üç satırı kopyalayın, pencereye yapıştırın ve Enter’a basın. Betik tek bir şey sorar: uygulamadaki <strong style="color:var(--text)">cüzdan adresiniz</strong> (“Al” altında, 0x ile başlar). <strong style="color:var(--text)">Tüm anahtarları kendi sunucunuzda</strong> üretir — başkasından, bizden bile anahtar almayın: aynı sırrı taşıyan iki doğrulayıcı bir sayılır. Tanınan koordinatörlerin listesini ağdan alır, programı indirir (ilk seferde yaklaşık 5 GB), başlatır ve HTTPS’i kurar.',
  'vg-s3-t':'Adım 3 — Anahtarı onaylayın ve doğrulayıcı olarak başvurun (uygulamada)',
  'vg-s3-d':'Sonunda betik doğrulayıcınızın adresini gösterir. Uygulamayı açın: <strong style="color:var(--text)">Düğüm sekmesi → «Doğrulayıcı» kartı → «Anahtarı onayla»</strong>, doğrulayıcınızın adresini girin (https://…), «Kanıtı al»a dokunun ve cüzdanınızla onaylayın. Ardından <strong style="color:var(--text)">doğrulayıcı kaydını</strong> açın ve «Başvur»a dokunun. Doğrulayıcıların üçte ikisi onaylar onaylamaz kabul edilirsiniz — o andan itibaren doğrulayıcınız kendini ağa kendisi bildirir ve otomatik olarak kullanılır. Kimsenin elle bir şey girmesi gerekmez. Sunucunuz çökerse 30 dakika sonra kendiliğinden kullanılmaz olur.',
  'vg-check-d':'<code style="color:var(--teal)">"status":"ok"</code> ve <code style="color:var(--teal)">"sketch_seed_configured":true</code> şu anlama gelir: kendi projeksiyonunuzla çalışıyor. Günlük için: <code style="color:var(--teal)">docker compose logs -f verifier</code>.',
  'vg-update-d':'Program sürümü betikte sabittir; böylece her doğrulayıcı aynı şekilde denetler. Yeni sürüm depo ile gelir.',
  'vg-safe-d':'.env dosyası doğrulayıcınızın anahtarlarını içerir. Onu kendi bilgisayarınıza kopyalayın (aşağıdaki satır, orada çalıştırılır). Kaybolursa doğrulayıcınız yeni bir doğrulayıcı olur: yeni anahtarlar, yeni kabul. Betik bugün her doğrulayıcı gibi <strong style="color:var(--text)">test modunda</strong> başlar (ALLOW_REAL_BIOMETRIC_DATA=false); gerçek işletim ayrı bir karar ve hukuki onay gerektirir.',
  'vg-help-d':'<strong style="color:var(--text)">“Bu sunucu fazla zayıf”</strong>: yukarıdaki asgari donanımın altında. Daha büyük bir sunucu kullanın. <strong style="color:var(--text)">“imaj alınamıyor”</strong>: indirme kesildi ya da GitHub kısa süre erişilemezdi. <code style="color:var(--teal)">bash einrichten.sh</code> komutunu yeniden çalıştırın. <strong style="color:var(--text)">“80 numaralı bağlantı noktası kullanımda”</strong>: orada zaten bir web sunucusu çalışıyor. Ayrı bir sunucu kullanın. <strong style="color:var(--text)">“HTTPS henüz erişilemiyor”</strong>: sağlayıcınızın güvenlik duvarında 80 ve 443 numaralı bağlantı noktalarını açın, sonra <code style="color:var(--teal)">bash einrichten.sh</code> komutunu yeniden çalıştırın. <strong style="color:var(--text)">“koordinatör listesi okunamıyor”</strong>: ağ kısa süre erişilemezdi. Daha sonra yeniden deneyin. Özel anahtarı veya .env dosyasını asla kimseye göndermeyin.',
  'ubi-src-exit':'Çıkış kesintisi','ubi-src-exit-d':'AEQ bir stablecoin\'e çevrilirken %2. Kendi yatırdığınız tutar ücretsiz geri döner; insanlar ayrıca ayda 3.000 AEQ\'yu kesintisiz çevirir. %100\'ü temel gelire gider. 1 Eki 2026\'dan itibaren.',  'ubi-src-tx':'Transfer ücretleri','ubi-src-tx-d':'Her AEQ transferi üstüne %0,1 öder. İnsanlar ayın ilk 1.000 AEQ\'sunu ücretsiz harcar; işletmeler maaşlarda hiçbir şey ödemez. Ücretin tamamı buraya gelir.','pool-badge-v':'takas ücretinin %40','pool-badge-l':'takas ücretinin %30','pool-badge-u':'tüm yeniden dağıtım','pool-next':'⏰ Sonraki:','treasury-retired':'Eski hazine 24.09.2026 tarihinden beri devre dışı: hiçbir şey almaz ve kimse ondan ödeme yapamaz. Kalan bakiye:','x-flow-1':'● Transfer → %100 UBI','x-flow-2':'● Bekleyen para, çıkış, sınır → %100 UBI','x-flow-3':'● Takas → %30 UBI','x-flow-4':'%40 validator · %30 LP',
  'x-consensus-ghostdag-knightdag':'◆ Uzlaşı: GHOSTDAG + KNIGHTDAG',
  'x-contract-code':'Sözleşme kodu',
  
  'x-network-consensus':'→ Ağ / uzlaşı',
  'x-node-decentralization-roadmap':'Düğüm merkezsizleşme yol haritası',
  'x-open-source-chain-logic':'Açık kaynaklı zincir mantığı',
  'x-phase-0-now':'Aşama 0 (şimdi):',
  'x-phase-1-100-humans':'Aşama 1 (100+ kişi):',
  'x-phase-2-10-000-humans':'Aşama 2 (10.000+ kişi):',
  'x-phase-3-1m-humans-gini':'Aşama 3 (1 milyon+ kişi ve Gini &lt; 0,30):',
  'nr-intro':'30 Eylül 2026’daki yeniden başlatmadan beri blokları tek bir doğrulayıcı üretiyor; ikincisi şimdilik duraklatıldı. Doğrulayıcı düğümleri yalnızca kayıtlı insanlar çalıştırabilir — bu bir güvenlik şartıdır. Aşağıdaki adımlar protokol aşamalarına bağlı hedeflerdir: protokol aşamayı otomatik belirler ama henüz asgari düğüm sayısı dayatmaz.',
  'nr-0':'Blokları tek bir sunucu üretiyor; kendi veritabanı ve kendi kanıt sunucusuyla. İkincisi şimdilik duraklatıldı. Güven, açık kodla sağlanır. Her kayıtlı insan, her bloğu kendisi denetleyen bir düğüm çalıştırabilir — tek komut, stake yok. Her düğüm her değeri kendisi yeniden hesaplayana kadar yeni blok üreticileri elle kabul edilir.',
  'nr-1':'Daha çok bağımsız düğüm işletmecisi; her biri doğrulayıcı havuzundan pay alır (takas ücretlerinin %40’ı).',
  'nr-2':'Hedef: en az 10 bağımsız düğüm işletmecisi.',
  'nr-3':'Hedef: tümüyle merkezsiz bir BlockDAG — hiçbir tek işletmeci zinciri sansürleyemez ya da durduramaz.',
  'nr-outro':'Adım adım kılavuz Ağ → Node çalıştır bölümünde: kiralık bir sunucuda tek komut, ardından uygulamada bir kez onaylamak. Blok üreticileri doğrulayıcı havuzundan kazanır — ne kadar çok düğüm, ağ o kadar dayanıklı.',
  'x-protocol-mechanisms':'Protokol düzenekleri',
  'x-what-happens-to-aeq-when':'Biri öldüğünde ya da kalıcı olarak iş göremez hâle geldiğinde AEQ’ya ne olur? Bitcoin’de ve çoğu kripto parada kaybolan cüzdan, sonsuza dek kaybolmuş arz demektir — milyonlarca BTC’nin kalıcı olarak erişilemez olduğu tahmin ediliyor. Aequitas bunu çok aşamalı bir hareketsizlik kurtarmasıyla çözer: bir cüzdan uzun süre hareket göstermezse bakiyesi temel gelir havuzu üzerinden yavaş yavaş topluluğa döner, böylece gerçekten dolaşımdaki arz anlamını korur.',
  'x-what-if-someone-is-hospitalized':'Peki biri hastanede yatıyorsa, cezaevindeyse ya da aylarca cihazına erişemiyorsa? Güvenilen kişi düzeneği, bir başka doğrulanmış insanın cüzdan sahibinin hâlâ hayatta olduğunu doğrulamasına izin verir ve AEQ’sunun emanete geçmesini önler. Bu kişinin hiçbir mali erişimi yoktur: yalnızca hareketsizlik saatini sıfırlayan tek bir işlevi çağırabilir. Hiçbir koşulda para taşıyamaz, harcayamaz ya da paraya erişemez.',
  'bv-desc':'Bir doğrulayıcı <strong style="color:var(--text)">sayıların tutmasını</strong> güvence altına alır. Diğer her şeyin dayandığı tek şeyi güvence altına almaz: <strong style="color:var(--text)">kimsenin iki kez kaydolmamasını</strong>. O olmadan “bir insan, bir gelir” yalnızca bir slogandır — defter kusursuz doğru ve tamamen değersiz olurdu. Bugün bu söz çok az makineye dayanıyor ve eklediğiniz her makine onu kırmayı zorlaştırıyor. Onu taşıyan iki rol — bir yüzün zaten kayıtlı olup olmadığına karar veren <strong style="color:var(--text)">doğrulayıcı</strong> ve bu kararları toplayan <strong style="color:var(--text)">koordinatör</strong> — ayrı görevlerdir. Koordinatörleri bugün ağ operatörü çalıştırıyor; bu kılavuz tek bir komutla bir doğrulayıcı kurar.',
  'bv-honest-d':'Bu bölüm beta aşamasında ve sınırlar gerçek. Ortak karşılaştırma tek kullanımlık kriptografik malzeme tüketir ve bir teslimat şu an daha fazlası gerekmeden birkaç düzine kaydı karşılar — yani gizli yol önce küçük ölçekte kendini kanıtlar, milyonlarda değil. İş yükü ayrıca kayıtlı kişi sayısıyla birlikte büyür. Bu sayıları yuvarlamak yerine yayımlıyoruz: yüzünü isteyen bir sistemin, neyi yapıp neyi henüz yapamadığı konusunda belirsiz kalmaya hakkı yoktur.',
  'bv-honest-t':'Bugün durum ne — açıkça',
  'bv-status-d':'Kayıtlı herkes bugün aşağıdaki komutla bir doğrulayıcı kurabilir; tüm anahtarlar kendi sunucunuzda üretilir. Yeni doğrulayıcılar denetime <strong style="color:var(--text)">operatör tarafından elle</strong> alınır (denetim bulgusu K2, 30.09.2026): kendini kaydeden her anahtar hemen sayılsaydı, yeterince anahtarı olan tek bir kişi tek başına tüm yeter sayıyı oluşturabilirdi. Operatör her doğrulayıcının arkasında kayıtlı bir insan olduğunu ve bu kişinin yalnızca bir tane çalıştırdığını denetler. Kabul edilene kadar doğrulayıcınız çalışır ama istek almaz.',
  'bv-status-t':'Durum: açık — tek komut, kabul operatör tarafından',
  'bv-title':'Yalnızca doğrulayıcı çalıştırmak yetmez — nedeni şu',
  'bv-what-d':'Bir yüz size asla resim olarak gönderilmez: görüntü kontrolden sonra atılır ve makineniz yalnızca 64 baytlık bir özet (512 evet/hayır değeri) saklar — geri dönen birini tanımaya yeter, bir yüzü yeniden kurmaya yetmez. Makinenizin bu özetin yalnızca toplamsal bir payını tutacağı bölünmüş bir mod vardır — tek başına gürültüden ayırt edilemez, komitenizle birlikte karşılaştırılır, böylece kimse yanıttan fazlasını öğrenmez. Yapıldı ve test edildi ama <strong style="color:var(--text)">henüz etkin değil</strong>, çünkü eşiği hiç ayarlanmadı. O zamana kadar her doğrulayıcı özetin tamamını tutar ve henüz vermediğiniz bir korumayı ima etmektense bunu söylemeyi tercih ederiz.',
  'bv-what-t':'Neyi tutardınız — ve neyi asla görmezdiniz',
  'bv-why-d':'Bir kayıt ancak <strong style="color:var(--text)">birden fazla farklı doğrulayıcı</strong> onayladığında kabul edilir. Çalınan tek bir anahtar yetmez — saldırganın tüm bir komiteye ihtiyacı vardır. Ve <strong style="color:var(--neon)">bir insan tam olarak bir doğrulayıcı anahtarı tutabildiği</strong> için, bir komite satın almak o kadar insan olmak demektir. 100 doğrulayıcı varken 10’unu elinde tutan birinin üç kişilik bir komitenin tamamına sahip olma şansı 1.000’de 1’in altındadır. Katılan her kişi bu sayıyı küçültür. Katılımcı sayısının doğrudan güvenlik <em>olduğu</em> tek yer burasıdır. <strong style="color:var(--text)">Bu hesap her verifier anahtarı için bir insan varsayar.</strong> Blok üretiminde zincir bunu zorunlu kılar; verifier anahtarlarında bunu kabul sırasında operatör denetler, zincir henüz değil. O zamana kadar yukarıdaki sayı güvenliğin üst sınırıdır, ölçümü değil.',
  'bv-why-t':'Her yeni doğrulayıcı ağı neden bozmayı zorlaştırır',
  'x-0-1-split-40-30':'%0,1 · dağılım 40/30/30',
  'x-0-8211-100-humans-sliding':'0 &#8211; 100 kişi. Kayan servet tavanı 5x &#8594; 25x. Temel atma aşaması.',
  'x-0-8211-2-years':'0 &#8211; 2 yıl',
  'x-0-perfect-equality':'0 = tam eşitlik',
  'x-1-000-aeq-minted':'+1.000 AEQ basıldı',
  'x-1-000-aeq-per-human':'kişi başına 1.000 AEQ',
  'x-10-000-8211-1m-humans':'10.000 &#8211; 1 milyon kişi. Hedef: en az 10 bağımsız düğüm işletmecisi.',
  'x-100-8211-10-000-humans':'100 &#8211; 10.000 kişi. Tavan 25×. Hedef: daha çok bağımsız düğüm işletmecisi.',
  'x-100-maximum-concentration':'100 = en yüksek yoğunlaşma',
  'x-1m-humans-global-ubi-at':'1 milyon+ kişi ve 0,30 altında Gini — ikisi birden gerekir. Büyük ölçekte küresel temel gelir.',
  
  
  
  'x-active-validators':'Etkin doğrulayıcılar',
  'x-add-aequitas-chain-to-metamask':'AEQ bakiyenizi görmek, işlem göndermek ve V8 sözleşmesiyle tarayıcınızdan ya da mobil cüzdanınızdan doğrudan çalışmak için Aequitas zincirini MetaMask’e ekleyin.',
  'x-admin-keys-or-governance-votes':'yönetici anahtarları ya da yönetişim oyları',
  'x-aeq-activity':'AEQ HAREKETLERİ',
  'x-aeq-reserve-tusd-reserve-k':'AEQ_reserve × tUSD_reserve = k (constant)',
  'x-aequitas-blockdag-nothing-wasted':'Aequitas BlockDAG — hiçbir şey boşa gitmez',
  'x-aequitas-chain':'Aequitas Chain',
  'x-aequitas-chain-blockdag':'Aequitas zinciri (BlockDAG)',
  'x-aequitas-implements-this-mathematically-ever':'Aequitas bunu matematiksel olarak uygular. Her doğrulanmış insan tam olarak 1.000 AEQ alır — milyarder ya da geçimlik çiftçi, istisnasız. Sabit kurallar — atıl para kesintisi, servet tavanı ve günlük temel gelir — eşitsizliğin sınırsızca birikmesini önler. Gini katsayısı güncel bakiyelerden hesaplanır ve herkes tarafından kontrol edilebilir.',
  'x-aequitas-index-g-100':'Aequitas Index = G × 100',
  'x-aequitas-now':'Aequitas Now',
  'x-aequitas-proof-of-humanity-chain':'Aequitas — insanlık kanıtı zinciri',
  'x-android-apk-direct-download':'Android APK · doğrudan indirme',
  'x-architecture':'Mimari',
  'x-automatic-on-chain':'zincir üzerinde otomatik',
  'x-bitcoin-gini':'Bitcoin Gini',
  'x-blockdag-directed-acyclic-graph':'BlockDAG (yönlü çevrimsiz çizge)',
  
  'x-blockdag-proof-of-humanity':'BlockDAG + insanlık kanıtı',
  'x-blue-score':'«mavi puan»',
  'x-both-blocks-are-kept-ghostdag':'İki blok da korunur — GHOSTDAG eşzamanlı olanı da katar ve kanonik sıralamada saymayı sürdürür.',
  'x-canonical-winner':'kanonik kazanan',
  'x-comparable-to-the-usa-0':'ABD (~0,41) veya Fransa (~0,32) ile karşılaştırılabilir. Gelişmiş ekonomilerin çoğunun aralığında.',
  'x-confirm-ward-is-alive':'✓ KİŞİNİN HAYATTA OLDUĞUNU ONAYLA',
  'x-core-technology':'Temel teknoloji',
  'x-daily-ubi-returns-to-all':'günlük temel gelir tüm doğrulanmış kişilere geri döner',
  'x-demurrage-0-5-mo':'Atıl para kesintisi (%0,5–1/ay)',
  
  'x-diagonal-line-perfect-equality':'köşegen = tam eşitlik',
  'x-disconnect-wallet':'⊘ CÜZDAN BAĞLANTISINI KES',
  'x-distinct-proposers-recent-blocks':'Farklı üreticiler, son bloklar',
  'x-distribution':'📈 Dağılım',
  'x-elliptic-curve':'Eliptik eğri',
  'x-entire-distribution':'tüm dağılım',
  'x-evm-compatible':'EVM uyumlu',
  'x-fill-ghostdag-verdict-thin-ring':'Dolgu = GHOSTDAG kararı · ince halka = üretici · her yükseklik için bir sütun. Ayrıntılar için bloğun üzerine gel.',
  'co-power-t':'Bir koordinatör ne yapabilir — ve ne yapamaz',
  'co-power-d':'<strong style="color:var(--text)">Bir insan uyduramaz</strong>. Birden çok farklı doğrulayıcı tanıklık etmeden hiçbir bio_hash var olmaz ve koordinatör onların hiçbir anahtarını tutmaz. Yapabileceği şey, <strong style="color:var(--text)">mevcut</strong> bir bio_hash\'i bir cüzdana bağlamaktır — dürüst olmayan biri tahsisi seçtiği bir adrese yönlendirebilir. Bu gerçek bir yetkidir, eklenen her koordinatörle büyür ve güvenip güvenmemeyi tartan herkesin bu farkı bilmesi gerekir.',
  'x-ghostdag-2018-one-true-order':'GHOSTDAG (2018) — karışık bir çizgeden tek bir geçerli sıra',
  'x-ghostdag-knightdag':'GHOSTDAG + KnightDAG',
  'x-gini-coefficient':'Gini katsayısı',
  'x-gini-coefficient-0-1':'Gini katsayısı (0–1)',
  'x-gini-index-history':'Gini endeksi geçmişi',
  'x-gini-target-scandinavian-level':'Gini hedefi (İskandinav düzeyi)',
  'x-github-open-source':'GitHub — Open Source',
  'x-go-1-24-chain-node':'Go 1.24 (chain) · Node.js (proof server)',
  'x-groth16-bn128':'Groth16 / BN128',
  'x-groth16-snarkjs-circom':'Groth16 / snarkjs / circom',
  'x-groth16-zkp-zero-knowledge':'Groth16 ZKP (sıfır bilgi)',
  'x-guardian-system-8212-human-failsafe':'Güvenilen kişi &#8212; kayıp cüzdanlar için insani güvence',
  'x-hash-wallet':'Özet / cüzdan',
  'x-healthier-than-most-nations-on':'Dünyadaki çoğu ülkeden daha sağlıklı. İskandinavya (~0,27) ve Almanya (~0,31) ile karşılaştırılabilir.',
  'x-higher-than-most-european-nations':'Çoğu Avrupa ülkesinden yüksek — Brezilya (~0,53) ile karşılaştırılabilir. Kurallar endekse göre değişmez; atıl para kesintisi ve servet tavanı sürekli işler.',
  'x-honest-limitation':'Açıkça belirtilen sınır:',
  'x-why-sybil-resistance':'Neden Sybil direnci?','x-how-it-works':'Nasıl çalışır',
  'x-how-to-read-this-chart':'Bu grafik nasıl okunur:',
  'x-https-aequitas-digital-rpc':'https://aequitas.digital/rpc',
  'x-humans-could-register':'kişi kaydolabilir',
  'x-imagine-a-world-where-every':'«Yeryüzündeki her insanın &#8212; nerede doğduğuna, hangi dili konuştuğuna ya da ailesinin ne kadar parası olduğuna bakılmaksızın &#8212; yalnızca insan olduğu için güvenceli bir günlük gelir aldığı bir dünya düşün. Sadaka olarak değil. Hiçbir hükümetin ya da şirketin geçersiz kılamayacağı bir kodun uyguladığı matematiksel bir hak olarak.»',
  'x-inactive-escrow':'Hareketsizlik emaneti',
  'x-inactivity-timeline':'Hareketsizlik zaman çizelgesi',
  'x-ip4-84-247-160-213':'/ip4/84.247.160.213/tcp/4001/p2p/12D3KooWFQyUpthkkVAii4ayMX4wpFGjDaGJxkNQXRBrmC2kx1gc',
  'x-bio-hash-random':'rastgele değer, yüz doğrulamasından sonra verilir (yüzden türetilmez)',
  'x-key-protections':'Temel korumalar:',
  'x-knightdag-2026-aequitas-s-own':'◆ KNIGHTDAG (2026) — sabit K’li GHOSTDAG’ın ötesinde Aequitas’ın kendi geliştirmesi',
  'x-knightdag-secured':'· KnightDAG korumalı',
  'x-libp2p-bootstrap-addresses':'LIBP2P BOOTSTRAP ADDRESSES',
  'x-libp2p-go-implementation':'libp2p (Go implementation)',
  'x-like-scandinavia-0-27':'İskandinavya gibi (~0,27)',
  'x-liquidity-pool-30':'Likidite havuzu (%30)',
  'x-loading-blocks':'Bloklar yükleniyor…',
  'x-seite-neueste':"En yeni",
  'x-seite-neuer':"← Daha yeni",
  'x-seite-aelter':"Daha eski →",
  'x-seite-gehe':"Yüksekliğe git",
  'x-pq-stempel':'Kuantuma dayanıklı damga: üretici bu bloğu ayrıca ML-DSA-65 ile imzaladı (her 60. blok). Her düğüm bunu doğrular.',
  'x-qg-titel':"Merkeziyetsiz kuantum para",
  'x-qg-k-status':"Durum",
  'x-qg-k-saetze':"Parametre setleri (doğrulayıcıların ⅔'ü tarafından etkinleştirilir)",
  'x-qg-k-noten':"Kayıtlı banknotlar",
  'x-qg-k-gedeckt':"Havuzdaki karşılık",
  'x-qg-k-topf':"Havuz adresi (anahtarı yoktur)",
  'x-qg-hinweis':"Herkes kuantum banknot basabilir; zincir onu bir kez, AEQ karşılığıyla kaydeder ve her alıcı kendisi doğrular. Bir parametre seti, kuantum donanımı banknotları bir ödemenin süresinden daha uzun tutabildiğinde yalnızca doğrulayıcıların ⅔'ü tarafından etkinleştirilir — bugünkü gerçek çiplerde bir banknot yaklaşık 20 µs yaşar. O zamana kadar Aequitas kendini kuantum sonrası imzalarla korur.",
  'x-qg-aktiv':"ana ağda etkin",
  'x-qg-ab':"ana ağda şu tarihten itibaren etkin:",
  'x-qg-wartet':"Henüz etkin bir parametre seti yok – banknotlar ancak bundan sonra kaydedilebilir",
  'x-loading-topology':'Ağ yapısı yükleniyor…',
  'x-loading-transactions':'İşlemler yükleniyor…',
  'x-lorenz-curve':'Lorenz Curve',
  'x-lorenz-curve-aeq-distribution-across':'Lorenz eğrisi — AEQ’nun kişiler arasındaki dağılımı',
  
  'x-metamask-mobile-if-aeq-balance':'📱 MetaMask Mobile: kayıttan sonra AEQ bakiyesi 0 görünüyorsa Ayarlar → Ağlar → Aequitas zincirini sil → bu siteden yeniden ekle',
  'x-metamask-mobile-if-aeq-shows':'📱 MetaMask Mobile: ekledikten sonra AEQ 0 görünüyorsa ağı silin ve yukarıdaki düğmeyle yeniden ekleyin.',
  'x-money-exists-because-people-exist':'Para, insanlar var olduğu için vardır. Öyleyse her insan, yalnızca insan olduğu için ondan eşit bir paya sahip olmalıdır.',
  'x-money-exists-because-people-exist-2':'«Para, insanlar var olduğu için vardır. Ne fazlası ne eksiği.»',
  'x-most-unequal-currency-ever':'Gelmiş geçmiş en eşitsiz para',
  'x-multi-validator-network':'Çok doğrulayıcılı ağ',
  'x-n-lt-10-not-yet':'⚠ N&lt;10: henüz anlamlı değil',
  'x-no-snapshots-yet-first-one':'Henüz kayıt yok — ilki bir sonraki dağıtımdan sonra saklanacak.',
  'x-no-stake-blockchain':'Teminatsız blok zinciri',
  'x-one-human-one-wallet-1':'Bir insan = bir cüzdan = 1.000 AEQ',
  'x-p2p-protocol':'P2P protokolü',
  'x-paid-out-daily':'her gün ödenir',
  'x-permanent-on-chain':'Kalıcı · zincir üzerinde',
  'x-phase-roadmap-8212-the-path':'Aşama planı &#8212; küresel ölçeğe giden yol',
  'x-phase-transitions-are-automatic-8212':'Protokol aşamayı otomatik belirler — 0 ile 2 arası insan sayısına göre, 3. aşama ancak 1 milyon insan ve 0,30 altında Gini ile. Yönetişim oylaması yok, yönetici anahtarı yok. Aşama bir durumdur: servet tavanı ve atıl para kesintisi ona bağlı değildir, düğüm hedefleri henüz kodla uygulanmaz.',
  'x-postgresql-persistent':'PostgreSQL (kalıcı)',
  'x-protocol-v7':'📜 Protocol V8',
  'x-provide-aeq-tusd-liquidity-to':'AEQ / tUSD likiditesi sağlayın ve her gün dağıtılan tüm takas ücretlerinin %30’unu kazanın.',
  'x-recorded-after-each-ubi-distribution':'Her temel gelir dağıtımından sonra kaydedilir. Ağ büyürken eşitliğin nasıl geliştiğini gösterir. Düşük olması iyidir — hedef 0,30’un altında bir Gini.',
  'x-redistribution':'YENİDEN DAĞITIM',
  'x-run-a-node':'⚙️ Düğüm işlet',
  'x-run-a-verifier':'⚙️ Doğrulayıcı çalıştır',
  'x-set-guardian':'🛡 GÜVENİLEN KİŞİYİ BELİRLE',
  'x-swap-fees-0-1':'Transfer ve takas ücretleri (%0,1)',
  'x-sybil-resistance-8212-current-state':'Sybil direnci &#8212; bugünkü durum, dürüstçe',
  'x-the-4-redistribution-mechanisms':'3 yeniden dağıtım havuzu',
  'x-the-core-innovation':'Temel fikir',
  'x-the-matching-threshold-has-not':'Eşleşme eşiği henüz gerçek çekimlerle ayarlanmadı',
  'x-the-vision-8212-a-global':'Tasavvur &#8212; küresel bir temel gelir protokolü',
  'x-the-year-is-2009-satoshi':'Yıl 2009. Satoshi Nakamoto Bitcoin’i yayımlar. İlk kez değer, banka olmadan iki kişi arasında geçebilir. Gerçek bir devrim. Ama neredeyse hemen bir şeyler ters gider.',
  'x-this-is-not-a-0815':'Bu, her seferinde tek blok üreten sıradan bir blok zinciri değil. Aequitas gerçek bir BlockDAG çalıştırır, GHOSTDAG ile sıralanan — ve 2026’dan beri KnightDAG ile, yani kendi uyarlanabilir geliştirmesiyle korunan. Her bakiye, her ödeme ve her servet tavanı, tek ve üzerinde uzlaşılmış bir tarih için sonunda bu düzeneğe dayanır.',
  
  'x-traditional-blockchain-wasted-work':'Geleneksel blok zinciri — boşa giden emek',
  'x-trusted-verified-human':'doğrulanmış, güvenilir kişi',
  'x-two-validators-produce-at-once':'İki doğrulayıcı aynı anda üretir → biri kazanır, diğeri atılır — boşa giden emek, ve ağın güvenle ne kadar hızlanabileceğini sınırlar.',
  'x-ubi-pool-20':'Temel gelir havuzu',
  'x-validators-pool-40':'Doğrulayıcı havuzu (%40)',
  'x-view-source-on-github':'🐙 Kaynağı GitHub’da gör',
  'x-wealth-cap-multiplier-bootstrap-slider':'Servet tavanı çarpanı — başlangıç kaydırıcısı',
  'x-wealth-cap-overflow':'Servet tavanı taşması',
  'x-wealth-distribution-analysis':'Servet dağılımı çözümlemesi',
  'x-what-happens-when-someone-is':'Biri hastaneye kaldırılırsa, hapse girerse ya da ölürse ne olur? Çoğu kripto sisteminde kayıp cüzdan sonsuza dek kayıptır. Aequitas’ta üç katmanlı bir hareketsizlik kurtarması var.',
  'x-what-is-a-guardian':'Güvenilen kişi nedir?',
  'x-what-is-and-is-not':'Neyin özel olduğu ve neyin olmadığı:',
  'x-what-would-a-cryptocurrency-look':'«Her insana adil olacak biçimde en baştan tasarlanmış bir kripto para nasıl görünürdü?»',
  'x-why-a-normal-blockchain-isn':'Sıradan bir blok zinciri neden yetmez',
  'x-worse-than-any-country-on':'Dünyadaki her ülkeden kötü (Güney Afrika rekoru: ~0,63). Bitcoin\'e (~0,85) yaklaşıyor. Az sayıda kayıtlı insanla bu hızla olabilir; kurallar aynı kalır.',
  'x-year-2-180d':'2. yıl +180 g',
  'x-zk-device-key-proof':'Cihaz anahtarının ZK kanıtı',
  'swap-price-flat':'Bu dönemde işlem yok — fiyat hiç hareket etmedi. Grafik çalışıyor; piyasa sakin.',
  'logo-sub':'İNSANLIK KANITI','phase0-badge':'Beta · yüz doğrulama','nav-register':'Kaydol','foot-launched':'15.11.2026\'da sıfırdan yeniden başlatıldı','foot-phase':'Beta','foot-quote':'Para, insanlar var olduğu için vardır. Ne fazlası, ne eksiği.',
  'nav-home':'Ana sayfa','nav-why':'Neden Aequitas','nav-biz':'İşletmeler için','nav-how':'Nasıl çalışır','nav-join':'Katıl','nav-trans':'Şeffaflık','nav-explorer':'Gezgin','nav-equality':'Eşitlik','nav-network':'Ağ','nav-exchange':'Takas',
  'reg-title':'🔐 Doğrulanmış İnsan Olarak Kayıt Ol',
  'reg-disclaimer':'Beta: her kayıt bağımsız bir eşleştirme servisinin imzalı onayını gerektirir — ikinci bir telefon aynı yüze ikinci bir hesap vermez. 3 Ekim 2026’dan beri yalnızca bir eşleştirme servisi çalışıyor (ikinci sunucu kapatıldı); ikincisi yeniden çalışana kadar günde en fazla 25 yeni kayıt kabul edilir. 30 Eylül 2026’daki yeniden başlatmadan beri bu, ağdaki her hesap için geçerlidir. Henüz doğru olmayan: hata oranları kalibre edilmedi (bunun için ~1.000 sahtekâr çifti gerekir). Canlılık: bugün yalnızca bakış görevi bağlayıcı; renk flaşları, nabız ve paralaks ölçülüyor ama henüz karar vermiyor. “Bir insan, bir hesap” ifadesini “atlatılması imkânsız” olarak değil, “belirtilen sınırlarla denetlenmiş” olarak okuyun. Uzun vadede Aequitas, bir kişi–bir kayıt ilkesini gerçekten güvenceye almak için iris taramasına dayanacak. Bunun güvenilir ve gizliliği koruyarak nasıl uygulanacağı üzerinde şu anda çalışılıyor; donanım ve zamanlama henüz belli değil.',
  'reg-disc-sum':'Beta uyarısı: neyin geçerli olduğu, neyin henüz olmadığı (aç)',
  'beta-why':'<strong>Beta ne için:</strong> bir insanın, kimse fotoğrafını ya da tam yüz şablonunu saklamadan yeniden tanınıp tanınamayacağını test eder. Fotoğraf ve tam yüz tanımı birkaç saniye içinde silinir; her eşleştirme servisi yalnızca 64 baytlık bir özet (512 evet/hayır değeri) saklar. Ondan yüz yeniden oluşturulamaz, ama aynı kişinin ikinci kaydını tanır. Bu, aynı ilkeyle çalışması planlanan iris taramasının temelidir. <strong>Bugünkü durum:</strong> her servis özeti hâlâ bütün olarak tutar; hiçbir servisin onu bütün tutmaması için bölme yapıldı ve test edildi ama henüz etkin değil; hata oranları henüz ayarlanmadı.',
  'reg-sub':'Aequitas ağına katılın ve 1.000 AEQ başlangıç ödemenizi alın. Kayıt tek seferlik ve kalıcıdır. Beta aşamasında: doğrulanmış, belirtilen sınırlarla — aşağıdaki beta uyarısına bakın.',
  'app-title':'KAYIT YALNIZCA ANDROİD UYGULAMASI İLE',
  'app-text':'Kayıt yalnızca Android uygulamasında yapılır: bağımsız bir eşleştirme servisinin (şu an bir tane; normalde en az iki) denetlediği kısa bir yüz çekimi. Ardından <strong style="color:var(--gold)">1.000 AEQ otomatik olarak hesabınıza geçer</strong>. Neyin saklandığı ve saklanmadığı: 1. adım ve aşağıdaki beta uyarısı.',
  's1t':'Bağlan','s1d':'Uygulama yüzünüzü ve kısa bir canlılık dizisini (göz kırpma, rastgele bir yana bakış, renk flaşları) kaydeder ve eşleştirme servislerine (şu an bir tane, beta uyarısına bakın) gönderir. Servisler yüzü, yüzüyle kayıtlı herkesle karşılaştırır. Fotoğraf saniyeler içinde silinir; yalnızca 64 baytlık bir özet saklanır.',
  's2t':'Kanıtla','s2d':'Groth16 ZK kanıtı, bio_hash’inizi açığa çıkarmadan bir taahhüde (bio_hash, cüzdan ve bir tuzun Poseidon’u) bağlar. Kanıt sunucusu onu yalnızca cüzdan bağlaması ve eşleştirme servislerinin (şu an bir tane) imzalı onayıyla verir; nullifier yalnızca bir kez harcanabilir — aynı yüz iki kez sayılmaz.',
  's3t':'Al','s3d':'Kayıt 1 saniye içinde Aequitas BlockDAG\'da onaylandı · 1.000 AEQ anında yatırıldı · kimliğiniz kalıcı olarak doğrulanmış insan olarak kaydedildi',
  'priv-bar':'🔒 Beta · Bağımsız bir eşleştirme servisiyle yüz doğrulama (şu an bir tane) · İmzalı onay zorunlu · Groth16 ZKP · Yalnızca 64 baytlık özet saklanır',
  'conn-wallet':'BAĞLI CÜZDAN','proof-recv':'⚡ ZK KANITI ALINDI','proof-hint':'Kayıt için cüzdanınızı bağlayın',
  'btn-conn':'🦊 METAMASK BAĞLA','btn-reg':'🔐 ZİNCİRE KAYIT OL','reg-apk-note':'Kayıt için yüz doğrulamalı uygulama gerekir (bu sitedeki app.apk; bir ret durumunda itiraz kodunun görünmesi için güncel sürümü kullanın).',
  'btn-wc':'🔗 WALLETCONNECT BAĞLA',
  'reg-log-hint':'// Uygulama kaydınızı kendisi yapar. Yukarıdaki düğmeler yalnızca buraya hazır bir kanıt içeren bir bağlantıyla geldiyseniz gerekir.',
  'reg-details':'Kayıt Detayları','k-network':'Ağ','k-chainid':'Zincir ID','k-grant':'UBI Hibesi',
  'k-fee':'Gas Ücreti','free':'%0,1 protokol ücreti — EVM gas yok','k-limit':'Kayıtlar','k-limit-v':'Kişi başına bir kez · kalıcı · değiştirilemez',
  'k-bio':'Yüz','never-stored':'Fotoğraflar saniyeler içinde atılır — her eşleştirme servisi yalnızca 64 baytlık bir özet saklar',
  'k-proof':'Kanıt Sistemi','k-conf':'Onay','k-conf-v':'1 saniye içinde (1 blok)',
  'k-sybil':'Sybil Koruması','k-sybil-v':'Kişi başına tek kimlik · yüze bağlı, eşik henüz kalibre edilmedi',
  's-height':'Blok Yüksekliği',
  's-humans':'Doğrulanmış İnsanlar',
  's-supply':'Toplam Arz',
  's-uptime':'Çalışma Süresi',
  'k-chain':'Zincir Adı','k-symbol':'Sembol','k-btime':'Blok Süresi',
  'k-cons':'Konsensüs','k-storage':'Depolama','k-dec':'Ondalık',
  'btn-add-mm':'+ AEQUITAS AĞINI EKLE',
  'humans-title':'Aequitas Zincirindeki Doğrulanmış İnsanlar',
  'h-what':'Doğrulanmış İnsan Nedir?','h-what-t':'Doğrulanmış İnsan, yüzü henüz kayıtlı olmayan birine ait olduğu kanıtlanmış bir cüzdan adresidir. Bağımsız eşleştirme servislerinin yeter sayıyla anlaşması gerekir ve zincire yalnızca bir Groth16 ZK kanıtı ulaşır — hiçbir görüntü ve hiçbir şablon. <strong style="color:var(--gold)">23.08.2026 tarihine kadar bu, bir insanı değil bir cihazı doğruluyordu; artık öyle değil.</strong>',
  'h-zkp':'Sıfır Bilgi Kanıtı Sistemi','h-zkp-t':'Aequitas, BN128 üzerinde Groth16 kullanır — Ethereum ve Zcash ile aynı eğri. Kanıt: ~200 bayt. Doğrulama: ~10 ms. commitment = Poseidon(bioHash, wallet, deviceSalt), nullifier = Poseidon(bioHash). Nullifier yüzden gelir, telefondan değil: ikinci bir cihaz aynı kişinin yeniden kaydolmasını sağlamaz, telefonu kaybetmek de kaydınıza mal olmaz. Çarpma yerine Poseidon kullanılır, çünkü önceki devrenin nullifier\'ı tersine çevrilebilirdi — herkes ondan bioHash\'i geri hesaplayabilirdi.',
  'h-sybil':'Sybil Direnci — Mevcut Durum','h-sybil-t':'Kanıt sunucusu, eşleştirme hizmetlerinin (şu an bir tane) imzalı onayı olmadan bir kaydı reddeder — böylece aynı yüz iki kez kaydedilemez, farklı cihazlardan da; bu, bir cihaz anahtarının asla yapamadığı bir şeydir. 30 Eylül 2026’daki yeniden başlatmadan beri ağdaki her hesap bu kontrolden geçmiştir. Belirtilen sınır: eşleştirme eşiği gerçek çekimlerle kalibre edilmedi: kriptografi kesindir, altındaki biyometri ise hata oranı sayılarla belirlenmemiş bir ölçümdür. Canlılık: bugün yalnızca bakış görevi bağlayıcıdır; renk flaşları, nabız ve paralaks ölçülür ve kalibre edildiklerinde karar verecektir.',
  'h-global':'Küresel Finansal Kapsayıcılık','h-global-t':'Banka hesabı, kredi kartı veya kripto deneyimi gerekmez. Kamerası olan bir Android telefon yeterlidir. Aequitas, Dünya üzerindeki her insan için erişilebilir olacak şekilde tasarlanmıştır.',
  'h-bio-hw':'Kimlik Doğrulama Yol Haritası','h-bio-hw-t':'Bugün (Beta): çoğunluğu onay vermesi gereken bağımsız eşleştirme servisleriyle yüz doğrulaması (3 Ekim 2026’dan beri yalnızca biri çalışıyor; bu yüzden ikincisi çalışana kadar günde en fazla 25 yeni kayıt kabul ediliyor) ve onların imzalı onayı olmadan kayıtları reddeden bir kanıt sunucusu. Yalnızca 64 baytlık bir özet saklanır; asla fotoğraf ya da tam bir şablon değil. Eşik henüz gerçek çekimlerle kalibre edilmedi — herhangi bir sayı söylemeden önce yaklaşık 1.000 sahtekâr çifti gerekiyor. Planlanan: bu kalibrasyon, zaten ölçülen sinyallerden (renk flaşları, nabız, paralaks) bağlayıcı canlılık, belirsiz çekimler için kademeli ödeme ve hiçbir servisin özetin tamamını bile tutmadığı bir kopya kontrolü. Uzun vadede Aequitas, bir kişi–bir kayıt ilkesini gerçekten güvenceye almak için iris taramasına dayanacak. Bunun güvenilir ve gizliliği koruyarak nasıl uygulanacağı üzerinde şu anda çalışılıyor; donanım ve zamanlama henüz belli değil.',
  'reg-humans':'Kayıtlı İnsanlar','h-desc':'Aşağıdaki her adres, hesabına tam olarak 1.000 AEQ yatırılmış kayıtlı bir insandır. Her kayıt, bağımsız hizmetler tarafından önceki tüm kayıtlara karşı bir yüz kontrolünden geçti ve bir ZK kanıtıyla kanıtlandı — 30 Eylül 2026’daki yeniden başlatmadan beri istisnasız. Kayıt kalıcı, değiştirilemez ve zincir üzerindedir.',
  'no-humans':'Henüz kayıtlı insan yok.\n\nAequitas Android Uygulamasını indirin ve zincirdeki ilk insan olun!',
  'reg-stats':'Kayıt İstatistikleri','total-humans':'Toplam İnsan',
  'idx-title':'Aequitas Endeksi — Gerçek Zamanlı Ekonomik Eşitlik Puanı',
  'idx-desc':'Aequitas Endeksi, tüm doğrulanmış insanların ekonomik eşitsizliğini gerçek zamanlı olarak ölçer. Zincir üzerindeki bakiye dağılımının <strong style="color:var(--teal)">Gini katsayısından</strong> türetilir. <strong style="color:var(--neon)">0 = mükemmel eşitlik</strong>. <strong style="color:var(--red)">100 = maksimum eşitsizlik</strong>. Bitcoin Gini ≈ 0,85 · Güney Afrika ≈ 0,63 · İskandinavya ≈ 0,27 · Aequitas hedefi: Gini 0,30\'in altında.',
  'gini-what-title':'Gini Katsayısı Nedir?',
  'gini-what-text':'İtalyan istatistikçi Corrado Gini tarafından 1912\'de geliştirilmiştir. Lorenz eğrisi ile görselleştirilen gerçek dağılımı mükemmel eşit dağılımla karşılaştırarak servet dağılımını ölçer. Ölçek: 0 (herkes aynı miktarı tutar) ile 1 (bir kişi her şeyi tutar). Dünya Bankası, OECD ve BM tarafından kullanılır. 3. aşamaya (olgunluk) ancak 1 milyon insan ve 0,30 altında Gini ile ulaşılır.',
  'gini-calc-title':'Aequitas Endeksi Nasıl Hesaplanır?',
  'gini-calc-text':'Doğrulanmış insanların tüm AEQ bakiyeleri toplanır. Formül, olası tüm bakiye çiftleri arasındaki ortalama mutlak farkı hesaplar; nüfusun karesi (n²) ve ortalama bakiye (x̄) ile normalleştirir. 0–1 sonucu 100 ile çarpılır = Aequitas Endeksi. Düğüm bunu güncel bakiyelerden hesaplar; her günlük temel gelir ödemesinden sonra geçmiş grafiği için bir anlık görüntü kaydedilir.',
  'gini-why-title':'Neden Gini — Daha Basit Bir Metrik Değil?',
  'gini-why-text':'Basit bir en zengin/en yoksul oranı kolayca kandırılabilir: 10.000 cüzdan küçük bir fark gösterirken AEQ\'nin %90\'ı 100 elde olabilir — Gini bunu görür, oran görmez. Tüm doğrulanmış insanlar arasındaki dağılımı herkesin yeniden hesaplayabileceği tek bir sayıda toplar. Bu bir ölçümdür, bir kontrol kolu değil: aşamalar ve servet tavanı kayıtlı insan sayısına göre belirlenir, yeniden dağıtım kuralları protokolde sabittir. Kimse ölçümü değiştiremez.',
  'curr-idx':'Mevcut Endeks','bar-0':'0 — Mükemmel Eşitlik','bar-100':'100 — Maks. Eşitsizlik',
  'wcap-lbl':'Mevcut Servet Tavanı:','wcap-mult':'Çarpan:','wcap-avg':'Adil pay:',
  'gini':'Gini Katsayısı','gini-desc':'0 = eşit · 1 = eşitsiz',
  'supply-desc':'Her zaman = İnsanlar × 1.000 AEQ',
  'phase':'Protokol Aşaması','phase-desc':'İnsan sayısına göre otomatik ilerler',
  'humans-desc':'Yüzle doğrulanmış kayıtlar',
  'pools-title':'Yeniden Dağıtım Havuzları',
  'pools-desc':'Transfer ücretleri %100 UBI\'ye gider. Takas ücretleri %40 doğrulayıcılar / %30 likidite sağlayıcılar / %30 UBI olarak bölünür. Bekleyen para kesintisi, %2 çıkış kesintisi ve sınır aşımı %100 UBI\'ye gider. Kimse bir havuzdan ödeme yapamaz, anahtarına sahip olsa bile; yalnızca protokol her gün dağıtır.',
  'vel-pool':'Doğrulayıcı Havuzu','vel-pool-desc':'Takas ücretlerinin %40 kadarı → validator çalıştıran her doğrulanmış insan eşit pay alır; yalnızca düğümünün o gün çevrimiçi kaldığı dakikalara göre ağırlıklandırılır.',
  'liq-pool':'Likidite Havuzu','liq-pool-desc':'Takas ücretlerinin %30 kadarı → AEQ/tUSD likidite sağlayıcılarına, LP paylarıyla orantılı. Daha derin likidite = herkes için daha az fiyat etkisi.',
  'ubi-pool':'UBI Havuzu','ubi-pool-desc':'Transfer ücretlerinin %100\'ü + takas ücretlerinin %30\'u + bekleyen para kesintisi, çıkış kesintisi ve sınır aşımının %100\'ü → her 24 saatte doğrulanmış tüm insanlara eşit olarak.',
  'phases-title':'Protokol Aşamaları',
  'phases-desc':'İnsanlar için sınır Aşama 0\'da bir başlangıç çarpanı kullanır: max(5, min(N, 25))× adil pay (kişi başı 1.000 AEQ). 1–4 kişide: 5×. Her yeni insan 1× ekler. 25 kişiden itibaren: kalıcı olarak 25× = 25.000 AEQ. Tüm geçişler insan sayısına göre otomatik gerçekleşir. Sınır yalnızca insanlar için geçerlidir: işletmelerin sabit sınırı yoktur ve bunun yerine bekleyen para kesintisi öderler; diğer adresler en fazla 1.000 AEQ tutar.',
  'p0':'Bootstrap · &lt;100 insan · Servet Tavanı: max(5,min(N,25))× ort. · 5×→25× arası kayar · Şu anda aktif',
  'p1':'Büyüme · 100–10.000 insan · Servet Tavanı: 25× adil pay = 25.000 AEQ',
  'p2':'Kararlılık · 10.000–1M insan · Servet Tavanı: 25× adil pay = 25.000 AEQ',
  'p3':'Olgunluk · 1 milyon+ kişi ve 0,30 altında Gini · Servet Tavanı: 25× adil pay = 25.000 AEQ',
  'wealth-cap-explain':'Aşama 0\'da (başlangıç) insanlar için sınır max(5, min(N, 25))× 1.000 AEQ\'luk adil paydır; N = kayıtlı insan sayısı. 1–4 kişi: 5×. Her yeni insan 1× ekler. 25\'ten itibaren: kalıcı 25× = 25.000 AEQ. İşletmelerin sabit sınırı yoktur (bekleyen para kesintisi öderler); diğer adresler en fazla 1.000 AEQ tutar.',
  'demurrage-title':'Bekleyen para kesintisi: dolaşım için bir teşvik',
  'demurrage-desc':'26 Eylül 2026’dan beri boşta duran para, hesap türüne bağlı küçük bir kesinti öder. Günlük yaşam ve normal birikim etkilenmez; kesintinin %100’ü temel gelire gider.',
  'dem-rate-k':'Oranlar','dem-rate-v':'İnsanlar: 5.000 AEQ üzeri ayda %0,5 · İşletmeler: 1,5 aylık ciro üzeri ayda %0,5, 3 aylık ciro üzeri %1 · Diğer adresler: ayda %1',
  'dem-grace-k':'Muaf tutarlar','dem-grace-v':'İnsanlar: 5.000 AEQ birikim · İşletmeler: 1,5 aylık ciro, en az 2.000 AEQ; ilk altı ay asla bir insandan fazla değil (25.000 AEQ\'ya kadar), kişi başına yılda bir kez',
  'dem-reset-k':'Ciro','dem-reset-v':'Son 90 günün ya da daha yüksekse son 12 ayın ortalaması (mevsimlik işletmeler). Alışverişler kişi ve çeyrek başına 9.000 AEQ\'ya kadar sayılır; işletmeler arasında yalnızca fazla sayılır, bu yüzden döngüler hiçbir şey katmaz; ücretler, kendi ödemeler ve AEQ\'ya dönüşüm sayılmaz',
  'dem-dest-k':'Bozunan AEQ şuraya gider','dem-dest-v':'UBI havuzu (%100) — tüm insanlara eşit dağıtılır',
  'dem-warn-k':'Şeffaflık','dem-warn-v':'Beklenen aylık kesinti her adres için gösterilir (/api/wirtschaft/konto); günde bir kez, temel gelir ödenmeden önce hesaplanır',
  'story-title':'Aequitas\'ın Hikayesi — Neden Var Olduğu',
  'nodes-title':'Aktif Node\'lar — Mevcut Ağ Topolojisi',
  'nodes-desc':'Aequitas ağı şu anda birden fazla coğrafi olarak dağıtılmış node üzerinde çalışıyor (güncel sayı yukarıda). Hepsi blok üretimine, durum senkronizasyonuna ve API hizmetine katılıyor. libp2p aracılığıyla eşler arası iletişim kuruyor ve HTTP aracılığıyla blok durumunu senkronize ediyorlar. Ağ ek node\'ları desteklemek üzere tasarlanmıştır.',
  'run-node-title':'Kendi düğümünüzü çalıştırın — ağın güvenliğine katkıda bulunun',
  'run-node-desc':'Her kayıtlı insan bir Aequitas düğümü çalıştırabilir — stake yok, kripto bilgisi gerekmez, tek komut. Düğüm tüm zinciri tutar ve her bloğu kendisi denetler. Onu, uygulamada tek bir onayla kendinize bağlarsınız; cüzdanınızın özel anahtarı asla sunucuya gitmez. <strong style="color:var(--text)">Bir insan, bir doğrulayıcı:</strong> operatörü kayıtlı bir insan olmayan düğüm reddedilir. Her düğüm bir bloğun her değerini kendisi yeniden hesaplayana kadar blok üreticileri bugün operatör tarafından elle kabul edilir. Doğrulayıcı havuzundan (tüm swap ücretlerinin %40’ı) günlük pay alırlar; pay yalnızca düğümlerinin gün içinde katıldığı dakikalara göre ağırlıklandırılır.',
  'bootstrap-title':'Yeni Node Bağla','bootstrap-desc':'Yapılandırılacak bir giriş noktası yok — doğrulayıcı adresleri yerleşiktir. Node kendini otomatik kaydeder, tam zincir durumunu senkronize eder ve blok üretimine katılır. PRIMARY_NODE_URL yalnızca belirli bir giriş noktasını bilinçli olarak sabitlemek istiyorsanız gereklidir.',
  'tech-title':'Teknik Özellikler','mm-config':'MetaMask Yapılandırması',
  'k-lang':'Dil','k-src':'Kaynak Kodu','evm-yes':'Evet — JSON-RPC /rpc · MetaMask uyumlu',
  'proto-label':'Aequitas V8 Protokolü — Teknik Dokümantasyon',
  'ca-title':'Sözleşme Adresleri','ca-text':'Zincir: Aequitas Chain (Zincir ID: <span class="aeq-cid-voll">—</span>)<br>RPC: __RPC__<br><br>BioVerifier: 0xc369D27b49DE017d113Bbcb9A1884a9e745B6BE2<br>AequitasV8 (Ana): 0x20D271028f32577FCd07b4583A8e0E4eBBdB4F78',
  'ca-desc':'AequitasV8 insanların kaydını tutar: her nullifier ve her commitment tam olarak bir kez, ve kimin kayıtlı insan olduğu. Ayrıca cüzdanlara bakiyeleri gösterir (ERC-20 görünümü). Geri kalan her şeyi — bakiyeler, temel gelir, servet sınırı, kesintiler, ücretler — zincirin kendisi kaydeder (Go L1): sözleşmeye yapılan bir transfer EVM’den önce yakalanır ve orada, bir saniyeden kısa sürede, EVM gazı olmadan, %0,1 ücretle kaydedilir.<br><br>Bir kayıt üç şey gerektirir: telefonda oluşturulan bir Groth16 sıfır bilgi kanıtı, yüz kontrolünün imzalı onayları ve kişinin tam olarak bu kanıt, bu ağ ve bir süre üzerindeki kendi imzası (EIP-712). BioVerifier sözleşmesi kanıtı zincirde yaklaşık 10 ms’de doğrular ve zincir daha önce gördüğü her nullifier’ı reddeder — asla bir isim, kimlik ya da biyometrik veri öğrenmeden.<br><br>Burada yeni olan: kaydın sahibi, yönetici işlevi ve güncelleme yolu yoktur; onu çalıştıran kod açıktır ve bu depodan yeniden üretilebilir. Güven gerektiren şey hâlâ düğümlerin işletilmesidir; bunu azaltmanın dürüst yolu daha fazla bağımsız doğrulayıcı ve verifier’dır, burada daha güçlü bir cümle değil.',
  'poa-title':'1. HAYAT KANITI — Hareketsiz Bakiye Kurtarma','poa-text':'<p>İnsanlar ölünce veya kalıcı olarak yetersiz hale gelince AEQ\'ya ne olur? Bitcoin\'de kaybedilen cüzdanlar, kalıcı olarak kaybedilen arz anlamına gelir. Aequitas bunu çok aşamalı bir hareketsizlik kurtarma sistemiyle çözer.</p>',
  'poa-box':'Yıl 0–2: Normal kullanım — kısıtlama yok<br>Yıl 2: Uyarı 1 — Vasi adına yanıt verebilir<br>Yıl 2+60g: Uyarı 2 — artan aciliyet<br>Yıl 2+120g: Uyarı 3 — son bildirim<br>Yıl 2+180g: AEQ kişisel EMANET\'e taşındı (hâlâ kurtarılabilir)<br>Yıl 4: Hâlâ hareketsizse — EMANET UBI Havuzuna serbest bırakıldı',
  'guard-text':'<p>Ya biri hastanede ya da başka bir nedenle aylarca cihazına erişemiyorsa? Vasi sistemi, güvenilen bir kişinin — başka bir doğrulanmış insanın — cüzdan sahibinin hâlâ hayatta olduğunu onaylamasına izin verir. Vasinin kesinlikle sıfır finansal erişimi vardır: yalnızca hareketsizlik zamanlayıcısını sıfırlayan tek bir işlevi çağırabilir.</p>',
  'guard-box':'İnsan başına 1 Vasi · Aequitas\'ta doğrulanmış insan olmalı<br>Vasi YALNIZCA confirmAlive() çağırabilir — sıfır işlem hakkı<br>Vasi fon taşıyamaz, AEQ transfer edemez veya cüzdana erişemez<br>Vasi başına en fazla 3 korunan · 7 günlük kilit · Döngüsel ilişkiye izin yok',
  'dem-title':'3. BEKLEYEN PARA KESİNTİSİ: istiflemeye karşı mekanizma',
  'dem-box':'İnsanlar: yalnızca 5.000 AEQ üzerindeki kısma ayda %0,5; günlük hayat ve birikim etkilenmez<br>İşletmeler: 1,5 aylık ciroya kadar ücretsiz (en az 2.000 AEQ), sonra ayda %0,5, 3 aylık ciro üzeri ayda %1<br>Diğer adresler: ayda %1, en fazla 250 AEQ<br>Her gün hesaplanır, %100 temel gelire gider (yakılmaz)',
  'dem-text':'<p>Tarihsel örnek: Wörgl deneyi (Avusturya, 1932) demurajlı bir para kullandı ve bir yılda işsizliği %25 azalttı. Chiemgauer (Almanya, 2003) benzer bir mekanizmayla 20 yılı aşkın süredir başarıyla işliyor.</p><p>Bu kurallar 26 Eylül 2026’dan beri geçerlidir ve 30 Eylül 2026’da yeniden başlatılan ağda aynen uygulanır.</p>',
  'cap-title':'4. SERVET TAVANI — Matematiksel Adalet Uygulaması','cap-box':'İnsanlar için sınır: max(5,min(N,25))× adil pay (1.000 AEQ)<br>1–4 kişi: 5× · kişi başı +1× · 25\'ten itibaren: kalıcı 25×<br>Fazlası anında yeniden dağıtılır · İşletmeler: sabit sınır yok, bekleyen para kesintisi · Diğer adresler: en fazla 250 AEQ',
  'ubi-title':'5. EVRENSEL TEMEL GELİR — Günlük Yeniden Dağıtım','ubi-box':'Kaynaklar: transfer ücretleri (%100) · takas ücretleri (%30) · bekleyen para kesintisi · çıkış kesintisi (%2) · sınır aşımı · hareketsizlik emaneti<br><br>Her gün: UBI havuzu kayıtlı tüm insanlara eşit olarak bölünür. Her dağıtımdan sonra sıfırlanır ve sürekli yeniden dolar.',
  'inf-title':'6. ALGORİTMİK ENFLASYON YOK — Sabit Arz Formülü','inf-box':'Yeni AEQ yaratan TEK kural: yeni bir doğrulanmış insan kaydolur.<br><br>Toplam Arz = Doğrulanmış İnsanlar × 1.000 AEQ<br><br>Dürüstçe, beta süresince: bu kuralı blok üreten düğüm uygular ve bugün bu, operatörün tek düğümü ve tek eşleştirme hizmetidir. Diğer düğümler bir kaydın yüz kontrolünden geçtiğini henüz kendileri doğrulayamaz. Bu kontrol mutabakatın parçası olana kadar operatör AEQ yaratabilir. Kurucu tahsisi yapılmadı.',
  'btn-download-app':'AEQUİTAS UYGULAMASINI İNDİR',
  'swap-title':'🔄 AEQ ↔ tUSD Takas Et','swap-sub':'Yerel likidite havuzu üzerinden AEQ\'yu tUSD (simüle edilmiş test doları) ile takas edin. Takaslar %0,1 ücret öder; normal AEQ transferleri de tamamı temel gelire giden %0,1 protokol ücreti öder (EVM gas yok).',
  'swap-priv-bar':'🔒 %0,1 takas ücreti · AEQ transferlerinde %0,1 protokol (EVM gas yok) · tUSD test para birimi',
  'swap-your-aeq':'AEQ bakiyeniz','swap-your-tusd':'tUSD bakiyeniz',
  'swap-fee-est':'Protokol ücreti (%0,1)','swap-details-hdr':'Takas Detayları',
  'swap-out-lbl':'Alacağınız (tahmini)','swap-impact-lbl':'Fiyat etkisi','swap-rate-lbl':'Döviz kuru',
  'swap-depth-lbl':'Havuz Bileşimi','amm-title':'x × y = k — Sabit Çarpım AMM',
  'amm-text':'AEQ\'yu tUSD karşılığında takas ettiğinde, AEQ rezervi büyür ve tUSD rezervi küçülür — çarpımları her zaman k\'ya eşit kalır. Daha büyük takaslar daha fazla fiyat etkisine neden olur. %0,1 ücreti formül uygulanmadan önce düşülür.',
  'swap-btn-go':'🔄 TAKAS ET',
  'swap-log-hint':'// Takas yapmak için cüzdanınızı bağlayın...',
  'swap-no-liquidity':'Henüz tUSD yok mu?','swap-faucet-desc':'Kayıtlı insanlar bir kez test tUSD talep edebilir','swap-btn-faucet':'💧 TEST tUSD TALEP ET',
  'swap-addliq-title':'Likidite Sağla','swap-addliq-desc':'İlk yatıran siz olun — oranınız başlangıç fiyatını belirler.','swap-btn-addliq':'💧 LİKİDİTE EKLE',
  'swap-lp-title':'LP pozisyonunuz','swap-lp-share':'Havuz Payı','swap-lp-withdrawable':'Çekilebilir',
  'swap-lp-pct-label':'% pozisyonunuz','swap-lp-youget':'Alacağınız','swap-btn-removeliq':'🔥 LİKİDİTE KALDIR',
  'swap-pool-title':'AEQ / tUSD — Havuz Durumu',
  'swap-pool-aeq':'AEQ Rezervi','swap-pool-tusd':'tUSD Rezervi','swap-pool-price':'Spot Fiyat',
  'swap-fee-bps':'Takas Ücreti',
  'swap-pools-addr-title':'Tokenomik Havuz Adresleri',
  'swap-validators':'Doğrulayıcılar (%40)','swap-lps':'Likidite Sağlayıcıları (%30)','swap-ubi':'UBI Havuzu (%30)','swap-treasury':'Hazine (%0)',
  'ubi-hero-title':'EVRENSEL TEMEL GELİR — UBI HAVUZU',
  'ubi-hero-sub':'Biriktirilmekte — bir sonraki ödeme tüm doğrulanmış insanlara eşit olarak dağıtılıyor:',
  'ubi-hero-sub-empty':'Havuz, son 20:00 ödemesinden beri boş. Transfer ücretleri, takas ücretleri (%0,1\'in %30\'u), bekleyen para kesintisi, çıkış kesintisi ve sınır aşımıyla dolar.',
  'ubi-time-bar-lbl':'Günlük ödemeye kalan süre (Berlin saatiyle 20:00)',
  'ubi-bal-lbl':'mevcut havuz bakiyesi','ubi-hero-desc':'Tümüne eşit bölünür · her 24 saatte ödenir · havuz sıfırlanır · minimum bakiye gerekmez',
  'ubi-how-fills':'UBI Havuzu Nasıl Dolar',
  'ubi-src-swap':'Takas Ücretleri','ubi-src-swap-d':'Her AEQ↔tUSD takası, %0,1 ücretinin %30\'sini katkıda bulunur. Daha fazla işlem = daha hızlı dolma.',
  'ubi-src-dem':'Bekleyen para kesintisi','ubi-src-dem-d':'5.000 AEQ üzerindeki insanlar (ayda %0,5), 1,5 aylık ciro üzerindeki işletmeler (ayda %0,5–1) ve diğer adresler (ayda %1). Her gün hesaplanır, %100 temel gelire gider. 26 Eylül 2026\'dan itibaren.',
  'ubi-src-cap':'Servet Tavanı Taşması','ubi-src-cap-d':'Tavanın üzerindeki kişilerde (adil payın 25 katı = 25.000 AEQ; 25\'ten az insan kayıtlıyken daha düşük: insan başına 1.000 AEQ, en az 5.000) fazlası anında yeniden dağıtılır. %100\'ü temel gelire gider. İşletmelerin sabit tavanı yoktur.',
  'pools4-header':'ÜÇ YENİDEN DAĞITIM HAVUZU',
  'ubi-see-above':'yukarıdaki geri sayımı gör','ubi-timer-above':'⏰ geri sayım yukarıda gösterildi',
  'usp-headline':'Tarihte ilk kez — herkes eşit başlıyor',
  'usp-sub':'Android akıllı telefonunuz varsa katılabilirsiniz. Banka yok, kripto bilgisi yok, yatırım yok.',
  'usp-c1-title':'%0,1 ücret · EVM gazı yok','usp-c1-desc':'Kayıt için ETH/MATIC gazı gerekmez. Transferler %0,1 protokol ücreti öder (düğümden canlı) — “sonsuza dek ücretsiz” değil.',
  'usp-c2-title':'Her insan için 1.000 AEQ','usp-c2-desc':'Milyarder ya da geçimlik çiftçi — herkes tam 1.000 AEQ alır. Ne fazla ne eksik. Herkes için aynı başlangıç, kodda sabit.',
  'usp-c3-title':'Herkese erişilebilir','usp-c3-desc':'Banka hesabı yok, kredi kartı yok, kimlik belgesi yok, satın alınacak ek donanım yok — yalnızca Android telefonunuzda zaten bulunan kamera.',
  'usp-c4-title':'Sonsuza kadar günlük UBI','usp-c4-desc':'Kaydolduktan sonra, hiçbir işlem yapmadan günlük temel gelir dağıtımına otomatik olarak katılırsınız. Ücretlerin ve servet sınırının ortak havuza kattığı tutar dağıtılır — sakin günlerde bu az ya da hiç olabilir.',
  'v7-intro-title':'AequitasV8 Nedir?',
  'v7-intro-text':'AequitasV8’in tam olarak iki görevi var: insanların kaydı ve cüzdanlar için bakiyelerin ERC-20 görünümü. Her kayıt kişinin kendi imzasını (EIP-712) taşır; bu ağa, bu kanıta ve bir süreye bağlıdır — 30 Eylül 2026’daki yeniden başlatmadan önceki bir imza burada geçersizdir. Sahip yok, yönetici işlevi yok, güncelleme yok. Bakiyeleri, temel geliri ve ücretleri zincirin kendisi kaydeder (Go L1), transferleri de (EVM gazı yok, %0,1 ücret).',
  'swap-sell-label':'Sat','swap-receive-label':'Al',
  'guard-title':'🛡 Koruyucu Sistemi','guard-my-lbl':'Koruyucum','guard-none':'Yok',
  'guard-set-lbl':'Koruyucu belirleyin / değiştirin','guard-set-hint':'Kayıtlı bir Aequitas insanı olmalıdır · 7 günlük zaman kilidi · Koruyucu yalnızca canlılığınızı onaylayabilir, fonlara erişemez · Koruyucu başına maks. 3 korunan',
  'guard-confirm-lbl':'Hayatta olduğunu onaylayın (koruyucu olarak)','guard-confirm-hint':'Korunanınız cüzdanına erişemiyorsa, 910 günlük hareketsizlik sonrasında fonlarının emanete geçmesini önlemek için canlılığını onaylayın.','guard-recover-btn':'🔓 EMANETTEN GERİ AL',
  'faq-title':'❓ Sık Sorulan Sorular','faq-q1':'Biyometrik verilerim güvende mi?','faq-a1':'Yüzünüz çekilir ve bağımsız eşleştirme servislerine (şu an bir tane) gönderilir — “bir insan, bir hesap” ancak böyle denetlenebilir. Fotoğraf ve tam yüz tanımı saniyeler içinde silinir; saklanmaz. Saklanan, 64 baytlık bir özettir (512 evet/hayır değeri): yüz ondan yeniden oluşturulamaz ama geri gelen bir kişiyi tanır; bu yüzden biyometrik veri olarak işlenir. Saklanmadan açıkça söylenen bir sınır: her servis özetin tamamını tutar. Hiçbir servisin tamamını tutmadığı bölünmüş bir mod kuruldu ve test edildi, ancak henüz bağlayıcı denetim değil.',
  'faq-q1b':'Kayıt, benzersiz gerçek bir insan olduğumu kanıtlıyor mu?','faq-a1b':'Bir cihaz anahtarının yapabileceğinden daha iyi, ama henüz bir sayıyla kanıtlanamıyor. Yüz, çoğunluğu onay vermesi gereken bağımsız eşleştirme servisleriyle karşılaştırılır (3 Ekim 2026’dan beri yalnızca biri çalışıyor, günde en fazla 25 yeni kayıt) ve kanıt sunucusu onların imzalı onayı olmadan bir kaydı reddeder — böylece ikinci bir telefondaki aynı kişi yakalanır; bunu bir cihaz anahtarı hiçbir zaman yapamadı. 30 Eylül 2026’daki yeniden başlatmadan beri bu her hesap için geçerli. Belirtilen sınır: hata oranı belli değil — eşik gerçek çekimlerle kalibre edilmedi; bunun için yaklaşık 1.000 sahtekâr çifti gerekiyor. Canlılık: bugün yalnızca bakış görevi bağlayıcı; daha güçlü sinyaller ölçülüyor ve kalibre ediliyor. Uzun vadede Aequitas, bir kişi–bir kayıt ilkesini gerçekten güvenceye almak için iris taramasına dayanacak. Bunun güvenilir ve gizliliği koruyarak nasıl uygulanacağı üzerinde şu anda çalışılıyor; donanım ve zamanlama henüz belli değil.',
  'faq-q2':'Daha sonra farklı bir cüzdanla kayıt olabilir miyim?','faq-a2':'Yeniden kayıt olamazsınız ama taşınabilirsiniz. Bir kayıt tam olarak bir cüzdana aittir: yüzünüzden türetilen nullifier yalnızca bir kez kullanılır. Cüzdanınızı kaybederseniz uygulamada yüzünüzle insanlığınızı yeni bir cüzdana taşırsınız (“Hesabı geri al”): kurtarma koduyla hemen, aksi halde eski cüzdanın itiraz edebileceği 14 günün ardından. Bakiye eski cüzdanda kalır ve ikinci bir başlangıç desteği yoktur.',
  'faq-q3':'Telefonumu kaybedersem ne olur?','faq-a3':'AEQ\'leriniz telefonunuza değil özel anahtarınıza bağlıdır: kurtarma ifadenizle cüzdanınıza her cihazdan erişirsiniz. Kurtarma ifadesi de kaybolduysa insanlığınızı yüzünüzle yeni bir cüzdana taşırsınız: kurtarma koduyla hemen (uygulama kayıttan hemen sonra sunar; cüzdan başına tam bir tane, değiştirilemez), aksi halde 14 gün sonra. Ancak eski cüzdandaki bakiye kaybolur.',
  'path-title':'Yolunuzu Seçin','path-human-title':'Ben bir İnsanım','path-human-desc':'Kayıt olmak, 1.000 AEQ almak ve temel gelir ağına katılmak istiyorum.','path-human-steps':'1. Aequitas Android uygulamasını indirin<br>2. Uygulamada kısa canlı yüz kontrolünü yapın<br>3. MetaMask\'i bağlayın<br>4. Kontrol geçince 1.000 AEQ alın',
  'path-node-title':'Ben bir Node Operatörüyüm','path-node-desc':'Tam bir node çalıştırmak, blok üretimine katılmak ve %40 doğrulayıcı havuzundan kazanmak istiyorum.','path-node-steps':'1. Uygulamada insan olarak kaydolun (zorunlu)<br>2. Küçük bir Linux sunucu kiralayın<br>3. Tek bir komut yapıştırın — yalnızca cüzdan adresinizi sorar<br>4. İsteği uygulamada onaylayın (Node sekmesi)<br>5. Blok üreticisi olarak kabul edildikten sonra: doğrulayıcı havuzundan günlük pay',
  'path-dev-title':'Ben bir Geliştiriciyim','path-dev-desc':'Aequitas üzerinde inşa etmek, API\'yi entegre etmek veya protokole katkıda bulunmak istiyorum.','path-dev-steps':'1. EVM uyumlu JSON-RPC<br>2. Chain ID: <span class="aeq-cid">—</span> · RPC: /rpc<br>3. OpenAPI: /api/* uç noktaları<br>4. Metrikler: /metrics (Prometheus)',
  'story-flow-title':'AEQ Token Akış Şeması','story-topo-title':'Ağ Topolojisi — Mevcut Durum',
  'swap-price-title':'AEQ / tUSD — Canlı Fiyat','swap-price-desc':'Havuz rezervlerinden gerçek zamanlı fiyat (x·y=k). Her 8 saniyede yeni havuz verileriyle güncellenir.','swap-price-empty':'Henüz havuz verisi yok — fiyat grafiğini görmek için likidite ekleyin.',
  'k-zkp':'ZKP Sistemi','k-hash':'Hash Sistemi','k-sybil-prot':'Sybil Koruması',
  
  
  's-validators':'Aktif Doğrulayıcılar',
  'expl-heading':'Blok Gezgini'},
fr:{
  'g-full-guide':'📘 Guide complet (GitHub, en allemand)',
  'g-need-t':'Ce qu’il vous faut',
  'g-ssh-t':'Étape 1 — Se connecter au serveur',
  'g-ssh-d':'Louez un serveur sous Ubuntu 22.04 ou 24.04 chez n’importe quel hébergeur ; l’adresse IP et le mot de passe arrivent par e-mail. Sous Windows ouvrez « PowerShell », sur Mac « Terminal », tapez la ligne ci-dessous avec l’adresse IP de votre serveur puis le mot de passe. Rien ne s’affiche pendant la saisie du mot de passe — c’est normal.',
  'g-paste-t':'Étape 2 — Coller trois lignes',
  'g-check-t':'Est-ce qu’il tourne ?',
  'g-update-t':'Mettre à jour',
  'g-safe-t':'Sauvegarder un fichier',
  'g-help-t':'Si quelque chose ne marche pas',
  'ng-kopf':'Une commande · aucune connaissance en crypto · environ 20 minutes, surtout de l’attente',
  'ng-need-d':'<strong style="color:var(--text)">Un serveur Linux loué (VPS)</strong> sous Ubuntu 22.04 ou 24.04, avec une adresse IPv4 publique et les ports 8080 et 4001 ouverts. <strong style="color:var(--text)">Matériel minimal, sans exception :</strong> 4 cœurs de processeur de génération actuelle, 8 Go de RAM, 40 Go libres sur un SSD NVMe. Comptez environ 10 à 15 € par mois chez la plupart des hébergeurs. <strong style="color:var(--text)">L’application Aequitas</strong> sur votre téléphone, avec votre inscription faite. C’est tout : ni domaine, ni MetaMask, ni clé privée à copier. Votre portefeuille, sa liste de mots et sa clé privée ne vont jamais sur le serveur, seulement son adresse.<br><br><strong style="color:var(--text)">Un matériel trop faible est refusé automatiquement.</strong> Cela se fait à trois endroits, sans qu’une personne décide : (1) Avant l’installation, le script vérifie les cœurs, la mémoire et l’espace libre et s’arrête si l’un d’eux est sous le minimum. (2) Après le démarrage, le nœud se mesure lui-même. Il lui faut au moins 20 000 vérifications de signature par seconde et au plus 5 ms par commit de base de données, sinon le script l’arrête. (3) À l’inscription, le réseau mesure le serveur une nouvelle fois avec son propre test de calcul. Un serveur qui échoue est refusé comme validateur, et le nœud est arrêté. La raison : un validateur trop lent ralentit chaque bloc pour tout le monde.',
  'ng-s2-d':'Copiez les trois lignes, collez-les dans la fenêtre et appuyez sur Entrée. La première installe Docker, la deuxième récupère Aequitas, la troisième configure tout. Le script demande <strong style="color:var(--text)">l’adresse de votre portefeuille</strong> dans l’application (sous « Recevoir », commence par 0x) et vous laisse confirmer l’adresse IP du serveur. Il affiche ensuite la liste des producteurs de blocs qu’il a lue sur le réseau. Comparez-la au champ <code style="color:var(--teal)">produzenten</code> sur <code style="color:var(--teal)">aequitas.digital/api/status</code> et confirmez avec y. Ensuite, il construit et démarre le nœud tout seul ; la première fois, cela prend environ 10 minutes.',
  'ng-s3-t':'Étape 3 — Confirmer dans l’app',
  'ng-s3-d':'À la fin, un nombre de contrôle à six chiffres apparaît dans la fenêtre. Dans l’app, ouvrez l’onglet <strong style="color:var(--text)">Nœud</strong> : la demande de votre serveur y apparaît avec un nombre. Seulement s’il est exactement identique, touchez <strong style="color:var(--text)">Confirmer</strong>. Votre portefeuille demande jusqu’à deux signatures — l’une relie le nœud à vous, l’autre l’inscrit au registre des validateurs sur la chaîne. Aucune ne coûte rien ni ne déplace d’argent. L’app vérifie que la demande a été créée pour votre portefeuille et que le nœud détient vraiment la clé affichée — une demande étrangère ou modifiée est refusée avant que vous ne signiez. Le script remarque la confirmation tout seul et redémarre le nœud. Rien à copier, rien à taper.',
  'ng-s4-t':'Étape 4 — Admission comme producteur de blocs',
  'ng-s4-d':'Votre nœud tourne maintenant en observateur complet : il conserve toute la chaîne et vérifie lui-même chaque bloc. Les producteurs de blocs sont encore admis à la main par l’opérateur — tant que chaque nœud ne recalcule pas lui-même chaque valeur d’un bloc, un producteur malveillant pourrait créer de l’argent. Envoyez l’adresse de signature de votre nœud (le script l’affiche) au groupe Telegram indiqué sur la page d’accueil. Une fois ce contrôle complet, l’admission disparaît et tout humain inscrit avec un nœud devient producteur automatiquement.',
  'ng-check-d':'Les deux nombres devraient être égaux, à quelques blocs près. Pour voir le journal : <code style="color:var(--teal)">docker compose logs -f node</code> — Ctrl+C ferme seulement l’affichage, le nœud continue de tourner.',
  'ng-update-d':'Après un redémarrage, le nœud revient tout seul et rattrape ce qu’il a manqué.',
  'ng-safe-d':'Le fichier .env contient les clés de votre nœud. Copiez-le sur votre propre ordinateur (la ligne ci-dessous, exécutée là-bas). S’il est perdu, le nœud reçoit une nouvelle identité : il faut le relier et être admis à nouveau. Vous changez de serveur ? Emportez l’ancien .env et tout reste comme avant.',
  'ng-help-d':'<strong style="color:var(--text)">« not a registered human »</strong> — inscrivez-vous d’abord dans l’app. <strong style="color:var(--text)">« No confirmation from the app »</strong> — relancez <code style="color:var(--teal)">bash einrichten.sh</code> et confirmez à nouveau dans l’app, onglet Nœud. <strong style="color:var(--text)">App : « créé pour un autre portefeuille »</strong> — vous avez saisi une autre adresse à l’installation ; réinstallez avec l’adresse affichée dans l’app. <strong style="color:var(--text)">La hauteur prend du retard</strong> — ouvrez les ports 8080 et 4001 dans le pare-feu de l’hébergeur. Toujours bloqué ? Demandez dans le groupe Telegram — n’envoyez jamais de clé privée ni le fichier .env.',
  'vg-kopf':'Une commande · une question · environ 20 minutes, surtout le téléchargement',
  'vg-need-d':'<strong style="color:var(--text)">Un serveur Linux loué (VPS)</strong> sous Ubuntu 22.04 ou 24.04, avec une adresse IPv4 publique et les ports 80 et 443 ouverts. <strong style="color:var(--text)">Matériel minimal :</strong> 2 cœurs de processeur, 4 Go de RAM, 40 Go libres sur un SSD. Le programme avec ses modèles de visage occupe à lui seul environ 5 Go. <strong style="color:var(--text)">Un matériel trop faible est refusé automatiquement :</strong> avant l’installation, le script vérifie les cœurs, la mémoire et l’espace et s’arrête si l’un d’eux est sous le minimum. Un service de comparaison trop lent ferait attendre chaque inscription. <strong style="color:var(--text)">Pas de domaine à vous :</strong> le script utilise l’adresse https://&lt;votre-IP-avec-tirets&gt;.sslip.io, et le serveur obtient lui-même son certificat HTTPS. <strong style="color:var(--text)">Inscrit dans l’application Aequitas.</strong> Seule l’adresse de votre portefeuille va sur le serveur. Un vérificateur et un validateur peuvent partager un serveur ; il lui faut alors au moins 10 cœurs, 20 Go de RAM et 100 Go de SSD.',
  'vg-s2-d':'Copiez les trois lignes, collez-les dans la fenêtre et appuyez sur Entrée. Le script ne demande qu’une chose : <strong style="color:var(--text)">votre adresse de portefeuille</strong> dans l’app (sous « Recevoir », commence par 0x). Il génère <strong style="color:var(--text)">toutes les clés sur votre propre serveur</strong> — n’acceptez jamais de clés de quelqu’un d’autre, pas même de nous : deux vérificateurs avec le même secret comptent pour un. Il récupère sur le réseau la liste des coordinateurs reconnus, télécharge le programme (environ 5 Go la première fois), le démarre et met en place HTTPS.',
  'vg-s3-t':'Étape 3 — Approuver la clé et postuler comme vérificateur (dans l’app)',
  'vg-s3-d':'À la fin, le script affiche l’adresse de votre vérificateur. Ouvrez l’app : <strong style="color:var(--text)">onglet Nœud → carte « Vérificateur » → « Approuver la clé »</strong>, saisissez l’adresse de votre vérificateur (https://…), touchez « Récupérer la preuve » puis approuvez avec votre portefeuille. Ouvrez ensuite le <strong style="color:var(--text)">registre des vérificateurs</strong> et touchez « Postuler ». Dès que deux tiers des vérificateurs approuvent, vous êtes admis : votre vérificateur s’annonce alors lui-même au réseau et est utilisé automatiquement. Personne n’a rien à saisir à la main. Si votre serveur tombe, il cesse d’être utilisé de lui-même au bout de 30 minutes.',
  'vg-check-d':'<code style="color:var(--teal)">"status":"ok"</code> et <code style="color:var(--teal)">"sketch_seed_configured":true</code> signifient : il tourne, avec votre propre projection. Pour le journal : <code style="color:var(--teal)">docker compose logs -f verifier</code>.',
  'vg-update-d':'La version du programme est fixée dans le script, pour que tous les vérificateurs contrôlent de la même façon ; une nouvelle version arrive avec le dépôt.',
  'vg-safe-d':'Le fichier .env contient les clés de votre vérificateur. Copiez-le sur votre propre ordinateur (la ligne ci-dessous, exécutée là-bas). S’il est perdu, votre vérificateur est un nouveau : nouvelles clés, nouvelle admission. Le script démarre en <strong style="color:var(--text)">mode test</strong> (ALLOW_REAL_BIOMETRIC_DATA=false), comme tous les vérificateurs aujourd’hui ; le fonctionnement réel exige une décision distincte et un feu vert juridique.',
  'vg-help-d':'<strong style="color:var(--text)">« Ce serveur est trop faible »</strong> : il est sous le matériel minimal indiqué plus haut. Prenez un serveur plus puissant. <strong style="color:var(--text)">« image non disponible »</strong> : le téléchargement a été interrompu, ou GitHub était brièvement injoignable. Relancez <code style="color:var(--teal)">bash einrichten.sh</code>. <strong style="color:var(--text)">« Le port 80 est occupé »</strong> : un serveur web tourne déjà. Prenez un serveur séparé. <strong style="color:var(--text)">« HTTPS pas encore joignable »</strong> : ouvrez les ports 80 et 443 dans le pare-feu de l’hébergeur, puis relancez <code style="color:var(--teal)">bash einrichten.sh</code>. <strong style="color:var(--text)">« liste des coordinateurs illisible »</strong> : le réseau était brièvement injoignable. Réessayez plus tard. N’envoyez jamais à personne une clé privée ni le fichier .env.',
  'ubi-src-exit':'Prélèvement de sortie','ubi-src-exit-d':'2 % lors du change d’AEQ en stablecoin. Ce que vous avez versé vous-même revient librement ; les personnes changent en plus 3 000 AEQ par mois sans prélèvement. 100 % vont au revenu de base. Dès le 26 sept. 2026.',  'ubi-src-tx':'Frais de virement','ubi-src-tx-d':'Chaque virement d’AEQ paie 0,1 % en plus. Les personnes dépensent leurs 1 000 premiers AEQ du mois sans frais ; les entreprises ne paient rien sur les salaires. Les frais vont entièrement ici.','pool-badge-v':'40 % des frais de swap','pool-badge-l':'30 % des frais de swap','pool-badge-u':'toute la redistribution','pool-next':'⏰ Prochain :','treasury-retired':'L’ancienne trésorerie est retirée depuis le 24/09/2026 : elle ne reçoit plus rien et personne ne peut payer depuis elle. Solde restant :','x-flow-1':'● Virements → 100 % UBI','x-flow-2':'● Argent dormant, sortie, plafond → 100 % UBI','x-flow-3':'● Swap → 30 % UBI','x-flow-4':'40 % validateurs · 30 % LP',
  'x-consensus-ghostdag-knightdag':'◆ Consensus : GHOSTDAG + KNIGHTDAG',
  'x-contract-code':'Code du contrat',
  
  'x-network-consensus':'→ Réseau / consensus',
  'x-node-decentralization-roadmap':'Feuille de route de la décentralisation des nœuds',
  'x-open-source-chain-logic':'Logique de chaîne en source ouverte',
  'x-phase-0-now':'Phase 0 (maintenant) :',
  'x-phase-1-100-humans':'Phase 1 (100 personnes et plus) :',
  'x-phase-2-10-000-humans':'Phase 2 (10 000 personnes et plus) :',
  'x-phase-3-1m-humans-gini':'Phase 3 (1 M+ de personnes et Gini &lt; 0,30) :',
  'nr-intro':'Depuis le redémarrage du 30 septembre 2026, un validateur produit les blocs ; le second est en pause pour l’instant. Seuls des humains inscrits peuvent exploiter des nœuds validateurs — c’est une exigence de sécurité. Les étapes ci-dessous sont des objectifs liés aux phases du protocole : le protocole fixe la phase automatiquement, mais n’impose pas encore de nombre minimal de nœuds.',
  'nr-0':'Un serveur produit les blocs, avec sa propre base de données et son propre serveur de preuves ; le second est en pause pour l’instant. Confiance par la transparence du code. Tout humain inscrit peut faire tourner un nœud qui vérifie lui-même chaque bloc — une commande, sans mise. Les nouveaux producteurs de blocs sont admis à la main tant que chaque nœud ne recalcule pas lui-même chaque valeur.',
  'nr-1':'Davantage d’opérateurs de nœud indépendants ; chacun reçoit une part du pool des validateurs (40 % des frais d’échange).',
  'nr-2':'Objectif : au moins 10 opérateurs de nœud indépendants.',
  'nr-3':'Objectif : un BlockDAG entièrement décentralisé — aucun opérateur seul ne peut censurer ou arrêter la chaîne.',
  'nr-outro':'Le guide pas à pas se trouve sous Réseau → Faire tourner un nœud : une commande sur un serveur loué, puis confirmer une fois dans l’app. Les producteurs de blocs sont rémunérés par le pool des validateurs — plus il y a de nœuds, plus le réseau est résilient.',
  'x-protocol-mechanisms':'Mécanismes du protocole',
  'x-what-happens-to-aeq-when':'Qu’advient-il des AEQ lorsqu’une personne meurt ou devient définitivement incapable ? Dans Bitcoin et la plupart des cryptomonnaies, un portefeuille perdu signifie une offre perdue à jamais — on estime que des millions de BTC sont inaccessibles pour toujours. Aequitas résout cela par une récupération d’inactivité à plusieurs étages : si un portefeuille ne montre aucune activité pendant une longue période, son solde revient progressivement à la communauté via le fonds de revenu de base, afin que l’offre réellement en circulation garde un sens.',
  'x-what-if-someone-is-hospitalized':'Et si quelqu’un est hospitalisé, incarcéré ou privé de son appareil pendant des mois ? Le dispositif de personne de confiance permet à une autre personne vérifiée de confirmer que la titulaire est toujours en vie, empêchant que ses AEQ ne partent en séquestre. Cette personne n’a strictement aucun accès financier : elle ne peut appeler qu’une seule fonction, qui remet à zéro l’horloge d’inactivité. Elle ne peut en aucun cas déplacer, dépenser ni consulter des fonds.',
  'bv-desc':'Un validateur garantit que <strong style="color:var(--text)">les comptes sont justes</strong>. Il ne garantit pas la seule chose sur laquelle tout le reste repose : que <strong style="color:var(--text)">personne ne s\'inscrive deux fois</strong>. Sans cela, « un humain, un revenu » n\'est qu\'un slogan : le registre serait parfaitement exact et parfaitement inutile. Aujourd\'hui cette promesse repose sur très peu de machines, et chacune que vous ajoutez la rend plus difficile à briser. Les deux rôles qui la portent — le <strong style="color:var(--text)">vérificateur</strong>, qui décide si un visage est déjà inscrit, et le <strong style="color:var(--text)">coordinateur</strong>, qui rassemble ces décisions — sont deux tâches distinctes. Les coordinateurs sont aujourd\'hui exploités par l\'opérateur du réseau ; ce guide installe un vérificateur, en une seule commande.',
  'bv-honest-d':'Cette partie est en bêta et les limites sont réelles. La comparaison conjointe consomme du matériel cryptographique à usage unique, et une livraison couvre pour l’instant quelques dizaines d’inscriptions avant qu’il n’en faille davantage — la voie confidentielle fait donc ses preuves à petite échelle d’abord, pas sur des millions. Le travail croît aussi avec le nombre de personnes inscrites. Nous publions ces chiffres plutôt que de les arrondir : un système qui réclame votre visage n’a pas le droit de rester vague sur ce qu’il sait faire et ce qu’il ne sait pas encore.',
  'bv-honest-t':'Où en est-on aujourd’hui — sans détour',
  'bv-status-d':'Toute personne inscrite peut installer aujourd’hui un vérificateur avec la commande ci-dessous ; toutes les clés sont générées sur votre propre serveur. Les nouveaux vérificateurs sont admis dans le contrôle <strong style="color:var(--text)">par l’opérateur, à la main</strong> (constat d’audit K2, 30/09/2026) : si chaque clé auto-inscrite comptait aussitôt, une personne disposant d’assez de clés pourrait former seule tout un quorum. L’opérateur vérifie qu’un humain inscrit se tient derrière chaque vérificateur et qu’il n’en exploite qu’un seul. Jusqu’à l’admission, votre vérificateur tourne mais ne reçoit aucune requête.',
  'bv-status-t':'Statut : ouvert — une commande, admission par l’opérateur',
  'bv-title':'Un validateur ne suffit pas — et voici pourquoi',
  'bv-what-d':'Un visage ne vous est jamais envoyé sous forme d\'image : l\'image est supprimée après le contrôle et votre machine ne stocke qu\'un extrait de 64 octets (512 valeurs oui/non) — assez pour reconnaître quelqu\'un qui revient, pas assez pour reconstruire un visage. Il existe un mode réparti dans lequel votre machine ne détiendrait qu\'une part additive de cet extrait — seule, indiscernable du bruit, comparée conjointement avec votre comité pour que personne n\'apprenne plus que la réponse. Il est construit et testé mais <strong style="color:var(--text)">pas encore actif</strong>, car son seuil n\'a jamais été étalonné. D\'ici là, chaque vérificateur détient l\'extrait entier, et nous préférons le dire plutôt que de suggérer une protection que vous n\'apportez pas encore.',
  'bv-what-t':'Ce que vous détiendriez — et ce que vous ne verriez jamais',
  'bv-why-d':'Une inscription n’est acceptée qu’une fois attestée par <strong style="color:var(--text)">plusieurs vérificateurs différents</strong>. Une clé volée ne suffit donc pas — il faut tout un comité. Et comme <strong style="color:var(--neon)">une personne ne peut détenir qu’une seule clé de validateur</strong>, acheter un comité revient à être autant de personnes. Avec 100 vérificateurs, quelqu’un qui en contrôle 10 a moins d’une chance sur 1 000 de posséder un comité entier de trois. Chaque personne qui rejoint réduit ce nombre. C’est le seul endroit où le nombre de participants <em>est</em> la sécurité. <strong style="color:var(--text)">Ce calcul suppose une personne par clé de vérificateur.</strong> Pour la production de blocs, la chaîne l’impose ; pour les clés de vérificateur, l’opérateur le vérifie à l’admission, la chaîne pas encore. D’ici là, le chiffre ci-dessus est une borne supérieure de la sécurité, pas une mesure.',
  'bv-why-t':'Pourquoi chaque vérificateur supplémentaire rend le réseau plus difficile à corrompre',
  'x-0-1-split-40-30':'0,1 % · répartition 40/30/30',
  'x-0-8211-100-humans-sliding':'0 &#8211; 100 personnes. Plafond de richesse glissant 5x &#8594; 25x. Phase de fondation.',
  'x-0-8211-2-years':'0 &#8211; 2 ans',
  'x-0-perfect-equality':'0 = égalité parfaite',
  'x-1-000-aeq-minted':'+1 000 AEQ émis',
  'x-1-000-aeq-per-human':'1 000 AEQ par personne',
  'x-10-000-8211-1m-humans':'10 000 &#8211; 1 M de personnes. Objectif : au moins 10 opérateurs de nœud indépendants.',
  'x-100-8211-10-000-humans':'100 &#8211; 10 000 personnes. Plafond 25×. Objectif : davantage d’opérateurs de nœud indépendants.',
  'x-100-maximum-concentration':'100 = concentration maximale',
  'x-1m-humans-global-ubi-at':'1 M+ de personnes et un Gini sous 0,30 — les deux sont requis. Revenu de base mondial à grande échelle.',
  
  
  
  'x-active-validators':'Validateurs actifs',
  'x-add-aequitas-chain-to-metamask':'Ajoutez la chaîne Aequitas à MetaMask pour voir votre solde AEQ, envoyer des transactions et interagir avec le contrat V8 depuis votre navigateur ou votre portefeuille mobile.',
  'x-admin-keys-or-governance-votes':'clés d’administration ou votes de gouvernance',
  'x-aeq-activity':'ACTIVITÉ AEQ',
  'x-aeq-reserve-tusd-reserve-k':'AEQ_reserve × tUSD_reserve = k (constant)',
  'x-aequitas-blockdag-nothing-wasted':'BlockDAG Aequitas — rien n’est gaspillé',
  'x-aequitas-chain':'Aequitas Chain',
  'x-aequitas-chain-blockdag':'Chaîne Aequitas (BlockDAG)',
  'x-aequitas-implements-this-mathematically-ever':'Aequitas le met en œuvre mathématiquement. Chaque humain vérifié reçoit exactement 1 000 AEQ — milliardaire ou agriculteur de subsistance, sans exception. Des règles fixes — la taxe sur l’argent dormant, le plafond de richesse et le revenu de base quotidien — empêchent l’inégalité de s’accumuler indéfiniment. Le coefficient de Gini est calculé à partir des soldes actuels et chacun peut le vérifier.',
  'x-aequitas-index-g-100':'Aequitas Index = G × 100',
  'x-aequitas-now':'Aequitas Now',
  'x-aequitas-proof-of-humanity-chain':'Aequitas — chaîne de preuve d’humanité',
  'x-android-apk-direct-download':'APK Android · téléchargement direct',
  'x-architecture':'Architecture',
  'x-automatic-on-chain':'automatique, sur la chaîne',
  'x-bitcoin-gini':'Bitcoin Gini',
  'x-blockdag-directed-acyclic-graph':'BlockDAG (graphe orienté acyclique)',
  
  'x-blockdag-proof-of-humanity':'BlockDAG + preuve d’humanité',
  'x-blue-score':'« score bleu »',
  'x-both-blocks-are-kept-ghostdag':'Les deux blocs sont conservés — GHOSTDAG intègre le bloc concurrent et le compte dans l’ordre canonique.',
  'x-canonical-winner':'gagnant canonique',
  'x-comparable-to-the-usa-0':'Comparable aux États-Unis (~0,41) ou à la France (~0,32). Dans la fourchette de la plupart des économies développées.',
  'x-confirm-ward-is-alive':'✓ CONFIRMER QUE LA PERSONNE EST EN VIE',
  'x-core-technology':'Technologie centrale',
  'x-daily-ubi-returns-to-all':'le revenu de base quotidien revient à toutes les personnes vérifiées',
  'x-demurrage-0-5-mo':'Taxe sur l’argent dormant (0,5–1 %/mois)',
  
  'x-diagonal-line-perfect-equality':'diagonale = égalité parfaite',
  'x-disconnect-wallet':'⊘ DÉCONNECTER LE PORTEFEUILLE',
  'x-distinct-proposers-recent-blocks':'Producteurs distincts, blocs récents',
  'x-distribution':'📈 Répartition',
  'x-elliptic-curve':'Courbe elliptique',
  'x-entire-distribution':'répartition entière',
  'x-evm-compatible':'Compatible EVM',
  'x-fill-ghostdag-verdict-thin-ring':'Remplissage = verdict GHOSTDAG · anneau fin = producteur · une colonne par hauteur. Survolez un bloc pour les détails.',
  'co-power-t':'Ce qu\'un coordinateur peut faire — et ce qu\'il ne peut pas',
  'co-power-d':'Il <strong style="color:var(--text)">ne peut pas inventer un être humain</strong>. Aucun bio_hash n\'existe tant que plusieurs vérificateurs différents ne l\'ont pas attesté, et le coordinateur ne détient aucune de leurs clés. Ce qu\'il peut faire, c\'est lier un bio_hash <strong style="color:var(--text)">existant</strong> à un portefeuille — un coordinateur malhonnête pourrait donc détourner une attribution vers une adresse de son choix. C\'est un pouvoir réel, il croît avec chaque coordinateur ajouté, et quiconque évalue s\'il faut faire confiance devrait connaître la différence.',
  'x-ghostdag-2018-one-true-order':'GHOSTDAG (2018) — un ordre unique tiré d’un graphe enchevêtré',
  'x-ghostdag-knightdag':'GHOSTDAG + KnightDAG',
  'x-gini-coefficient':'Coefficient de Gini',
  'x-gini-coefficient-0-1':'Coefficient de Gini (0–1)',
  'x-gini-index-history':'Historique de l’indice de Gini',
  'x-gini-target-scandinavian-level':'Objectif Gini (niveau scandinave)',
  'x-github-open-source':'GitHub — Open Source',
  'x-go-1-24-chain-node':'Go 1.24 (chain) · Node.js (proof server)',
  'x-groth16-bn128':'Groth16 / BN128',
  'x-groth16-snarkjs-circom':'Groth16 / snarkjs / circom',
  'x-groth16-zkp-zero-knowledge':'ZKP Groth16 (divulgation nulle)',
  'x-guardian-system-8212-human-failsafe':'Personne de confiance &#8212; sécurité humaine pour les portefeuilles perdus',
  'x-hash-wallet':'Empreinte / portefeuille',
  'x-healthier-than-most-nations-on':'Plus sain que la plupart des pays du monde. Comparable à la Scandinavie (~0,27) et à l’Allemagne (~0,31).',
  'x-higher-than-most-european-nations':'Plus élevé que dans la plupart des pays européens — comparable au Brésil (~0,53). Les règles ne changent pas avec l’indice ; la taxe sur l’argent dormant et le plafond de richesse agissent en permanence.',
  'x-honest-limitation':'Limite assumée :',
  'x-why-sybil-resistance':'Pourquoi la résistance Sybil ?','x-how-it-works':'Comment cela fonctionne',
  'x-how-to-read-this-chart':'Comment lire ce graphique :',
  'x-https-aequitas-digital-rpc':'https://aequitas.digital/rpc',
  'x-humans-could-register':'personnes pourraient s’inscrire',
  'x-imagine-a-world-where-every':'« Imaginez un monde où chaque personne sur Terre &#8212; peu importe où elle est née, quelle langue elle parle ou combien d’argent avaient ses parents &#8212; reçoit un revenu quotidien garanti simplement parce qu’elle est humaine. Non par charité. Comme un droit mathématique, appliqué par un code qu’aucun gouvernement ni aucune entreprise ne peut contourner. »',
  'x-inactive-escrow':'Séquestre pour inactivité',
  'x-inactivity-timeline':'Calendrier d’inactivité',
  'x-ip4-84-247-160-213':'/ip4/84.247.160.213/tcp/4001/p2p/12D3KooWFQyUpthkkVAii4ayMX4wpFGjDaGJxkNQXRBrmC2kx1gc',
  'x-bio-hash-random':'valeur aléatoire, délivrée après le contrôle du visage (non dérivée du visage)',
  'x-key-protections':'Protections essentielles :',
  'x-knightdag-2026-aequitas-s-own':'◆ KNIGHTDAG (2026) — l’évolution propre à Aequitas au-delà d’un GHOSTDAG à K fixe',
  'x-knightdag-secured':'· sécurisé par KnightDAG',
  'x-libp2p-bootstrap-addresses':'LIBP2P BOOTSTRAP ADDRESSES',
  'x-libp2p-go-implementation':'libp2p (Go implementation)',
  'x-like-scandinavia-0-27':'Comme la Scandinavie (~0,27)',
  'x-liquidity-pool-30':'Pool de liquidité (30 %)',
  'x-loading-blocks':'Chargement des blocs…',
  'x-seite-neueste':"Les plus récents",
  'x-seite-neuer':"← Plus récents",
  'x-seite-aelter':"Plus anciens →",
  'x-seite-gehe':"Aller à la hauteur",
  'x-pq-stempel':'Tampon résistant au quantique : le producteur a aussi signé ce bloc avec ML-DSA-65 (un bloc sur 60). Chaque nœud le vérifie.',
  'x-qg-titel':"Monnaie quantique décentralisée",
  'x-qg-k-status':"Statut",
  'x-qg-k-saetze':"Jeux de paramètres (activés par ⅔ des vérificateurs)",
  'x-qg-k-noten':"Billets enregistrés",
  'x-qg-k-gedeckt':"Couverture dans le fonds",
  'x-qg-k-topf':"Adresse du fonds (aucune clé n'existe)",
  'x-qg-hinweis':"Chacun peut frapper un billet quantique ; la chaîne l'enregistre une seule fois, avec une couverture en AEQ, et chaque destinataire le vérifie lui-même. Un jeu de paramètres n'est activé que par ⅔ des vérificateurs lorsque le matériel quantique conserve les billets plus longtemps que ne dure un paiement — sur les vraies puces d'aujourd'hui, un billet vit environ 20 µs. D'ici là, Aequitas se protège par des signatures post-quantiques.",
  'x-qg-aktiv':"actif sur le réseau principal",
  'x-qg-ab':"actif sur le réseau principal à partir du",
  'x-qg-wartet':"Aucun jeu de paramètres activé pour l'instant – les billets ne pourront être enregistrés qu'ensuite",
  'x-loading-topology':'Chargement de la topologie…',
  'x-loading-transactions':'Chargement des transactions…',
  'x-lorenz-curve':'Lorenz Curve',
  'x-lorenz-curve-aeq-distribution-across':'Courbe de Lorenz — répartition des AEQ entre les personnes',
  
  'x-metamask-mobile-if-aeq-balance':'📱 MetaMask Mobile : si le solde AEQ affiche 0 après l’inscription, allez dans Paramètres → Réseaux → supprimez la chaîne Aequitas → rajoutez-la via ce site',
  'x-metamask-mobile-if-aeq-shows':'📱 MetaMask Mobile : si AEQ affiche 0 après l’ajout, supprimez le réseau et rajoutez-le avec le bouton ci-dessus.',
  'x-money-exists-because-people-exist':'L’argent existe parce que les gens existent. Chaque personne devrait donc en avoir une part égale, du simple fait d’être humaine.',
  'x-money-exists-because-people-exist-2':'« L’argent existe parce que les gens existent. Rien de plus, rien de moins. »',
  'x-most-unequal-currency-ever':'Monnaie la plus inégalitaire jamais vue',
  'x-multi-validator-network':'Réseau à plusieurs validateurs',
  'x-n-lt-10-not-yet':'⚠ N&lt;10 : pas encore significatif',
  'x-no-snapshots-yet-first-one':'Aucun relevé pour l’instant — le premier sera enregistré après la prochaine distribution.',
  'x-no-stake-blockchain':'Blockchain sans mise',
  'x-one-human-one-wallet-1':'Une personne = un portefeuille = 1 000 AEQ',
  'x-p2p-protocol':'Protocole P2P',
  'x-paid-out-daily':'versé quotidiennement',
  'x-permanent-on-chain':'Permanent · sur la chaîne',
  'x-phase-roadmap-8212-the-path':'Feuille de route par phases &#8212; le chemin vers l’échelle mondiale',
  'x-phase-transitions-are-automatic-8212':'Le protocole fixe la phase automatiquement — les phases 0 à 2 selon le nombre d’humains, la phase 3 seulement avec 1 million d’humains et un Gini sous 0,30. Pas de vote de gouvernance, pas de clé d’administrateur. La phase est un statut : le plafond de richesse et la taxe sur l’argent dormant n’en dépendent pas, et aucun code n’impose encore les objectifs de nœuds.',
  'x-postgresql-persistent':'PostgreSQL (persistant)',
  'x-protocol-v7':'📜 Protocol V8',
  'x-provide-aeq-tusd-liquidity-to':'Apportez de la liquidité AEQ / tUSD pour percevoir 30 % de tous les frais d’échange, distribués quotidiennement.',
  'x-recorded-after-each-ubi-distribution':'Enregistré après chaque distribution du revenu de base. Montre l’évolution de l’égalité à mesure que le réseau grandit. Plus bas est mieux — l’objectif est un Gini inférieur à 0,30.',
  'x-redistribution':'REDISTRIBUTION',
  'x-run-a-node':'⚙️ Faire tourner un nœud',
  'x-run-a-verifier':'⚙️ Faire tourner un vérificateur',
  'x-set-guardian':'🛡 DÉSIGNER UNE PERSONNE DE CONFIANCE',
  'x-swap-fees-0-1':'Frais de virement et de swap (0,1 %)',
  'x-sybil-resistance-8212-current-state':'Résistance Sybil &#8212; l’état actuel, honnêtement',
  'x-the-4-redistribution-mechanisms':'Les 3 fonds de redistribution',
  'x-the-core-innovation':'L’idée centrale',
  'x-the-matching-threshold-has-not':'Le seuil de correspondance n’a pas encore été étalonné sur des captures réelles',
  'x-the-vision-8212-a-global':'La vision &#8212; un protocole mondial de revenu de base',
  'x-the-year-is-2009-satoshi':'Nous sommes en 2009. Satoshi Nakamoto publie Bitcoin. Pour la première fois, de la valeur peut circuler entre deux personnes sans banque. Une véritable révolution. Mais presque aussitôt, quelque chose tourne mal.',
  'x-this-is-not-a-0815':'Ce n’est pas une blockchain ordinaire produisant un bloc à la fois. Aequitas fait tourner un véritable BlockDAG, ordonné par GHOSTDAG — et depuis 2026 sécurisé par KnightDAG, sa propre évolution adaptative. C’est le mécanisme dont dépendent en dernier ressort chaque solde, chaque versement et chaque plafond, pour qu’il existe une histoire unique et admise par tous.',
  
  'x-traditional-blockchain-wasted-work':'Blockchain classique — travail gaspillé',
  'x-trusted-verified-human':'personne vérifiée et de confiance',
  'x-two-validators-produce-at-once':'Deux validateurs produisent en même temps → l’un gagne, l’autre est écarté — du travail perdu, et cela limite la vitesse à laquelle le réseau peut avancer sans risque.',
  'x-ubi-pool-20':'Fonds de revenu de base',
  'x-validators-pool-40':'Fonds des validateurs (40 %)',
  'x-view-source-on-github':'🐙 Voir le code sur GitHub',
  'x-wealth-cap-multiplier-bootstrap-slider':'Multiplicateur du plafond de richesse — curseur d’amorçage',
  'x-wealth-cap-overflow':'Dépassement du plafond de richesse',
  'x-wealth-distribution-analysis':'Analyse de la répartition des richesses',
  'x-what-happens-when-someone-is':'Que se passe-t-il si quelqu’un est hospitalisé, incarcéré ou décède ? Dans la plupart des systèmes crypto, un portefeuille perdu l’est pour toujours. Aequitas dispose d’un dispositif de récupération à trois niveaux.',
  'x-what-is-a-guardian':'Qu’est-ce qu’une personne de confiance ?',
  'x-what-is-and-is-not':'Ce qui est privé et ce qui ne l’est pas :',
  'x-what-would-a-cryptocurrency-look':'« À quoi ressemblerait une cryptomonnaie conçue dès l’origine pour être juste envers chaque être humain ? »',
  'x-why-a-normal-blockchain-isn':'Pourquoi une blockchain ordinaire ne suffit pas',
  'x-worse-than-any-country-on':'Pire que n’importe quel pays (record de l’Afrique du Sud : ~0,63). Proche de Bitcoin (~0,85). Avec peu d’humains enregistrés, cela arrive vite ; les règles restent les mêmes.',
  'x-year-2-180d':'An 2 +180 j',
  'x-zk-device-key-proof':'Preuve ZK de la clé d’appareil',
  'swap-price-flat':'Aucune transaction sur cette période — le prix n’a pas bougé. Le graphique fonctionne ; c’est le marché qui est calme.',
  'logo-sub':'PREUVE D\'HUMANITÉ','phase0-badge':'Bêta · contrôle du visage','nav-register':'S\'inscrire','foot-launched':'Redémarrée à zéro le 15/11/2026','foot-phase':'Bêta','foot-quote':'L\'argent existe parce que les gens existent. Rien de plus, rien de moins.',
  'nav-home':'Accueil','nav-why':'Pourquoi Aequitas','nav-biz':'Pour les entreprises','nav-how':'Comment ça marche','nav-join':'Participer','nav-trans':'Transparence','nav-explorer':'Explorateur','nav-equality':'Égalité','nav-network':'Réseau','nav-exchange':'Échange',
  'reg-title':'🔐 S\'inscrire en tant qu\'humain vérifié',
  'reg-disclaimer':'Bêta : chaque inscription exige l’attestation signée d’un service de comparaison indépendant — un second téléphone ne donne pas un second compte au même visage. Depuis le 3 octobre 2026, un seul service de comparaison fonctionne (le second serveur a été arrêté) ; tant qu’un second ne fonctionne pas de nouveau, 25 nouvelles inscriptions au plus sont acceptées par jour. Depuis le redémarrage du 30 septembre 2026, cela vaut pour chaque compte du réseau. Ce qui n’est pas encore vrai : les taux d’erreur ne sont pas calibrés (il faut pour cela ~1 000 paires d’imposteurs). Vivacité : aujourd’hui seule la tâche du regard est contraignante ; flashs de couleur, pouls et parallaxe sont mesurés mais ne décident pas encore. Lisez « une personne, un compte » comme « vérifié, avec des limites nommées » — pas comme « impossible à contourner ». À long terme, Aequitas s’appuiera sur le scan de l’iris pour garantir réellement une personne, une inscription. La manière de le mettre en œuvre de façon fiable et respectueuse de la vie privée est en cours d’étude ; le matériel et le calendrier ne sont pas encore décidés.',
  'reg-disc-sum':'Avertissement bêta : ce qui vaut déjà et ce qui pas encore (ouvrir)',
  'beta-why':'<strong>À quoi sert la bêta :</strong> elle teste si une personne peut être reconnue à nouveau sans que personne ne garde son image ni un gabarit complet du visage. La photo et la description complète du visage sont supprimées en quelques secondes ; chaque service de comparaison ne garde qu\'un extrait de 64 octets (512 valeurs oui/non), à partir duquel le visage ne peut pas être reconstruit, mais qui reconnaît une seconde inscription de la même personne. C\'est la base du scan de l\'iris, qui doit fonctionner sur le même principe. <strong>Où on en est :</strong> chaque service détient encore l\'extrait entier ; le répartir pour qu\'aucun service ne le détienne entier est construit et testé, mais pas encore actif, et les taux d\'erreur ne sont pas encore étalonnés.',
  'reg-sub':'Rejoignez le réseau Aequitas et recevez votre allocation de départ de 1 000 AEQ. L\'inscription est unique et permanente. Elle est en bêta : vérifiée, avec des limites nommées — voir l\'avertissement bêta ci-dessous.',
  'app-title':'INSCRIPTION VIA L\'APPLICATION ANDROID',
  'app-text':'L’inscription se fait uniquement dans l’app Android : une courte capture du visage, vérifiée par un service de comparaison indépendant (un seul pour l’instant ; normalement au moins deux). Ensuite, <strong style="color:var(--gold)">1 000 AEQ sont crédités automatiquement</strong>. Ce qui est conservé et ce qui ne l’est pas : étape 1 et l’avertissement bêta ci-dessous.',
  's1t':'Connecter','s1d':'L’app enregistre votre visage et une courte séquence de vivacité (clignement, regard vers un côté au hasard, flashs de couleur) et les envoie aux services de comparaison (un seul pour l’instant, voir l’avertissement bêta). Ils comparent le visage à toutes les personnes inscrites avec un visage. La photo est supprimée en quelques secondes ; seul un extrait de 64 octets est conservé.',
  's2t':'Prouver','s2d':'Une preuve ZK Groth16 lie votre bio_hash à un engagement (Poseidon de bio_hash, du portefeuille et d’un sel) sans le révéler. Le serveur de preuves ne la délivre qu’avec la liaison du portefeuille et l’attestation signée des services de comparaison (un seul pour l’instant), et le nullifier ne peut être dépensé qu’une fois : le même visage ne compte pas deux fois.',
  's3t':'Recevoir','s3d':'Inscription confirmée sur le BlockDAG Aequitas en 1 seconde · 1 000 AEQ crédités instantanément · votre identité est enregistrée de façon permanente comme humain vérifié',
  'priv-bar':'🔒 Bêta · Contrôle du visage par un service de comparaison indépendant (un seul pour l’instant) · Attestation signée obligatoire · ZKP Groth16 · Seul un extrait de 64 octets est conservé',
  'conn-wallet':'PORTEFEUILLE CONNECTÉ','proof-recv':'⚡ PREUVE ZK REÇUE','proof-hint':'Connecter un portefeuille pour s\'inscrire',
  'btn-conn':'🦊 CONNECTER METAMASK','btn-reg':'🔐 INSCRIPTION ON-CHAIN','reg-apk-note':'L\'inscription nécessite l\'app avec contrôle du visage (app.apk de ce site ; utilisez la version actuelle pour qu\'un refus affiche son code de contestation).',
  'btn-wc':'🔗 CONNECTER WALLETCONNECT',
  'reg-log-hint':'// L\'app vous inscrit elle-même. Les boutons ci-dessus ne servent que si un lien avec une preuve déjà générée vous a amené ici.',
  'reg-details':'Détails d\'inscription','k-network':'Réseau','k-chainid':'ID de chaîne','k-grant':'Allocation UBI',
  'k-fee':'Frais de gaz','free':'0,1 % de frais de protocole — pas de gas EVM','k-limit':'Inscriptions','k-limit-v':'Une fois par personne · permanent · immuable',
  'k-bio':'Visage','never-stored':'Photos supprimées en quelques secondes — chaque service de comparaison ne garde qu\'un extrait de 64 octets',
  'k-proof':'Système de preuve','k-conf':'Confirmation','k-conf-v':'En 1 seconde (1 bloc)',
  'k-sybil':'Protection Sybil','k-sybil-v':'Une identité par personne · liée au visage, seuil pas encore calibré',
  's-height':'Hauteur de bloc',
  's-humans':'Humains vérifiés',
  's-supply':'Offre totale',
  's-uptime':'Disponibilité',
  'k-chain':'Nom de chaîne','k-symbol':'Symbole','k-btime':'Temps de bloc',
  'k-cons':'Consensus','k-storage':'Stockage','k-dec':'Décimales',
  'btn-add-mm':'+ AJOUTER LE RÉSEAU AEQUITAS',
  'humans-title':'Humains vérifiés sur Aequitas Chain',
  'h-what':'Qu\'est-ce qu\'un humain vérifié ?','h-what-t':'Un Humain vérifié est une adresse de portefeuille dont il est prouvé qu\'elle appartient à quelqu\'un dont le visage n\'est pas déjà enregistré. Des services de comparaison indépendants doivent s\'accorder par quorum, et seule une preuve ZK Groth16 atteint la chaîne — aucune image et aucun gabarit. <strong style="color:var(--gold)">Jusqu\'au 23-08-2026, cela vérifiait un appareil et non une personne ; ce n\'est plus le cas.</strong>',
  'h-zkp':'Système de preuve ZK','h-zkp-t':'Aequitas utilise Groth16 sur BN128 — la même courbe qu\'Ethereum et Zcash. Preuve : ~200 octets. Vérification : ~10 ms. commitment = Poseidon(bioHash, wallet, deviceSalt), nullifier = Poseidon(bioHash). Le nullificateur vient du visage, pas du téléphone : un second appareil ne permet pas à la même personne de s\'inscrire à nouveau, et perdre son téléphone ne coûte pas l\'inscription. Poseidon plutôt qu\'une multiplication, car le nullificateur du circuit précédent était inversible : n\'importe qui pouvait en retrouver le bioHash.',
  'h-sybil':'Résistance Sybil — État Actuel','h-sybil-t':'Le serveur de preuves refuse une inscription sans l’attestation signée des services de comparaison (un seul pour l’instant) — le même visage ne peut donc pas être inscrit deux fois, pas même depuis des appareils différents, ce qu’une clé d’appareil n’a jamais permis. Depuis le redémarrage du 30 septembre 2026, chaque compte du réseau est passé par ce contrôle. Limite nommée : le seuil de comparaison n’est pas calibré sur de vraies captures : la cryptographie est exacte, la biométrie en dessous est une mesure dont le taux d’erreur n’est pas chiffré. Vivacité : seule la tâche du regard est contraignante aujourd’hui ; flashs de couleur, pouls et parallaxe sont mesurés et décideront une fois calibrés.',
  'h-global':'Inclusion financière mondiale','h-global-t':'Pas besoin de compte bancaire, de carte de crédit ni d\'expérience préalable des cryptomonnaies. Juste un smartphone Android avec une caméra. Aequitas est conçu pour être accessible à chaque être humain sur Terre.',
  'h-bio-hw':'Feuille de Route de Vérification d\'Identité','h-bio-hw-t':'Aujourd’hui (bêta) : un contrôle du visage par des services de comparaison indépendants dont la majorité doit être d’accord (depuis le 3 octobre 2026, un seul fonctionne, donc 25 nouvelles inscriptions au plus sont acceptées par jour tant qu’un second ne fonctionne pas), et un serveur de preuves qui refuse les inscriptions sans leur attestation signée. Seul un extrait de 64 octets est conservé, jamais la photo ni un modèle complet. Le seuil n’est pas encore calibré sur de vraies captures : il faut environ 1 000 paires d’imposteurs avant d’annoncer le moindre chiffre. Prévu : cette calibration, une vivacité contraignante à partir des signaux déjà mesurés (flashs de couleur, pouls, parallaxe), une allocation échelonnée pour les captures incertaines et un contrôle des doublons où aucun service ne détient même l’extrait entier. À long terme, Aequitas s’appuiera sur le scan de l’iris pour garantir réellement une personne, une inscription. La manière de le mettre en œuvre de façon fiable et respectueuse de la vie privée est en cours d’étude ; le matériel et le calendrier ne sont pas encore décidés.',
  'reg-humans':'Humains inscrits','h-desc':'Chaque adresse ci-dessous est une personne inscrite créditée d’exactement 1 000 AEQ. Chaque inscription est passée par un contrôle facial contre toutes les inscriptions précédentes par des services indépendants, prouvé par une preuve ZK — sans exception depuis le redémarrage du 30 septembre 2026. Le registre est permanent, immuable et sur la chaîne.',
  'no-humans':'Aucun humain inscrit pour l\'instant.\n\nTéléchargez l\'application Android Aequitas et soyez le premier !',
  'reg-stats':'Statistiques du registre','total-humans':'Total d\'humains',
  'idx-title':'Index Aequitas — Score d\'égalité économique en temps réel',
  'idx-desc':'L\'Index Aequitas est dérivé du <strong style="color:var(--teal)">coefficient de Gini</strong> — la norme internationale pour mesurer les inégalités (Banque mondiale, OCDE, ONU). <strong style="color:var(--neon)">0 = égalité parfaite</strong>. <strong style="color:var(--red)">100 = concentration totale</strong>. Objectif : Gini sous 0,30.',
  'gini-what-title':'Qu\'est-ce que le coefficient de Gini ?',
  'gini-what-text':'Développé par Corrado Gini (1912). Mesure la distribution des richesses. Échelle : 0 (tous égaux) à 1 (une personne détient tout). Utilisé par la Banque mondiale, l\'OCDE, l\'ONU. La phase 3 (maturité) n’est atteinte qu’avec 1 million d’humains et un Gini sous 0,30.',
  'gini-calc-title':'Comment l\'Index est-il calculé ?',
  'gini-calc-text':'Tous les soldes AEQ des humains vérifiés sont collectés. La formule calcule la différence absolue moyenne entre toutes les paires de soldes possibles, normalisée par la population au carré (n²) et le solde moyen (x̄). Résultat 0–1 multiplié par 100 = Indice Aequitas. Le nœud le calcule à partir des soldes actuels ; après chaque versement quotidien du revenu de base, un instantané est enregistré pour le graphique historique.',
  'gini-why-title':'Pourquoi le Gini ?',
  'gini-why-text':'Un simple rapport entre le plus riche et le plus pauvre se contourne facilement : 10 000 portefeuilles pourraient afficher un faible écart alors que 90 % des AEQ sont entre 100 mains — le Gini le détecte, un rapport non. Il résume toute la distribution entre les humains vérifiés en un nombre que chacun peut recalculer. C’est une mesure, pas un levier de pilotage : les phases et le plafond de richesse dépendent du nombre d’humains enregistrés, et les règles de redistribution sont fixées dans le protocole. Personne ne peut modifier la mesure.',
  'curr-idx':'Index actuel','bar-0':'0 — Égalité parfaite','bar-100':'100 — Inégalité max','wcap-lbl':'Plafond de richesse :','wcap-mult':'Multiplicateur :','wcap-avg':'Part équitable :',
  'gini':'Coefficient de Gini','gini-desc':'0 = égal · 1 = inégal',
  'supply-desc':'Toujours = Humains × 1 000 AEQ',
  'phase':'Phase du protocole','phase-desc':'Avance automatiquement par nombre d\'humains',
  'humans-desc':'Enregistrements vérifiés par le visage',
  'pools-title':'Pools de redistribution',
  'pools-desc':'Les frais de transfert vont à 100 % à l’UBI. Les frais de swap sont répartis 40 % validateurs / 30 % fournisseurs de liquidité / 30 % UBI. Le prélèvement sur l’argent dormant, le prélèvement de sortie de 2 % et l’excédent au-delà du plafond vont à 100 % à l’UBI. Personne ne peut payer depuis un fonds, même avec sa clé ; seul le protocole distribue, chaque jour.',
  'vel-pool':'Pool des validateurs','vel-pool-desc':'40 % des frais de swap → chaque humain vérifié qui exploite un validateur reçoit la même part, pondérée uniquement par les minutes où son nœud était en ligne ce jour-là.',
  'liq-pool':'Pool de liquidité','liq-pool-desc':'30 % des frais de swap → fournisseurs de liquidité AEQ/tUSD, au prorata de leur part LP. Plus de liquidité = moins d’impact sur le prix pour tous.',
  'ubi-pool':'Pool UBI','ubi-pool-desc':'100 % des frais de transfert + 30 % des frais de swap + 100 % du prélèvement sur l’argent dormant, du prélèvement de sortie et de l’excédent → partagés à parts égales entre toutes les personnes vérifiées toutes les 24 heures.',
  'phases-title':'Phases du protocole',
  'phases-desc':'Le plafond pour les personnes utilise en phase 0 un multiplicateur de démarrage : max(5, min(N, 25))× la juste part (1 000 AEQ par personne). Avec 1–4 personnes : 5×. Chaque nouvelle personne ajoute 1×. À partir de 25 personnes : fixé à 25× = 25 000 AEQ pour toujours. Toutes les transitions sont déclenchées automatiquement selon le nombre de personnes. Le plafond ne vaut que pour les personnes : les entreprises n’ont pas de limite fixe et paient à la place le prélèvement sur l’argent dormant ; les autres adresses détiennent au plus 1 000 AEQ.',
  'p0':'Bootstrap · &lt;100 humains · Plafond : max(5,min(N,25))× moyen · 5×→25× · Actuellement actif',
  'p1':'Croissance · 100–10 000 humains · Plafond : 25× la part équitable = 25 000 AEQ',
  'p2':'Stabilité · 10 000–1M humains · Plafond : 25× la part équitable = 25 000 AEQ',
  'p3':'Maturité · 1 M+ de personnes et Gini sous 0,30 · Plafond : 25× la part équitable = 25 000 AEQ',
  'wealth-cap-explain':'Le plafond pour les personnes en phase 0 (démarrage) est max(5, min(N, 25))× la juste part de 1 000 AEQ, où N = personnes enregistrées. 1–4 personnes : 5×. Chaque nouvelle personne ajoute 1×. À partir de 25 : 25× = 25 000 AEQ pour toujours. Les entreprises n’ont pas de limite fixe (elles paient le prélèvement sur l’argent dormant) ; les autres adresses détiennent au plus 1 000 AEQ.',
  'demurrage-title':'Prélèvement sur l’argent dormant : une incitation à circuler',
  'demurrage-desc':'Depuis le 26 septembre 2026, l’argent qui dort paie un petit prélèvement qui dépend du type de compte. La vie quotidienne et l’épargne normale restent intactes, et le prélèvement va à 100 % au revenu de base.',
  'dem-rate-k':'Taux','dem-rate-v':'Personnes : 0,5 %/mois au-delà de 5 000 AEQ · Entreprises : 0,5 %/mois au-delà de 1,5 mois de chiffre d’affaires, 1 % au-delà de 3 mois · Autres adresses : 1 %/mois',
  'dem-grace-k':'Montants libres','dem-grace-v':'Personnes : 5 000 AEQ d’épargne · Entreprises : 1,5 mois de chiffre d’affaires, au moins 2 000 AEQ ; les six premiers mois jamais plus qu’une personne (jusqu’à 25 000 AEQ), une fois par personne et par an',
  'dem-reset-k':'Chiffre d’affaires','dem-reset-v':'Moyenne des 90 derniers jours, ou des 12 derniers mois si elle est plus élevée (activités saisonnières). Les achats comptent jusqu’à 9 000 AEQ par personne et par trimestre ; entre entreprises, seul l’excédent compte, les circuits n’apportent donc rien ; salaires, versements propres et change en AEQ ne comptent pas',
  'dem-dest-k':'L\'AEQ décroissant va vers','dem-dest-v':'Pool UBI (100%) — partagé à parts égales entre tous les humains',
  'dem-warn-k':'Transparence','dem-warn-v':'Le prélèvement mensuel attendu est affiché pour chaque adresse (/api/wirtschaft/konto) ; il est réglé une fois par jour, avant le versement du revenu de base',
  'story-title':'L\'histoire d\'Aequitas',
  'nodes-title':'Nœuds actifs — Topologie réseau actuelle',
  'nodes-desc':'Le réseau Aequitas fonctionne sur plusieurs nœuds géographiquement distribués (nombre actuel ci-dessus) participant à la production de blocs, synchronisation d\'état et service API. Nœuds supplémentaires bienvenus.',
  'run-node-title':'Exécuter votre propre nœud','run-node-desc':'Tout humain inscrit peut faire tourner un nœud Aequitas — sans mise, sans connaissances en crypto, en une commande. Le nœud conserve toute la chaîne et vérifie lui-même chaque bloc. Vous le reliez à vous par une seule confirmation dans l’app ; la clé privée de votre portefeuille ne va jamais sur le serveur. <strong style="color:var(--text)">Un humain, un validateur :</strong> un nœud dont l’opérateur n’est pas un humain inscrit est refusé. Les producteurs de blocs sont aujourd’hui admis à la main par l’opérateur, tant que chaque nœud ne recalcule pas lui-même chaque valeur d’un bloc. Ils reçoivent chaque jour une part du pool des validateurs (40 % de tous les frais de swap), pondérée uniquement par les minutes de la journée pendant lesquelles leur nœud a participé.',
  'bootstrap-title':'Connecter un nouveau nœud','bootstrap-desc':'Aucun point d\'entrée à configurer — les adresses des validateurs sont intégrées. Votre nœud s\'enregistre seul et synchronise automatiquement l\'état complet de la chaîne. Définissez PRIMARY_NODE_URL uniquement si vous voulez délibérément fixer un point d\'entrée précis.',
  'tech-title':'Spécifications techniques','mm-config':'Configuration MetaMask',
  'k-lang':'Langue','k-src':'Source','evm-yes':'Oui — JSON-RPC /rpc · Compatible MetaMask',
  'proto-label':'Protocole Aequitas V8 — Documentation technique',
  'ca-title':'Adresses des contrats',
  'ca-text':'Chaîne : Aequitas Chain (Chain ID : <span class="aeq-cid-voll">—</span>)<br>RPC : __RPC__<br><br>BioVerifier : 0xc369D27b49DE017d113Bbcb9A1884a9e745B6BE2<br>AequitasV8 : 0x20D271028f32577FCd07b4583A8e0E4eBBdB4F78',
  'ca-desc':'AequitasV8 tient le registre des personnes : chaque nullifier et chaque commitment exactement une fois, et qui est une personne inscrite. Il affiche aussi les soldes aux portefeuilles (vue ERC-20). Tout le reste — soldes, revenu de base, plafond de richesse, prélèvements, frais — est comptabilisé par la chaîne elle-même (Go L1) : un virement vers le contrat est intercepté avant l’EVM et comptabilisé là, en moins d’une seconde, sans gaz EVM, avec 0,1 % de frais.<br><br>Une inscription exige trois choses : une preuve à divulgation nulle Groth16 créée sur le téléphone, les attestations signées du contrôle facial et la signature propre de la personne (EIP-712) sur exactement cette preuve, ce réseau et un délai. Le contrat BioVerifier vérifie la preuve sur la chaîne en environ 10 ms, et la chaîne refuse tout nullifier déjà vu — sans jamais apprendre un nom, une identité ou des données biométriques.<br><br>Ce qui est nouveau ici : le registre n’a ni propriétaire, ni fonction d’administration, ni voie de mise à niveau, et le code qui l’exécute est ouvert et reproductible depuis ce dépôt. Ce qui demande encore de la confiance, c’est l’exploitation des nœuds eux-mêmes, et la manière honnête de la réduire, ce sont davantage de validateurs et de vérificateurs indépendants, pas une phrase plus forte ici.',
  'poa-title':'1. PREUVE DE VIE','poa-text':'<p>Quand les gens décèdent, leurs AEQ retournent progressivement à la communauté via le pool UBI plutôt que d\'être perdus comme dans Bitcoin.</p>',
  'poa-box':'Années 0–2 : Utilisation normale<br>Année 2 : Avertissement 1 — Gardien peut répondre<br>Année 2+60j : Avertissement 2<br>Année 2+120j : Avertissement 3<br>Année 2+180j : AEQ en séquestre personnel<br>Année 4 : Si inactif — retourne au Pool UBI',
  'guard-text':'<p>Un Gardien de confiance (autre humain vérifié) peut confirmer qu\'une personne est encore en vie, sans aucun droit de transaction.</p>',
  'guard-box':'1 Gardien par humain · doit être humain vérifié Aequitas<br>Gardien peut UNIQUEMENT appeler confirmAlive() · zéro droit financier<br>Gardien NE PEUT PAS déplacer des fonds · Max 3 protégés · Timelock 7j',
  'dem-title':'3. PRÉLÈVEMENT SUR L’ARGENT DORMANT : mécanisme anti-thésaurisation',
  'dem-box':'Personnes : 0,5 %/mois seulement sur la part au-delà de 5 000 AEQ ; la vie quotidienne et l’épargne restent intactes<br>Entreprises : jusqu’à 1,5 mois de chiffre d’affaires sans frais (au moins 2 000 AEQ), puis 0,5 %/mois, au-delà de 3 mois 1 %/mois<br>Autres adresses : 1 %/mois, au plus 250 AEQ<br>Réglé chaque jour, 100 % au revenu de base (rien n’est brûlé)',
  'dem-text':'<p>Précédent historique : l’expérience de Wörgl (Autriche, 1932) a utilisé une monnaie à démurrage et réduit le chômage de 25 % en un an. Le Chiemgauer (Allemagne, 2003) fonctionne avec succès depuis plus de 20 ans selon un mécanisme similaire.</p><p>Ces règles s’appliquent depuis le 26 septembre 2026 et restent inchangées sur le réseau redémarré le 30 septembre 2026.</p>',
  'cap-title':'4. PLAFOND DE RICHESSE','cap-box':'Plafond pour les personnes : max(5,min(N,25))× la juste part (1 000 AEQ)<br>1–4 personnes : 5× · +1× par personne · à partir de 25 : 25× pour toujours<br>Excédent redistribué aussitôt · Entreprises : pas de limite fixe, prélèvement sur l’argent dormant · Autres adresses : au plus 250 AEQ',
  'ubi-title':'5. REVENU DE BASE UNIVERSEL','ubi-box':'Sources : frais de transfert (100 %) · frais de swap (30 %) · prélèvement sur l’argent dormant · prélèvement de sortie (2 %) · excédent au-delà du plafond · séquestre d’inactivité<br><br>Chaque jour : le fonds UBI est partagé à parts égales entre toutes les personnes enregistrées. Après chaque distribution, il revient à zéro et se remplit en continu.',
  'inf-title':'6. PAS D\'INFLATION ALGORITHMIQUE','inf-box':'La SEULE règle qui crée de l’AEQ : un nouvel humain vérifié s’inscrit.<br><br>Offre totale = Humains vérifiés × 1 000 AEQ<br><br>En toute honnêteté, pendant la bêta : cette règle est appliquée par le nœud qui produit les blocs, et aujourd’hui c’est un seul nœud de l’opérateur, avec un seul service de comparaison. Les autres nœuds ne peuvent pas encore vérifier eux-mêmes qu’une inscription a passé le contrôle du visage. Tant que ce contrôle ne fait pas partie du consensus, l’opérateur pourrait créer de l’AEQ. Aucune allocation aux fondateurs.',
  'btn-download-app':'TÉLÉCHARGER AEQUITAS',
  'swap-title':'🔄 Échanger AEQ ↔ tUSD','swap-sub':'Échangez AEQ contre tUSD (dollar test) via le pool de liquidité natif. Les swaps paient 0,1 % de frais ; les transferts AEQ ordinaires paient aussi 0,1 % de frais de protocole, versés intégralement au revenu de base (pas de gas EVM).',
  'swap-priv-bar':'🔒 0,1% de frais swap · Transferts AEQ 0,1% protocole (pas de gas EVM) · tUSD monnaie test',
  'swap-your-aeq':'Votre AEQ','swap-your-tusd':'Votre tUSD',
  'swap-fee-est':'Frais de protocole (0,1%)','swap-details-hdr':'Détails de l\'échange',
  'swap-out-lbl':'Vous recevez (est.)','swap-impact-lbl':'Impact sur le prix','swap-rate-lbl':'Taux de change',
  'swap-depth-lbl':'Composition du Pool','amm-title':'x × y = k — AMM à produit constant',
  'amm-text':'Lors d\'un swap, les réserves AEQ augmentent et les réserves tUSD diminuent — produit toujours égal à k. Swaps plus grands = plus grand impact sur le prix.',
  'swap-btn-go':'🔄 ÉCHANGER',
  'swap-log-hint':'// Connecter un portefeuille pour échanger...',
  'swap-no-liquidity':'Pas encore de tUSD ?','swap-faucet-desc':'Humains inscrits peuvent réclamer du tUSD test une fois','swap-btn-faucet':'💧 RÉCLAMER tUSD TEST',
  'swap-addliq-title':'Fournir de la liquidité','swap-addliq-desc':'Soyez le premier à déposer — votre ratio fixe le prix initial.','swap-btn-addliq':'💧 AJOUTER LIQUIDITÉ',
  'swap-lp-title':'Votre position LP','swap-lp-share':'Part du Pool','swap-lp-withdrawable':'Retirable',
  'swap-lp-pct-label':'% de votre position','swap-lp-youget':'Vous recevrez','swap-btn-removeliq':'🔥 RETIRER LIQUIDITÉ',
  'swap-pool-title':'AEQ / tUSD — Statut du Pool',
  'swap-pool-aeq':'Réserve AEQ','swap-pool-tusd':'Réserve tUSD','swap-pool-price':'Prix Spot',
  'swap-fee-bps':'Frais de Swap',
  'swap-pools-addr-title':'Adresses des Pools Tokenomiques',
  'swap-validators':'Validateurs (40%)','swap-lps':'Fournisseurs de Liquidité (30%)','swap-ubi':'Pool UBI (30%)','swap-treasury':'Trésorerie (0%)',
  'ubi-hero-title':'REVENU DE BASE UNIVERSEL — POOL UBI',
  'ubi-hero-sub':'Accumulation — prochain paiement distribué à tous les humains vérifiés dans :',
  'ubi-hero-sub-empty':'Fonds vide depuis le dernier versement de 20 h. Il se remplit avec les frais de transfert, les frais de swap (30 % de 0,1 %), le prélèvement sur l’argent dormant, le prélèvement de sortie et l’excédent au-delà du plafond.',
  'ubi-time-bar-lbl':'Temps jusqu\'au versement quotidien (20 h, heure de Berlin)',
  'ubi-bal-lbl':'solde actuel du pool','ubi-hero-desc':'Divisé également · payé toutes les 24h · pool remis à zéro · solde minimum non requis',
  'ubi-how-fills':'Comment le Pool UBI se remplit',
  'ubi-src-swap':'Frais de Swap','ubi-src-swap-d':'Chaque swap AEQ↔tUSD contribue 30% de ses frais. Plus d\'échanges = remplissage plus rapide.',
  'ubi-src-dem':'Prélèvement sur l’argent dormant','ubi-src-dem-d':'Personnes au-delà de 5 000 AEQ (0,5 %/mois), entreprises au-delà de 1,5 mois de chiffre d’affaires (0,5–1 %/mois) et autres adresses (1 %/mois). Réglé chaque jour, 100 % vont au revenu de base. À partir du 26 sept. 2026.',
  'ubi-src-cap':'Dépassement du Plafond','ubi-src-cap-d':'Pour les personnes au-dessus du plafond (25× la part équitable = 25 000 AEQ ; plus bas tant que moins de 25 humains sont inscrits : 1 000 AEQ par humain, au moins 5 000), l’excédent est redistribué immédiatement. 100 % vont au revenu de base. Les entreprises n’ont pas de plafond fixe.',
  'pools4-header':'LES TROIS POOLS DE REDISTRIBUTION',
  'ubi-see-above':'voir compte à rebours ci-dessus','ubi-timer-above':'⏰ compte à rebours affiché ci-dessus',
  'usp-headline':'Pour la première fois dans l\'histoire — tout le monde commence à égalité',
  'usp-sub':'Si vous avez un smartphone Android, vous êtes éligible. Pas de banque, pas de crypto, pas d\'investissement.',
  'usp-c1-title':'Frais de 0,1 % · pas de gas EVM','usp-c1-desc':'Aucun gas ETH/MATIC pour s\'inscrire. Les transferts paient des frais de protocole de 0,1 % (en direct depuis le nœud), pas « gratuit pour toujours ».',
  'usp-c2-title':'1 000 AEQ pour chaque humain','usp-c2-desc':'Milliardaire ou agriculteur de subsistance — chacun reçoit exactement 1 000 AEQ. Ni plus, ni moins. Le même départ pour tous, inscrit dans le code.',
  'usp-c3-title':'Accessible à tous','usp-c3-desc':'Pas de compte bancaire, pas de carte de crédit, pas de pièce d\'identité, aucun matériel supplémentaire à acheter — juste la caméra déjà présente dans votre téléphone Android.',
  'usp-c4-title':'UBI quotidien pour toujours','usp-c4-desc':'Une fois inscrit, vous participez automatiquement à la distribution quotidienne du revenu de base, sans rien faire. Elle répartit ce que les frais et le plafond de patrimoine ont versé dans la caisse commune — les jours calmes, cela peut être peu ou rien.',
  'v7-intro-title':'Qu\'est-ce qu\'AequitasV8 ?',
  'v7-intro-text':'AequitasV8 a exactement deux tâches : le registre des personnes et la vue ERC-20 des soldes pour les portefeuilles. Chaque inscription porte la signature propre de la personne (EIP-712), liée à ce réseau, à cette preuve et à un délai — une signature antérieure au redémarrage du 30 septembre 2026 n’est pas valable ici. Pas de propriétaire, pas de fonction d’administration, pas de mise à niveau. Les soldes, le revenu de base et les frais sont comptabilisés par la chaîne elle-même (Go L1), les virements aussi (pas de gaz EVM, frais de 0,1 %).',
  'swap-sell-label':'Vendre','swap-receive-label':'Recevoir',
  'guard-title':'🛡 Système de Gardien','guard-my-lbl':'Mon Gardien','guard-none':'Aucun',
  'guard-set-lbl':'Définir / Changer de Gardien','guard-set-hint':'Doit être un humain enregistré sur Aequitas · Verrou temporel de 7 jours · Le gardien peut uniquement confirmer votre vitalité, pas accéder aux fonds · Max 3 protégés par gardien',
  'guard-confirm-lbl':'Confirmer en Vie (En tant que Gardien)','guard-confirm-hint':'Si votre protégé ne peut pas accéder à son portefeuille, confirmez sa vitalité pour éviter que ses fonds soient transférés en séquestre après 910 jours d\'inactivité.','guard-recover-btn':'🔓 RÉCUPÉRER DU SÉQUESTRE',
  'faq-title':'❓ FAQ','faq-q1':'Mes données biométriques sont-elles sécurisées ?','faq-a1':'Votre visage est capturé et envoyé aux services de comparaison indépendants (un seul pour l’instant) — c’est la seule façon de vérifier « une personne, un compte ». La photo et la description complète du visage sont supprimées en quelques secondes ; elles ne sont pas conservées. Ce qui est gardé, c’est un extrait de 64 octets (512 valeurs oui/non) : on ne peut pas en reconstruire le visage, mais il reconnaît une personne qui revient ; il est donc traité comme une donnée biométrique. Une limite honnête, énoncée plutôt que cachée : chaque service détient l’extrait entier. Un mode partagé, où aucun service ne le détient entier, est construit et testé, mais n’est pas encore le contrôle déterminant.',
  'faq-q1b':'L\'inscription prouve-t-elle que je suis une personne réelle et unique ?','faq-a1b':'Mieux qu’une clé d’appareil ne l’a jamais pu, et pas encore démontrable par un chiffre. Le visage est comparé par des services de comparaison indépendants dont la majorité doit être d’accord (depuis le 3 octobre 2026, un seul fonctionne, avec 25 nouvelles inscriptions au plus par jour), et le serveur de preuves refuse une inscription sans leur attestation signée — la même personne sur un second téléphone est donc repérée, ce qu’une clé d’appareil n’a jamais pu faire. Depuis le redémarrage du 30 septembre 2026, cela vaut pour chaque compte. Limite nommée : le taux d’erreur n’est pas établi, car le seuil n’est pas calibré sur de vraies captures, ce qui demande environ 1 000 paires d’imposteurs. Vivacité : aujourd’hui seule la tâche du regard est contraignante ; des signaux plus forts sont mesurés et en cours de calibration. À long terme, Aequitas s’appuiera sur le scan de l’iris pour garantir réellement une personne, une inscription. La manière de le mettre en œuvre de façon fiable et respectueuse de la vie privée est en cours d’étude ; le matériel et le calendrier ne sont pas encore décidés.',
  'faq-q2':'Puis-je m\'inscrire avec un portefeuille différent plus tard ?','faq-a2':'Pas de nouvelle inscription, mais un transfert. Une inscription appartient à un seul portefeuille : le nullifier issu de votre visage n’est utilisé qu’une fois. Si vous perdez votre portefeuille, vous transférez votre humanité vers un nouveau portefeuille dans l’application avec votre visage (« Récupérer le compte ») : immédiatement avec votre code de récupération, sinon après 14 jours pendant lesquels l’ancien portefeuille peut s’y opposer. Le solde reste sur l’ancien portefeuille et il n’y a pas de seconde aide de départ.',
  'faq-q3':'Que se passe-t-il si je perds mon téléphone ?','faq-a3':'Vos AEQ sont liés à votre clé privée, pas à votre téléphone : avec votre phrase de récupération, vous accédez à votre portefeuille depuis n’importe quel appareil. Si la phrase de récupération est perdue elle aussi, vous transférez votre humanité vers un nouveau portefeuille avec votre visage : immédiatement avec le code de récupération (l’application le propose juste après l’inscription ; un seul par portefeuille, non modifiable), sinon après 14 jours. Le solde de l’ancien portefeuille est alors perdu.',
  'path-title':'Choisissez Votre Voie','path-human-title':'Je suis un Humain','path-human-desc':'Je veux m\'inscrire, recevoir 1 000 AEQ et rejoindre le réseau de revenu de base.','path-human-steps':'1. Téléchargez l’app Android Aequitas<br>2. Faites le court contrôle facial en direct dans l’app<br>3. Connectez MetaMask<br>4. Recevez 1 000 AEQ dès que le contrôle est réussi',
  'path-node-title':'Je suis un Opérateur de Nœud','path-node-desc':'Je veux exécuter un nœud complet, participer à la production de blocs et gagner du pool de validateurs à 40%.','path-node-steps':'1. S’inscrire comme humain dans l’app (obligatoire)<br>2. Louer un petit serveur Linux<br>3. Coller une commande — elle ne demande que votre adresse de portefeuille<br>4. Confirmer la demande dans l’app (onglet Nœud)<br>5. Une fois admis comme producteur de blocs : une part quotidienne du pool des validateurs',
  'path-dev-title':'Je suis un Développeur','path-dev-desc':'Je veux construire sur Aequitas, intégrer l\'API ou contribuer au protocole.','path-dev-steps':'1. JSON-RPC compatible EVM<br>2. Chain ID: <span class="aeq-cid">—</span> · RPC: /rpc<br>3. OpenAPI: /api/* endpoints<br>4. Métriques: /metrics (Prometheus)',
  'story-flow-title':'Diagramme de Flux du Token AEQ','story-topo-title':'Topologie Réseau — État Actuel',
  'swap-price-title':'AEQ / tUSD — Prix en Direct','swap-price-desc':'Prix en temps réel dérivé des réserves du pool (x·y=k). Mis à jour toutes les 8 secondes.','swap-price-empty':'Pas encore de données de pool — ajoutez de la liquidité pour voir le graphique de prix.',
  'k-zkp':'Système ZKP','k-hash':'Système de Hachage','k-sybil-prot':'Protection Sybil',
  
  
  's-validators':'Validateurs actifs',
  'expl-heading':'Explorateur de blocs'},
pt:{
  'g-full-guide':'📘 Guia completo (GitHub, em alemão)',
  'g-need-t':'O que precisa',
  'g-ssh-t':'Passo 1 — Ligue-se ao seu servidor',
  'g-ssh-d':'Alugue um servidor com Ubuntu 22.04 ou 24.04 em qualquer fornecedor; o endereço IP e a palavra-passe chegam por e-mail. No Windows abra o “PowerShell”, no Mac o “Terminal”, escreva a linha abaixo com o IP do seu servidor e introduza a palavra-passe. Ao escrever a palavra-passe nada aparece — é normal.',
  'g-paste-t':'Passo 2 — Cole três linhas',
  'g-check-t':'Está a funcionar?',
  'g-update-t':'Atualizar',
  'g-safe-t':'Faça cópia de um ficheiro',
  'g-help-t':'Se algo correr mal',
  'ng-kopf':'Um comando · sem conhecimentos de cripto · cerca de 20 minutos, quase tudo espera',
  'ng-need-d':'<strong style="color:var(--text)">Um servidor Linux alugado (VPS)</strong> com Ubuntu 22.04 ou 24.04, um endereço IPv4 público e as portas 8080 e 4001 abertas. <strong style="color:var(--text)">Hardware mínimo, sem exceções:</strong> 4 núcleos de CPU de geração atual, 8 GB de RAM, 40 GB livres num SSD NVMe. Custa cerca de 10–15 € por mês na maioria dos fornecedores. <strong style="color:var(--text)">A aplicação Aequitas</strong> no telemóvel, com o registo feito. Mais nada: nem domínio, nem MetaMask, nem chave privada para copiar. A sua carteira, a sua lista de palavras e a sua chave privada nunca vão para o servidor, só o endereço.<br><br><strong style="color:var(--text)">Hardware fraco demais é recusado automaticamente.</strong> Isto acontece em três pontos, sem que uma pessoa decida: (1) Antes da instalação, o script verifica núcleos, memória e espaço livre e para se algo estiver abaixo do mínimo. (2) Depois de arrancar, o nó mede-se a si próprio. Precisa de pelo menos 20 000 verificações de assinatura por segundo e no máximo 5 ms por commit da base de dados; caso contrário, o script para-o. (3) No registo, a rede mede o servidor mais uma vez com o seu próprio teste de cálculo. Um servidor que falha é recusado como validador e o nó é parado. O motivo: um validador lento demais atrasa cada bloco para todos.',
  'ng-s2-d':'Copie as três linhas, cole-as na janela e prima Enter. A primeira instala o Docker, a segunda obtém o Aequitas, a terceira configura tudo. O script pede <strong style="color:var(--text)">o endereço da sua carteira</strong> na aplicação (em “Receber”, começa por 0x) e deixa-o confirmar o endereço IP do servidor. Depois mostra a lista de produtores de blocos que leu da rede. Compare-a com o campo <code style="color:var(--teal)">produzenten</code> em <code style="color:var(--teal)">aequitas.digital/api/status</code> e confirme com y. A seguir constrói e arranca o nó sozinho; da primeira vez demora cerca de 10 minutos.',
  'ng-s3-t':'Passo 3 — Confirme na app',
  'ng-s3-d':'No fim aparece na janela um número de controlo de seis dígitos. Na app abra o separador <strong style="color:var(--text)">Nó</strong>: o pedido do seu servidor aparece lá com um número. Só se for exatamente igual, toque em <strong style="color:var(--text)">Confirmar</strong>. A carteira pede até duas assinaturas — uma liga o nó a si, a outra inscreve-o no registo de validadores da cadeia. Nenhuma custa nada nem move dinheiro. A app verifica que o pedido foi gerado para a sua carteira e que o nó tem mesmo a chave que mostra — um pedido alheio ou alterado é recusado antes de assinar. O script deteta a confirmação sozinho e reinicia o nó. Nada para copiar, nada para escrever.',
  'ng-s4-t':'Passo 4 — Admissão como produtor de blocos',
  'ng-s4-d':'O seu nó funciona agora como observador completo: guarda toda a cadeia e verifica cada bloco por si. Os produtores de blocos ainda são admitidos à mão pelo operador — enquanto nem todos os nós recalcularem cada valor de um bloco, um produtor malicioso poderia criar dinheiro. Envie o endereço de assinatura do seu nó (o script mostra-o) para o grupo de Telegram indicado na página inicial. Quando essa verificação estiver completa, a admissão deixa de existir e cada pessoa registada com um nó passa a produtora automaticamente.',
  'ng-check-d':'Os dois números devem ser iguais, com poucos blocos de diferença. Para ver o registo: <code style="color:var(--teal)">docker compose logs -f node</code> — Ctrl+C só fecha a visualização, o nó continua a funcionar.',
  'ng-update-d':'Depois de reiniciar, o nó volta sozinho e recupera o que perdeu.',
  'ng-safe-d':'O ficheiro .env contém as chaves do seu nó. Copie-o para o seu próprio computador (a linha abaixo, executada lá). Se se perder, o nó recebe uma identidade nova: tem de o ligar e ser admitido de novo. Muda de servidor? Leve o .env antigo e tudo fica como estava.',
  'ng-help-d':'<strong style="color:var(--text)">“not a registered human”</strong> — registe-se primeiro na app. <strong style="color:var(--text)">“No confirmation from the app”</strong> — execute de novo <code style="color:var(--teal)">bash einrichten.sh</code> e confirme de novo na app, no separador Nó. <strong style="color:var(--text)">App: “gerado para outra carteira”</strong> — introduziu outro endereço na instalação; volte a instalar com o endereço que a app mostra. <strong style="color:var(--text)">A altura fica para trás</strong> — abra as portas 8080 e 4001 na firewall do fornecedor. Continua sem conseguir? Pergunte no grupo de Telegram — nunca envie uma chave privada nem o ficheiro .env.',
  'vg-kopf':'Um comando · uma pergunta · cerca de 20 minutos, quase tudo a transferência',
  'vg-need-d':'<strong style="color:var(--text)">Um servidor Linux alugado (VPS)</strong> com Ubuntu 22.04 ou 24.04, um endereço IPv4 público e as portas 80 e 443 abertas. <strong style="color:var(--text)">Hardware mínimo:</strong> 2 núcleos de CPU, 4 GB de RAM, 40 GB livres num SSD. O programa com os modelos faciais ocupa sozinho cerca de 5 GB. <strong style="color:var(--text)">Hardware fraco demais é recusado automaticamente:</strong> antes da instalação, o script verifica núcleos, memória e espaço e para se algo estiver abaixo do mínimo. Um serviço de comparação lento demais faria esperar cada registo. <strong style="color:var(--text)">Sem domínio próprio:</strong> o script usa o endereço https://&lt;o-seu-IP-com-hífenes&gt;.sslip.io, e o servidor obtém sozinho o certificado HTTPS. <strong style="color:var(--text)">Registado na aplicação Aequitas.</strong> No servidor fica só o endereço da sua carteira. Um verificador e um validador podem partilhar um servidor; deve então ter pelo menos 10 núcleos, 20 GB de RAM e 100 GB de SSD.',
  'vg-s2-d':'Copie as três linhas, cole-as na janela e prima Enter. O script só pede uma coisa: <strong style="color:var(--text)">o endereço da sua carteira</strong> na app (em “Receber”, começa por 0x). Gera <strong style="color:var(--text)">todas as chaves no seu próprio servidor</strong> — nunca aceite chaves de outra pessoa, nem de nós: dois verificadores com o mesmo segredo contam como um. Obtém da rede a lista de coordenadores reconhecidos, transfere o programa (cerca de 5 GB da primeira vez), inicia-o e configura o HTTPS.',
  'vg-s3-t':'Passo 3 — Aprovar a chave e candidatar-se a verificador (na app)',
  'vg-s3-d':'No fim o script mostra o endereço do seu verificador. Abra a app: <strong style="color:var(--text)">separador Nó → cartão «Verificador» → «Aprovar chave»</strong>, introduza o endereço do verificador (https://…), toque em «Obter prova» e aprove com a sua carteira. Depois abra o <strong style="color:var(--text)">registo de verificadores</strong> e toque em «Candidatar». Assim que dois terços dos verificadores concordarem, fica admitido: a partir daí o seu verificador anuncia-se sozinho na rede e é usado automaticamente. Ninguém tem de introduzir nada à mão. Se o servidor falhar, deixa de ser usado sozinho ao fim de 30 minutos.',
  'vg-check-d':'<code style="color:var(--teal)">"status":"ok"</code> e <code style="color:var(--teal)">"sketch_seed_configured":true</code> significam: está a funcionar, com a sua própria projeção. Para o registo: <code style="color:var(--teal)">docker compose logs -f verifier</code>.',
  'vg-update-d':'A versão do programa está fixada no script, para que todos os verificadores verifiquem da mesma forma; uma versão nova chega com o repositório.',
  'vg-safe-d':'O ficheiro .env contém as chaves do seu verificador. Copie-o para o seu próprio computador (a linha abaixo, executada lá). Se se perder, o seu verificador é um novo: chaves novas, nova admissão. O script arranca em <strong style="color:var(--text)">modo de teste</strong> (ALLOW_REAL_BIOMETRIC_DATA=false), como todos os verificadores hoje; o funcionamento real exige uma decisão própria e a autorização legal.',
  'vg-help-d':'<strong style="color:var(--text)">“Este servidor é fraco demais”</strong>: está abaixo do hardware mínimo indicado acima. Use um servidor maior. <strong style="color:var(--text)">“imagem não disponível”</strong>: o download foi interrompido ou o GitHub esteve inacessível por um momento. Execute de novo <code style="color:var(--teal)">bash einrichten.sh</code>. <strong style="color:var(--text)">“A porta 80 está ocupada”</strong>: já corre lá um servidor web. Use um servidor separado. <strong style="color:var(--text)">“HTTPS ainda não acessível”</strong>: abra as portas 80 e 443 na firewall do fornecedor e execute de novo <code style="color:var(--teal)">bash einrichten.sh</code>. <strong style="color:var(--text)">“lista de coordenadores ilegível”</strong>: a rede esteve inacessível por um momento. Tente mais tarde. Nunca envie a ninguém uma chave privada ou o ficheiro .env.',
  'ubi-src-exit':'Encargo de saída','ubi-src-exit-d':'2 % ao trocar AEQ por uma stablecoin. O que você mesmo depositou volta livre; as pessoas trocam ainda 3.000 AEQ por mês sem taxa. 100 % vai para o rendimento básico. A partir de 26 set. 2026.',  'ubi-src-tx':'Taxas de transferência','ubi-src-tx-d':'Cada transferência de AEQ paga 0,1 % por cima. As pessoas gastam os primeiros 1.000 AEQ do mês sem taxa; as empresas não pagam nada sobre salários. A taxa inteira vem para aqui.','pool-badge-v':'40% do swap','pool-badge-l':'30% do swap','pool-badge-u':'toda a redistribuição','pool-next':'⏰ Próximo:','treasury-retired':'A antiga tesouraria está desativada desde 24/09/2026: não recebe nada e ninguém pode pagar a partir dela. Saldo restante:','x-flow-1':'● Transferências → 100% UBI','x-flow-2':'● Dinheiro parado, saída, teto → 100% UBI','x-flow-3':'● Swap → 30% UBI','x-flow-4':'40% validadores · 30% LP',
  'x-consensus-ghostdag-knightdag':'◆ Consenso: GHOSTDAG + KNIGHTDAG',
  'x-contract-code':'Código do contrato',
  
  'x-network-consensus':'→ Rede / consenso',
  'x-node-decentralization-roadmap':'Roteiro de descentralização dos nós',
  'x-open-source-chain-logic':'Lógica da cadeia em código aberto',
  'x-phase-0-now':'Fase 0 (agora):',
  'x-phase-1-100-humans':'Fase 1 (mais de 100 pessoas):',
  'x-phase-2-10-000-humans':'Fase 2 (mais de 10.000 pessoas):',
  'x-phase-3-1m-humans-gini':'Fase 3 (mais de 1 M de pessoas e Gini &lt; 0,30):',
  'nr-intro':'Desde o reinício de 30 de setembro de 2026 um validador produz os blocos; o segundo está em pausa por agora. Só pessoas registadas podem operar nós validadores — é um requisito de segurança. Os passos abaixo são metas ligadas às fases do protocolo: o protocolo define a fase automaticamente, mas ainda não impõe um número mínimo de nós.',
  'nr-0':'Um servidor produz os blocos, com a sua própria base de dados e o seu próprio servidor de provas; o segundo está em pausa por agora. Confiança pela transparência do código. Qualquer pessoa registada pode operar um nó que verifica cada bloco por si — um comando, sem stake. Novos produtores de blocos são admitidos à mão até que cada nó recalcule cada valor por si.',
  'nr-1':'Mais operadores de nó independentes; cada um recebe uma parte do fundo de validadores (40% das taxas de troca).',
  'nr-2':'Meta: pelo menos 10 operadores de nó independentes.',
  'nr-3':'Meta: um BlockDAG totalmente descentralizado — nenhum operador sozinho pode censurar ou parar a cadeia.',
  'nr-outro':'O guia passo a passo está em Rede → Operar um nó: um comando num servidor alugado e depois confirmar uma vez na app. Os produtores de blocos ganham do fundo de validadores — quanto mais nós, mais resiliente é a rede.',
  'x-protocol-mechanisms':'Mecanismos do protocolo',
  'x-what-happens-to-aeq-when':'O que acontece aos AEQ quando alguém morre ou fica permanentemente incapacitado? No Bitcoin e na maioria das criptomoedas, uma carteira perdida significa oferta perdida para sempre — estima-se que milhões de BTC estejam inacessíveis para sempre. A Aequitas resolve isto com uma recuperação por inatividade em várias fases: se uma carteira não mostrar atividade durante muito tempo, o seu saldo regressa gradualmente à comunidade através do fundo de rendimento básico, para que a oferta realmente em circulação continue a fazer sentido.',
  'x-what-if-someone-is-hospitalized':'E se alguém for hospitalizado, preso ou ficar meses sem acesso ao aparelho? A pessoa de confiança — outro ser humano verificado — pode confirmar que a titular continua viva, impedindo que os seus AEQ passem para depósito. Essa pessoa não tem qualquer acesso financeiro: só pode chamar uma única função, que reinicia o relógio da inatividade. Em circunstância alguma pode mover, gastar ou consultar fundos.',
  'bv-desc':'Um validador garante que as <strong style="color:var(--text)">contas batem certo</strong>. Não garante aquilo em que tudo o resto assenta: que <strong style="color:var(--text)">ninguém se regista duas vezes</strong>. Sem isso, «uma pessoa, um rendimento» é apenas um slogan — o registo estaria perfeitamente correto e seria completamente inútil. Hoje essa promessa assenta em pouquíssimas máquinas, e cada uma que acrescentar torna-a mais difícil de quebrar. Os dois papéis que a sustentam — o <strong style="color:var(--text)">verificador</strong>, que decide se um rosto já está inscrito, e o <strong style="color:var(--text)">coordenador</strong>, que reúne essas decisões — são tarefas distintas. Hoje os coordenadores são operados pelo operador da rede; este guia instala um verificador com um único comando.',
  'bv-honest-d':'Esta parte está em beta e os limites são reais. A comparação conjunta consome material criptográfico de uso único, e uma entrega cobre por agora algumas dezenas de registos antes de ser preciso mais — a via confidencial prova-se primeiro em pequena escala, não em milhões. O trabalho cresce também com o número de pessoas inscritas. Publicamos estes números em vez de os arredondar: um sistema que pede o seu rosto não tem o direito de ser vago sobre o que consegue e o que ainda não.',
  'bv-honest-t':'Onde isto está hoje — sem rodeios',
  'bv-status-d':'Qualquer pessoa registada pode instalar hoje um verificador com o comando abaixo; todas as chaves são geradas no seu próprio servidor. Os novos verificadores são admitidos na verificação <strong style="color:var(--text)">pelo operador, à mão</strong> (constatação de auditoria K2, 30/09/2026): se cada chave autorregistada contasse de imediato, uma pessoa com chaves suficientes poderia formar sozinha um quórum inteiro. O operador verifica que por trás de cada verificador está uma pessoa registada e que ela opera apenas um. Até à admissão, o seu verificador corre, mas não recebe pedidos.',
  'bv-status-t':'Estado: aberto — um comando, admissão pelo operador',
  'bv-title':'Um validador não chega — e eis porquê',
  'bv-what-d':'Um rosto nunca lhe chega como imagem: a imagem é descartada após a verificação e a sua máquina guarda apenas um extrato de 64 bytes (512 valores sim/não) — suficiente para reconhecer quem regressa, insuficiente para reconstruir um rosto. Existe um modo repartido em que a sua máquina teria apenas uma parte aditiva desse extrato — sozinha indistinguível de ruído, comparada em conjunto com o seu comité para que ninguém saiba mais do que a resposta. Está construído e testado, mas <strong style="color:var(--text)">ainda não está ativo</strong>, porque o seu limiar nunca foi calibrado. Até lá, cada verificador guarda o extrato inteiro, e preferimos dizê-lo a sugerir uma proteção que ainda não está a dar.',
  'bv-what-t':'O que teria — e o que nunca veria',
  'bv-why-d':'Um registo só é aceite quando <strong style="color:var(--text)">vários verificadores diferentes</strong> o atestaram. Uma chave roubada não chega — é preciso um comité inteiro. E como <strong style="color:var(--neon)">uma pessoa só pode ter uma chave de validador</strong>, comprar um comité significa ser essas tantas pessoas. Com 100 verificadores, quem controlar 10 tem menos de uma hipótese em 1.000 de possuir um comité completo de três. Cada pessoa que adere reduz esse número. É o único ponto em que o número de participantes <em>é</em> a segurança. <strong style="color:var(--text)">Este cálculo pressupõe uma pessoa por chave de verificador.</strong> Para a produção de blocos a cadeia impõe-no; nas chaves de verificador é o operador que o verifica na admissão; a cadeia ainda não. Até lá, o número acima é um limite superior da segurança, não uma medição.',
  'bv-why-t':'Porque cada verificador adicional torna a rede mais difícil de corromper',
  'x-0-1-split-40-30':'0,1 % · repartição 40/30/30',
  'x-0-8211-100-humans-sliding':'0 &#8211; 100 pessoas. Teto de riqueza móvel 5x &#8594; 25x. Fase de alicerces.',
  'x-0-8211-2-years':'0 &#8211; 2 anos',
  'x-0-perfect-equality':'0 = igualdade perfeita',
  'x-1-000-aeq-minted':'+1.000 AEQ emitidos',
  'x-1-000-aeq-per-human':'1.000 AEQ por pessoa',
  'x-10-000-8211-1m-humans':'10.000 &#8211; 1 M de pessoas. Meta: pelo menos 10 operadores de nó independentes.',
  'x-100-8211-10-000-humans':'100 &#8211; 10.000 pessoas. Teto 25×. Meta: mais operadores de nó independentes.',
  'x-100-maximum-concentration':'100 = concentração máxima',
  'x-1m-humans-global-ubi-at':'Mais de 1 M de pessoas e Gini abaixo de 0,30 — ambos têm de se verificar. Rendimento básico mundial em larga escala.',
  
  
  
  'x-active-validators':'Validadores ativos',
  'x-add-aequitas-chain-to-metamask':'Adicione a cadeia Aequitas ao MetaMask para ver o seu saldo AEQ, enviar transações e interagir com o contrato V8 a partir do navegador ou da carteira no telemóvel.',
  'x-admin-keys-or-governance-votes':'chaves de administração ou votações de governação',
  'x-aeq-activity':'ATIVIDADE AEQ',
  'x-aeq-reserve-tusd-reserve-k':'AEQ_reserve × tUSD_reserve = k (constant)',
  'x-aequitas-blockdag-nothing-wasted':'BlockDAG da Aequitas — nada é desperdiçado',
  'x-aequitas-chain':'Aequitas Chain',
  'x-aequitas-chain-blockdag':'Cadeia Aequitas (BlockDAG)',
  'x-aequitas-implements-this-mathematically-ever':'A Aequitas implementa isto matematicamente. Cada humano verificado recebe exatamente 1.000 AEQ — bilionário ou agricultor de subsistência, sem exceções. Regras fixas — a taxa sobre dinheiro parado, o limite de riqueza e o rendimento básico diário — impedem que a desigualdade se acumule sem limite. O coeficiente de Gini é calculado a partir dos saldos atuais e qualquer pessoa o pode verificar.',
  'x-aequitas-index-g-100':'Aequitas Index = G × 100',
  'x-aequitas-now':'Aequitas Now',
  'x-aequitas-proof-of-humanity-chain':'Aequitas — cadeia de prova de humanidade',
  'x-android-apk-direct-download':'APK Android · descarga direta',
  'x-architecture':'Arquitetura',
  'x-automatic-on-chain':'automático, na cadeia',
  'x-bitcoin-gini':'Bitcoin Gini',
  'x-blockdag-directed-acyclic-graph':'BlockDAG (grafo acíclico dirigido)',
  
  'x-blockdag-proof-of-humanity':'BlockDAG + prova de humanidade',
  'x-blue-score':'«pontuação azul»',
  'x-both-blocks-are-kept-ghostdag':'Ambos os blocos ficam — o GHOSTDAG integra o concorrente e continua a contá-lo na ordem canónica.',
  'x-canonical-winner':'vencedor canónico',
  'x-comparable-to-the-usa-0':'Comparável aos EUA (~0,41) ou à França (~0,32). Dentro do intervalo da maioria das economias desenvolvidas.',
  'x-confirm-ward-is-alive':'✓ CONFIRMAR QUE A PESSOA ESTÁ VIVA',
  'x-core-technology':'Tecnologia central',
  'x-daily-ubi-returns-to-all':'o rendimento básico diário volta a todas as pessoas verificadas',
  'x-demurrage-0-5-mo':'Taxa sobre dinheiro parado (0,5–1 %/mês)',
  
  'x-diagonal-line-perfect-equality':'diagonal = igualdade perfeita',
  'x-disconnect-wallet':'⊘ DESLIGAR A CARTEIRA',
  'x-distinct-proposers-recent-blocks':'Proponentes distintos, blocos recentes',
  'x-distribution':'📈 Distribuição',
  'x-elliptic-curve':'Curva elíptica',
  'x-entire-distribution':'distribuição inteira',
  'x-evm-compatible':'Compatível com EVM',
  'x-fill-ghostdag-verdict-thin-ring':'Preenchimento = veredito GHOSTDAG · anel fino = proponente · uma coluna por altura. Passa o rato sobre um bloco para ver os detalhes.',
  'co-power-t':'O que um coordenador pode fazer — e o que não pode',
  'co-power-d':'<strong style="color:var(--text)">Não pode inventar uma pessoa</strong>. Nenhum bio_hash existe enquanto vários verificadores diferentes não o tiverem atestado, e o coordenador não detém nenhuma das suas chaves. O que pode fazer é ligar um bio_hash <strong style="color:var(--text)">existente</strong> a uma carteira — um coordenador desonesto poderia assim desviar uma atribuição para um endereço à sua escolha. É um poder real, cresce com cada coordenador acrescentado, e quem pondera confiar deve conhecer a diferença.',
  'x-ghostdag-2018-one-true-order':'GHOSTDAG (2018) — uma ordem única a partir de um grafo emaranhado',
  'x-ghostdag-knightdag':'GHOSTDAG + KnightDAG',
  'x-gini-coefficient':'Coeficiente de Gini',
  'x-gini-coefficient-0-1':'Coeficiente de Gini (0–1)',
  'x-gini-index-history':'Histórico do índice de Gini',
  'x-gini-target-scandinavian-level':'Meta Gini (nível escandinavo)',
  'x-github-open-source':'GitHub — Open Source',
  'x-go-1-24-chain-node':'Go 1.24 (chain) · Node.js (proof server)',
  'x-groth16-bn128':'Groth16 / BN128',
  'x-groth16-snarkjs-circom':'Groth16 / snarkjs / circom',
  'x-groth16-zkp-zero-knowledge':'ZKP Groth16 (conhecimento nulo)',
  'x-guardian-system-8212-human-failsafe':'Pessoa de confiança &#8212; salvaguarda humana para carteiras perdidas',
  'x-hash-wallet':'Hash / carteira',
  'x-healthier-than-most-nations-on':'Mais saudável do que a maioria dos países do mundo. Comparável à Escandinávia (~0,27) e à Alemanha (~0,31).',
  'x-higher-than-most-european-nations':'Mais alto do que na maioria dos países europeus — comparável ao Brasil (~0,53). As regras não mudam com o índice; a taxa sobre dinheiro parado e o limite de riqueza atuam continuamente.',
  'x-honest-limitation':'Limitação assumida:',
  'x-why-sybil-resistance':'Porquê resistência Sybil?','x-how-it-works':'Como funciona',
  'x-how-to-read-this-chart':'Como ler este gráfico:',
  'x-https-aequitas-digital-rpc':'https://aequitas.digital/rpc',
  'x-humans-could-register':'pessoas poderiam registar-se',
  'x-imagine-a-world-where-every':'«Imagina um mundo em que cada pessoa da Terra &#8212; independentemente de onde nasceu, que língua fala ou de quanto dinheiro os pais tinham &#8212; recebe um rendimento diário garantido apenas por ser humana. Não como caridade. Como um direito matemático, imposto por código que nenhum governo ou empresa pode contornar.»',
  'x-inactive-escrow':'Depósito por inatividade',
  'x-inactivity-timeline':'Cronologia da inatividade',
  'x-ip4-84-247-160-213':'/ip4/84.247.160.213/tcp/4001/p2p/12D3KooWFQyUpthkkVAii4ayMX4wpFGjDaGJxkNQXRBrmC2kx1gc',
  'x-bio-hash-random':'valor aleatório, emitido após a verificação facial (não derivado do rosto)',
  'x-key-protections':'Proteções essenciais:',
  'x-knightdag-2026-aequitas-s-own':'◆ KNIGHTDAG (2026) — a evolução própria da Aequitas para além de um GHOSTDAG de K fixo',
  'x-knightdag-secured':'· protegido por KnightDAG',
  'x-libp2p-bootstrap-addresses':'LIBP2P BOOTSTRAP ADDRESSES',
  'x-libp2p-go-implementation':'libp2p (Go implementation)',
  'x-like-scandinavia-0-27':'Como a Escandinávia (~0,27)',
  'x-liquidity-pool-30':'Fundo de liquidez (30 %)',
  'x-loading-blocks':'A carregar blocos…',
  'x-seite-neueste':"Mais recentes",
  'x-seite-neuer':"← Mais novos",
  'x-seite-aelter':"Mais antigos →",
  'x-seite-gehe':"Ir para altura",
  'x-pq-stempel':'Carimbo resistente à computação quântica: o produtor também assinou este bloco com ML-DSA-65 (a cada 60 blocos). Cada nó verifica-o.',
  'x-qg-titel':"Dinheiro quântico descentralizado",
  'x-qg-k-status':"Estado",
  'x-qg-k-saetze':"Conjuntos de parâmetros (ativados por ⅔ dos verificadores)",
  'x-qg-k-noten':"Cédulas registradas",
  'x-qg-k-gedeckt':"Lastro no fundo",
  'x-qg-k-topf':"Endereço do fundo (não existe chave)",
  'x-qg-hinweis':"Qualquer pessoa pode cunhar uma cédula quântica; a cadeia a registra uma única vez, com lastro em AEQ, e cada destinatário a verifica por conta própria. Um conjunto de parâmetros só é ativado por ⅔ dos verificadores quando o hardware quântico conservar as cédulas por mais tempo do que dura um pagamento — nos chips reais de hoje uma cédula vive cerca de 20 µs. Até lá, a Aequitas se protege com assinaturas pós-quânticas.",
  'x-qg-aktiv':"ativo na rede principal",
  'x-qg-ab':"ativo na rede principal a partir de",
  'x-qg-wartet':"Ainda nenhum conjunto de parâmetros habilitado – as notas só podem ser registradas depois disso",
  'x-loading-topology':'A carregar a topologia…',
  'x-loading-transactions':'A carregar transações…',
  'x-lorenz-curve':'Lorenz Curve',
  'x-lorenz-curve-aeq-distribution-across':'Curva de Lorenz — distribuição de AEQ pelas pessoas',
  
  'x-metamask-mobile-if-aeq-balance':'📱 MetaMask Mobile: se o saldo AEQ mostrar 0 após o registo, vai a Definições → Redes → apaga a cadeia Aequitas → volta a adicioná-la por este site',
  'x-metamask-mobile-if-aeq-shows':'📱 MetaMask Mobile: se o AEQ mostrar 0 depois de adicionares, apaga a rede e volta a adicioná-la com o botão acima.',
  'x-money-exists-because-people-exist':'O dinheiro existe porque as pessoas existem. Por isso, cada pessoa deveria ter uma parte igual, só por ser humana.',
  'x-money-exists-because-people-exist-2':'«O dinheiro existe porque as pessoas existem. Nada mais, nada menos.»',
  'x-most-unequal-currency-ever':'A moeda mais desigual de sempre',
  'x-multi-validator-network':'Rede com vários validadores',
  'x-n-lt-10-not-yet':'⚠ N&lt;10: ainda não significativo',
  'x-no-snapshots-yet-first-one':'Ainda sem registos — o primeiro será guardado após a próxima distribuição.',
  'x-no-stake-blockchain':'Blockchain sem aposta',
  'x-one-human-one-wallet-1':'Uma pessoa = uma carteira = 1.000 AEQ',
  'x-p2p-protocol':'Protocolo P2P',
  'x-paid-out-daily':'pago diariamente',
  'x-permanent-on-chain':'Permanente · na cadeia',
  'x-phase-roadmap-8212-the-path':'Plano por fases &#8212; o caminho para a escala mundial',
  'x-phase-transitions-are-automatic-8212':'O protocolo define a fase automaticamente — as fases 0 a 2 pelo número de pessoas, a fase 3 só com 1 M de pessoas e um Gini abaixo de 0,30. Sem votação de governança, sem chave de administrador. A fase é um estado: o teto de riqueza e a taxa sobre dinheiro parado não dependem dela, e nenhum código impõe ainda as metas de nós.',
  'x-postgresql-persistent':'PostgreSQL (persistente)',
  'x-protocol-v7':'📜 Protocol V8',
  'x-provide-aeq-tusd-liquidity-to':'Forneça liquidez AEQ / tUSD para ganhar 30 % de todas as comissões de troca, distribuídas diariamente.',
  'x-recorded-after-each-ubi-distribution':'Registado após cada distribuição do rendimento básico. Mostra como a igualdade evolui à medida que a rede cresce. Quanto mais baixo, melhor — a meta é um Gini abaixo de 0,30.',
  'x-redistribution':'REDISTRIBUIÇÃO',
  'x-run-a-node':'⚙️ Manter um nó',
  'x-run-a-verifier':'⚙️ Executar um verificador',
  'x-set-guardian':'🛡 DEFINIR PESSOA DE CONFIANÇA',
  'x-swap-fees-0-1':'Taxas de transferência e swap (0,1%)',
  'x-sybil-resistance-8212-current-state':'Resistência Sybil &#8212; o estado atual, com franqueza',
  'x-the-4-redistribution-mechanisms':'Os 3 fundos de redistribuição',
  'x-the-core-innovation':'A ideia central',
  'x-the-matching-threshold-has-not':'O limiar de correspondência ainda não foi calibrado com capturas reais',
  'x-the-vision-8212-a-global':'A visão &#8212; um protocolo mundial de rendimento básico',
  'x-the-year-is-2009-satoshi':'Estamos em 2009. Satoshi Nakamoto publica o Bitcoin. Pela primeira vez, valor pode passar entre duas pessoas sem um banco. Uma revolução verdadeira. Mas quase de imediato algo corre mal.',
  'x-this-is-not-a-0815':'Isto não é uma blockchain vulgar, com um bloco de cada vez. A Aequitas corre um BlockDAG a sério, ordenado pelo GHOSTDAG — e desde 2026 protegido pelo KnightDAG, a sua própria evolução adaptativa. É deste mecanismo que dependem, em última análise, cada saldo, cada pagamento e cada teto de riqueza, para que exista uma única história acordada.',
  
  'x-traditional-blockchain-wasted-work':'Blockchain tradicional — trabalho desperdiçado',
  'x-trusted-verified-human':'pessoa verificada e de confiança',
  'x-two-validators-produce-at-once':'Dois validadores produzem ao mesmo tempo → um ganha, o outro é descartado — trabalho perdido, e limita a velocidade a que a rede pode avançar com segurança.',
  'x-ubi-pool-20':'Fundo de rendimento básico',
  'x-validators-pool-40':'Fundo dos validadores (40 %)',
  'x-view-source-on-github':'🐙 Ver o código no GitHub',
  'x-wealth-cap-multiplier-bootstrap-slider':'Multiplicador do teto de riqueza — cursor de arranque',
  'x-wealth-cap-overflow':'Excedente do teto de riqueza',
  'x-wealth-distribution-analysis':'Análise da distribuição da riqueza',
  'x-what-happens-when-someone-is':'O que acontece se alguém for hospitalizado, preso ou morrer? Na maioria dos sistemas cripto, uma carteira perdida fica perdida para sempre. A Aequitas tem uma recuperação por inatividade em três camadas.',
  'x-what-is-a-guardian':'O que é uma pessoa de confiança?',
  'x-what-is-and-is-not':'O que é privado e o que não é:',
  'x-what-would-a-cryptocurrency-look':'«Como seria uma criptomoeda desenhada de raiz para ser justa com todo o ser humano?»',
  'x-why-a-normal-blockchain-isn':'Porque é que uma blockchain normal não chega',
  'x-worse-than-any-country-on':'Pior do que qualquer país do mundo (recorde da África do Sul: ~0,63). Aproxima-se da Bitcoin (~0,85). Com poucos humanos registados isto acontece depressa; as regras mantêm-se.',
  'x-year-2-180d':'Ano 2 +180 d',
  'x-zk-device-key-proof':'Prova ZK da chave do aparelho',
  'swap-price-flat':'Sem negócios neste período — o preço não se moveu. O gráfico funciona; o mercado é que está parado.',
  'logo-sub':'PROVA DE HUMANIDADE','phase0-badge':'Beta · verificação facial','nav-register':'Registar','foot-launched':'Reiniciada do zero em 15/11/2026','foot-phase':'Beta','foot-quote':'O dinheiro existe porque as pessoas existem. Nada mais, nada menos.',
  'nav-home':'Início','nav-why':'Porquê a Aequitas','nav-biz':'Para empresas','nav-how':'Como funciona','nav-join':'Participar','nav-trans':'Transparência','nav-explorer':'Explorador','nav-equality':'Igualdade','nav-network':'Rede','nav-exchange':'Câmbio',
  'reg-title':'🔐 Registrar como Humano Verificado',
  'reg-disclaimer':'Beta: cada registo precisa da atestação assinada de um serviço de comparação independente — um segundo telemóvel não dá ao mesmo rosto uma segunda conta. Desde 3 de outubro de 2026 funciona apenas um serviço de comparação (o segundo servidor foi desligado); até voltar a funcionar um segundo, são aceites no máximo 25 novos registos por dia. Desde o reinício de 30 de setembro de 2026 isto vale para cada conta da rede. O que ainda não é verdade: as taxas de erro não estão calibradas (para isso são precisos ~1.000 pares de impostores). Vivacidade: hoje só a tarefa do olhar é vinculativa; flashes de cor, pulso e paralaxe são medidos mas ainda não decidem. Leia «uma pessoa, uma conta» como «verificado, com limites declarados» — não como «impossível de contornar». A longo prazo, a Aequitas vai apoiar-se no scan da íris para garantir de facto uma pessoa, um registo. Como implementá-lo de forma fiável e respeitadora da privacidade está a ser trabalhado agora; o hardware e o calendário ainda não estão decididos.',
  'reg-disc-sum':'Aviso beta: o que já se verifica e o que ainda não (abrir)',
  'beta-why':'<strong>Para que serve a beta:</strong> testa se uma pessoa pode ser reconhecida de novo sem que ninguém guarde a sua imagem nem um modelo facial completo. A foto e a descrição facial completa são apagadas em poucos segundos; cada serviço de comparação guarda apenas um extrato de 64 bytes (512 valores sim/não), a partir do qual o rosto não pode ser reconstruído, mas que reconhece um segundo registo da mesma pessoa. É a base para o scan da íris, que deverá funcionar com o mesmo princípio. <strong>Situação atual:</strong> cada serviço ainda guarda o extrato inteiro; reparti-lo para que nenhum serviço o tenha inteiro está construído e testado, mas ainda não ativo, e as taxas de erro ainda não estão calibradas.',
  'reg-sub':'Junte-se à rede Aequitas e receba a sua atribuição inicial de 1.000 AEQ. O registo é único e permanente. Está em beta: verificado, com limites declarados — veja o aviso beta abaixo.',
  'app-title':'REGISTRO VIA APLICATIVO ANDROID',
  'app-text':'O registo só é feito na app Android: uma curta captura do rosto, verificada por um serviço de comparação independente (por agora um; normalmente pelo menos dois). Depois, <strong style="color:var(--gold)">1.000 AEQ são creditados automaticamente</strong>. O que é guardado e o que não é: passo 1 e o aviso beta abaixo.',
  's1t':'Conectar','s1d':'A app grava o seu rosto e uma curta sequência de vivacidade (pestanejar, um olhar para um lado ao acaso, flashes de cor) e envia-os aos serviços de comparação (por agora um, ver o aviso beta). Eles comparam o rosto com todas as pessoas registadas com rosto. A foto é descartada em segundos; só fica um extrato de 64 bytes.',
  's2t':'Provar','s2d':'Uma prova ZK Groth16 liga o seu bio_hash a um compromisso (Poseidon de bio_hash, carteira e um sal) sem o revelar. O servidor de provas só a emite com a ligação da carteira e a atestação assinada dos serviços de comparação (por agora um), e o nullifier só pode ser gasto uma vez — o mesmo rosto não conta duas vezes.',
  's3t':'Receber','s3d':'Registo confirmado no BlockDAG Aequitas em 1 segundo · 1.000 AEQ creditados instantaneamente · a sua identidade fica permanentemente registada como humano verificado',
  'priv-bar':'🔒 Beta · Verificação facial por um serviço de comparação independente (por agora um) · Atestação assinada obrigatória · ZKP Groth16 · Só fica um extrato de 64 bytes',
  'conn-wallet':'CARTEIRA CONECTADA','proof-recv':'⚡ PROVA ZK RECEBIDA','proof-hint':'Conectar carteira para registrar',
  'btn-conn':'🦊 CONECTAR METAMASK','btn-reg':'🔐 REGISTRAR ON-CHAIN','reg-apk-note':'O registo requer a app com verificação facial (app.apk deste site; use a versão atual para que uma recusa mostre o seu código de reclamação).',
  'btn-wc':'🔗 CONECTAR WALLETCONNECT',
  'reg-log-hint':'// A app regista-o sozinha. Os botões acima só são precisos se chegou aqui através de uma ligação com uma prova já gerada.',
  'reg-details':'Detalhes do Registro','k-network':'Rede','k-chainid':'ID da Cadeia','k-grant':'Concessão UBI',
  'k-fee':'Taxa de Gás','free':'0,1% taxa de protocolo — sem gas EVM','k-limit':'Registros','k-limit-v':'Uma vez por pessoa · permanente · imutável',
  'k-bio':'Rosto','never-stored':'Fotos descartadas em segundos — cada serviço de comparação guarda apenas um extrato de 64 bytes',
  'k-proof':'Sistema de Prova','k-conf':'Confirmação','k-conf-v':'Em 1 segundo (1 bloco)',
  'k-sybil':'Proteção Sybil','k-sybil-v':'Uma identidade por pessoa · ligada ao rosto, limiar ainda não calibrado',
  's-height':'Altura do Bloco',
  's-humans':'Humanos Verificados',
  's-supply':'Oferta Total',
  's-uptime':'Disponibilidade',
  'k-chain':'Nome da Cadeia','k-symbol':'Símbolo','k-btime':'Tempo de Bloco',
  'k-cons':'Consenso','k-storage':'Armazenamento','k-dec':'Decimais',
  'btn-add-mm':'+ ADICIONAR REDE AEQUITAS',
  'humans-title':'Humanos Verificados na Aequitas Chain',
  'h-what':'O que é um Humano Verificado?','h-what-t':'Um Humano Verificado é um endereço de carteira para o qual está provado que pertence a alguém cujo rosto ainda não está registado. Serviços de comparação independentes têm de concordar por quórum, e à cadeia chega apenas uma prova ZK Groth16 — nenhuma imagem e nenhum modelo. <strong style="color:var(--gold)">Até 23-08-2026 isto verificava um dispositivo e não uma pessoa; já não é assim.</strong>',
  'h-zkp':'Sistema de Prova ZK','h-zkp-t':'A Aequitas usa Groth16 em BN128 — a mesma curva do Ethereum e do Zcash. Prova: ~200 bytes. Verificação: ~10 ms. commitment = Poseidon(bioHash, wallet, deviceSalt), nullifier = Poseidon(bioHash). O nulificador vem do rosto, não do telemóvel: um segundo dispositivo não permite que a mesma pessoa se registe de novo, e perder o telemóvel não custa o registo. Usa-se Poseidon em vez de uma multiplicação porque o nulificador do circuito anterior era invertível — qualquer pessoa podia recuperar dele o bioHash.',
  'h-sybil':'Resistência Sybil — Estado Atual','h-sybil-t':'O servidor de provas recusa um registo sem a atestação assinada dos serviços de comparação (por agora um) — assim o mesmo rosto não pode ser registado duas vezes, nem a partir de dispositivos diferentes, algo que uma chave de dispositivo nunca conseguiu. Desde o reinício de 30 de setembro de 2026 todas as contas da rede passaram por esta verificação. Limite nomeado: o limiar de comparação não está calibrado com capturas reais: a criptografia é exata, a biometria por baixo é uma medição cuja taxa de erro não foi quantificada. Prova de vida: hoje só a tarefa do olhar é vinculativa; flashes de cor, pulso e paralaxe são medidos e decidirão quando estiverem calibrados.',
  'h-global':'Inclusão Financeira Global','h-global-t':'Sem conta bancária, sem cartão de crédito, sem experiência prévia em criptomoedas. Basta um smartphone Android com câmara. A Aequitas foi concebida para ser acessível a todos os seres humanos do planeta.',
  'h-bio-hw':'Roteiro de Verificação de Identidade','h-bio-hw-t':'Hoje (beta): uma verificação facial por serviços de comparação independentes cuja maioria tem de concordar (desde 3 de outubro de 2026 funciona apenas um, por isso são aceites no máximo 25 novos registos por dia até funcionar um segundo), e um servidor de provas que recusa registos sem a sua atestação assinada. Só é guardado um extrato de 64 bytes, nunca a foto nem um modelo completo. O limiar ainda não foi calibrado com capturas reais — são precisos cerca de 1.000 pares de impostores antes de indicar qualquer número. Previsto: essa calibração, uma vivacidade vinculativa a partir dos sinais já medidos (flashes de cor, pulso, paralaxe), uma atribuição escalonada para capturas duvidosas e uma verificação de duplicados em que nenhum serviço guarde sequer o extrato inteiro. A longo prazo, a Aequitas vai apoiar-se no scan da íris para garantir de facto uma pessoa, um registo. Como implementá-lo de forma fiável e respeitadora da privacidade está a ser trabalhado agora; o hardware e o calendário ainda não estão decididos.',
  'reg-humans':'Humanos Registrados','h-desc':'Cada endereço abaixo é uma pessoa registada a quem foram creditados exatamente 1.000 AEQ. Cada registo passou por uma verificação facial contra todos os registos anteriores por serviços independentes, comprovada com uma prova ZK — desde o reinício de 30 de setembro de 2026 sem exceção. O registo é permanente, imutável e está na cadeia.',
  'no-humans':'Nenhum humano registrado ainda.\n\nBaixe o App Android Aequitas e seja o primeiro humano na cadeia!',
  'reg-stats':'Estatísticas do Registro','total-humans':'Total de Humanos',
  'idx-title':'Índice Aequitas — Pontuação de Igualdade Econômica em Tempo Real',
  'idx-desc':'O Índice Aequitas é derivado do <strong style="color:var(--teal)">coeficiente de Gini</strong> (Banco Mundial, OCDE, ONU). <strong style="color:var(--neon)">0 = igualdade perfeita</strong>. <strong style="color:var(--red)">100 = concentração total</strong>. Meta: Gini abaixo de 0,30.',
  'gini-what-title':'O que é o Coeficiente de Gini?',
  'gini-what-text':'Desenvolvido por Corrado Gini (1912). Mede a distribuição de riqueza. Escala: 0 (todos iguais) a 1 (uma pessoa detém tudo). Banco Mundial, OCDE, ONU. A fase 3 (maturidade) só é atingida com 1 M de pessoas e um Gini abaixo de 0,30.',
  'gini-calc-title':'Como o Índice é calculado?',
  'gini-calc-text':'São recolhidos todos os saldos de AEQ dos humanos verificados. A fórmula calcula a diferença absoluta média entre todos os pares possíveis de saldos, normalizada pela população ao quadrado (n²) e pelo saldo médio (x̄). Resultado 0–1 multiplicado por 100 = Índice Aequitas. O nó calcula-o a partir dos saldos atuais; após cada pagamento diário do rendimento básico é guardado um registo para o gráfico histórico.',
  'gini-why-title':'Por que Gini?',
  'gini-why-text':'Uma simples razão entre o mais rico e o mais pobre é fácil de contornar: 10.000 carteiras podem mostrar pouca dispersão enquanto 90 % dos AEQ estão em 100 mãos — o Gini deteta isso, uma razão não. Resume toda a distribuição entre os humanos verificados num número que qualquer pessoa pode recalcular. É uma medição, não uma alavanca de controlo: as fases e o limite de riqueza seguem o número de humanos registados, e as regras de redistribuição estão fixadas no protocolo. Ninguém pode alterar a leitura.',
  'curr-idx':'Índice Atual','bar-0':'0 — Igualdade Perfeita','bar-100':'100 — Desigualdade Máx.','wcap-lbl':'Teto de Riqueza Atual:','wcap-mult':'Multiplicador:','wcap-avg':'Parte justa:',
  'gini':'Coeficiente de Gini','gini-desc':'0 = igual · 1 = desigual',
  'supply-desc':'Sempre = Humanos × 1.000 AEQ',
  'phase':'Fase do Protocolo','phase-desc':'Avança automaticamente pelo número de humanos',
  'humans-desc':'Registos verificados pelo rosto',
  'pools-title':'Pools de Redistribuição',
  'pools-desc':'As taxas de transferência vão 100% para a UBI. As taxas de swap são divididas 40% validadores / 30% provedores de liquidez / 30% UBI. O encargo sobre dinheiro parado, o encargo de saída de 2% e o excedente acima do teto vão 100% para a UBI. Ninguém pode pagar a partir de um fundo, nem mesmo com sua chave; só o protocolo distribui, diariamente.',
  'vel-pool':'Pool de Validadores','vel-pool-desc':'40% das taxas de swap → cada humano verificado que opera um validador recebe a mesma parte, ponderada apenas pelos minutos em que seu nó esteve online naquele dia.',
  'liq-pool':'Pool de Liquidez','liq-pool-desc':'30% das taxas de swap → provedores de liquidez AEQ/tUSD, proporcional à sua participação LP. Mais liquidez = menor impacto no preço para todos.',
  'ubi-pool':'Pool UBI','ubi-pool-desc':'100% das taxas de transferência + 30% das taxas de swap + 100% do encargo sobre dinheiro parado, do encargo de saída e do excedente → divididos igualmente entre todas as pessoas verificadas a cada 24 horas.',
  'phases-title':'Fases do Protocolo',
  'phases-desc':'O teto para pessoas usa na Fase 0 um multiplicador inicial: max(5, min(N, 25))× a parte justa (1.000 AEQ por pessoa). Com 1–4 pessoas: 5×. Cada nova pessoa acrescenta 1×. A partir de 25 pessoas: fixo em 25× = 25.000 AEQ para sempre. Todas as transições ocorrem automaticamente pelo número de pessoas. O teto vale só para pessoas: empresas não têm limite fixo e pagam em vez disso o encargo sobre dinheiro parado; outros endereços mantêm no máximo 1.000 AEQ.',
  'p0':'Bootstrap · &lt;100 humanos · Teto: max(5,min(N,25))× médio · 5×→25× · Ativo agora',
  'p1':'Crescimento · 100–10.000 humanos · Teto: 25× a parte justa = 25.000 AEQ',
  'p2':'Estabilidade · 10.000–1M humanos · Teto: 25× a parte justa = 25.000 AEQ',
  'p3':'Maturidade · mais de 1 M de pessoas e Gini abaixo de 0,30 · Teto: 25× a parte justa = 25.000 AEQ',
  'wealth-cap-explain':'O teto para pessoas na Fase 0 (início) é max(5, min(N, 25))× a parte justa de 1.000 AEQ, com N = pessoas registradas. 1–4 pessoas: 5×. Cada nova pessoa acrescenta 1×. A partir de 25: 25× = 25.000 AEQ para sempre. Empresas não têm limite fixo (pagam o encargo sobre dinheiro parado); outros endereços mantêm no máximo 1.000 AEQ.',
  'demurrage-title':'Encargo sobre dinheiro parado: um incentivo à circulação',
  'demurrage-desc':'Desde 26 de setembro de 2026, o dinheiro parado paga uma pequena taxa que depende do tipo de conta. A vida diária e a poupança normal não são afetadas, e a taxa vai 100 % para o rendimento básico.',
  'dem-rate-k':'Taxas','dem-rate-v':'Pessoas: 0,5 %/mês acima de 5.000 AEQ · Empresas: 0,5 %/mês acima de 1,5 mês de faturação, 1 % acima de 3 meses · Outros endereços: 1 %/mês',
  'dem-grace-k':'Valores livres','dem-grace-v':'Pessoas: 5.000 AEQ de poupança · Empresas: 1,5 mês de faturação, no mínimo 2.000 AEQ; nos primeiros seis meses nunca mais do que uma pessoa (até 25.000 AEQ), uma vez por pessoa por ano',
  'dem-reset-k':'Faturação','dem-reset-v':'Média dos últimos 90 dias, ou dos últimos 12 meses se for maior (negócios sazonais). As compras contam até 9.000 AEQ por pessoa e trimestre; entre empresas só conta o excedente, por isso os círculos não somam nada; salários, entradas próprias e câmbio para AEQ não contam',
  'dem-dest-k':'AEQ decaído vai para','dem-dest-v':'Pool de UBI (100%) — dividido igualmente entre todas as pessoas',
  'dem-warn-k':'Transparência','dem-warn-v':'O encargo mensal esperado é mostrado para cada endereço (/api/wirtschaft/konto); é liquidado uma vez por dia, antes do pagamento da renda básica',
  'story-title':'A História da Aequitas',
  'nodes-title':'Nodes Ativos — Topologia de Rede Atual',
  'nodes-desc':'A rede Aequitas opera atualmente em múltiplos nodes distribuídos geograficamente (número atual acima), participando da produção de blocos, sincronização e API. Nodes adicionais são bem-vindos.',
  'run-node-title':'Execute seu Próprio Node','run-node-desc':'Qualquer pessoa registada pode operar um nó Aequitas — sem stake, sem conhecimentos de cripto, com um único comando. O nó guarda toda a cadeia e verifica cada bloco por si. Liga-o a si com uma confirmação na app; a chave privada da sua carteira nunca vai para o servidor. <strong style="color:var(--text)">Uma pessoa, um validador:</strong> um nó cujo operador não seja uma pessoa registada é recusado. Hoje os produtores de blocos são admitidos à mão pelo operador, até que cada nó recalcule por si cada valor de um bloco. Recebem diariamente uma parte do fundo de validadores (40% de todas as taxas de swap), ponderada apenas pelos minutos do dia em que o seu nó participou.',
  'bootstrap-title':'Conectar um Novo Node','bootstrap-desc':'Não há ponto de entrada a configurar — os endereços dos validadores estão integrados. O seu node regista-se sozinho e sincroniza automaticamente o estado completo da cadeia. Defina PRIMARY_NODE_URL apenas se quiser fixar deliberadamente um ponto de entrada específico.',
  'tech-title':'Especificações Técnicas','mm-config':'Configuração MetaMask',
  'k-lang':'Idioma','k-src':'Fonte','evm-yes':'Sim — JSON-RPC /rpc · Compatível MetaMask',
  'proto-label':'Protocolo Aequitas V8 — Documentação Técnica',
  'ca-title':'Endereços dos Contratos',
  'ca-text':'Cadeia: Aequitas Chain (Chain ID: <span class="aeq-cid-voll">—</span>)<br>RPC: __RPC__<br><br>BioVerifier: 0xc369D27b49DE017d113Bbcb9A1884a9e745B6BE2<br>AequitasV8: 0x20D271028f32577FCd07b4583A8e0E4eBBdB4F78',
  'ca-desc':'O AequitasV8 mantém o registo das pessoas: cada nullifier e cada commitment exatamente uma vez, e quem é uma pessoa registada. Além disso, mostra os saldos às carteiras (vista ERC-20). Tudo o resto — saldos, rendimento básico, limite de riqueza, taxas sobre dinheiro parado, comissões — é contabilizado pela própria cadeia (Go L1): uma transferência para o contrato é intercetada antes da EVM e contabilizada ali, em menos de um segundo, sem gás EVM, com taxa de 0,1 %.<br><br>Um registo precisa de três coisas: uma prova de conhecimento zero Groth16 criada no telemóvel, as atestações assinadas da verificação facial e a assinatura da própria pessoa (EIP-712) sobre exatamente esta prova, esta rede e um prazo. O contrato BioVerifier verifica a prova na cadeia em cerca de 10 ms, e a cadeia recusa qualquer nullifier que já conheça — sem nunca saber um nome, uma identidade ou dados biométricos.<br><br>O que é novo aqui: o registo não tem dono, nem função de administração, nem caminho de atualização, e o código que o executa é aberto e reproduzível a partir deste repositório. O que ainda exige confiança é o funcionamento dos próprios nós, e a forma honesta de o reduzir são mais validadores e verificadores independentes, não uma frase mais forte aqui.',
  'poa-title':'1. PROVA DE VIDA','poa-text':'<p>AEQ de pessoas falecidas retorna gradualmente à comunidade via pool UBI, em vez de ser perdido para sempre como no Bitcoin.</p>',
  'poa-box':'Anos 0–2: Uso normal<br>Ano 2: Aviso 1 — Guardião pode responder<br>Ano 2+60d: Aviso 2<br>Ano 2+120d: Aviso 3<br>Ano 2+180d: AEQ em custódia pessoal<br>Ano 4: Se inativo — retorna ao Pool UBI',
  'guard-text':'<p>Um Guardião de confiança (outro humano verificado) pode confirmar que alguém está vivo, sem nenhum direito de transação.</p>',
  'guard-box':'1 Guardião por humano · deve ser humano verificado Aequitas<br>Guardião pode APENAS chamar confirmAlive() · zero direitos financeiros<br>Guardião NÃO PODE mover fundos · Máx. 3 protegidos · Timelock 7d',
  'dem-title':'3. ENCARGO SOBRE DINHEIRO PARADO: mecanismo contra o acúmulo',
  'dem-box':'Pessoas: 0,5 %/mês só sobre a parte acima de 5.000 AEQ; o dia a dia e a poupança ficam intactos<br>Empresas: até 1,5 mês de faturação livre (mínimo 2.000 AEQ), depois 0,5 %/mês, acima de 3 meses 1 %/mês<br>Outros endereços: 1 %/mês, no máximo 250 AEQ<br>Liquidado diariamente, 100 % para a renda básica (não é queimado)',
  'dem-text':'<p>Precedente histórico: o experimento de Wörgl (Áustria, 1932) usou uma moeda com demurrage e reduziu o desemprego em 25% em um ano. O Chiemgauer (Alemanha, 2003) funciona com sucesso há mais de 20 anos com um mecanismo semelhante.</p><p>Estas regras vigoram desde 26 de setembro de 2026 e aplicam-se sem alterações na rede reiniciada a 30 de setembro de 2026.</p>',
  'cap-title':'4. TETO DE RIQUEZA','cap-box':'Teto para pessoas: max(5,min(N,25))× a parte justa (1.000 AEQ)<br>1–4 pessoas: 5× · +1× por pessoa · a partir de 25: 25× para sempre<br>Excedente redistribuído na hora · Empresas: sem limite fixo, encargo sobre dinheiro parado · Outros endereços: no máximo 250 AEQ',
  'ubi-title':'5. RENDA BÁSICA UNIVERSAL','ubi-box':'Fontes: taxas de transferência (100%) · taxas de swap (30%) · encargo sobre dinheiro parado · encargo de saída (2%) · excedente acima do teto · custódia por inatividade<br><br>Diariamente: o fundo UBI é dividido igualmente entre todas as pessoas registradas. Após cada distribuição ele volta a zero e se enche continuamente.',
  'inf-title':'6. SEM INFLAÇÃO ALGORÍTMICA','inf-box':'A ÚNICA regra que cria AEQ novo: um novo humano verificado se registra.<br><br>Oferta Total = Humanos Verificados × 1.000 AEQ<br><br>Com honestidade, durante a beta: esta regra é aplicada pelo nó que produz os blocos, e hoje é um único nó do operador, com um único serviço de comparação. Os outros nós ainda não conseguem verificar sozinhos que um registro passou pela verificação facial. Até essa verificação fazer parte do consenso, o operador poderia criar AEQ. Não houve alocação para fundadores.',
  'btn-download-app':'BAIXAR AEQUITAS',
  'swap-title':'🔄 Trocar AEQ ↔ tUSD','swap-sub':'Troque AEQ por tUSD (dólar de teste) via pool de liquidez nativo. Swaps pagam taxa de 0,1%; transferências AEQ comuns também pagam 0,1% de taxa de protocolo, destinada integralmente à renda básica (sem gas EVM).',
  'swap-priv-bar':'🔒 0,1% taxa de swap · Transferências AEQ 0,1% protocolo (sem gas EVM) · tUSD moeda de teste',
  'swap-your-aeq':'Seu AEQ','swap-your-tusd':'Seu tUSD',
  'swap-fee-est':'Taxa de protocolo (0,1%)','swap-details-hdr':'Detalhes da Troca',
  'swap-out-lbl':'Você recebe (est.)','swap-impact-lbl':'Impacto no preço','swap-rate-lbl':'Taxa de câmbio',
  'swap-depth-lbl':'Composição do Pool','amm-title':'x × y = k — AMM de Produto Constante',
  'amm-text':'No swap, reservas AEQ aumentam e reservas tUSD diminuem — produto sempre igual a k. Swaps maiores causam maior impacto no preço.',
  'swap-btn-go':'🔄 TROCAR',
  'swap-log-hint':'// Conectar carteira para trocar...',
  'swap-no-liquidity':'Ainda sem tUSD?','swap-faucet-desc':'Humanos registrados podem reivindicar tUSD de teste uma vez','swap-btn-faucet':'💧 REIVINDICAR tUSD TESTE',
  'swap-addliq-title':'Fornecer Liquidez','swap-addliq-desc':'Seja o primeiro a depositar — sua proporção define o preço inicial.','swap-btn-addliq':'💧 ADICIONAR LIQUIDEZ',
  'swap-lp-title':'Sua Posição LP','swap-lp-share':'Cota do Pool','swap-lp-withdrawable':'Retirável',
  'swap-lp-pct-label':'% da sua posição','swap-lp-youget':'Você receberá','swap-btn-removeliq':'🔥 REMOVER LIQUIDEZ',
  'swap-pool-title':'AEQ / tUSD — Status do Pool',
  'swap-pool-aeq':'Reserva AEQ','swap-pool-tusd':'Reserva tUSD','swap-pool-price':'Preço Spot',
  'swap-fee-bps':'Taxa de Swap',
  'swap-pools-addr-title':'Endereços dos Pools Tokenômicos',
  'swap-validators':'Validadores (40%)','swap-lps':'Provedores de Liquidez (30%)','swap-ubi':'Pool UBI (30%)','swap-treasury':'Tesouro (0%)',
  'ubi-hero-title':'RENDA BÁSICA UNIVERSAL — POOL UBI',
  'ubi-hero-sub':'Acumulando — próximo pagamento distribuído a todos os humanos verificados em:',
  'ubi-hero-sub-empty':'Fundo vazio desde o último pagamento das 20:00. Ele se enche com taxas de transferência, taxas de swap (30% de 0,1%), o encargo sobre dinheiro parado, o encargo de saída e o excedente acima do teto.',
  'ubi-time-bar-lbl':'Tempo até ao pagamento diário (20:00, hora de Berlim)',
  'ubi-bal-lbl':'saldo atual do pool','ubi-hero-desc':'Dividido igualmente · pago a cada 24h · pool zerado · saldo mínimo não necessário',
  'ubi-how-fills':'Como o Pool UBI se enche',
  'ubi-src-swap':'Taxas de Swap','ubi-src-swap-d':'Cada swap AEQ↔tUSD contribui 30% de suas taxas. Mais trading = enchimento mais rápido.',
  'ubi-src-dem':'Encargo sobre dinheiro parado','ubi-src-dem-d':'Pessoas acima de 5.000 AEQ (0,5 %/mês), empresas acima de 1,5 mês de faturação (0,5–1 %/mês) e outros endereços (1 %/mês). Liquidado diariamente, 100 % vai para a renda básica. A partir de 26 set. 2026.',
  'ubi-src-cap':'Excesso do Teto','ubi-src-cap-d':'Às pessoas acima do limite (25× a parte justa = 25.000 AEQ; mais baixo enquanto houver menos de 25 humanos registados: 1.000 AEQ por humano, pelo menos 5.000) o excedente é redistribuído de imediato. 100 % vai para o rendimento básico. As empresas não têm limite fixo.',
  'pools4-header':'OS TRÊS POOLS DE REDISTRIBUIÇÃO',
  'ubi-see-above':'ver contagem regressiva acima','ubi-timer-above':'⏰ contagem regressiva exibida acima',
  'usp-headline':'Pela primeira vez na história — todos começam em igualdade',
  'usp-sub':'Com um smartphone Android você é elegível. Sem banco, sem crypto, sem investimento.',
  'usp-c1-title':'Taxa de 0,1% · sem gás EVM','usp-c1-desc':'Registar-se não custa gás ETH/MATIC. As transferências pagam uma taxa de protocolo de 0,1% (em direto do nó), não «grátis para sempre».',
  'usp-c2-title':'1.000 AEQ para cada humano','usp-c2-desc':'Bilionário ou agricultor de subsistência — cada um recebe exatamente 1.000 AEQ. Nem mais, nem menos. O mesmo começo para todos, fixado no código.',
  'usp-c3-title':'Acessível a todos','usp-c3-desc':'Sem conta bancária, sem cartão de crédito, sem documento de identidade, sem hardware adicional — apenas a câmara que o seu telemóvel Android já tem.',
  'usp-c4-title':'UBI diário para sempre','usp-c4-desc':'Após o registo, participa automaticamente na ronda diária do rendimento básico, sem nenhuma ação. Reparte-se o que as taxas e o limite de património puseram no fundo comum — em dias calmos pode ser pouco ou nada.',
  'v7-intro-title':'O que é AequitasV8?',
  'v7-intro-text':'O AequitasV8 tem exatamente duas tarefas: o registo das pessoas e a vista ERC-20 dos saldos para as carteiras. Cada registo leva a assinatura da própria pessoa (EIP-712), ligada a esta rede, a esta prova e a um prazo — uma assinatura anterior ao reinício de 30 de setembro de 2026 não vale aqui. Sem dono, sem função de administração, sem atualização. Saldos, rendimento básico e taxas são contabilizados pela própria cadeia (Go L1), as transferências também (sem gás EVM, taxa de 0,1 %).',
  'swap-sell-label':'Vender','swap-receive-label':'Receber',
  'guard-title':'🛡 Sistema Guardian','guard-my-lbl':'Meu Guardian','guard-none':'Nenhum',
  'guard-set-lbl':'Definir / Alterar Guardian','guard-set-hint':'Deve ser um humano registado na Aequitas · Bloqueio temporal de 7 dias · O Guardian só pode confirmar a sua vitalidade, não aceder a fundos · Máx. 3 protegidos por Guardian',
  'guard-confirm-lbl':'Confirmar Vivo (Como Guardian)','guard-confirm-hint':'Se o seu protegido não conseguir aceder à sua carteira, confirme a sua vitalidade para evitar que os fundos sejam transferidos para custódia após 910 dias de inatividade.','guard-recover-btn':'🔓 RECUPERAR DA CUSTÓDIA',
  'faq-title':'❓ Perguntas Frequentes','faq-q1':'Os meus dados biométricos estão seguros?','faq-a1':'O seu rosto é captado e enviado aos serviços de comparação independentes (por agora um) — é a única forma de verificar «uma pessoa, uma conta». A foto e a descrição completa do rosto são descartadas em segundos; não são guardadas. Fica um extrato de 64 bytes (512 valores sim/não): o rosto não pode ser reconstruído a partir dele, mas reconhece uma pessoa que volta, por isso é tratado como dado biométrico. Um limite honesto, dito e não escondido: cada serviço guarda o extrato inteiro. Um modo dividido, em que nenhum serviço o tem inteiro, está construído e testado, mas ainda não é a verificação vinculativa.',
  'faq-q1b':'O registo prova que sou uma pessoa real e única?','faq-a1b':'Melhor do que uma chave do dispositivo alguma vez conseguiu, e ainda não demonstrável como número. O rosto é comparado por serviços de comparação independentes cuja maioria tem de concordar (desde 3 de outubro de 2026 funciona apenas um, com no máximo 25 novos registos por dia), e o servidor de provas recusa um registo sem a sua atestação assinada — assim a mesma pessoa num segundo telemóvel é apanhada, o que uma chave do dispositivo nunca conseguiu. Desde o reinício de 30 de setembro de 2026 isto vale para cada conta. Limite declarado: a taxa de erro não está estabelecida, porque o limiar não foi calibrado com capturas reais, o que exige cerca de 1.000 pares de impostores. Vivacidade: hoje só a tarefa do olhar é vinculativa; sinais mais fortes estão a ser medidos e calibrados. A longo prazo, a Aequitas vai apoiar-se no scan da íris para garantir de facto uma pessoa, um registo. Como implementá-lo de forma fiável e respeitadora da privacidade está a ser trabalhado agora; o hardware e o calendário ainda não estão decididos.',
  'faq-q2':'Posso registar-me com uma carteira diferente mais tarde?','faq-a2':'Não pode registar-se de novo, mas pode mudar. Um registo pertence a exatamente uma carteira: o nullifier derivado do seu rosto só é usado uma vez. Se perder a carteira, muda a sua condição de pessoa para uma carteira nova na app com o seu rosto («Recuperar conta»): de imediato com o código de recuperação; caso contrário, após 14 dias em que a carteira antiga pode opor-se. O saldo fica na carteira antiga e não há segundo apoio inicial.',
  'faq-q3':'O que acontece se perder o telemóvel?','faq-a3':'Os seus AEQ estão ligados à sua chave privada, não ao telemóvel: com a frase-semente acede à carteira em qualquer dispositivo. Se também perdeu a frase-semente, muda a sua condição de pessoa para uma carteira nova com o seu rosto: de imediato com o código de recuperação (a app oferece-o logo após o registo; exatamente um por carteira, não pode ser alterado), caso contrário após 14 dias. O saldo da carteira antiga, porém, perde-se.',
  'path-title':'Escolha o Seu Caminho','path-human-title':'Sou um Humano','path-human-desc':'Quero registar-me, receber 1.000 AEQ e juntar-me à rede de rendimento básico.','path-human-steps':'1. Descarregue a app Android Aequitas<br>2. Faça na app a breve verificação facial ao vivo<br>3. Ligue o MetaMask<br>4. Receba 1.000 AEQ assim que a verificação for aprovada',
  'path-node-title':'Sou um Operador de Node','path-node-desc':'Quero executar um node completo, participar na produção de blocos e ganhar do pool de validadores de 40%.','path-node-steps':'1. Registe-se como pessoa na app (obrigatório)<br>2. Alugue um pequeno servidor Linux<br>3. Cole um comando — só pede o endereço da sua carteira<br>4. Confirme o pedido na app (separador Nó)<br>5. Depois de admitido como produtor de blocos: uma parte diária do fundo de validadores',
  'path-dev-title':'Sou um Desenvolvedor','path-dev-desc':'Quero construir no Aequitas, integrar a API ou contribuir para o protocolo.','path-dev-steps':'1. JSON-RPC compatível com EVM<br>2. Chain ID: <span class="aeq-cid">—</span> · RPC: /rpc<br>3. OpenAPI: /api/* endpoints<br>4. Métricas: /metrics (Prometheus)',
  'story-flow-title':'Diagrama de Fluxo do Token AEQ','story-topo-title':'Topologia de Rede — Estado Atual',
  'swap-price-title':'AEQ / tUSD — Preço ao Vivo','swap-price-desc':'Preço em tempo real derivado das reservas do pool (x·y=k). Atualizado a cada 8 segundos.','swap-price-empty':'Sem dados do pool ainda — adicione liquidez para ver o gráfico de preços.',
  'k-zkp':'Sistema ZKP','k-hash':'Sistema Hash','k-sybil-prot':'Proteção Sybil',
  
  
  's-validators':'Validadores Ativos',
  'expl-heading':'Explorador de Blocos'},
ar:{
  'g-full-guide':'📘 الدليل الكامل (GitHub، بالألمانية)',
  'g-need-t':'ما تحتاج إليه',
  'g-ssh-t':'الخطوة 1 — اتصل بخادمك',
  'g-ssh-d':'استأجر خادماً بنظام Ubuntu 22.04 أو 24.04 لدى أي مزوّد؛ يصلك عنوان IP وكلمة المرور بالبريد الإلكتروني. على Windows افتح «PowerShell»، وعلى Mac افتح «Terminal»، واكتب السطر أدناه مع عنوان IP لخادمك ثم أدخل كلمة المرور. لا يظهر شيء أثناء كتابة كلمة المرور — هذا طبيعي.',
  'g-paste-t':'الخطوة 2 — الصق ثلاثة أسطر',
  'g-check-t':'هل يعمل؟',
  'g-update-t':'التحديث',
  'g-safe-t':'احفظ نسخة من ملف واحد',
  'g-help-t':'إذا لم ينجح شيء',
  'ng-kopf':'أمر واحد · لا حاجة لمعرفة بالعملات الرقمية · نحو 20 دقيقة، معظمها انتظار',
  'ng-need-d':'<strong style="color:var(--text)">خادم لينكس مستأجر (VPS)</strong> بنظام Ubuntu 22.04 أو 24.04، وعنوان IPv4 عام، والمنفذان 8080 و4001 مفتوحان. <strong style="color:var(--text)">الحد الأدنى للعتاد، بلا استثناء:</strong> 4 أنوية معالج من جيل حديث، و8 غيغابايت ذاكرة، و40 غيغابايت مساحة فارغة على قرص NVMe SSD. يكلف ذلك نحو 10–15 يورو شهرياً لدى معظم المزودين. <strong style="color:var(--text)">تطبيق Aequitas</strong> على هاتفك، مع إتمام التسجيل. هذا كل شيء: لا نطاق، ولا MetaMask، ولا مفتاح خاص للنسخ. محفظتك وقائمة كلماتها ومفتاحها الخاص لا تصل إلى الخادم أبداً، بل عنوانها فقط.<br><br><strong style="color:var(--text)">العتاد الضعيف جداً يُرفض تلقائياً.</strong> يحدث ذلك في ثلاثة مواضع، دون أن يقرر أي شخص: (1) قبل التثبيت يفحص النص البرمجي الأنوية والذاكرة والمساحة الفارغة، ويتوقف إن كان أي منها دون الحد الأدنى. (2) بعد التشغيل تقيس العقدة نفسها. تحتاج إلى 20,000 تحقق من التوقيع في الثانية على الأقل، وإلى 5 ملي ثانية على الأكثر لكل تثبيت في قاعدة البيانات، وإلا أوقفها النص البرمجي. (3) عند التسجيل تقيس الشبكة الخادم مرة أخرى باختبار حساب خاص بها. الخادم الذي لا يجتازه يُرفض كمدقِّق كتل، وتُوقَف العقدة. السبب: المدقِّق البطيء جداً يؤخر كل كتلة على الجميع.',
  'ng-s2-d':'انسخ الأسطر الثلاثة والصقها في النافذة واضغط Enter. الأول يثبت Docker، والثاني يجلب Aequitas، والثالث يعدّ كل شيء. يطلب النص البرمجي <strong style="color:var(--text)">عنوان محفظتك</strong> من التطبيق (تحت «استلام»، يبدأ بـ 0x) ويتيح لك تأكيد عنوان IP للخادم. ثم يعرض قائمة منتجي الكتل التي قرأها من الشبكة. قارنها بالحقل <code style="color:var(--teal)">produzenten</code> في <code style="color:var(--teal)">aequitas.digital/api/status</code> وأكّد بالحرف y. بعد ذلك يبني العقدة ويشغّلها بنفسه؛ يستغرق ذلك في المرة الأولى نحو 10 دقائق.',
  'ng-s3-t':'الخطوة 3 — أكّد في التطبيق',
  'ng-s3-d':'في النهاية يظهر في النافذة رقم تحقق من ست خانات. في التطبيق افتح تبويب <strong style="color:var(--text)">العقدة</strong>: يظهر هناك طلب خادمك مع رقم. اضغط <strong style="color:var(--text)">تأكيد</strong> فقط إذا كان مطابقاً تماماً. تطلب محفظتك توقيعين على الأكثر — أحدهما يربط العقدة بك، والآخر يدرجها في سجل المدققين على السلسلة. كلاهما مجاني ولا ينقل أي مال. يتحقق التطبيق من أن الطلب أُنشئ لمحفظتك وأن العقدة تملك فعلاً المفتاح الذي تعرضه — ويُرفض الطلب الغريب أو المعدَّل قبل أن توقّع. يلاحظ البرنامج التأكيد بنفسه ويعيد تشغيل العقدة. لا شيء للنسخ ولا شيء للكتابة.',
  'ng-s4-t':'الخطوة 4 — القبول منتجاً للكتل',
  'ng-s4-d':'تعمل عقدتك الآن مراقِباً كاملاً: تحتفظ بالسلسلة كلها وتفحص كل كتلة بنفسها. لا يزال المشغّل يقبل منتجي الكتل يدوياً — فما دامت ليست كل عقدة تعيد حساب كل قيمة في الكتلة بنفسها، قد يستطيع منتج خبيث خلق المال. أرسل عنوان التوقيع لعقدتك (يعرضه البرنامج) إلى مجموعة Telegram المرتبطة في الصفحة الرئيسية. حين يكتمل هذا الفحص يسقط شرط القبول، ويصبح كل إنسان مسجَّل لديه عقدة منتجاً تلقائياً.',
  'ng-check-d':'يجب أن يتطابق الرقمان مع فارق بضع كتل. لمتابعة السجل: <code style="color:var(--teal)">docker compose logs -f node</code> — يغلق Ctrl+C العرض فقط، وتستمر العقدة في العمل.',
  'ng-update-d':'تعود العقدة من تلقاء نفسها بعد إعادة التشغيل وتلحق بما فاتها.',
  'ng-safe-d':'يحتوي ملف .env على مفاتيح عقدتك. انسخه إلى حاسوبك (السطر أدناه، يُنفَّذ هناك). إن ضاع تحصل العقدة على هوية جديدة: عليك ربطها من جديد والحصول على القبول من جديد. تنتقل إلى خادم جديد؟ خذ ملف .env القديم معك ويبقى كل شيء كما كان.',
  'ng-help-d':'<strong style="color:var(--text)">«not a registered human»</strong> — سجّل في التطبيق أولاً. <strong style="color:var(--text)">«No confirmation from the app»</strong> — شغّل <code style="color:var(--teal)">bash einrichten.sh</code> من جديد وأكّد من جديد في التطبيق في تبويب العقدة. <strong style="color:var(--text)">التطبيق: «أُنشئ لمحفظة أخرى»</strong> — أدخلت عنواناً آخر أثناء الإعداد؛ أعد الإعداد بالعنوان الظاهر في التطبيق. <strong style="color:var(--text)">الارتفاع يتأخر</strong> — افتح المنفذين 8080 و4001 في جدار الحماية لدى المزوّد. ما زلت عالقاً؟ اسأل في مجموعة Telegram — ولا ترسل أبداً مفتاحاً خاصاً أو ملف .env.',
  'vg-kopf':'أمر واحد · سؤال واحد · نحو 20 دقيقة، معظمها التنزيل',
  'vg-need-d':'<strong style="color:var(--text)">خادم لينكس مستأجر (VPS)</strong> بنظام Ubuntu 22.04 أو 24.04، وعنوان IPv4 عام، والمنفذان 80 و443 مفتوحان. <strong style="color:var(--text)">الحد الأدنى للعتاد:</strong> نواتا معالج، و4 غيغابايت ذاكرة، و40 غيغابايت مساحة فارغة على قرص SSD. البرنامج مع نماذج الوجه وحده نحو 5 غيغابايت. <strong style="color:var(--text)">العتاد الضعيف جداً يُرفض تلقائياً:</strong> قبل التثبيت يفحص النص البرمجي الأنوية والذاكرة والمساحة، ويتوقف إن كان أي منها دون الحد الأدنى. خدمة المقارنة البطيئة جداً ستُبقي كل تسجيل منتظراً. <strong style="color:var(--text)">لا حاجة إلى نطاق خاص:</strong> يستخدم النص البرمجي العنوان https://&lt;عنوان-IP-بشرطات&gt;.sslip.io، ويحصل الخادم على شهادة HTTPS بنفسه. <strong style="color:var(--text)">مسجّل في تطبيق Aequitas.</strong> لا يصل إلى الخادم إلا عنوان محفظتك. يمكن للمدقِّق ومدقِّق الكتل أن يتشاركا خادماً واحداً؛ ويجب عندها أن يكون فيه 10 أنوية على الأقل و20 غيغابايت ذاكرة و100 غيغابايت SSD.',
  'vg-s2-d':'انسخ الأسطر الثلاثة والصقها في النافذة واضغط Enter. يسأل البرنامج عن شيء واحد: <strong style="color:var(--text)">عنوان محفظتك</strong> من التطبيق (تحت «استلام»، يبدأ بـ 0x). يولّد <strong style="color:var(--text)">كل المفاتيح على خادمك أنت</strong> — لا تأخذ مفاتيح من أحد، ولا منّا: مدقِّقان يتشاركان السرّ نفسه يُحسبان مدقِّقاً واحداً. يجلب قائمة المنسّقين المعترف بهم من الشبكة، وينزّل البرنامج (نحو 5 GB في المرة الأولى)، ويشغّله ويُعدّ HTTPS.',
  'vg-s3-t':'الخطوة 3 — اعتمد المفتاح وتقدّم كمدقق (في التطبيق)',
  'vg-s3-d':'في النهاية يعرض السكربت عنوان المدقق الخاص بك. افتح التطبيق: <strong style="color:var(--text)">تبويب العقدة ← بطاقة «المدقق» ← «اعتماد المفتاح»</strong>، أدخل عنوان المدقق (https://…)، اضغط «جلب الإثبات» ثم اعتمد بمحفظتك. بعد ذلك افتح <strong style="color:var(--text)">سجل المدققين</strong> واضغط «تقديم طلب». بمجرد موافقة ثلثي المدققين تُقبل — ومن حينها يعلن المدقق عن نفسه للشبكة ويُستخدم تلقائيًا. لا يحتاج أحد لإدخال أي شيء يدويًا. إذا توقف خادمك يتوقف استخدامه تلقائيًا بعد 30 دقيقة.',
  'vg-check-d':'<code style="color:var(--teal)">"status":"ok"</code> و<code style="color:var(--teal)">"sketch_seed_configured":true</code> يعنيان: يعمل، بإسقاطك الخاص. لمتابعة السجل: <code style="color:var(--teal)">docker compose logs -f verifier</code>.',
  'vg-update-d':'إصدار البرنامج مثبَّت في البرنامج النصي كي يفحص كل المدقّقين بالطريقة نفسها؛ ويأتي الإصدار الجديد مع المستودع.',
  'vg-safe-d':'يحتوي ملف .env على مفاتيح مدقِّقك. انسخه إلى حاسوبك (السطر أدناه، يُنفَّذ هناك). إن ضاع صار مدقِّقك جديداً: مفاتيح جديدة وقبول جديد. يبدأ البرنامج في <strong style="color:var(--text)">وضع الاختبار</strong> (ALLOW_REAL_BIOMETRIC_DATA=false) مثل كل المدقّقين اليوم؛ ويحتاج التشغيل الفعلي إلى قرار مستقل وإذن قانوني.',
  'vg-help-d':'<strong style="color:var(--text)">«هذا الخادم ضعيف جداً»</strong>: إنه دون الحد الأدنى للعتاد المذكور أعلاه. استخدم خادماً أكبر. <strong style="color:var(--text)">«الصورة غير متاحة»</strong>: انقطع التنزيل، أو تعذّر الوصول إلى GitHub لحظةً. شغّل <code style="color:var(--teal)">bash einrichten.sh</code> مرة أخرى. <strong style="color:var(--text)">«المنفذ 80 مشغول»</strong>: يعمل هناك خادم ويب بالفعل. استخدم خادماً منفصلاً. <strong style="color:var(--text)">«HTTPS غير متاح بعد»</strong>: افتح المنفذين 80 و443 في جدار حماية المزوّد، ثم شغّل <code style="color:var(--teal)">bash einrichten.sh</code> مرة أخرى. <strong style="color:var(--text)">«قائمة المنسّقين غير مقروءة»</strong>: تعذّر الوصول إلى الشبكة لحظةً. حاول لاحقاً. لا ترسل أبداً مفتاحاً خاصاً أو ملف ‎.env لأي أحد.',
  'ubi-src-exit':'اقتطاع الخروج','ubi-src-exit-d':'2 % عند تحويل AEQ إلى عملة مستقرة. ما أودعتموه بأنفسكم يعود مجانًا؛ ويحوّل الأفراد إضافةً إلى ذلك 3,000 AEQ شهريًا بلا رسم. 100 % يذهب إلى الدخل الأساسي. اعتبارًا من 26 سبتمبر 2026.',  'ubi-src-tx':'رسوم التحويل','ubi-src-tx-d':'كل تحويل AEQ يدفع 0.1% فوق المبلغ. ينفق الأفراد أول 1,000 AEQ شهريًا دون رسوم؛ ولا تدفع الشركات شيئًا على الأجور. الرسوم كلها تذهب إلى هنا.','pool-badge-v':'40٪ من رسوم المبادلة','pool-badge-l':'30٪ من رسوم المبادلة','pool-badge-u':'كل إعادة التوزيع','pool-next':'⏰ التالي:','treasury-retired':'الخزانة السابقة متوقفة منذ 24/09/2026: لا تتلقى شيئًا ولا يمكن لأحد الدفع منها. الرصيد المتبقي:','x-flow-1':'● التحويل → 100٪ UBI','x-flow-2':'● مال راكد، خروج، حد ← 100% للدخل الأساسي','x-flow-3':'● المبادلة → 30٪ UBI','x-flow-4':'40٪ للمدققين · 30٪ LP',
  'x-consensus-ghostdag-knightdag':'◆ التوافق: GHOSTDAG + KNIGHTDAG',
  'x-contract-code':'شِفرة العقد',
  
  'x-network-consensus':'← الشبكة / التوافق',
  'x-node-decentralization-roadmap':'خارطة لامركزية العُقد',
  'x-open-source-chain-logic':'منطق السلسلة مفتوح المصدر',
  'x-phase-0-now':'المرحلة 0 (الآن):',
  'x-phase-1-100-humans':'المرحلة 1 (أكثر من 100 شخص):',
  'x-phase-2-10-000-humans':'المرحلة 2 (أكثر من 10,000 شخص):',
  'x-phase-3-1m-humans-gini':'المرحلة 3 (أكثر من مليون شخص وجيني أقل من 0.30):',
  'nr-intro':'منذ إعادة التشغيل في 30 سبتمبر 2026 يُنتج مدقّق واحد الكتل؛ والثاني متوقف مؤقتاً. لا يمكن تشغيل عُقد التحقق إلا لبشر مسجّلين — وهذا شرط أمني. الخطوات أدناه أهداف مرتبطة بمراحل البروتوكول: يحدد البروتوكول المرحلة تلقائياً، لكنه لا يفرض بعد حداً أدنى لعدد العُقد.',
  'nr-0':'يُنتج خادم واحد الكتل، بقاعدة بياناته وخادم إثباتاته الخاصين؛ والثاني متوقف مؤقتاً. الثقة عبر شفافية الشيفرة. يستطيع كل إنسان مسجَّل تشغيل عقدة تفحص كل كتلة بنفسها — أمر واحد، بلا رهن. يُقبل منتجو الكتل الجدد يدوياً إلى أن تعيد كل عقدة حساب كل قيمة بنفسها.',
  'nr-1':'مزيد من مشغّلي العُقد المستقلين؛ يحصل كلٌّ منهم على حصة من مجمع المدقّقين (40% من رسوم المبادلة).',
  'nr-2':'الهدف: عشرة مشغّلي عُقد مستقلين على الأقل.',
  'nr-3':'الهدف: BlockDAG لامركزي بالكامل — لا يستطيع أي مشغّل منفرد حجب السلسلة أو إيقافها.',
  'nr-outro':'الدليل خطوة بخطوة موجود في الشبكة ← تشغيل عقدة: أمر واحد على خادم مستأجر، ثم التأكيد مرة واحدة في التطبيق. يربح منتجو الكتل من صندوق المدققين — كلما زادت العُقد زادت متانة الشبكة.',
  'x-protocol-mechanisms':'آليات البروتوكول',
  'x-what-happens-to-aeq-when':'ماذا يحدث لـ AEQ حين يموت المرء أو يفقد أهليته نهائياً؟ في بيتكوين ومعظم العملات المشفَّرة، المحفظة المفقودة تعني معروضاً مفقوداً إلى الأبد — إذ يُقدَّر أن ملايين البيتكوين تعذَّر الوصول إليها للأبد. تعالج Aequitas ذلك عبر استرداد متعدّد المراحل عند الخمول: إذا لم تُظهر محفظة أي نشاط لمدة طويلة، يعود رصيدها تدريجياً إلى الجماعة عبر صندوق الدخل الأساسي، بحيث يظل المعروض المتداول فعلياً ذا معنى.',
  'x-what-if-someone-is-hospitalized':'وماذا لو دخل أحدهم المستشفى أو السجن أو تعذَّر عليه الوصول إلى جهازه شهوراً؟ يتيح نظام الشخص المؤتمَن لإنسان آخر مُتحقَّق منه أن يؤكِّد أن صاحب المحفظة ما زال حياً، فلا تنتقل عملاته إلى الحجز. وهذا الشخص لا يملك أي صلاحية مالية على الإطلاق: كل ما يستطيعه هو استدعاء دالة واحدة تُصفِّر مؤقّت الخمول. ولا يمكنه بأي حال تحريك الأموال أو إنفاقها أو الاطلاع عليها.',
  'bv-desc':'المُصادِق يضمن أن <strong style="color:var(--text)">الأرقام متطابقة</strong>. وهو لا يضمن الشيء الوحيد الذي يقوم عليه كل ما عداه: ألّا <strong style="color:var(--text)">يسجّل أحد مرتين</strong>. من دون ذلك يبقى «إنسان واحد، دخل واحد» شعارًا فحسب — سجلّ صحيح تمامًا وعديم القيمة تمامًا. اليوم يستند هذا الوعد إلى آلات قليلة جدًا، وكل آلة تضيفها تجعل كسره أصعب. الدوران اللذان يحملانه — <strong style="color:var(--text)">المدقق</strong> الذي يقرّر ما إذا كان الوجه مسجَّلًا، و<strong style="color:var(--text)">المنسّق</strong> الذي يجمع تلك القرارات — مهمتان منفصلتان. يشغّل مشغّلُ الشبكة المنسّقين اليوم؛ وهذا الدليل يُعِدّ مدقِّقًا بأمر واحد.',
  'bv-honest-d':'هذا الجزء في طور التجربة وحدوده حقيقية. المقارنة المشتركة تستهلك مادة تعمية تُستعمل مرة واحدة، ودفعة واحدة تكفي حالياً لبضع عشرات من التسجيلات قبل أن يلزم المزيد — أي أن المسار السرّي يثبت نفسه أولاً على نطاق صغير لا على الملايين. كما يزداد العمل بازدياد عدد المسجَّلين. ننشر هذه الأرقام بدل تدويرها: نظام يطلب وجهك لا يحق له أن يكون غامضاً بشأن ما يقدر عليه وما لا يقدر عليه بعد.',
  'bv-honest-t':'أين نقف اليوم — بصراحة',
  'bv-status-d':'يستطيع أي شخص مسجَّل اليوم إعداد مدقِّق بالأمر أدناه؛ وتُولَّد كل المفاتيح على خادمك أنت. يُقبل المدقّقون الجدد في الفحص <strong style="color:var(--text)">يدوياً من المشغّل</strong> (نتيجة التدقيق K2، 2026-09-30): لو احتُسب كل مفتاح يسجّل نفسه فوراً لاستطاع شخص واحد يملك مفاتيح كافية أن يشكّل وحده نصاباً كاملاً. يتحقق المشغّل من أن وراء كل مدقِّق إنساناً مسجَّلاً وأنه يشغّل مدقِّقاً واحداً فقط. وحتى القبول يعمل مدقِّقك لكنه لا يتلقى طلبات.',
  'bv-status-t':'الحالة: مفتوح — أمر واحد، والقبول من المشغّل',
  'bv-title':'تشغيل مُصادِق وحده لا يكفي — وهذا السبب',
  'bv-what-d':'لا يصلك الوجه أبداً كصورة: تُتلف الصورة بعد الفحص، ولا تخزن آلتك منه إلا مستخلصاً من 64 بايت (512 قيمة نعم/لا) — يكفي للتعرّف على من يعود، ولا يكفي لإعادة بناء وجه. يوجد وضع مجزّأ لا تحمل فيه آلتك إلا حصة جمعية من ذلك المستخلص — لا تتميّز وحدها عن الضجيج، وتُقارن مع لجنتك مجتمعةً بحيث لا يعرف أحد أكثر من الجواب. إنه مبني ومختبر لكنه <strong style="color:var(--text)">غير مفعّل بعد</strong>، لأن عتبته لم تُعايَر قط. وحتى ذلك الحين يحمل كل مدقّق المستخلص كاملاً، ونفضّل قول ذلك على الإيحاء بحماية لا تقدّمها بعد.',
  'bv-what-t':'ما الذي ستحتفظ به — وما الذي لن تراه أبداً',
  'bv-why-d':'لا يُقبل التسجيل إلا بعد أن يشهد به <strong style="color:var(--text)">عدة مُحقِّقين مختلفين</strong>. فمفتاح واحد مسروق لا يكفي — يحتاج المهاجم إلى لجنة كاملة. ولأن <strong style="color:var(--neon)">الإنسان الواحد لا يملك إلا مفتاح مُحقِّق واحداً</strong>، فشراء لجنة يعني أن تكون ذلك العدد من البشر. مع 100 مُحقِّق، من يسيطر على 10 منهم فرصته أقل من واحد في الألف لامتلاك لجنة ثلاثية كاملة. كل شخص ينضم يُصغِّر هذا الرقم. هذا هو الموضع الوحيد الذي يكون فيه عدد المشاركين <em>هو</em> الأمان. <strong style="color:var(--text)">يفترض هذا الحساب إنساناً واحداً لكل مفتاح مُحقِّق.</strong> في إنتاج الكتل تفرض السلسلة ذلك؛ أما مفاتيح المُحقِّقين فيتحقق منها المشغّل عند القبول، ولا تفرضه السلسلة بعد. وحتى ذلك الحين، الرقم أعلاه حدٌّ أعلى للأمان لا قياسٌ له.',
  'bv-why-t':'لماذا يجعل كل مُحقِّق إضافي إفسادَ الشبكة أصعب',
  'x-0-1-split-40-30':'0.1 % · توزيع 40/30/30',
  'x-0-8211-100-humans-sliding':'0 &#8211; 100 شخص. سقف ثروة متحرك 5x &#8594; 25x. مرحلة التأسيس.',
  'x-0-8211-2-years':'0 &#8211; سنتان',
  'x-0-perfect-equality':'0 = مساواة تامة',
  'x-1-000-aeq-minted':'+1,000 AEQ مُصدَرة',
  'x-1-000-aeq-per-human':'1,000 AEQ لكل شخص',
  'x-10-000-8211-1m-humans':'10,000 &#8211; مليون شخص. الهدف: عشرة مشغّلي عُقد مستقلين على الأقل.',
  'x-100-8211-10-000-humans':'100 &#8211; 10,000 شخص. السقف 25×. الهدف: مزيد من مشغّلي العُقد المستقلين.',
  'x-100-maximum-concentration':'100 = أقصى تركّز',
  'x-1m-humans-global-ubi-at':'أكثر من مليون شخص ومعامل جيني أقل من 0.30 — يجب تحقق الشرطين معاً. دخل أساسي عالمي على نطاق واسع.',
  
  
  
  'x-active-validators':'المُحقِّقون النشطون',
  'x-add-aequitas-chain-to-metamask':'أضِف سلسلة Aequitas إلى MetaMask لترى رصيدك من AEQ، وترسل المعاملات، وتتعامل مع عقد V8 مباشرةً من متصفحك أو محفظتك على الهاتف.',
  'x-admin-keys-or-governance-votes':'مفاتيح إدارية أو تصويتات حوكمة',
  'x-aeq-activity':'حركة AEQ',
  'x-aeq-reserve-tusd-reserve-k':'AEQ_reserve × tUSD_reserve = k (constant)',
  'x-aequitas-blockdag-nothing-wasted':'BlockDAG في Aequitas — لا شيء يذهب هدراً',
  'x-aequitas-chain':'Aequitas Chain',
  'x-aequitas-chain-blockdag':'سلسلة Aequitas ‏(BlockDAG)',
  'x-aequitas-implements-this-mathematically-ever':'تطبّق Aequitas ذلك رياضياً. كل إنسان مُتحقَّق منه يحصل على 1,000 AEQ بالضبط — مليارديراً كان أو مزارعاً بسيطاً، بلا استثناء. قواعد ثابتة — رسم المال الراكد وسقف الثروة والدخل الأساسي اليومي — تمنع تراكم اللامساواة بلا حدود. يُحسب معامل جيني من الأرصدة الحالية ويمكن لأي أحد التحقق منه.',
  'x-aequitas-index-g-100':'Aequitas Index = G × 100',
  'x-aequitas-now':'Aequitas Now',
  'x-aequitas-proof-of-humanity-chain':'Aequitas — سلسلة إثبات الإنسانية',
  'x-android-apk-direct-download':'‏APK لأندرويد · تنزيل مباشر',
  'x-architecture':'البنية',
  'x-automatic-on-chain':'تلقائي على السلسلة',
  'x-bitcoin-gini':'Bitcoin Gini',
  'x-blockdag-directed-acyclic-graph':'‏BlockDAG (رسم بياني موجَّه بلا دورات)',
  
  'x-blockdag-proof-of-humanity':'‏BlockDAG + إثبات الإنسانية',
  'x-blue-score':'«الدرجة الزرقاء»',
  'x-both-blocks-are-kept-ghostdag':'يُحتفَظ بالكتلتين معاً — إذ يُدمِج GHOSTDAG الكتلة المتزامنة ويظل يحتسبها ضمن الترتيب المعتمد.',
  'x-canonical-winner':'الفائز المعتمد',
  'x-comparable-to-the-usa-0':'يماثل الولايات المتحدة (~0.41) أو فرنسا (~0.32). ضمن نطاق معظم الاقتصادات المتقدمة.',
  'x-confirm-ward-is-alive':'✓ تأكيد أن الشخص على قيد الحياة',
  'x-core-technology':'التقنية الأساسية',
  'x-daily-ubi-returns-to-all':'الدخل الأساسي اليومي يعود إلى كل الأشخاص المُتحقَّق منهم',
  'x-demurrage-0-5-mo':'رسم المال الراكد (0.5–1%/شهر)',
  
  'x-diagonal-line-perfect-equality':'الخط القُطري = مساواة تامة',
  'x-disconnect-wallet':'⊘ فصل المحفظة',
  'x-distinct-proposers-recent-blocks':'مُنتِجون مختلفون، كتل حديثة',
  'x-distribution':'📈 التوزيع',
  'x-elliptic-curve':'منحنى إهليلجي',
  'x-entire-distribution':'التوزيع بأكمله',
  'x-evm-compatible':'متوافق مع EVM',
  'x-fill-ghostdag-verdict-thin-ring':'التعبئة = حكم GHOSTDAG · الحلقة الرفيعة = المُنتِج · عمود لكل ارتفاع. مرِّر المؤشر فوق أي كتلة للتفاصيل.',
  'co-power-t':'ما يستطيعه المنسّق — وما لا يستطيعه',
  'co-power-d':'<strong style="color:var(--text)">لا يستطيع اختلاق إنسان</strong>. لا يوجد bio_hash قبل أن يشهد عليه عدة مدققين مختلفين، والمنسّق لا يملك أيًّا من مفاتيحهم. ما يستطيعه هو ربط bio_hash <strong style="color:var(--text)">قائم</strong> بمحفظة — فقد يحوّل منسّق غير أمين مخصّصًا إلى عنوان يختاره. هذه سلطة حقيقية، تكبر مع كل منسّق يُضاف، ومن يوازن مسألة الثقة ينبغي أن يعرف الفرق.',
  'x-ghostdag-2018-one-true-order':'‏GHOSTDAG ‏(2018) — ترتيب واحد صحيح من رسم بياني متشابك',
  'x-ghostdag-knightdag':'GHOSTDAG + KnightDAG',
  'x-gini-coefficient':'معامل جيني',
  'x-gini-coefficient-0-1':'معامل جيني ‏(0–1)',
  'x-gini-index-history':'تاريخ مؤشر جيني',
  'x-gini-target-scandinavian-level':'هدف جيني (المستوى الإسكندنافي)',
  'x-github-open-source':'GitHub — Open Source',
  'x-go-1-24-chain-node':'Go 1.24 (chain) · Node.js (proof server)',
  'x-groth16-bn128':'Groth16 / BN128',
  'x-groth16-snarkjs-circom':'Groth16 / snarkjs / circom',
  'x-groth16-zkp-zero-knowledge':'‏Groth16 ZKP (معرفة صفرية)',
  'x-guardian-system-8212-human-failsafe':'الشخص المؤتمَن &#8212; ضمانة بشرية للمحافظ المفقودة',
  'x-hash-wallet':'البصمة / المحفظة',
  'x-healthier-than-most-nations-on':'أفضل من معظم دول العالم. يماثل الدول الإسكندنافية (~0.27) وألمانيا (~0.31).',
  'x-higher-than-most-european-nations':'أعلى من معظم الدول الأوروبية — يماثل البرازيل (~0.53). القواعد لا تتغير مع المؤشر؛ رسم المال الراكد وسقف الثروة يعملان باستمرار.',
  'x-honest-limitation':'قيدٌ نُقرّ به:',
  'x-why-sybil-resistance':'لماذا مقاومة Sybil؟','x-how-it-works':'كيف يعمل',
  'x-how-to-read-this-chart':'كيف تقرأ هذا الرسم:',
  'x-https-aequitas-digital-rpc':'https://aequitas.digital/rpc',
  'x-humans-could-register':'شخصاً يمكنهم التسجيل',
  'x-imagine-a-world-where-every':'«تخيَّل عالماً يتلقى فيه كل إنسان على الأرض &#8212; بغضّ النظر عن مكان ولادته أو لغته أو ثروة والديه &#8212; دخلاً يومياً مضموناً لمجرد كونه إنساناً. لا صدقةً، بل حقاً رياضياً تفرضه شِفرة لا تستطيع حكومة ولا شركة تجاوزها.»',
  'x-inactive-escrow':'حجز عند الخمول',
  'x-inactivity-timeline':'الجدول الزمني للخمول',
  'x-ip4-84-247-160-213':'/ip4/84.247.160.213/tcp/4001/p2p/12D3KooWFQyUpthkkVAii4ayMX4wpFGjDaGJxkNQXRBrmC2kx1gc',
  'x-bio-hash-random':'قيمة عشوائية تصدر بعد التحقق من الوجه (غير مشتقة من الوجه)',
  'x-key-protections':'الحمايات الأساسية:',
  'x-knightdag-2026-aequitas-s-own':'◆ ‏KNIGHTDAG ‏(2026) — تطوير Aequitas الخاص متجاوزاً GHOSTDAG ذا الـ K الثابت',
  'x-knightdag-secured':'· محميّ بـ KnightDAG',
  'x-libp2p-bootstrap-addresses':'LIBP2P BOOTSTRAP ADDRESSES',
  'x-libp2p-go-implementation':'libp2p (Go implementation)',
  'x-like-scandinavia-0-27':'مثل إسكندنافيا (~0.27)',
  'x-liquidity-pool-30':'مجمع السيولة (30 %)',
  'x-loading-blocks':'جارٍ تحميل الكتل…',
  'x-seite-neueste':"الأحدث",
  'x-seite-neuer':"← أحدث",
  'x-seite-aelter':"أقدم →",
  'x-seite-gehe':"انتقل إلى الارتفاع",
  'x-pq-stempel':'ختم مقاوم للحوسبة الكمومية: وقّع المُنتِج هذه الكتلة أيضًا بـ ML-DSA-65 (كل كتلة ستين). تتحقق منه كل عقدة.',
  'x-qg-titel':"نقود كمومية لامركزية",
  'x-qg-k-status':"الحالة",
  'x-qg-k-saetze':"مجموعات المعاملات (يفعّلها ⅔ المدققين)",
  'x-qg-k-noten':"الأوراق المسجلة",
  'x-qg-k-gedeckt':"الغطاء في الصندوق",
  'x-qg-k-topf':"عنوان الصندوق (لا يوجد مفتاح)",
  'x-qg-hinweis':"يمكن لأي شخص سكّ ورقة كمومية؛ تسجلها السلسلة مرة واحدة بغطاء من AEQ، ويتحقق منها كل مستلم بنفسه. لا يفعّل مجموعة المعاملات إلا ⅔ المدققين عندما تحفظ الأجهزة الكمومية الأوراق مدة أطول من مدة الدفع — على الرقائق الحقيقية اليوم تعيش الورقة نحو 20 ميكروثانية. وحتى ذلك الحين تحمي Aequitas نفسها بتوقيعات ما بعد الكم.",
  'x-qg-aktiv':"مفعّل على الشبكة الرئيسية",
  'x-qg-ab':"مفعّل على الشبكة الرئيسية اعتبارًا من",
  'x-qg-wartet':"لم يُفعَّل أي مجموعة معاملات بعد – لا يمكن تسجيل الأوراق النقدية إلا بعد ذلك",
  'x-loading-topology':'جارٍ تحميل بنية الشبكة…',
  'x-loading-transactions':'جارٍ تحميل المعاملات…',
  'x-lorenz-curve':'Lorenz Curve',
  'x-lorenz-curve-aeq-distribution-across':'منحنى لورنز — توزيع AEQ بين الأشخاص',
  
  'x-metamask-mobile-if-aeq-balance':'📱 MetaMask للهاتف: إذا ظهر رصيد AEQ صفراً بعد التسجيل، فاذهب إلى الإعدادات ← الشبكات ← احذف سلسلة Aequitas ← ثم أضِفها من جديد عبر هذا الموقع',
  'x-metamask-mobile-if-aeq-shows':'📱 MetaMask للهاتف: إذا ظهر AEQ صفراً بعد الإضافة، فاحذف الشبكة وأضِفها ثانيةً بالزر أعلاه.',
  'x-money-exists-because-people-exist':'المال موجود لأن الناس موجودون. إذن ينبغي أن يكون لكل إنسان نصيب متساوٍ منه، لمجرد كونه إنساناً.',
  'x-money-exists-because-people-exist-2':'«المال موجود لأن الناس موجودون. لا أكثر ولا أقل.»',
  'x-most-unequal-currency-ever':'أكثر عملة تفاوتاً على الإطلاق',
  'x-multi-validator-network':'شبكة بعدة مُحقِّقين',
  'x-n-lt-10-not-yet':'⚠ ‏N&lt;10: غير ذي دلالة بعد',
  'x-no-snapshots-yet-first-one':'لا سجلات بعد — سيُحفَظ الأول بعد التوزيع القادم.',
  'x-no-stake-blockchain':'سلسلة كتل بلا رهان',
  'x-one-human-one-wallet-1':'إنسان واحد = محفظة واحدة = 1,000 AEQ',
  'x-p2p-protocol':'بروتوكول P2P',
  'x-paid-out-daily':'يُصرَف يومياً',
  'x-permanent-on-chain':'دائم · على السلسلة',
  'x-phase-roadmap-8212-the-path':'خارطة المراحل &#8212; الطريق إلى النطاق العالمي',
  'x-phase-transitions-are-automatic-8212':'يحدد البروتوكول المرحلة تلقائياً — المراحل من 0 إلى 2 حسب عدد البشر، والمرحلة 3 فقط عند مليون إنسان ومعامل جيني أقل من 0.30. لا تصويت حوكمة ولا مفتاح مسؤول. المرحلة حالةٌ فقط: سقف الثروة ورسم المال الخامل لا يعتمدان عليها، وأهداف العُقد لا يفرضها أي كود بعد.',
  'x-postgresql-persistent':'‏PostgreSQL (تخزين دائم)',
  'x-protocol-v7':'📜 Protocol V8',
  'x-provide-aeq-tusd-liquidity-to':'وفِّر سيولة AEQ / tUSD لتكسب 30 % من كل رسوم التبادل، تُوزَّع يومياً.',
  'x-recorded-after-each-ubi-distribution':'يُسجَّل بعد كل توزيع للدخل الأساسي، ويُظهر كيف تتطور المساواة مع نمو الشبكة. كلما انخفض كان أفضل — والهدف جيني دون 0.30.',
  'x-redistribution':'إعادة التوزيع',
  'x-run-a-node':'⚙️ شغِّل عُقدة',
  'x-run-a-verifier':'⚙️ تشغيل مُحقِّق',
  'x-set-guardian':'🛡 تعيين شخص مؤتمَن',
  'x-swap-fees-0-1':'رسوم التحويل والمبادلة (0.1٪)',
  'x-sybil-resistance-8212-current-state':'مقاومة سيبيل &#8212; الوضع الحالي بصراحة',
  'x-the-4-redistribution-mechanisms':'صناديق إعادة التوزيع الثلاثة',
  'x-the-core-innovation':'الفكرة الجوهرية',
  'x-the-matching-threshold-has-not':'لم تُعايَر عتبة المطابقة بعد على صور حقيقية',
  'x-the-vision-8212-a-global':'الرؤية &#8212; بروتوكول عالمي للدخل الأساسي',
  'x-the-year-is-2009-satoshi':'نحن في عام 2009. يُطلِق ساتوشي ناكاموتو بيتكوين. ولأول مرة تنتقل القيمة بين أي شخصين دون مصرف. ثورة حقيقية. لكن سرعان ما يختل شيء ما.',
  'x-this-is-not-a-0815':'ليست هذه سلسلة كتل عادية تُنتِج كتلة واحدة في كل مرة. تُشغِّل Aequitas سلسلة BlockDAG حقيقية، يرتّبها GHOSTDAG — ومنذ 2026 يحميها KnightDAG، وهو تطويرها التكيفي الخاص. على هذه الآلية يعتمد في نهاية المطاف كل رصيد وكل دفعة وكل سقف ثروة، كي يوجد تاريخ واحد متفق عليه.',
  
  'x-traditional-blockchain-wasted-work':'سلسلة الكتل التقليدية — جهد ضائع',
  'x-trusted-verified-human':'شخص مُتحقَّق منه وموثوق',
  'x-two-validators-produce-at-once':'يُنتِج مُحقِّقان في الوقت نفسه ← يفوز أحدهما ويُطرَح الآخر — جهد ضائع، وهو يحدّ من السرعة التي يمكن للشبكة بلوغها بأمان.',
  'x-ubi-pool-20':'صندوق الدخل الأساسي',
  'x-validators-pool-40':'صندوق المُحقِّقين ‏(40 %)',
  'x-view-source-on-github':'🐙 اطّلع على الشِفرة في GitHub',
  'x-wealth-cap-multiplier-bootstrap-slider':'مُضاعِف سقف الثروة — مؤشر مرحلة الانطلاق',
  'x-wealth-cap-overflow':'الفائض عن سقف الثروة',
  'x-wealth-distribution-analysis':'تحليل توزيع الثروة',
  'x-what-happens-when-someone-is':'ماذا يحدث إذا دخل أحدهم المستشفى أو السجن أو تُوفِّي؟ في معظم أنظمة العملات المشفَّرة، المحفظة المفقودة مفقودة إلى الأبد. أما Aequitas فلديها استرداد عند الخمول من ثلاث طبقات.',
  'x-what-is-a-guardian':'ما الشخص المؤتمَن؟',
  'x-what-is-and-is-not':'ما هو خاص وما ليس كذلك:',
  'x-what-would-a-cryptocurrency-look':'«كيف تبدو عملة مشفَّرة صُمِّمت منذ البداية لتكون عادلة مع كل إنسان؟»',
  'x-why-a-normal-blockchain-isn':'لماذا لا تكفي سلسلة كتل عادية',
  'x-worse-than-any-country-on':'أسوأ من أي دولة في العالم (رقم جنوب أفريقيا القياسي: ~0.63). يقترب من بيتكوين (~0.85). مع قلة البشر المسجّلين يحدث هذا بسرعة؛ والقواعد تبقى كما هي.',
  'x-year-2-180d':'السنة 2 +180 يوماً',
  'x-zk-device-key-proof':'إثبات ZK لمفتاح الجهاز',
  'swap-price-flat':'لا صفقات في هذه الفترة — لم يتحرك السعر. الرسم البياني يعمل، لكن السوق هادئ.',
  'logo-sub':'إثبات الإنسانية','phase0-badge':'النسخة التجريبية · تحقق من الوجه','nav-register':'تسجيل','foot-launched':'أُعيد تشغيلها من الصفر في 15/11/2026','foot-phase':'النسخة التجريبية','foot-quote':'المال موجود لأن الناس موجودون. لا أكثر ولا أقل.',
  'nav-home':'الرئيسية','nav-why':'لماذا Aequitas','nav-biz':'للشركات','nav-how':'كيف يعمل','nav-join':'انضم','nav-trans':'الشفافية','nav-explorer':'المستكشف','nav-equality':'المساواة','nav-network':'الشبكة','nav-exchange':'التبادل',
  'reg-title':'🔐 التسجيل كإنسان موثق',
  'reg-disclaimer':'النسخة التجريبية: يحتاج كل تسجيل إلى شهادة موقَّعة من خدمة مطابقة مستقلة — الهاتف الثاني لا يمنح الوجه نفسه حساباً ثانياً. منذ 3 أكتوبر 2026 لا تعمل إلا خدمة مطابقة واحدة (أُوقف الخادم الثاني)؛ وحتى تعمل خدمة ثانية من جديد لا يُقبل أكثر من 25 تسجيلاً جديداً في اليوم. ومنذ إعادة التشغيل في 30 سبتمبر 2026 ينطبق هذا على كل حساب في الشبكة. ما ليس صحيحاً بعد: معدلات الخطأ غير معايَرة (يلزم لذلك نحو 1,000 زوج من المنتحلين). إثبات الحياة: مهمة النظرة وحدها ملزِمة اليوم؛ تُقاس ومضات الألوان والنبض واختلاف المنظر لكنها لا تحسم بعد. اقرأ «شخص واحد، حساب واحد» على أنه «تم التحقق، مع حدود مُعلنة» — لا على أنه «يستحيل الالتفاف عليه». على المدى البعيد ستعتمد Aequitas على مسح قزحية العين لضمان شخص واحد، تسجيل واحد فعلاً. ويجري العمل الآن على كيفية تنفيذ ذلك بموثوقية ومع حماية الخصوصية؛ ولم يُحسم بعد أمر الأجهزة والتوقيت.',
  'reg-disc-sum':'تنبيه النسخة التجريبية: ما يصحّ الآن وما لا يصحّ بعد (افتح)',
  'beta-why':'<strong>الغرض من النسخة التجريبية:</strong> تختبر ما إذا كان يمكن التعرّف على الشخص مجدداً دون أن يحتفظ أحد بصورته أو بقالب وجه كامل. تُحذف الصورة والوصف الكامل للوجه خلال ثوانٍ؛ ولا تحتفظ كل خدمة مطابقة إلا بمستخلص من 64 بايت (512 قيمة نعم/لا) لا يمكن إعادة بناء الوجه منه، لكنه يتعرّف على التسجيل الثاني للشخص نفسه. هذا هو الأساس لمسح قزحية العين الذي يُراد له أن يعمل بالمبدأ نفسه. <strong>الوضع اليوم:</strong> ما زالت كل خدمة تحتفظ بالمستخلص كاملاً؛ وتقسيمه بحيث لا تملكه أي خدمة كاملاً مبنيّ ومختبر لكنه غير مفعّل بعد، ومعدلات الخطأ لم تُعايَر بعد.',
  'reg-sub':'انضم إلى شبكة Aequitas واحصل على منحة البداية 1,000 AEQ. التسجيل لمرة واحدة ودائم. إنه في النسخة التجريبية: مُتحقَّق منه بحدود مُعلنة — انظر التنبيه أدناه.',
  'app-title':'التسجيل عبر تطبيق أندرويد',
  'app-text':'يتم التسجيل في تطبيق Android فقط: التقاط قصير للوجه تتحقق منه خدمة مطابقة مستقلة (واحدة حالياً؛ عادةً اثنتان على الأقل). بعد ذلك <strong style="color:var(--gold)">تُضاف 1,000 AEQ تلقائياً</strong>. ما يُحفظ وما لا يُحفظ: الخطوة 1 وتنبيه النسخة التجريبية أدناه.',
  's1t':'ربط','s1d':'يسجّل التطبيق وجهك وتسلسلاً قصيراً لإثبات الحياة (رمشة، ونظرة إلى جانب عشوائي، وومضات ألوان) ويرسلها إلى خدمات المطابقة (واحدة حالياً، راجع تنبيه النسخة التجريبية). تقارن هذه الخدمات الوجه بكل من سُجّل بوجهه. تُحذف الصورة خلال ثوانٍ؛ ولا يُحفظ إلا مستخلص من 64 بايت.',
  's2t':'إثبات','s2d':'يربط إثبات Groth16 ZK قيمة bio_hash الخاصة بك بالتزام (Poseidon من bio_hash والمحفظة وملح) دون كشفها. لا يُصدره خادم الإثباتات إلا مع ربط المحفظة والشهادة الموقَّعة من خدمات المطابقة (واحدة حالياً)، ولا يمكن إنفاق الـ nullifier إلا مرة واحدة — فلا يُحتسب الوجه نفسه مرتين.',
  's3t':'استلام','s3d':'تأكيد التسجيل على BlockDAG Aequitas خلال ثانية · إيداع 1,000 AEQ فوراً · هويتك مسجّلة دائماً كإنسان موثّق',
  'priv-bar':'🔒 النسخة التجريبية · تحقق من الوجه عبر خدمة مطابقة مستقلة (واحدة حالياً) · شهادة موقَّعة إلزامية · Groth16 ZKP · لا يُحفظ إلا مستخلص من 64 بايت',
  'conn-wallet':'المحفظة المتصلة','proof-recv':'⚡ تم استلام دليل ZK','proof-hint':'ربط محفظة للتسجيل',
  'btn-conn':'🦊 ربط METAMASK','btn-reg':'🔐 التسجيل ON-CHAIN','reg-apk-note':'يتطلب التسجيل التطبيق مع التحقق من الوجه (app.apk من هذا الموقع؛ استخدم الإصدار الحالي كي يظهر رمز الاعتراض عند الرفض).',
  'btn-wc':'🔗 ربط WALLETCONNECT',
  'reg-log-hint':'// يسجّلك التطبيق بنفسه. لا تحتاج إلى الأزرار أعلاه إلا إذا أوصلك إلى هنا رابط يحمل برهاناً جاهزاً.',
  'reg-details':'تفاصيل التسجيل','k-network':'الشبكة','k-chainid':'معرّف السلسلة','k-grant':'منحة UBI',
  'k-fee':'رسوم الغاز','free':'رسوم بروتوكول 0.1٪ — بدون غاز EVM','k-limit':'التسجيلات','k-limit-v':'مرة واحدة لكل شخص · دائم · غير قابل للتغيير',
  'k-bio':'الوجه','never-stored':'تُتلف الصور خلال ثوانٍ — لا تحتفظ كل خدمة مطابقة إلا بمستخلص من 64 بايت',
  'k-proof':'نظام الأدلة','k-conf':'التأكيد','k-conf-v':'خلال ثانية واحدة (كتلة واحدة)',
  'k-sybil':'حماية Sybil','k-sybil-v':'هوية واحدة لكل شخص · مرتبطة بالوجه، والعتبة لم تُعايَر بعد',
  's-height':'ارتفاع الكتلة',
  's-humans':'البشر الموثقون',
  's-supply':'إجمالي العرض',
  's-uptime':'وقت التشغيل',
  'k-chain':'اسم السلسلة','k-symbol':'الرمز','k-btime':'وقت الكتلة',
  'k-cons':'التوافق','k-storage':'التخزين','k-dec':'الأرقام العشرية',
  'btn-add-mm':'+ إضافة شبكة AEQUITAS',
  'humans-title':'البشر الموثقون على Aequitas Chain',
  'h-what':'ما هو الإنسان الموثق؟','h-what-t':'الإنسان الموثق هو عنوان محفظة ثبت أنه يعود لشخص لم يُسجَّل وجهه من قبل. يجب أن تتفق خدمات مطابقة مستقلة بالنصاب، ولا يصل إلى السلسلة سوى إثبات Groth16 — دون أي صورة ودون أي قالب. <strong style="color:var(--gold)">حتى 2026-08-23 كان هذا يوثّق جهازاً لا شخصاً؛ ولم يعد الأمر كذلك.</strong>',
  'h-zkp':'نظام أدلة ZK','h-zkp-t':'تستخدم Aequitas خوارزمية Groth16 على منحنى BN128 — المنحنى نفسه الذي تستخدمه إيثيريوم وزيكاش. حجم الإثبات نحو 200 بايت، والتحقق نحو 10 أجزاء من الألف من الثانية. commitment = Poseidon(bioHash, wallet, deviceSalt) و nullifier = Poseidon(bioHash). المُبطِل مشتق من الوجه لا من الهاتف: جهاز ثانٍ لا يتيح للشخص نفسه التسجيل مرة أخرى، وفقدان الهاتف لا يكلّفك تسجيلك. واستُخدمت Poseidon بدل الضرب لأن مُبطِل الدارة السابقة كان قابلاً للعكس — إذ كان بوسع أي أحد أن يستخرج منه bioHash.',
  'h-sybil':'مقاومة Sybil — الوضع الحالي','h-sybil-t':'يرفض خادم الإثباتات أي تسجيل بلا شهادة موقَّعة من خدمات المطابقة (واحدة حالياً) — فلا يمكن تسجيل الوجه نفسه مرتين، ولا عبر أجهزة مختلفة، وهو ما لم يستطعه مفتاح الجهاز قط. ومنذ إعادة التشغيل في 30 سبتمبر 2026 اجتاز كل حساب في الشبكة هذا الفحص. حدّ مُعلن: عتبة المطابقة غير معايَرة على لقطات حقيقية: التشفير دقيق، أما القياسات الحيوية تحته فقياسٌ لم يُحدَّد معدل خطئه. فحص الحيوية: وحدها مهمة النظرة ملزمة اليوم؛ ومضات الألوان والنبض واختلاف المنظر تُقاس وستقرر بعد معايرتها.',
  'h-global':'الشمول المالي العالمي','h-global-t':'لا حاجة لحساب مصرفي ولا بطاقة ائتمان ولا خبرة سابقة بالعملات المشفرة. يكفي هاتف أندرويد بكاميرا. صُمّمت Aequitas لتكون في متناول كل إنسان على الأرض.',
  'h-bio-hw':'خارطة طريق التحقق من الهوية','h-bio-hw-t':'اليوم (النسخة التجريبية): تحقق من الوجه عبر خدمات مطابقة مستقلة يجب أن توافق أغلبيتها (منذ 3 أكتوبر 2026 لا تعمل إلا واحدة، لذا لا يُقبل أكثر من 25 تسجيلاً جديداً في اليوم حتى تعمل خدمة ثانية)، وخادم إثباتات يرفض التسجيلات بلا شهادتها الموقَّعة. لا يُحفظ إلا مستخلص من 64 بايت، ولا تُحفظ الصورة ولا قالب كامل أبداً. لم تُعايَر العتبة بعد على التقاطات حقيقية — يلزم نحو 1,000 زوج من المنتحلين قبل ذكر أي رقم. المخطط: تلك المعايرة، وإثبات حياة ملزِم من الإشارات المقيسة أصلاً (ومضات الألوان، النبض، اختلاف المنظر)، ومنحة متدرجة للالتقاطات المشكوك فيها، وفحص للتكرار لا تحتفظ فيه أي خدمة حتى بالمستخلص كاملاً. على المدى البعيد ستعتمد Aequitas على مسح قزحية العين لضمان شخص واحد، تسجيل واحد فعلاً. ويجري العمل الآن على كيفية تنفيذ ذلك بموثوقية ومع حماية الخصوصية؛ ولم يُحسم بعد أمر الأجهزة والتوقيت.',
  'reg-humans':'البشر المسجلون','h-desc':'كل عنوان أدناه إنسان مسجَّل أُضيف إليه 1000 AEQ بالضبط. اجتاز كل تسجيل فحص وجه مقابل جميع التسجيلات السابقة لدى خدمات مستقلة، مثبتًا بإثبات ZK — دون استثناء منذ إعادة التشغيل في 30 سبتمبر 2026. السجل دائم وغير قابل للتغيير وعلى السلسلة.',
  'no-humans':'لا يوجد بشر مسجلون بعد.\n\nحمّل تطبيق Aequitas Android وكن أول إنسان على السلسلة!',
  'reg-stats':'إحصائيات السجل','total-humans':'إجمالي البشر',
  'idx-title':'مؤشر Aequitas — درجة المساواة الاقتصادية في الوقت الفعلي',
  'idx-desc':'مؤشر Aequitas مشتق من <strong style="color:var(--teal)">معامل جيني</strong> — المعيار الدولي لقياس عدم المساواة (البنك الدولي، OECD، الأمم المتحدة). <strong style="color:var(--neon)">0 = مساواة مثالية</strong>. <strong style="color:var(--red)">100 = تركيز كامل</strong>. الهدف: جيني أقل من 0.30.',
  'gini-what-title':'ما هو معامل جيني؟',
  'gini-what-text':'طوّره كورادو جيني (1912). يقيس توزيع الثروة. المقياس: 0 (الجميع متساوون) إلى 1 (شخص واحد يملك كل شيء). يُستخدم من قِبل البنك الدولي وOECD والأمم المتحدة. لا تُبلغ المرحلة 3 (النضج) إلا بمليون إنسان ومعامل جيني أقل من 0.30.',
  'gini-calc-title':'كيف يتم حساب مؤشر Aequitas؟','gini-calc-text':'تُجمع كل أرصدة AEQ للبشر المُتحقَّق منهم. تحسب الصيغة متوسط الفرق المطلق بين كل أزواج الأرصدة الممكنة، مُطبَّعاً بمربع عدد السكان (n²) ومتوسط الرصيد (x̄). النتيجة 0–1 مضروبة في 100 = مؤشر Aequitas. تحسبه العقدة من الأرصدة الحالية؛ وبعد كل صرف يومي للدخل الأساسي تُحفظ لقطة للرسم البياني التاريخي.',
  'gini-why-title':'لماذا جيني — ولا مقياس أبسط؟','gini-why-text':'نسبة بسيطة بين الأغنى والأفقر سهلة التلاعب: قد تُظهر 10,000 محفظة تفاوتاً ضئيلاً بينما 90% من AEQ في 100 يد — معامل جيني يكشف ذلك والنسبة لا تكشفه. إنه يلخّص التوزيع الكامل بين جميع البشر المُتحقَّق منهم في رقم واحد يمكن لأي أحد إعادة حسابه. إنه قياس لا أداة تحكّم: المراحل وسقف الثروة تتبع عدد البشر المسجّلين، وقواعد إعادة التوزيع ثابتة في البروتوكول. لا يستطيع أحد تغيير القراءة.',
  'curr-idx':'المؤشر الحالي','bar-0':'0 — مساواة مثالية','bar-100':'100 — أقصى عدم مساواة','wcap-lbl':'سقف الثروة الحالي:','wcap-mult':'المضاعف:','wcap-avg':'الحصة العادلة:',
  'phases-desc':'يستخدم حد الأفراد في المرحلة 0 مضاعِف بدء: max(5, min(N, 25))× الحصة العادلة (1,000 AEQ لكل شخص). مع 1–4 أشخاص: 5×. كل شخص جديد يضيف 1×. من 25 شخصًا: ثابت عند 25× = 25,000 AEQ إلى الأبد. كل الانتقالات تتم تلقائيًا حسب عدد الأشخاص. الحد يسري على الأفراد فقط: الشركات ليس لها حد ثابت وتدفع بدلًا منه اقتطاع المال الراكد؛ والعناوين الأخرى تحتفظ بـ 1,000 AEQ كحد أقصى.',
  'wealth-cap-explain':'حد الأفراد في المرحلة 0 (البدء) هو max(5, min(N, 25))× الحصة العادلة البالغة 1,000 AEQ، حيث N = عدد الأشخاص المسجلين. 1–4 أشخاص: 5×. كل شخص جديد يضيف 1×. من 25: 25× = 25,000 AEQ إلى الأبد. الشركات ليس لها حد ثابت (تدفع اقتطاع المال الراكد)؛ والعناوين الأخرى تحتفظ بـ 1,000 AEQ كحد أقصى.',
  'p0':'التأسيس · أقل من 100 إنسان · سقف الثروة: max(5,min(N,25))× المتوسط · ينزلق من 5× إلى 25× حتى الإنسان الخامس والعشرين · نشط حاليًا',
  'p1':'النمو · 100–10,000 إنسان · سقف الثروة: 25× الحصة العادلة = 25,000 AEQ',
  'p2':'الاستقرار · 10,000–1M إنسان · سقف الثروة: 25× الحصة العادلة = 25,000 AEQ',
  'p3':'النضج · أكثر من مليون شخص ومعامل جيني أقل من 0.30 · سقف الثروة: 25× الحصة العادلة = 25,000 AEQ',
  'gini':'معامل جيني','gini-desc':'0 = متساوٍ · 1 = غير متساوٍ',
  'supply-desc':'دائماً = البشر × 1,000 AEQ',
  'phase':'مرحلة البروتوكول','phase-desc':'يتقدم تلقائياً بعدد البشر',
  'humans-desc':'تسجيلات موثّقة بالوجه',
  'pools-title':'مجمعات إعادة التوزيع',
  'pools-desc':'تذهب رسوم التحويل بنسبة 100% إلى الدخل الأساسي. تُقسم رسوم المبادلة: 40% للمدققين / 30% لمزودي السيولة / 30% للدخل الأساسي. واقتطاع المال الراكد واقتطاع الخروج البالغ 2% وما يتجاوز الحد تذهب بنسبة 100% إلى الدخل الأساسي. لا يمكن لأحد الدفع من صندوق، ولو بمفتاحه؛ البروتوكول وحده يوزّع، يوميًا.',
  'vel-pool':'مجمع المدققين','vel-pool-desc':'40٪ من رسوم المبادلة → يحصل كل إنسان موثّق يشغّل مدققًا على حصة متساوية، مرجّحة فقط بعدد الدقائق التي كانت فيها عقدته متصلة في ذلك اليوم.',
  'liq-pool':'مجمع السيولة','liq-pool-desc':'30٪ من رسوم المبادلة → لمزوّدي سيولة AEQ/tUSD بنسبة حصتهم. سيولة أعمق = أثر سعري أقل على الجميع.',
  'ubi-pool':'مجمع UBI','ubi-pool-desc':'100% من رسوم التحويل + 30% من رسوم المبادلة + 100% من اقتطاع المال الراكد واقتطاع الخروج وما يتجاوز الحد ← يُقسم بالتساوي على جميع الأشخاص الموثَّقين كل 24 ساعة.',
  'phases-title':'مراحل البروتوكول',
  'demurrage-title':'اقتطاع المال الراكد: حافز على التداول',
  'demurrage-desc':'منذ 26 سبتمبر 2026 تدفع الأموال الراكدة رسمًا صغيرًا يتوقف على نوع الحساب. تبقى الحياة اليومية والادخار العادي بمنأى، ويذهب الرسم بنسبة 100% إلى الدخل الأساسي.',
  'dem-rate-k':'النسب','dem-rate-v':'الأفراد: 0.5%/شهريًا فوق 5,000 AEQ · الشركات: 0.5%/شهريًا فوق 1.5 شهر من المبيعات، و1% فوق 3 أشهر · العناوين الأخرى: 1%/شهريًا',
  'dem-grace-k':'المبالغ المعفاة','dem-grace-v':'الأفراد: 5,000 AEQ من المدخرات · الشركات: مبيعات 1.5 شهر، 2,000 AEQ على الأقل؛ في الأشهر الستة الأولى لا أكثر أبدًا من شخص (حتى 25,000 AEQ)، مرة لكل شخص في السنة',
  'dem-reset-k':'المبيعات','dem-reset-v':'متوسط آخر 90 يومًا، أو آخر 12 شهرًا إن كان أعلى (الأعمال الموسمية). تُحتسب المشتريات حتى 9,000 AEQ لكل شخص في كل ربع سنة؛ وبين الشركات يُحتسب الفائض فقط، فلا تضيف الدوائر شيئًا؛ ولا تُحتسب الأجور والمدفوعات الخاصة والتحويل إلى AEQ',
  'dem-dest-k':'AEQ المتلاشي يذهب إلى','dem-dest-v':'مجمع UBI (100%) — يُوزَّع بالتساوي على جميع البشر',
  'dem-warn-k':'الشفافية','dem-warn-v':'يُعرض الاقتطاع الشهري المتوقع لكل عنوان (/api/wirtschaft/konto)؛ ويُسوّى مرة يوميًا قبل صرف الدخل الأساسي',
  'story-title':'قصة Aequitas',
  'nodes-title':'العقد النشطة — طوبولوجيا الشبكة الحالية',
  'nodes-desc':'تعمل شبكة Aequitas على عدة عقد موزعة جغرافياً (العدد الحالي أعلاه)، تشارك في إنتاج الكتل والمزامنة وخدمة API.',
  'run-node-title':'قم بتشغيل عقدتك الخاصة','run-node-desc':'يستطيع كل إنسان مسجَّل تشغيل عقدة Aequitas — بلا رهن، وبلا معرفة بالعملات الرقمية، وبأمر واحد. تحتفظ العقدة بالسلسلة كاملة وتفحص كل كتلة بنفسها. تربطها بنفسك بتأكيد واحد في التطبيق؛ ولا يصل المفتاح الخاص لمحفظتك إلى الخادم أبداً. <strong style="color:var(--text)">إنسان واحد، مدقّق واحد:</strong> تُرفض العقدة التي لا يكون مشغّلها إنساناً مسجَّلاً. يقبل المشغّل منتجي الكتل يدوياً اليوم، إلى أن تعيد كل عقدة حساب كل قيمة في الكتلة بنفسها. ويتلقون يومياً حصة من صندوق المدققين (40% من جميع رسوم المبادلة)، مرجَّحة فقط بدقائق اليوم التي شاركت فيها عقدتهم.',
  'bootstrap-title':'ربط عقدة جديدة','bootstrap-desc':'لا توجد نقطة دخول لإعدادها — عناوين المتحققين مدمجة في البرنامج. تسجّل عقدتك نفسها تلقائياً وتزامن حالة السلسلة كاملة وتشارك في إنتاج الكتل. عيّن PRIMARY_NODE_URL فقط إذا أردت عمداً تثبيت نقطة دخول محددة.',
  'tech-title':'المواصفات التقنية','mm-config':'إعداد MetaMask',
  'k-lang':'اللغة','k-src':'المصدر','evm-yes':'نعم — JSON-RPC /rpc · متوافق مع MetaMask',
  'proto-label':'بروتوكول Aequitas V8 — وثائق تقنية',
  'ca-title':'عناوين العقود',
  'ca-text':'السلسلة: Aequitas Chain (Chain ID: <span class="aeq-cid-voll">—</span>)<br>RPC: __RPC__<br><br>BioVerifier: 0xc369D27b49DE017d113Bbcb9A1884a9e745B6BE2<br>AequitasV8: 0x20D271028f32577FCd07b4583A8e0E4eBBdB4F78',
  'ca-desc':'يحتفظ AequitasV8 بسجل البشر: كل nullifier وكل commitment مرة واحدة فقط، ومن هو إنسان مسجَّل. كما يعرض الأرصدة للمحافظ (عرض ERC-20). وكل ما عدا ذلك — الأرصدة والدخل الأساسي وحد الثروة والرسوم والاقتطاعات — تقيّده السلسلة نفسها (Go L1): التحويل إلى العقد يُعترض قبل EVM ويُقيَّد هناك في أقل من ثانية، بلا غاز EVM، ورسوم 0.1%.<br><br>يحتاج التسجيل إلى ثلاثة أشياء: إثبات معرفة صفرية Groth16 يُنشأ على الهاتف، وشهادات موقَّعة من فحص الوجه، وتوقيع الشخص نفسه (EIP-712) على هذا الإثبات بعينه وهذه الشبكة ومهلة زمنية. يتحقق عقد BioVerifier من الإثبات على السلسلة في نحو 10 ميلي ثانية، وترفض السلسلة أي nullifier رأته من قبل — دون أن تعرف أبدًا اسمًا أو هوية أو بيانات حيوية.<br><br>الجديد هنا: ليس للسجل مالك ولا وظيفة إدارة ولا مسار ترقية، والشيفرة التي تنفّذه مفتوحة ويمكن إعادة بنائها من هذا المستودع. ما زال تشغيل العقد نفسها يتطلب الثقة، والطريقة الصادقة لتقليل ذلك هي المزيد من المدقّقين والمحقِّقين المستقلين، لا جملة أقوى هنا.',
  'poa-title':'1. إثبات الحياة','poa-text':'<p>عند وفاة الأشخاص، تعود AEQ الخاصة بهم تدريجياً إلى المجتمع عبر مجمع UBI بدلاً من ضياعها للأبد.</p>',
  'poa-box':'السنوات 0–2: استخدام طبيعي<br>السنة 2: تحذير 1 — الحارس يمكنه الرد<br>السنة 2+60 يوم: تحذير 2<br>السنة 2+120 يوم: تحذير 3<br>السنة 2+180 يوم: AEQ في ضمان شخصي<br>السنة 4: إذا لا يزال خاملاً — يعود لمجمع UBI',
  'guard-text':'<p>حارس موثوق (إنسان موثق آخر) يمكنه تأكيد أن شخصاً ما لا يزال حياً، دون أي حقوق مالية.</p>',
  'guard-box':'حارس واحد لكل إنسان · يجب أن يكون إنساناً موثقاً<br>الحارس يمكنه فقط استدعاء confirmAlive() · صفر حقوق مالية<br>الحارس لا يمكنه تحريك الأموال · الحد الأقصى 3 · Timelock 7 أيام',
  'dem-title':'3. اقتطاع المال الراكد: آلية ضد الاكتناز',
  'dem-box':'الأفراد: 0.5%/شهريًا فقط على الجزء فوق 5,000 AEQ؛ الحياة اليومية والادخار لا يُمسّان<br>الشركات: حتى 1.5 شهر من المبيعات مجانًا (2,000 AEQ على الأقل)، ثم 0.5%/شهريًا، وفوق 3 أشهر من المبيعات 1%/شهريًا<br>العناوين الأخرى: 1%/شهريًا، بحد أقصى 250 AEQ<br>تُسوّى يوميًا، 100% إلى الدخل الأساسي (لا تُحرق)',
  'dem-text':'<p>سابقة تاريخية: استخدمت تجربة فورغل (النمسا، 1932) عملة برسوم ركود وخفّضت البطالة بنسبة 25% في عام واحد. وتعمل عملة كيمغاور (ألمانيا، 2003) بنجاح منذ أكثر من 20 عامًا بآلية مماثلة.</p><p>تسري هذه القواعد منذ 26 سبتمبر 2026 وتنطبق دون تغيير على الشبكة التي أُعيد تشغيلها في 30 سبتمبر 2026.</p>',
  'cap-title':'4. سقف الثروة','cap-box':'حد الأفراد: max(5,min(N,25))× الحصة العادلة (1,000 AEQ)<br>1–4 أشخاص: 5× · +1× لكل شخص · من 25: 25× إلى الأبد<br>يُعاد توزيع الفائض فورًا · الشركات: لا حد ثابت، بل اقتطاع المال الراكد · العناوين الأخرى: 250 AEQ كحد أقصى',
  'ubi-title':'5. الدخل الأساسي الشامل','ubi-box':'المصادر: رسوم التحويل (100%) · رسوم المبادلة (30%) · اقتطاع المال الراكد · اقتطاع الخروج (2%) · ما يتجاوز الحد · أمانة الخمول<br><br>يوميًا: يُقسم صندوق الدخل الأساسي بالتساوي على جميع الأشخاص المسجلين. بعد كل توزيع يعود إلى الصفر ويمتلئ باستمرار.',
  'inf-title':'6. لا تضخم خوارزمي','inf-box':'القاعدة الوحيدة التي تُنشئ AEQ جديدًا: تسجيل إنسان موثَّق جديد.<br><br>إجمالي العرض = البشر الموثَّقون × 1,000 AEQ<br><br>بصراحة، خلال النسخة التجريبية: يطبّق هذه القاعدة العقدةُ التي تُنتج الكتل، وهي اليوم عقدة واحدة للمشغّل مع خدمة مطابقة واحدة. لا تستطيع العقد الأخرى بعدُ أن تتحقق بنفسها من أن التسجيل اجتاز فحص الوجه. وإلى أن يصبح هذا الفحص جزءًا من الإجماع، يستطيع المشغّل إنشاء AEQ. لم تكن هناك حصة للمؤسسين.',
  'btn-download-app':'تحميل تطبيق AEQUITAS',
  'swap-title':'🔄 تبادل AEQ ↔ tUSD','swap-sub':'تبادل AEQ مع tUSD (دولار اختبار محاكى) عبر مجمع السيولة الأصلي. رسوم المبادلات 0.1%؛ والتحويلات العادية تدفع أيضاً رسوم بروتوكول 0.1% تذهب كاملة إلى الدخل الأساسي (بدون غاز EVM).',
  'swap-priv-bar':'🔒 رسوم مبادلة 0.1% · تحويلات AEQ برسوم بروتوكول 0.1% (بدون غاز EVM) · tUSD اختبار',
  'swap-your-aeq':'AEQ لديك','swap-your-tusd':'tUSD لديك',
  'swap-fee-est':'رسوم البروتوكول (0.1%)','swap-details-hdr':'تفاصيل التبادل',
  'swap-out-lbl':'ستحصل على (تقريباً)','swap-impact-lbl':'تأثير السعر','swap-rate-lbl':'سعر الصرف',
  'swap-depth-lbl':'تكوين المجمع','amm-title':'x × y = k — AMM ذو الجداء الثابت',
  'amm-text':'عند التبادل، تزداد احتياطيات AEQ وتنخفض احتياطيات tUSD — جداؤها يبقى دائماً مساوياً لـ k. التبادلات الكبيرة تسبب تأثيراً أكبر على السعر.',
  'swap-btn-go':'🔄 تبادل',
  'swap-log-hint':'// ربط محفظة للتبادل...',
  'swap-no-liquidity':'لا يوجد tUSD بعد?','swap-faucet-desc':'البشر المسجلون يمكنهم المطالبة بـ tUSD اختبار مرة واحدة','swap-btn-faucet':'💧 المطالبة بـ tUSD الاختبار',
  'swap-addliq-title':'توفير السيولة','swap-addliq-desc':'كن أول من يودع — نسبتك تحدد السعر الأولي.','swap-btn-addliq':'💧 إضافة سيولة',
  'swap-lp-title':'مركز LP الخاص بك','swap-lp-share':'حصة المجمع','swap-lp-withdrawable':'قابل للسحب',
  'swap-lp-pct-label':'% من مركزك','swap-lp-youget':'ستحصل على','swap-btn-removeliq':'🔥 سحب السيولة',
  'swap-pool-title':'AEQ / tUSD — حالة المجمع',
  'swap-pool-aeq':'احتياطي AEQ','swap-pool-tusd':'احتياطي tUSD','swap-pool-price':'السعر الفوري',
  'swap-fee-bps':'رسوم المبادلة',
  'swap-pools-addr-title':'عناوين مجمعات التوكينوميكس',
  'swap-validators':'المدققون (40%)','swap-lps':'مزودو السيولة (30%)','swap-ubi':'مجمع UBI (30%)','swap-treasury':'الخزينة (0%)',
  'ubi-hero-title':'الدخل الأساسي الشامل — مجمع UBI',
  'ubi-hero-sub':'يتراكم — الدفعة التالية توزَّع بالتساوي على جميع البشر الموثقين خلال:',
  'ubi-hero-sub-empty':'الصندوق فارغ منذ آخر صرف في الساعة 20:00. يمتلئ من رسوم التحويل ورسوم المبادلة (30% من 0.1%) واقتطاع المال الراكد واقتطاع الخروج وما يتجاوز الحد.',
  'ubi-time-bar-lbl':'الوقت حتى الدفعة اليومية (20:00 بتوقيت برلين)',
  'ubi-bal-lbl':'رصيد المجمع الحالي','ubi-hero-desc':'مقسَّم بالتساوي · يُدفع كل 24 ساعة · يُصفَّر المجمع · لا يشترط رصيد أدنى',
  'ubi-how-fills':'كيف يمتلئ مجمع UBI',
  'ubi-src-swap':'رسوم المبادلة','ubi-src-swap-d':'كل مبادلة AEQ↔tUSD تساهم بـ 30% من رسومها. المزيد من التداول = امتلاء أسرع.',
  'ubi-src-dem':'اقتطاع المال الراكد','ubi-src-dem-d':'الأفراد فوق 5,000 AEQ (0.5%/شهريًا)، والشركات فوق 1.5 شهر من المبيعات (0.5–1%/شهريًا)، والعناوين الأخرى (1%/شهريًا). تُسوّى يوميًا، و100% تذهب إلى الدخل الأساسي. اعتبارًا من 26 سبتمبر 2026.',
  'ubi-src-cap':'فائض السقف','ubi-src-cap-d':'الأشخاص فوق السقف (25 ضعف الحصة العادلة = 25,000 AEQ؛ وأقل ما دام عدد المسجّلين أقل من 25: ‏1,000 AEQ لكل إنسان، و5,000 على الأقل) يُعاد توزيع الفائض لديهم فوراً. 100% يذهب إلى الدخل الأساسي. الشركات ليس لها سقف ثابت.',
  'pools4-header':'مجمعات إعادة التوزيع الثلاثة',
  'ubi-see-above':'انظر العد التنازلي أعلاه','ubi-timer-above':'⏰ العد التنازلي معروض أعلاه',
  'usp-headline':'لأول مرة في التاريخ — الجميع يبدأ على قدم المساواة',
  'usp-sub':'إذا كان لديك هاتف أندرويد فأنت مؤهل. بدون بنك، بدون معرفة بالعملات المشفرة، بدون استثمار.',
  'usp-c1-title':'رسوم 0.1% · بلا غاز EVM','usp-c1-desc':'لا حاجة إلى غاز ETH/MATIC للتسجيل. تدفع التحويلات رسوم بروتوكول 0.1% (مباشرة من العقدة) — وليست «مجانية إلى الأبد».',
  'usp-c2-title':'1,000 AEQ لكل إنسان','usp-c2-desc':'مليارديراً كنت أو مزارع كفاف — يحصل الجميع على 1,000 AEQ بالضبط. لا أكثر ولا أقل. البداية نفسها للجميع، مثبتة في الكود.',
  'usp-c3-title':'متاح للجميع','usp-c3-desc':'بدون حساب مصرفي، بدون بطاقة ائتمان، بدون هوية رسمية، بدون أجهزة إضافية — فقط الكاميرا الموجودة أصلاً في هاتفك الأندرويد.',
  'usp-c4-title':'UBI يومي إلى الأبد','usp-c4-desc':'بعد التسجيل تشارك تلقائياً في جولة الدخل الأساسي اليومية دون أي إجراء. يُوزَّع ما أدخلته الرسوم وسقف الثروة في الصندوق المشترك — وفي الأيام الهادئة قد يكون قليلاً أو لا شيء.',
  'v7-intro-title':'ما هو AequitasV8؟',
  'v7-intro-text':'لعقد AequitasV8 مهمتان فقط: سجل البشر، وعرض الأرصدة بصيغة ERC-20 للمحافظ. يحمل كل تسجيل توقيع الشخص نفسه (EIP-712)، مرتبطًا بهذه الشبكة وهذا الإثبات ومهلة زمنية — التوقيع السابق لإعادة التشغيل في 30 سبتمبر 2026 لا يسري هنا. لا مالك، ولا وظيفة إدارة، ولا ترقية. تقيّد السلسلة نفسها الأرصدة والدخل الأساسي والرسوم (Go L1)، وكذلك التحويلات (بلا غاز EVM، رسوم 0.1%).',
  'swap-sell-label':'بيع','swap-receive-label':'استلام',
  'guard-title':'🛡 نظام الوصي','guard-my-lbl':'وصيّي','guard-none':'لا يوجد',
  'guard-set-lbl':'تعيين / تغيير الوصي','guard-set-hint':'يجب أن يكون إنساناً مسجلاً في Aequitas · قفل زمني لمدة 7 أيام · الوصي يستطيع فقط تأكيد حياتك، لا الوصول إلى الأموال · الحد الأقصى 3 محميين لكل وصي',
  'guard-confirm-lbl':'تأكيد الحياة (بصفة وصي)','guard-confirm-hint':'إذا لم يستطع محميّك الوصول إلى محفظته، أكّد حياته لمنع نقل أمواله إلى الضمان بعد 910 يوماً من الخمول.','guard-recover-btn':'🔓 استرداد من الضمان',
  'faq-title':'❓ الأسئلة الشائعة','faq-q1':'هل بياناتي البيومترية آمنة؟','faq-a1':'يُلتقط وجهك ويُرسل إلى خدمات المطابقة المستقلة (واحدة حالياً) — فهذه هي الطريقة الوحيدة للتحقق من «شخص واحد، حساب واحد». تُحذف الصورة والوصف الكامل للوجه خلال ثوانٍ؛ ولا يُحفظان. ما يُحفظ هو مستخلص من 64 بايت (512 قيمة نعم/لا): لا يمكن إعادة بناء الوجه منه، لكنه يتعرّف على الشخص العائد، لذا يُعامل كبيانات بيومترية. حدّ صريح نذكره ولا نخفيه: كل خدمة تحتفظ بالمستخلص كاملاً. وضع التقسيم، الذي لا تحتفظ فيه أي خدمة بالمستخلص كاملاً، مبني ومختبر، لكنه ليس بعد الفحص الملزِم.',
  'faq-q1b':'هل يثبت التسجيل أنني شخص حقيقي وفريد؟','faq-a1b':'أفضل مما استطاعه مفتاح الجهاز قط، ولا يمكن إثباته برقم بعد. تقارن الوجهَ خدماتُ مطابقة مستقلة يجب أن توافق أغلبيتها (منذ 3 أكتوبر 2026 لا تعمل إلا واحدة، بحد أقصى 25 تسجيلاً جديداً في اليوم)، ويرفض خادم الإثباتات أي تسجيل بلا شهادتها الموقَّعة — فيُكشف الشخص نفسه على هاتف ثانٍ، وهو ما لم يستطعه مفتاح الجهاز قط. ومنذ إعادة التشغيل في 30 سبتمبر 2026 ينطبق هذا على كل حساب. حدّ مُعلن: معدل الخطأ غير محدد — فالعتبة لم تُعايَر على التقاطات حقيقية، وهذا يحتاج إلى نحو 1,000 زوج من المنتحلين. إثبات الحياة: مهمة النظرة وحدها ملزِمة اليوم؛ وتُقاس إشارات أقوى ويجري معايرتها. على المدى البعيد ستعتمد Aequitas على مسح قزحية العين لضمان شخص واحد، تسجيل واحد فعلاً. ويجري العمل الآن على كيفية تنفيذ ذلك بموثوقية ومع حماية الخصوصية؛ ولم يُحسم بعد أمر الأجهزة والتوقيت.',
  'faq-q2':'هل يمكنني التسجيل بمحفظة مختلفة لاحقاً؟','faq-a2':'لا يمكنك التسجيل من جديد، لكن يمكنك الانتقال. التسجيل يخص محفظة واحدة فقط: الـ nullifier المشتق من وجهك يُستخدم مرة واحدة. إذا فقدت محفظتك، تنقل صفتك كإنسان إلى محفظة جديدة في التطبيق بوجهك («استعادة الحساب»): فورًا برمز الاسترداد، وإلا بعد 14 يومًا يمكن خلالها للمحفظة القديمة الاعتراض. يبقى الرصيد في المحفظة القديمة، ولا توجد منحة بدء ثانية.',
  'faq-q3':'ماذا يحدث إذا فقدت هاتفي؟','faq-a3':'ترتبط AEQ بمفتاحك الخاص لا بهاتفك: بعبارة الاسترداد تصل إلى محفظتك من أي جهاز. إذا فقدت عبارة الاسترداد أيضًا، تنقل صفتك كإنسان إلى محفظة جديدة بوجهك: فورًا برمز الاسترداد (يعرضه التطبيق مباشرة بعد التسجيل؛ رمز واحد فقط لكل محفظة ولا يمكن تغييره)، وإلا بعد 14 يومًا. لكن رصيد المحفظة القديمة يضيع حينها.',
  'path-title':'اختر مسارك','path-human-title':'أنا إنسان','path-human-desc':'أريد التسجيل وتلقي 1,000 AEQ والانضمام إلى شبكة الدخل الأساسي.','path-human-steps':'1. نزّل تطبيق Aequitas لأندرويد<br>2. أجرِ فحص الوجه الحي القصير في التطبيق<br>3. اربط MetaMask<br>4. استلم 1,000 AEQ فور اجتياز الفحص',
  'path-node-title':'أنا مشغّل عقدة','path-node-desc':'أريد تشغيل عقدة كاملة والمشاركة في إنتاج الكتل والكسب من مجموعة المتحققين 40%.','path-node-steps':'1. سجّل كإنسان في التطبيق (مطلوب)<br>2. استأجر خادم لينكس صغيراً<br>3. الصق أمراً واحداً — يسأل فقط عن عنوان محفظتك<br>4. أكّد الطلب في التطبيق (تبويب العقدة)<br>5. بعد قبولك منتجاً للكتل: حصة يومية من صندوق المدققين',
  'path-dev-title':'أنا مطوّر','path-dev-desc':'أريد البناء على Aequitas أو دمج API أو المساهمة في البروتوكول.','path-dev-steps':'1. JSON-RPC متوافق مع EVM<br>2. معرّف السلسلة: <span class="aeq-cid">—</span> · RPC: /rpc<br>3. OpenAPI: /api/* نقاط النهاية<br>4. المقاييس: /metrics (Prometheus)',
  'story-flow-title':'مخطط تدفق رمز AEQ','story-topo-title':'طوبولوجيا الشبكة — الحالة الراهنة',
  'swap-price-title':'AEQ / tUSD — السعر المباشر','swap-price-desc':'سعر فوري مشتق من احتياطيات المجموعة (x·y=k). يتحدث كل 8 ثوانٍ.','swap-price-empty':'لا توجد بيانات مجموعة بعد — أضف سيولة لرؤية مخطط السعر.',
  'k-zkp':'نظام ZKP','k-hash':'نظام التجزئة','k-sybil-prot':'حماية سيبل',
  
  
  's-validators':'المدققون النشطون',
  'expl-heading':'مستكشف الكتل'},
hi:{
  'g-full-guide':'📘 पूरी मार्गदर्शिका (GitHub, जर्मन में)',
  'g-need-t':'आपको क्या चाहिए',
  'g-ssh-t':'चरण 1 — अपने सर्वर से जुड़ें',
  'g-ssh-d':'किसी भी प्रदाता से Ubuntu 22.04 या 24.04 वाला सर्वर किराये पर लें; IP पता और पासवर्ड ई-मेल से आते हैं। Windows पर “PowerShell” खोलें, Mac पर “Terminal”, नीचे की पंक्ति अपने सर्वर के IP पते के साथ लिखें और पासवर्ड डालें। पासवर्ड लिखते समय स्क्रीन पर कुछ नहीं दिखता — यह सामान्य है।',
  'g-paste-t':'चरण 2 — तीन पंक्तियाँ चिपकाएँ',
  'g-check-t':'क्या यह चल रहा है?',
  'g-update-t':'अपडेट करना',
  'g-safe-t':'एक फ़ाइल का बैकअप लें',
  'g-help-t':'अगर कुछ ठीक न हो',
  'ng-kopf':'एक कमांड · क्रिप्टो का ज्ञान ज़रूरी नहीं · लगभग 20 मिनट, ज़्यादातर इंतज़ार',
  'ng-need-d':'<strong style="color:var(--text)">एक किराये का Linux सर्वर (VPS)</strong>, जिसमें Ubuntu 22.04 या 24.04 हो, सार्वजनिक IPv4 पता हो और पोर्ट 8080 व 4001 खुले हों। <strong style="color:var(--text)">न्यूनतम हार्डवेयर, बिना किसी अपवाद के:</strong> मौजूदा पीढ़ी के 4 CPU कोर, 8 GB RAM, NVMe SSD पर 40 GB खाली जगह। ज़्यादातर प्रदाताओं के यहाँ इसका ख़र्च महीने में लगभग 10–15 € है। <strong style="color:var(--text)">फ़ोन पर Aequitas ऐप</strong>, जिसमें आपका पंजीकरण पूरा हो। बस इतना ही: न डोमेन, न MetaMask, न कॉपी करने को कोई निजी कुंजी। आपका वॉलेट, उसकी शब्द-सूची और उसकी निजी कुंजी कभी सर्वर पर नहीं जाती, सिर्फ़ उसका पता जाता है।<br><br><strong style="color:var(--text)">बहुत कमज़ोर हार्डवेयर अपने-आप अस्वीकार कर दिया जाता है।</strong> यह तीन जगह होता है, किसी इंसान के फ़ैसले के बिना: (1) इंस्टॉल से पहले स्क्रिप्ट कोर, मेमोरी और खाली जगह जाँचती है और कुछ भी न्यूनतम से कम हो तो रुक जाती है। (2) चालू होने के बाद नोड ख़ुद को मापता है। उसे प्रति सेकंड कम से कम 20,000 हस्ताक्षर जाँच और हर डेटाबेस कमिट के लिए अधिकतम 5 ms चाहिए, वरना स्क्रिप्ट उसे रोक देती है। (3) पंजीकरण के समय नेटवर्क अपनी गणना-परीक्षा से सर्वर को एक बार फिर मापता है। जो सर्वर इसमें विफल हो, उसे वैलिडेटर के रूप में अस्वीकार कर दिया जाता है और नोड रोक दिया जाता है। कारण: बहुत धीमा वैलिडेटर सबके लिए हर ब्लॉक को धीमा कर देता है।',
  'ng-s2-d':'तीनों पंक्तियाँ कॉपी करें, विंडो में चिपकाएँ और Enter दबाएँ। पहली Docker इंस्टॉल करती है, दूसरी Aequitas लाती है, तीसरी सब कुछ सेट करती है। स्क्रिप्ट ऐप से <strong style="color:var(--text)">आपका वॉलेट पता</strong> पूछती है (“प्राप्त करें” के नीचे, 0x से शुरू) और आपसे सर्वर का IP पता पुष्टि करवाती है। फिर वह नेटवर्क से पढ़ी गई ब्लॉक-उत्पादकों की सूची दिखाती है। इसे <code style="color:var(--teal)">aequitas.digital/api/status</code> पर फ़ील्ड <code style="color:var(--teal)">produzenten</code> से मिलाएँ और y से पुष्टि करें। इसके बाद वह नोड को ख़ुद बनाती और चालू करती है; पहली बार में लगभग 10 मिनट लगते हैं।',
  'ng-s3-t':'चरण 3 — ऐप में पुष्टि करें',
  'ng-s3-d':'अंत में विंडो में छह अंकों की एक जाँच-संख्या दिखती है। ऐप में <strong style="color:var(--text)">नोड</strong> टैब खोलें: वहाँ आपके सर्वर का अनुरोध एक संख्या के साथ दिखता है। केवल अगर संख्या बिल्कुल वही हो, तो <strong style="color:var(--text)">पुष्टि करो</strong> दबाएँ। आपका वॉलेट दो बार तक हस्ताक्षर माँगता है — एक नोड को आपसे जोड़ता है, दूसरा उसे चेन के वैलिडेटर रजिस्टर में दर्ज करता है। दोनों मुफ़्त हैं और कोई पैसा नहीं हिलाते। ऐप जाँचता है कि अनुरोध आपके वॉलेट के लिए बना है और नोड के पास सच में दिखाई गई कुंजी है — अनजान या बदला हुआ अनुरोध आपके हस्ताक्षर से पहले ही अस्वीकार हो जाता है। स्क्रिप्ट पुष्टि खुद पहचानती है और नोड को फिर से शुरू करती है। कुछ कॉपी या टाइप नहीं करना।',
  'ng-s4-t':'चरण 4 — ब्लॉक उत्पादक के रूप में प्रवेश',
  'ng-s4-d':'आपका नोड अब पूर्ण प्रेक्षक के रूप में चल रहा है: यह पूरी चेन रखता है और हर ब्लॉक ख़ुद जाँचता है। ब्लॉक उत्पादकों को संचालक अभी भी हाथ से शामिल करता है — जब तक हर नोड ब्लॉक का हर मान ख़ुद नहीं गिनता, एक दुर्भावनापूर्ण उत्पादक पैसा बना सकता था। अपने नोड का हस्ताक्षर पता (स्क्रिप्ट दिखाती है) मुखपृष्ठ पर दिए Telegram समूह में भेजें। यह जाँच पूरी होते ही प्रवेश की ज़रूरत ख़त्म हो जाएगी और नोड वाला हर पंजीकृत व्यक्ति अपने आप उत्पादक बन जाएगा।',
  'ng-check-d':'दोनों संख्याएँ कुछ ब्लॉकों के अंतर के साथ बराबर होनी चाहिए। लॉग देखने के लिए: <code style="color:var(--teal)">docker compose logs -f node</code> — Ctrl+C केवल दृश्य बंद करता है, नोड चलता रहता है।',
  'ng-update-d':'रीस्टार्ट के बाद नोड अपने आप लौट आता है और जो छूटा उसे पकड़ लेता है।',
  'ng-safe-d':'.env फ़ाइल में आपके नोड की कुंजियाँ हैं। इसे अपने कंप्यूटर पर कॉपी करें (नीचे की पंक्ति, वहीं चलाएँ)। खो जाए तो नोड को नई पहचान मिलती है: फिर से जोड़ना और फिर से प्रवेश लेना होगा। नए सर्वर पर जा रहे हैं? पुरानी .env साथ ले जाएँ, सब कुछ पहले जैसा रहेगा।',
  'ng-help-d':'<strong style="color:var(--text)">“not a registered human”</strong> — पहले ऐप में पंजीकरण करें। <strong style="color:var(--text)">“No confirmation from the app”</strong> — <code style="color:var(--teal)">bash einrichten.sh</code> फिर से चलाएँ और ऐप के नोड टैब में फिर से पुष्टि करें। <strong style="color:var(--text)">ऐप: “दूसरे वॉलेट के लिए बना”</strong> — सेटअप में आपने दूसरा पता डाला; ऐप में दिखे पते से फिर से सेटअप करें। <strong style="color:var(--text)">ऊँचाई पीछे रह जाती है</strong> — प्रदाता के फ़ायरवॉल में पोर्ट 8080 और 4001 खोलें। फिर भी अटके? Telegram समूह में पूछें — कभी भी निजी कुंजी या .env फ़ाइल न भेजें।',
  'vg-kopf':'एक कमांड · एक सवाल · लगभग 20 मिनट, ज़्यादातर डाउनलोड',
  'vg-need-d':'<strong style="color:var(--text)">एक किराये का Linux सर्वर (VPS)</strong>, जिसमें Ubuntu 22.04 या 24.04 हो, सार्वजनिक IPv4 पता हो और पोर्ट 80 व 443 खुले हों। <strong style="color:var(--text)">न्यूनतम हार्डवेयर:</strong> 2 CPU कोर, 4 GB RAM, SSD पर 40 GB खाली जगह। चेहरे के मॉडल समेत प्रोग्राम अकेले लगभग 5 GB का है। <strong style="color:var(--text)">बहुत कमज़ोर हार्डवेयर अपने-आप अस्वीकार कर दिया जाता है:</strong> इंस्टॉल से पहले स्क्रिप्ट कोर, मेमोरी और जगह जाँचती है और कुछ भी न्यूनतम से कम हो तो रुक जाती है। बहुत धीमी तुलना-सेवा हर पंजीकरण को इंतज़ार करवाती। <strong style="color:var(--text)">अपना डोमेन ज़रूरी नहीं:</strong> स्क्रिप्ट पता https://&lt;डैश-वाला-आपका-IP&gt;.sslip.io इस्तेमाल करती है, और सर्वर अपना HTTPS प्रमाणपत्र ख़ुद लेता है। <strong style="color:var(--text)">Aequitas ऐप में पंजीकृत।</strong> सर्वर पर सिर्फ़ आपके वॉलेट का पता जाता है। एक सत्यापक और एक वैलिडेटर एक सर्वर साझा कर सकते हैं; तब उसमें कम से कम 10 कोर, 20 GB RAM और 100 GB SSD होना चाहिए।',
  'vg-s2-d':'तीनों पंक्तियाँ कॉपी करें, विंडो में चिपकाएँ और Enter दबाएँ। स्क्रिप्ट केवल एक चीज़ पूछती है: ऐप से <strong style="color:var(--text)">आपका वॉलेट पता</strong> (“प्राप्त करें” में, 0x से शुरू)। यह <strong style="color:var(--text)">सारी कुंजियाँ आपके अपने सर्वर पर</strong> बनाती है — कभी किसी और से कुंजियाँ न लें, हमसे भी नहीं: एक ही रहस्य वाले दो सत्यापक एक गिने जाते हैं। यह नेटवर्क से मान्य समन्वयकों की सूची लेती है, प्रोग्राम डाउनलोड करती है (पहली बार लगभग 5 GB), उसे चलाती है और HTTPS सेट करती है।',
  'vg-s3-t':'चरण 3 — कुंजी स्वीकृत करें और सत्यापक बनने का आवेदन करें (ऐप में)',
  'vg-s3-d':'अंत में स्क्रिप्ट आपके वेरिफ़ायर का पता दिखाती है। ऐप खोलें: <strong style="color:var(--text)">नोड टैब → «सत्यापक» कार्ड → «कुंजी स्वीकृत करें»</strong>, अपने वेरिफ़ायर का पता डालें (https://…), «प्रमाण लाएँ» दबाएँ और अपने वॉलेट से स्वीकृत करें। फिर <strong style="color:var(--text)">सत्यापक रजिस्टर</strong> खोलें और «आवेदन करें» दबाएँ। जैसे ही दो-तिहाई सत्यापक सहमत हों, आप शामिल हैं — तब से आपका वेरिफ़ायर खुद नेटवर्क को अपनी सूचना देता है और अपने-आप उपयोग होता है। किसी को हाथ से कुछ दर्ज नहीं करना पड़ता। सर्वर बंद होने पर 30 मिनट बाद वह अपने-आप उपयोग से हट जाता है।',
  'vg-check-d':'<code style="color:var(--teal)">"status":"ok"</code> और <code style="color:var(--teal)">"sketch_seed_configured":true</code> का अर्थ है: चल रहा है, आपके अपने प्रक्षेपण के साथ। लॉग के लिए: <code style="color:var(--teal)">docker compose logs -f verifier</code>।',
  'vg-update-d':'प्रोग्राम का संस्करण स्क्रिप्ट में तय है ताकि हर सत्यापक एक ही तरह जाँचे; नया संस्करण रिपॉज़िटरी के साथ आता है।',
  'vg-safe-d':'.env फ़ाइल में आपके सत्यापक की कुंजियाँ हैं। इसे अपने कंप्यूटर पर कॉपी करें (नीचे की पंक्ति, वहीं चलाएँ)। खो जाए तो आपका सत्यापक नया हो जाता है: नई कुंजियाँ, नया प्रवेश। स्क्रिप्ट आज के सभी सत्यापकों की तरह <strong style="color:var(--text)">परीक्षण मोड</strong> में शुरू होती है (ALLOW_REAL_BIOMETRIC_DATA=false); वास्तविक संचालन के लिए अलग निर्णय और क़ानूनी अनुमति चाहिए।',
  'vg-help-d':'<strong style="color:var(--text)">“यह सर्वर बहुत कमज़ोर है”</strong>: यह ऊपर दिए न्यूनतम हार्डवेयर से कम है। बड़ा सर्वर लें। <strong style="color:var(--text)">“इमेज उपलब्ध नहीं”</strong>: डाउनलोड रुक गया, या GitHub थोड़ी देर पहुँच से बाहर था। <code style="color:var(--teal)">bash einrichten.sh</code> फिर से चलाएँ। <strong style="color:var(--text)">“पोर्ट 80 व्यस्त है”</strong>: वहाँ पहले से एक वेब सर्वर चल रहा है। अलग सर्वर लें। <strong style="color:var(--text)">“HTTPS अभी पहुँच में नहीं”</strong>: प्रदाता के फ़ायरवॉल में पोर्ट 80 और 443 खोलें, फिर <code style="color:var(--teal)">bash einrichten.sh</code> दोबारा चलाएँ। <strong style="color:var(--text)">“समन्वयक सूची पढ़ी नहीं जा सकी”</strong>: नेटवर्क थोड़ी देर पहुँच से बाहर था। बाद में फिर कोशिश करें। निजी कुंजी या .env फ़ाइल कभी किसी को न भेजें।',
  'ubi-src-exit':'निकासी कटौती','ubi-src-exit-d':'AEQ को स्टेबलकॉइन में बदलने पर 2 %। जो आपने ख़ुद जमा किया, वह मुफ़्त वापस जाता है; लोग इसके अलावा हर महीने 3,000 AEQ बिना शुल्क बदलते हैं। 100 % बुनियादी आय में जाता है। 1 अक्टू. 2026 से।',  'ubi-src-tx':'ट्रांसफ़र शुल्क','ubi-src-tx-d':'हर AEQ ट्रांसफ़र ऊपर से 0.1% देता है। लोग हर महीने पहले 1,000 AEQ मुफ़्त ख़र्च करते हैं; व्यवसाय वेतन पर कुछ नहीं देते। पूरा शुल्क यहीं आता है।','pool-badge-v':'स्वैप शुल्क का 40%','pool-badge-l':'स्वैप शुल्क का 30%','pool-badge-u':'पूरा पुनर्वितरण','pool-next':'⏰ अगला:','treasury-retired':'पुराना ख़ज़ाना 24.09.2026 से बंद है: उसे कुछ नहीं मिलता और कोई उससे भुगतान नहीं कर सकता। शेष राशि:','x-flow-1':'● ट्रांसफ़र → 100% UBI','x-flow-2':'● रुका पैसा, निकासी, सीमा → 100% UBI','x-flow-3':'● स्वैप → 30% UBI','x-flow-4':'40% वैलिडेटर · 30% LP',
  'x-consensus-ghostdag-knightdag':'◆ सर्वसम्मति: GHOSTDAG + KNIGHTDAG',
  'x-contract-code':'अनुबंध कोड',
  
  'x-network-consensus':'→ नेटवर्क / सर्वसम्मति',
  'x-node-decentralization-roadmap':'नोड विकेंद्रीकरण की योजना',
  'x-open-source-chain-logic':'शृंखला-तर्क का खुला स्रोत',
  'x-phase-0-now':'चरण 0 (अभी):',
  'x-phase-1-100-humans':'चरण 1 (100+ लोग):',
  'x-phase-2-10-000-humans':'चरण 2 (10,000+ लोग):',
  'x-phase-3-1m-humans-gini':'चरण 3 (10 लाख+ लोग और जिनी 0.30 से कम):',
  'nr-intro':'30 सितंबर 2026 के पुनः आरंभ के बाद से एक वैलिडेटर ब्लॉक बनाता है; दूसरा फ़िलहाल रुका हुआ है। वैलिडेटर नोड केवल पंजीकृत लोग चला सकते हैं — यह सुरक्षा की शर्त है। नीचे के कदम प्रोटोकॉल चरणों से जुड़े लक्ष्य हैं: प्रोटोकॉल चरण अपने आप तय करता है, पर अभी नोडों की न्यूनतम संख्या लागू नहीं करता।',
  'nr-0':'एक सर्वर ब्लॉक बनाता है, अपने डेटाबेस और अपने प्रूफ़ सर्वर के साथ; दूसरा फ़िलहाल रुका हुआ है। भरोसा खुले कोड से। कोई भी पंजीकृत व्यक्ति ऐसा नोड चला सकता है जो हर ब्लॉक ख़ुद जाँचता है — एक कमांड, कोई स्टेक नहीं। जब तक हर नोड हर मान ख़ुद दोबारा नहीं गिनता, नए ब्लॉक उत्पादक हाथ से शामिल किए जाते हैं।',
  'nr-1':'अधिक स्वतंत्र नोड संचालक; हर एक को वैलिडेटर पूल से हिस्सा मिलता है (स्वैप शुल्क का 40%)।',
  'nr-2':'लक्ष्य: कम से कम 10 स्वतंत्र नोड संचालक।',
  'nr-3':'लक्ष्य: पूरी तरह विकेंद्रित BlockDAG — कोई अकेला संचालक चेन को सेंसर या बंद नहीं कर सकता।',
  'nr-outro':'चरण-दर-चरण मार्गदर्शिका नेटवर्क → नोड चलाएँ में है: किराये के सर्वर पर एक कमांड, फिर ऐप में एक बार पुष्टि करें। ब्लॉक उत्पादक वैलिडेटर पूल से कमाते हैं — जितने अधिक नोड, नेटवर्क उतना मज़बूत।',
  'x-protocol-mechanisms':'प्रोटोकॉल के तंत्र',
  'x-what-happens-to-aeq-when':'जब कोई व्यक्ति मर जाए या स्थायी रूप से असमर्थ हो जाए, तो AEQ का क्या होता है? बिटकॉइन और अधिकांश क्रिप्टोमुद्राओं में खोया बटुआ हमेशा के लिए खोई आपूर्ति है — अनुमान है कि लाखों BTC सदा के लिए अगम्य हैं। Aequitas इसे बहु-चरणीय निष्क्रियता-पुनर्प्राप्ति से हल करता है: यदि कोई बटुआ लंबे समय तक कोई गतिविधि न दिखाए, तो उसका शेष धीरे-धीरे मूल आय कोष के माध्यम से समुदाय को लौट जाता है, जिससे वास्तव में प्रचलित आपूर्ति सार्थक बनी रहे।',
  'x-what-if-someone-is-hospitalized':'और यदि कोई अस्पताल में हो, जेल में हो, या महीनों तक अपने उपकरण तक न पहुँच सके? विश्वासपात्र प्रणाली किसी अन्य सत्यापित व्यक्ति को यह पुष्टि करने देती है कि बटुए का स्वामी अब भी जीवित है, जिससे उसके AEQ अमानत में नहीं जाते। उस व्यक्ति के पास कोई वित्तीय पहुँच बिल्कुल नहीं होती: वह केवल एक फलन बुला सकता है जो निष्क्रियता की घड़ी को शून्य कर देता है। किसी भी परिस्थिति में वह धन हटा, खर्च या देख नहीं सकता।',
  'bv-desc':'एक वैलिडेटर यह सुनिश्चित करता है कि <strong style="color:var(--text)">आँकड़े मिलते हैं</strong>। वह उस एक चीज़ को सुनिश्चित नहीं करता जिस पर बाकी सब टिका है: कि <strong style="color:var(--text)">कोई दो बार पंजीकरण न करे</strong>। इसके बिना “एक मनुष्य, एक आय” केवल एक नारा है — बही पूरी तरह सही होगी और पूरी तरह बेकार। आज यह वादा बहुत थोड़ी मशीनों पर टिका है, और आप जो भी जोड़ते हैं उसे तोड़ना उतना ही कठिन हो जाता है। इसे उठाने वाली दो भूमिकाएँ — <strong style="color:var(--text)">सत्यापक</strong>, जो तय करता है कि चेहरा पहले से दर्ज है या नहीं, और <strong style="color:var(--text)">समन्वयक</strong>, जो उन निर्णयों को इकट्ठा करता है — अलग-अलग काम हैं। समन्वयक आज नेटवर्क संचालक चलाता है; यह मार्गदर्शिका एक ही कमांड से एक सत्यापक स्थापित करती है।',
  'bv-honest-d':'यह हिस्सा बीटा में है और सीमाएँ वास्तविक हैं। संयुक्त तुलना एक बार उपयोग होने वाली क्रिप्टोग्राफ़िक सामग्री खर्च करती है, और एक आपूर्ति अभी कुछ दर्जन पंजीकरणों तक ही चलती है — यानी गोपनीय मार्ग पहले छोटे पैमाने पर स्वयं को सिद्ध करता है, लाखों पर नहीं। काम पंजीकृत लोगों की संख्या के साथ भी बढ़ता है। हम ये आँकड़े गोल करने के बजाय प्रकाशित करते हैं: जो व्यवस्था आपका चेहरा माँगती है, उसे यह बताने में अस्पष्ट रहने का अधिकार नहीं कि वह क्या कर सकती है और क्या अभी नहीं।',
  'bv-honest-t':'आज स्थिति क्या है — साफ़-साफ़',
  'bv-status-d':'कोई भी पंजीकृत व्यक्ति आज नीचे दी गई कमांड से एक सत्यापक स्थापित कर सकता है; सारी कुंजियाँ आपके अपने सर्वर पर बनती हैं। नए सत्यापकों को जाँच में <strong style="color:var(--text)">संचालक हाथ से</strong> शामिल करता है (ऑडिट निष्कर्ष K2, 30.09.2026): अगर हर स्व-पंजीकृत कुंजी तुरंत गिनी जाती, तो पर्याप्त कुंजियों वाला एक व्यक्ति अकेले पूरा कोरम बना सकता था। संचालक जाँचता है कि हर सत्यापक के पीछे एक पंजीकृत व्यक्ति है और वह केवल एक ही चलाता है। शामिल होने तक आपका सत्यापक चलता है, पर उसे अनुरोध नहीं मिलते।',
  'bv-status-t':'स्थिति: खुला — एक कमांड, प्रवेश संचालक द्वारा',
  'bv-title':'केवल वैलिडेटर चलाना काफ़ी नहीं — और यही कारण है',
  'bv-what-d':'चेहरा आपको कभी तस्वीर के रूप में नहीं भेजा जाता: जाँच के बाद छवि हटा दी जाती है, और आपकी मशीन उसका केवल 64 बाइट का अंश (512 हाँ/ना मान) रखती है — लौटने वाले को पहचानने के लिए पर्याप्त, चेहरा दोबारा बनाने के लिए अपर्याप्त। एक बँटा हुआ मोड मौजूद है जिसमें आपकी मशीन उस अंश का केवल एक योगात्मक हिस्सा रखेगी — अकेले में शोर से अलग न पहचाना जा सके, अपनी समिति के साथ मिलकर तुलना किया जाए ताकि किसी को उत्तर से अधिक पता न चले। यह बना और परखा गया है, पर <strong style="color:var(--text)">अभी सक्रिय नहीं</strong>, क्योंकि इसकी सीमा कभी कैलिब्रेट नहीं हुई। तब तक हर सत्यापक पूरा अंश रखता है, और हम ऐसी सुरक्षा का संकेत देने के बजाय यह कहना पसंद करेंगे जो आप अभी नहीं दे रहे।',
  'bv-what-t':'आप क्या रखेंगे — और क्या कभी नहीं देखेंगे',
  'bv-why-d':'कोई पंजीकरण तभी स्वीकार होता है जब <strong style="color:var(--text)">कई अलग-अलग सत्यापक</strong> उसकी गवाही दे चुके हों। इसलिए एक चोरी हुई कुंजी काफी नहीं — हमलावर को पूरी समिति चाहिए। और चूँकि <strong style="color:var(--neon)">एक व्यक्ति ठीक एक ही सत्यापक कुंजी रख सकता है</strong>, समिति खरीदने का अर्थ है उतने लोग होना। 100 सत्यापकों में से 10 पर नियंत्रण रखने वाले के पास तीन की पूरी समिति पाने का अवसर 1000 में 1 से भी कम है। हर जुड़ने वाला व्यक्ति इस संख्या को घटाता है। यही एकमात्र जगह है जहाँ भागीदारों की संख्या <em>ही</em> सुरक्षा है। <strong style="color:var(--text)">यह गणना प्रति सत्यापक कुंजी एक व्यक्ति मानती है।</strong> ब्लॉक उत्पादन के लिए श्रृंखला इसे लागू करती है; सत्यापक कुंजियों के लिए इसे प्रवेश के समय संचालक जाँचता है, श्रृंखला अभी नहीं। तब तक ऊपर की संख्या सुरक्षा की ऊपरी सीमा है, उसका माप नहीं।',
  'bv-why-t':'हर अतिरिक्त सत्यापक नेटवर्क को भ्रष्ट करना कठिन क्यों बनाता है',
  'x-0-1-split-40-30':'0.1 % · बँटवारा 40/30/30',
  'x-0-8211-100-humans-sliding':'0 &#8211; 100 लोग। सरकती संपत्ति सीमा 5x &#8594; 25x। नींव का चरण।',
  'x-0-8211-2-years':'0 &#8211; 2 वर्ष',
  'x-0-perfect-equality':'0 = पूर्ण समानता',
  'x-1-000-aeq-minted':'+1,000 AEQ जारी',
  'x-1-000-aeq-per-human':'प्रति व्यक्ति 1,000 AEQ',
  'x-10-000-8211-1m-humans':'10,000 &#8211; 10 लाख लोग। लक्ष्य: कम से कम 10 स्वतंत्र नोड संचालक।',
  'x-100-8211-10-000-humans':'100 &#8211; 10,000 लोग। सीमा 25×। लक्ष्य: अधिक स्वतंत्र नोड संचालक।',
  'x-100-maximum-concentration':'100 = अधिकतम संकेंद्रण',
  'x-1m-humans-global-ubi-at':'10 लाख+ लोग और जिनी 0.30 से कम — दोनों ज़रूरी हैं। बड़े पैमाने पर वैश्विक मूल आय।',
  
  
  
  'x-active-validators':'सक्रिय सत्यापक',
  'x-add-aequitas-chain-to-metamask':'अपना AEQ शेष देखने, लेन-देन भेजने और ब्राउज़र या मोबाइल बटुए से सीधे V8 अनुबंध के साथ काम करने के लिए Aequitas शृंखला को MetaMask में जोड़ें।',
  'x-admin-keys-or-governance-votes':'प्रशासनिक कुंजियाँ या शासन-मतदान',
  'x-aeq-activity':'AEQ गतिविधि',
  'x-aeq-reserve-tusd-reserve-k':'AEQ_reserve × tUSD_reserve = k (constant)',
  'x-aequitas-blockdag-nothing-wasted':'Aequitas BlockDAG — कुछ भी व्यर्थ नहीं जाता',
  'x-aequitas-chain':'Aequitas Chain',
  'x-aequitas-chain-blockdag':'Aequitas शृंखला (BlockDAG)',
  'x-aequitas-implements-this-mathematically-ever':'Aequitas इसे गणितीय रूप से लागू करता है। हर सत्यापित मनुष्य को ठीक 1,000 AEQ मिलते हैं — अरबपति हो या छोटा किसान, बिना अपवाद। निश्चित नियम — निष्क्रिय धन शुल्क, धन-सीमा और दैनिक मूल आय — असमानता को असीमित रूप से जमा होने से रोकते हैं। गिनी गुणांक मौजूदा बैलेंस से गणना किया जाता है और कोई भी इसे जाँच सकता है।',
  'x-aequitas-index-g-100':'Aequitas Index = G × 100',
  'x-aequitas-now':'Aequitas Now',
  'x-aequitas-proof-of-humanity-chain':'Aequitas — मानवता प्रमाण शृंखला',
  'x-android-apk-direct-download':'Android APK · सीधा डाउनलोड',
  'x-architecture':'संरचना',
  'x-automatic-on-chain':'शृंखला पर स्वतः',
  'x-bitcoin-gini':'Bitcoin Gini',
  'x-blockdag-directed-acyclic-graph':'BlockDAG (दिशात्मक अचक्रीय ग्राफ़)',
  
  'x-blockdag-proof-of-humanity':'BlockDAG + मानवता प्रमाण',
  'x-blue-score':'«नीला अंक»',
  'x-both-blocks-are-kept-ghostdag':'दोनों ब्लॉक रखे जाते हैं — GHOSTDAG समवर्ती ब्लॉक को भी समेट लेता है और उसे मानक क्रम में गिनता रहता है।',
  'x-canonical-winner':'मानक विजेता',
  'x-comparable-to-the-usa-0':'अमेरिका (~0.41) या फ़्रांस (~0.32) के समान। अधिकांश विकसित अर्थव्यवस्थाओं की सीमा में।',
  'x-confirm-ward-is-alive':'✓ पुष्टि करें कि व्यक्ति जीवित है',
  'x-core-technology':'मूल तकनीक',
  'x-daily-ubi-returns-to-all':'दैनिक मूल आय सभी सत्यापित लोगों को लौटती है',
  'x-demurrage-0-5-mo':'निष्क्रिय धन शुल्क (0.5–1%/माह)',
  
  'x-diagonal-line-perfect-equality':'विकर्ण रेखा = पूर्ण समानता',
  'x-disconnect-wallet':'⊘ बटुआ अलग करें',
  'x-distinct-proposers-recent-blocks':'भिन्न प्रस्तावक, हाल के ब्लॉक',
  'x-distribution':'📈 वितरण',
  'x-elliptic-curve':'दीर्घवृत्तीय वक्र',
  'x-entire-distribution':'सम्पूर्ण वितरण',
  'x-evm-compatible':'EVM संगत',
  'x-fill-ghostdag-verdict-thin-ring':'भराव = GHOSTDAG का निर्णय · पतला वलय = प्रस्तावक · प्रति ऊँचाई एक स्तंभ। विवरण के लिए किसी ब्लॉक पर कर्सर ले जाएँ।',
  'co-power-t':'समन्वयक क्या कर सकता है — और क्या नहीं',
  'co-power-d':'वह <strong style="color:var(--text)">कोई मनुष्य गढ़ नहीं सकता</strong>। जब तक कई अलग-अलग सत्यापक प्रमाणित न कर दें, कोई bio_hash बनता ही नहीं, और समन्वयक के पास उनकी एक भी कुंजी नहीं होती। वह जो कर सकता है, वह है किसी <strong style="color:var(--text)">मौजूदा</strong> bio_hash को किसी बटुए से बाँधना — यानी बेईमान समन्वयक आवंटन को अपनी पसंद के पते पर मोड़ सकता है। यह वास्तविक अधिकार है, हर नए समन्वयक के साथ बढ़ता है, और जो भी भरोसे पर विचार करे उसे यह अंतर जानना चाहिए।',
  'x-ghostdag-2018-one-true-order':'GHOSTDAG (2018) — उलझे ग्राफ़ से एक सही क्रम',
  'x-ghostdag-knightdag':'GHOSTDAG + KnightDAG',
  'x-gini-coefficient':'जिनी गुणांक',
  'x-gini-coefficient-0-1':'जिनी गुणांक (0–1)',
  'x-gini-index-history':'जिनी सूचकांक का इतिहास',
  'x-gini-target-scandinavian-level':'जिनी लक्ष्य (स्कैंडिनेवियाई स्तर)',
  'x-github-open-source':'GitHub — Open Source',
  'x-go-1-24-chain-node':'Go 1.24 (chain) · Node.js (proof server)',
  'x-groth16-bn128':'Groth16 / BN128',
  'x-groth16-snarkjs-circom':'Groth16 / snarkjs / circom',
  'x-groth16-zkp-zero-knowledge':'Groth16 ZKP (शून्य-ज्ञान)',
  'x-guardian-system-8212-human-failsafe':'विश्वासपात्र &#8212; खोए बटुओं के लिए मानवीय सुरक्षा',
  'x-hash-wallet':'हैश / बटुआ',
  'x-healthier-than-most-nations-on':'दुनिया के अधिकांश देशों से बेहतर। स्कैंडिनेविया (~0.27) और जर्मनी (~0.31) के समान।',
  'x-higher-than-most-european-nations':'अधिकांश यूरोपीय देशों से अधिक — ब्राज़ील (~0.53) के समान। नियम सूचकांक के साथ नहीं बदलते; निष्क्रिय धन शुल्क और धन-सीमा लगातार काम करते हैं।',
  'x-honest-limitation':'स्वीकृत सीमा:',
  'x-why-sybil-resistance':'Sybil प्रतिरोध क्यों?','x-how-it-works':'यह कैसे काम करता है',
  'x-how-to-read-this-chart':'यह चार्ट कैसे पढ़ें:',
  'x-https-aequitas-digital-rpc':'https://aequitas.digital/rpc',
  'x-humans-could-register':'लोग पंजीकरण कर सकते हैं',
  'x-imagine-a-world-where-every':'«ऐसी दुनिया की कल्पना कीजिए जहाँ पृथ्वी का हर व्यक्ति &#8212; चाहे वह कहीं भी जन्मा हो, कोई भी भाषा बोलता हो, या उसके माता-पिता के पास कितना भी धन रहा हो &#8212; केवल मनुष्य होने के नाते एक सुनिश्चित दैनिक आय पाता है। दान के रूप में नहीं। एक गणितीय अधिकार के रूप में, जिसे ऐसा कोड लागू करता है जिसे कोई सरकार या निगम रद्द नहीं कर सकता।»',
  'x-inactive-escrow':'निष्क्रियता पर अमानत',
  'x-inactivity-timeline':'निष्क्रियता की समय-रेखा',
  'x-ip4-84-247-160-213':'/ip4/84.247.160.213/tcp/4001/p2p/12D3KooWFQyUpthkkVAii4ayMX4wpFGjDaGJxkNQXRBrmC2kx1gc',
  'x-bio-hash-random':'यादृच्छिक मान, चेहरा-जाँच के बाद जारी (चेहरे से व्युत्पन्न नहीं)',
  'x-key-protections':'मुख्य सुरक्षाएँ:',
  'x-knightdag-2026-aequitas-s-own':'◆ KNIGHTDAG (2026) — स्थिर K वाले GHOSTDAG से आगे Aequitas का अपना विकास',
  'x-knightdag-secured':'· KnightDAG द्वारा सुरक्षित',
  'x-libp2p-bootstrap-addresses':'LIBP2P BOOTSTRAP ADDRESSES',
  'x-libp2p-go-implementation':'libp2p (Go implementation)',
  'x-like-scandinavia-0-27':'स्कैंडिनेविया जैसा (~0.27)',
  'x-liquidity-pool-30':'तरलता कोष (30 %)',
  'x-loading-blocks':'ब्लॉक लोड हो रहे हैं…',
  'x-seite-neueste':"नवीनतम",
  'x-seite-neuer':"← नए",
  'x-seite-aelter':"पुराने →",
  'x-seite-gehe':"ऊँचाई पर जाएँ",
  'x-pq-stempel':'क्वांटम-सुरक्षित मुहर: उत्पादक ने इस ब्लॉक पर ML-DSA-65 से भी हस्ताक्षर किए (हर 60वाँ ब्लॉक)। हर नोड इसे जाँचता है।',
  'x-qg-titel':"विकेंद्रीकृत क्वांटम मुद्रा",
  'x-qg-k-status':"स्थिति",
  'x-qg-k-saetze':"पैरामीटर सेट (⅔ सत्यापनकर्ताओं द्वारा सक्षम)",
  'x-qg-k-noten':"पंजीकृत नोट",
  'x-qg-k-gedeckt':"पूल में समर्थन",
  'x-qg-k-topf':"पूल पता (कोई कुंजी मौजूद नहीं)",
  'x-qg-hinweis':"कोई भी क्वांटम नोट बना सकता है; चेन उसे एक बार, AEQ के समर्थन के साथ, पंजीकृत करती है और हर प्राप्तकर्ता उसे स्वयं जाँचता है। पैरामीटर सेट केवल ⅔ सत्यापनकर्ता तभी सक्षम करते हैं जब क्वांटम हार्डवेयर नोटों को किसी भुगतान की अवधि से अधिक समय तक रख सके — आज के वास्तविक चिप्स पर एक नोट लगभग 20 µs जीवित रहता है। तब तक Aequitas पोस्ट-क्वांटम हस्ताक्षरों से अपनी रक्षा करता है।",
  'x-qg-aktiv':"मुख्य नेटवर्क पर सक्रिय",
  'x-qg-ab':"मुख्य नेटवर्क पर सक्रिय होगा:",
  'x-qg-wartet':"अभी कोई पैरामीटर सेट सक्षम नहीं है – नोट उसके बाद ही पंजीकृत किए जा सकते हैं",
  'x-loading-topology':'नेटवर्क संरचना लोड हो रही है…',
  'x-loading-transactions':'लेन-देन लोड हो रहे हैं…',
  'x-lorenz-curve':'Lorenz Curve',
  'x-lorenz-curve-aeq-distribution-across':'लॉरेंज़ वक्र — लोगों के बीच AEQ का वितरण',
  
  'x-metamask-mobile-if-aeq-balance':'📱 MetaMask मोबाइल: यदि पंजीकरण के बाद AEQ शेष 0 दिखे, तो सेटिंग्स → नेटवर्क → Aequitas शृंखला हटाएँ → इसी वेबसाइट से दोबारा जोड़ें',
  'x-metamask-mobile-if-aeq-shows':'📱 MetaMask मोबाइल: यदि जोड़ने के बाद AEQ 0 दिखे, तो नेटवर्क हटाकर ऊपर वाले बटन से दोबारा जोड़ें।',
  'x-money-exists-because-people-exist':'पैसा इसलिए है क्योंकि लोग हैं। इसलिए हर व्यक्ति को उसमें बराबर हिस्सा मिलना चाहिए, केवल मनुष्य होने के नाते।',
  'x-money-exists-because-people-exist-2':'«पैसा इसलिए है क्योंकि लोग हैं। न इससे अधिक, न कम।»',
  'x-most-unequal-currency-ever':'अब तक की सबसे असमान मुद्रा',
  'x-multi-validator-network':'कई सत्यापकों वाला नेटवर्क',
  'x-n-lt-10-not-yet':'⚠ N&lt;10: अभी सार्थक नहीं',
  'x-no-snapshots-yet-first-one':'अभी कोई अभिलेख नहीं — पहला अगले वितरण के बाद सहेजा जाएगा।',
  'x-no-stake-blockchain':'बिना दाँव वाली ब्लॉकचेन',
  'x-one-human-one-wallet-1':'एक व्यक्ति = एक बटुआ = 1,000 AEQ',
  'x-p2p-protocol':'P2P प्रोटोकॉल',
  'x-paid-out-daily':'प्रतिदिन भुगतान',
  'x-permanent-on-chain':'स्थायी · शृंखला पर',
  'x-phase-roadmap-8212-the-path':'चरण-योजना &#8212; वैश्विक पैमाने तक का रास्ता',
  'x-phase-transitions-are-automatic-8212':'प्रोटोकॉल चरण अपने आप तय करता है — चरण 0 से 2 लोगों की संख्या से, चरण 3 तभी जब 10 लाख लोग हों और जिनी 0.30 से कम हो। कोई गवर्नेंस वोट नहीं, कोई एडमिन कुंजी नहीं। चरण केवल एक स्थिति है: धन सीमा और निष्क्रिय धन शुल्क इस पर निर्भर नहीं करते, और नोड लक्ष्य अभी कोड से लागू नहीं होते।',
  'x-postgresql-persistent':'PostgreSQL (स्थायी)',
  'x-protocol-v7':'📜 Protocol V8',
  'x-provide-aeq-tusd-liquidity-to':'AEQ / tUSD तरलता दें और सभी अदला-बदली शुल्कों का 30 % कमाएँ, जो प्रतिदिन बाँटा जाता है।',
  'x-recorded-after-each-ubi-distribution':'हर मूल आय वितरण के बाद दर्ज होता है। दिखाता है कि नेटवर्क बढ़ने के साथ समानता कैसे विकसित होती है। जितना कम उतना बेहतर — लक्ष्य 0.30 से नीचे का जिनी।',
  'x-redistribution':'पुनर्वितरण',
  'x-run-a-node':'⚙️ नोड चलाएँ',
  'x-run-a-verifier':'⚙️ सत्यापक चलाएँ',
  'x-set-guardian':'🛡 विश्वासपात्र नियुक्त करें',
  'x-swap-fees-0-1':'ट्रांसफ़र व स्वैप शुल्क (0.1%)',
  'x-sybil-resistance-8212-current-state':'सिबिल प्रतिरोध &#8212; वर्तमान स्थिति, ईमानदारी से',
  'x-the-4-redistribution-mechanisms':'3 पुनर्वितरण पूल',
  'x-the-core-innovation':'मूल विचार',
  'x-the-matching-threshold-has-not':'मिलान की सीमा अभी वास्तविक चित्रों पर अंशांकित नहीं हुई है',
  'x-the-vision-8212-a-global':'दृष्टि &#8212; एक वैश्विक मूल आय प्रोटोकॉल',
  'x-the-year-is-2009-satoshi':'वर्ष 2009 है। सतोशी नाकामोतो बिटकॉइन जारी करते हैं। पहली बार मूल्य किन्हीं दो लोगों के बीच बिना बैंक के जा सकता है। एक सच्ची क्रांति। पर लगभग तुरंत ही कुछ गड़बड़ हो जाता है।',
  'x-this-is-not-a-0815':'यह एक-एक ब्लॉक बनाने वाली कोई साधारण ब्लॉकचेन नहीं है। Aequitas एक वास्तविक BlockDAG चलाता है, जिसे GHOSTDAG क्रमबद्ध करता है — और 2026 से KnightDAG सुरक्षित करता है, जो इसका अपना अनुकूली विकास है। हर शेष, हर भुगतान और हर संपत्ति-सीमा अंततः इसी तंत्र पर निर्भर है, ताकि एक ही, सर्वसम्मत इतिहास बने।',
  
  'x-traditional-blockchain-wasted-work':'पारंपरिक ब्लॉकचेन — व्यर्थ गया श्रम',
  'x-trusted-verified-human':'भरोसेमंद, सत्यापित व्यक्ति',
  'x-two-validators-produce-at-once':'दो सत्यापक एक साथ ब्लॉक बनाते हैं → एक जीतता है, दूसरा हटा दिया जाता है — श्रम व्यर्थ, और यह सीमित करता है कि नेटवर्क कितनी तेज़ी से सुरक्षित रूप से चल सकता है।',
  'x-ubi-pool-20':'मूल आय कोष',
  'x-validators-pool-40':'सत्यापक कोष (40 %)',
  'x-view-source-on-github':'🐙 GitHub पर स्रोत देखें',
  'x-wealth-cap-multiplier-bootstrap-slider':'संपत्ति सीमा गुणक — आरंभिक चरण का स्लाइडर',
  'x-wealth-cap-overflow':'संपत्ति सीमा से अधिक की राशि',
  'x-wealth-distribution-analysis':'संपत्ति वितरण का विश्लेषण',
  'x-what-happens-when-someone-is':'यदि कोई अस्पताल में भर्ती हो, जेल चला जाए या उसकी मृत्यु हो जाए तो क्या होता है? अधिकांश क्रिप्टो प्रणालियों में खोया बटुआ हमेशा के लिए खो जाता है। Aequitas में निष्क्रियता के लिए तीन-स्तरीय पुनर्प्राप्ति है।',
  'x-what-is-a-guardian':'विश्वासपात्र क्या है?',
  'x-what-is-and-is-not':'क्या निजी है और क्या नहीं:',
  'x-what-would-a-cryptocurrency-look':'«ऐसी क्रिप्टोमुद्रा कैसी होती जो आरंभ से ही हर मनुष्य के प्रति न्यायसंगत होने के लिए बनाई गई हो?»',
  'x-why-a-normal-blockchain-isn':'साधारण ब्लॉकचेन क्यों पर्याप्त नहीं',
  'x-worse-than-any-country-on':'दुनिया के किसी भी देश से बदतर (दक्षिण अफ़्रीका रिकॉर्ड: ~0.63)। बिटकॉइन (~0.85) के क़रीब। कम पंजीकृत मनुष्यों के साथ ऐसा जल्दी हो जाता है; नियम वही रहते हैं।',
  'x-year-2-180d':'वर्ष 2 +180 दिन',
  'x-zk-device-key-proof':'उपकरण कुंजी का ZK प्रमाण',
  'swap-price-flat':'इस अवधि में कोई सौदा नहीं — कीमत हिली ही नहीं। चार्ट ठीक काम कर रहा है; बाज़ार शांत है।',
  'logo-sub':'मानवता का प्रमाण','phase0-badge':'बीटा · चेहरा जाँच','nav-register':'रजिस्टर','foot-launched':'15 नवंबर 2026 को शून्य से दोबारा शुरू','foot-phase':'बीटा','foot-quote':'पैसा इसलिए है क्योंकि लोग हैं। न इससे ज़्यादा, न इससे कम।',
  'nav-home':'होम','nav-why':'Aequitas क्यों','nav-biz':'व्यवसायों के लिए','nav-how':'यह कैसे काम करता है','nav-join':'जुड़ें','nav-trans':'पारदर्शिता','nav-explorer':'एक्सप्लोरर','nav-equality':'समानता','nav-network':'नेटवर्क','nav-exchange':'विनिमय',
  'reg-title':'🔐 सत्यापित मानव के रूप में रजिस्टर करें',
  'reg-disclaimer':'बीटा: हर पंजीकरण के लिए एक स्वतंत्र मिलान सेवा का हस्ताक्षरित सत्यापन चाहिए — दूसरा फ़ोन उसी चेहरे को दूसरा खाता नहीं देता। 3 अक्टूबर 2026 से केवल एक मिलान सेवा चल रही है (दूसरा सर्वर बंद कर दिया गया); जब तक दूसरी फिर से नहीं चलती, प्रतिदिन अधिकतम 25 नए पंजीकरण स्वीकार किए जाते हैं। 30 सितंबर 2026 के पुनः आरंभ के बाद से यह नेटवर्क के हर खाते पर लागू है। जो अभी सच नहीं है: त्रुटि दरें कैलिब्रेट नहीं हैं (इसके लिए ~1,000 नकली जोड़ों की ज़रूरत है)। जीवंतता: आज केवल नज़र वाला कार्य बाध्यकारी है; रंगीन फ़्लैश, नब्ज़ और पैरालैक्स मापे जाते हैं पर अभी निर्णय नहीं करते। “एक व्यक्ति, एक खाता” को “जाँचा हुआ, बताई गई सीमाओं के साथ” पढ़ें — “जिसे दरकिनार करना असंभव है” नहीं। दीर्घकाल में Aequitas वास्तव में एक व्यक्ति, एक पंजीकरण सुनिश्चित करने के लिए आइरिस स्कैन पर निर्भर करेगा। इसे भरोसेमंद और निजता की रक्षा करते हुए कैसे लागू किया जाए, इस पर अभी काम चल रहा है; हार्डवेयर और समय-सीमा अभी तय नहीं हैं।',
  'reg-disc-sum':'बीटा सूचना: क्या पहले से लागू है और क्या अभी नहीं (खोलें)',
  'beta-why':'<strong>बीटा किसलिए है:</strong> यह जाँचता है कि किसी व्यक्ति को दोबारा पहचाना जा सकता है या नहीं, बिना किसी के उसकी तस्वीर या पूरा चेहरा-टेम्पलेट रखे। फ़ोटो और चेहरे का पूरा विवरण कुछ ही सेकंड में मिटा दिया जाता है; हर मिलान सेवा केवल 64 बाइट का एक अंश (512 हाँ/ना मान) रखती है। इससे चेहरा दोबारा नहीं बनाया जा सकता, पर यह उसी व्यक्ति के दूसरे पंजीकरण को पहचान लेता है। यही आइरिस स्कैन की नींव है, जिसे इसी सिद्धांत पर काम करना है। <strong>आज की स्थिति:</strong> हर सेवा अभी पूरा अंश रखती है; इसे ऐसे बाँटना कि कोई सेवा इसे पूरा न रखे, बना और परखा जा चुका है पर अभी सक्रिय नहीं है; त्रुटि दरें अभी कैलिब्रेट नहीं हुई हैं।',
  'reg-sub':'Aequitas नेटवर्क से जुड़ें और अपना 1,000 AEQ प्रारंभिक अनुदान पाएँ। पंजीकरण एक बार और स्थायी है। यह बीटा में है: जाँचा गया, बताई गई सीमाओं के साथ — नीचे बीटा सूचना देखें।',
  'app-title':'एंड्रॉयड ऐप के माध्यम से रजिस्ट्रेशन',
  'app-text':'पंजीकरण केवल Android ऐप में होता है: चेहरे का एक छोटा कैप्चर, जिसे एक स्वतंत्र मिलान सेवा जाँचती है (अभी एक; सामान्यतः कम से कम दो)। उसके बाद <strong style="color:var(--gold)">1,000 AEQ स्वतः जमा हो जाते हैं</strong>। क्या संग्रहीत होता है और क्या नहीं: चरण 1 और नीचे की बीटा सूचना।',
  's1t':'कनेक्ट','s1d':'ऐप आपका चेहरा और एक छोटा जीवंतता क्रम (पलक झपकना, किसी यादृच्छिक दिशा में देखना, रंगीन फ़्लैश) रिकॉर्ड करता है और इन्हें मिलान सेवाओं (अभी एक, बीटा सूचना देखें) को भेजता है। वे चेहरे की तुलना चेहरे से पंजीकृत हर व्यक्ति से करती हैं। फ़ोटो कुछ ही सेकंड में हटा दी जाती है; केवल 64 बाइट का अंश रखा जाता है।',
  's2t':'सिद्ध करें','s2d':'Groth16 ZK प्रमाण आपके bio_hash को उजागर किए बिना एक प्रतिबद्धता (bio_hash, वॉलेट और एक साल्ट का Poseidon) में बाँधता है। प्रूफ़ सर्वर इसे केवल वॉलेट बाइंडिंग और मिलान सेवाओं (अभी एक) के हस्ताक्षरित सत्यापन के साथ जारी करता है, और nullifier केवल एक बार खर्च हो सकता है — एक ही चेहरा दो बार नहीं गिना जाता।',
  's3t':'प्राप्त करें','s3d':'Aequitas BlockDAG पर 1 सेकंड में पंजीकरण पुष्टि · तुरंत 1,000 AEQ जमा · आपकी पहचान स्थायी रूप से सत्यापित मानव के रूप में दर्ज',
  'priv-bar':'🔒 बीटा · स्वतंत्र मिलान सेवा द्वारा चेहरा जाँच (अभी एक) · हस्ताक्षरित सत्यापन अनिवार्य · Groth16 ZKP · केवल 64 बाइट का अंश रखा जाता है',
  'conn-wallet':'कनेक्टेड वॉलेट','proof-recv':'⚡ ZK प्रमाण प्राप्त','proof-hint':'रजिस्टर करने के लिए वॉलेट कनेक्ट करें',
  'btn-conn':'🦊 METAMASK कनेक्ट करें','btn-reg':'🔐 ON-CHAIN रजिस्टर करें','reg-apk-note':'पंजीकरण के लिए चेहरा-जाँच वाला ऐप चाहिए (इस साइट से app.apk; मौजूदा संस्करण लें ताकि अस्वीकृति पर आपत्ति कोड दिखे)।',
  'btn-wc':'🔗 WALLETCONNECT कनेक्ट करें',
  'reg-log-hint':'// ऐप आपका पंजीकरण खुद करता है। ऊपर के बटन तभी चाहिए जब आप तैयार प्रमाण वाले लिंक से यहाँ आए हों।',
  'reg-details':'रजिस्ट्रेशन विवरण','k-network':'नेटवर्क','k-chainid':'चेन ID','k-grant':'UBI अनुदान',
  'k-fee':'गैस शुल्क','free':'0.1% प्रोटोकॉल शुल्क — कोई EVM गैस नहीं','k-limit':'रजिस्ट्रेशन','k-limit-v':'प्रति व्यक्ति एक बार · स्थायी · अपरिवर्तनीय',
  'k-bio':'चेहरा','never-stored':'फ़ोटो कुछ सेकंड में हटा दी जाती हैं — हर मिलान सेवा केवल 64 बाइट का अंश रखती है',
  'k-proof':'प्रमाण प्रणाली','k-conf':'पुष्टि','k-conf-v':'1 सेकंड के भीतर (1 ब्लॉक)',
  'k-sybil':'Sybil सुरक्षा','k-sybil-v':'प्रति व्यक्ति एक पहचान · चेहरे से बँधी, सीमा अभी कैलिब्रेट नहीं',
  's-height':'ब्लॉक हाइट',
  's-humans':'सत्यापित मनुष्य',
  's-supply':'कुल आपूर्ति',
  's-uptime':'अपटाइम',
  'k-chain':'चेन नाम','k-symbol':'प्रतीक','k-btime':'ब्लॉक समय',
  'k-cons':'सहमति','k-storage':'स्टोरेज','k-dec':'दशमलव',
  'btn-add-mm':'+ AEQUITAS नेटवर्क जोड़ें',
  'humans-title':'Aequitas Chain पर सत्यापित मनुष्य',
  'h-what':'सत्यापित मानव क्या है?','h-what-t':'एक सत्यापित मानव एक वॉलेट पता है जिसके बारे में सिद्ध है कि वह ऐसे व्यक्ति का है जिसका चेहरा पहले से पंजीकृत नहीं है। स्वतंत्र मिलान सेवाओं को कोरम से सहमत होना होता है, और चेन तक केवल एक Groth16 ZK प्रमाण पहुँचता है — कोई छवि नहीं और कोई टेम्पलेट नहीं। <strong style="color:var(--gold)">23-08-2026 तक यह एक उपकरण को सत्यापित करता था, एक व्यक्ति को नहीं; अब ऐसा नहीं है।</strong>',
  'h-zkp':'ZK प्रमाण प्रणाली','h-zkp-t':'Aequitas BN128 पर Groth16 का उपयोग करता है — वही वक्र जो Ethereum और Zcash उपयोग करते हैं। प्रमाण: ~200 बाइट। सत्यापन: ~10 ms। commitment = Poseidon(bioHash, wallet, deviceSalt), nullifier = Poseidon(bioHash)। नलिफ़ायर चेहरे से आता है, फ़ोन से नहीं: दूसरा उपकरण उसी व्यक्ति को दोबारा पंजीकरण नहीं करने देता, और फ़ोन खोने से आपका पंजीकरण नहीं जाता। गुणा के बजाय Poseidon इसलिए, क्योंकि पहले के परिपथ का नलिफ़ायर उलटा जा सकता था — कोई भी उससे bioHash निकाल सकता था।',
  'h-sybil':'Sybil प्रतिरोध — वर्तमान स्थिति','h-sybil-t':'प्रूफ़ सर्वर मिलान सेवाओं (अभी एक) के हस्ताक्षरित प्रमाणपत्र के बिना पंजीकरण अस्वीकार करता है — इसलिए एक ही चेहरा दो बार पंजीकृत नहीं हो सकता, अलग-अलग उपकरणों से भी नहीं, जो डिवाइस कुंजी कभी नहीं कर सकी। 30 सितंबर 2026 के पुनः आरंभ के बाद से नेटवर्क का हर खाता इस जाँच से गुज़रा है। बताई गई सीमा: मिलान की सीमा असली कैप्चर पर कैलिब्रेट नहीं है: क्रिप्टोग्राफ़ी सटीक है, उसके नीचे की बायोमेट्रिक एक माप है जिसकी त्रुटि दर तय नहीं है। सजीवता: आज केवल नज़र वाला कार्य बाध्यकारी है; रंग-फ़्लैश, नाड़ी और पैरालैक्स मापे जाते हैं और कैलिब्रेट होने पर निर्णय करेंगे।',
  'h-global':'वैश्विक वित्तीय समावेशन','h-global-t':'किसी बैंक खाते, क्रेडिट कार्ड या पूर्व क्रिप्टो अनुभव की आवश्यकता नहीं। बस कैमरे वाला एक एंड्रॉइड स्मार्टफोन। Aequitas को इस तरह बनाया गया है कि यह पृथ्वी के हर मनुष्य के लिए सुलभ हो।',
  'h-bio-hw':'पहचान सत्यापन रोडमैप','h-bio-hw-t':'आज (बीटा): स्वतंत्र मिलान सेवाओं द्वारा चेहरा जाँच, जिनका बहुमत सहमत होना चाहिए (3 अक्टूबर 2026 से केवल एक चल रही है, इसलिए दूसरी चलने तक प्रतिदिन अधिकतम 25 नए पंजीकरण स्वीकार होते हैं), और एक प्रूफ़ सर्वर जो उनके हस्ताक्षरित सत्यापन के बिना पंजीकरण अस्वीकार करता है। केवल 64 बाइट का अंश रखा जाता है, कभी फ़ोटो या पूरा टेम्पलेट नहीं। सीमा अभी असली कैप्चर पर कैलिब्रेट नहीं हुई है — कोई भी संख्या बताने से पहले लगभग 1,000 नकली जोड़ों की ज़रूरत है। योजना में: वह कैलिब्रेशन, पहले से मापे जा रहे संकेतों (रंगीन फ़्लैश, नब्ज़, पैरालैक्स) से बाध्यकारी जीवंतता, संदिग्ध कैप्चर के लिए चरणबद्ध अनुदान, और ऐसी डुप्लिकेट जाँच जिसमें कोई भी सेवा पूरा अंश तक न रखे। दीर्घकाल में Aequitas वास्तव में एक व्यक्ति, एक पंजीकरण सुनिश्चित करने के लिए आइरिस स्कैन पर निर्भर करेगा। इसे भरोसेमंद और निजता की रक्षा करते हुए कैसे लागू किया जाए, इस पर अभी काम चल रहा है; हार्डवेयर और समय-सीमा अभी तय नहीं हैं।',
  'reg-humans':'रजिस्टर्ड मनुष्य','h-desc':'नीचे का हर पता एक पंजीकृत मनुष्य है जिसे ठीक 1,000 AEQ मिले। हर पंजीकरण स्वतंत्र सेवाओं द्वारा सभी पिछले पंजीकरणों के विरुद्ध चेहरा जाँच से गुज़रा, ZK प्रमाण से सिद्ध — 30 सितंबर 2026 के पुनः आरंभ के बाद से बिना अपवाद। रजिस्टर स्थायी, अपरिवर्तनीय और चेन पर है।',
  'no-humans':'अभी तक कोई मानव रजिस्टर्ड नहीं।\n\nAequitas Android App डाउनलोड करें और चेन पर पहले मानव बनें!',
  'reg-stats':'रजिस्ट्री आँकड़े','total-humans':'कुल मनुष्य',
  'idx-title':'Aequitas इंडेक्स — रियल-टाइम आर्थिक समानता स्कोर',
  'idx-desc':'Aequitas इंडेक्स <strong style="color:var(--teal)">जिनी गुणांक</strong> से लिया गया है — विश्व बैंक, OECD और UN द्वारा अपनाया गया अंतरराष्ट्रीय मानक। <strong style="color:var(--neon)">0 = पूर्ण समानता</strong>। <strong style="color:var(--red)">100 = अधिकतम एकाग्रता</strong>। लक्ष्य: जिनी 0.30 से कम।',
  'gini-what-title':'जिनी गुणांक क्या है?',
  'gini-what-text':'इतालवी सांख्यिकीविद् कोर्राडो जिनी (1912) द्वारा विकसित। धन वितरण मापता है। पैमाना: 0 (सब समान) से 1 (एक व्यक्ति के पास सब कुछ)। विश्व बैंक, OECD, UN उपयोग करते हैं। चरण 3 (परिपक्वता) तभी आता है जब 10 लाख लोग हों और जिनी 0.30 से कम हो।',
  'gini-calc-title':'Aequitas इंडेक्स की गणना कैसे होती है?','gini-calc-text':'सत्यापित मनुष्यों के सभी AEQ बैलेंस एकत्र किए जाते हैं। सूत्र बैलेंस के सभी संभव जोड़ों के बीच औसत निरपेक्ष अंतर निकालता है, जिसे जनसंख्या के वर्ग (n²) और औसत बैलेंस (x̄) से सामान्यीकृत किया जाता है। 0–1 परिणाम को 100 से गुणा = Aequitas सूचकांक। नोड इसे मौजूदा बैलेंस से गणना करता है; हर दैनिक मूल आय भुगतान के बाद इतिहास चार्ट के लिए एक स्नैपशॉट सहेजा जाता है।',
  'gini-why-title':'जिनी ही क्यों — कोई सरल मेट्रिक नहीं?','gini-why-text':'सबसे अमीर बनाम सबसे गरीब का सरल अनुपात आसानी से धोखा खा जाता है: 10,000 वॉलेट कम अंतर दिखा सकते हैं जबकि 90% AEQ 100 हाथों में हो — गिनी इसे पकड़ लेता है, अनुपात नहीं। यह सभी सत्यापित मनुष्यों के पूरे वितरण को एक ऐसी संख्या में समेटता है जिसे कोई भी दोबारा गणना कर सकता है। यह एक माप है, नियंत्रण का लीवर नहीं: चरण और धन-सीमा पंजीकृत मनुष्यों की संख्या पर चलते हैं, और पुनर्वितरण के नियम प्रोटोकॉल में तय हैं। कोई भी माप को बदल नहीं सकता।',
  'curr-idx':'वर्तमान इंडेक्स','bar-0':'0 — पूर्ण समानता','bar-100':'100 — अधिकतम असमानता','wcap-lbl':'वर्तमान धन सीमा:','wcap-mult':'गुणक:','wcap-avg':'उचित हिस्सा:',
  'phases-desc':'लोगों की सीमा चरण 0 में एक शुरुआती गुणक का उपयोग करती है: max(5, min(N, 25))× उचित हिस्सा (प्रति व्यक्ति 1,000 AEQ)। 1–4 लोगों पर: 5×। हर नया व्यक्ति 1× जोड़ता है। 25 लोगों से: हमेशा के लिए 25× = 25,000 AEQ। सभी बदलाव लोगों की संख्या से अपने आप होते हैं। सीमा सिर्फ़ लोगों पर लागू है: व्यवसायों की कोई तय सीमा नहीं, वे इसके बदले रुके पैसे की कटौती देते हैं; अन्य पते अधिकतम 1,000 AEQ रखते हैं।',
  'wealth-cap-explain':'चरण 0 (शुरुआत) में लोगों की सीमा max(5, min(N, 25))× 1,000 AEQ का उचित हिस्सा है, जहाँ N = पंजीकृत लोग। 1–4 लोग: 5×। हर नया व्यक्ति 1× जोड़ता है। 25 से: हमेशा के लिए 25× = 25,000 AEQ। व्यवसायों की कोई तय सीमा नहीं (वे रुके पैसे की कटौती देते हैं); अन्य पते अधिकतम 1,000 AEQ रखते हैं।',
  'p0':'बूटस्ट्रैप · 100 से कम मनुष्य · धन सीमा: max(5,min(N,25))× औसत · 25वें मनुष्य तक 5× से 25× तक बढ़ता है · वर्तमान में सक्रिय',
  'p1':'विकास · 100–10,000 मनुष्य · धन सीमा: 25× उचित हिस्सा = 25,000 AEQ',
  'p2':'स्थिरता · 10,000–1M मनुष्य · धन सीमा: 25× उचित हिस्सा = 25,000 AEQ',
  'p3':'परिपक्वता · 10 लाख+ लोग और जिनी 0.30 से कम · धन सीमा: 25× उचित हिस्सा = 25,000 AEQ',
  'gini':'जिनी गुणांक','gini-desc':'0 = समान · 1 = असमान',
  'supply-desc':'हमेशा = मनुष्य × 1,000 AEQ',
  'phase':'प्रोटोकॉल चरण','phase-desc':'मानवों की संख्या से स्वचालित रूप से आगे बढ़ता है',
  'humans-desc':'चेहरे से सत्यापित पंजीकरण',
  'pools-title':'पुनर्वितरण पूल',
  'pools-desc':'ट्रांसफ़र शुल्क 100% UBI में जाता है। स्वैप शुल्क 40% वैलिडेटर / 30% तरलता प्रदाता / 30% UBI में बँटता है। रुके पैसे की कटौती, 2% निकासी कटौती और सीमा से ज़्यादा राशि 100% UBI में जाती है। कोई भी पूल से भुगतान नहीं कर सकता, उसकी चाबी होने पर भी नहीं; सिर्फ़ प्रोटोकॉल रोज़ बाँटता है।',
  'vel-pool':'वैलिडेटर पूल','vel-pool-desc':'स्वैप शुल्क का 40% → वैलिडेटर चलाने वाले हर सत्यापित इंसान को बराबर हिस्सा, केवल उस दिन उसके नोड के ऑनलाइन रहने के मिनटों के अनुसार।',
  'liq-pool':'लिक्विडिटी पूल','liq-pool-desc':'स्वैप शुल्क का 30% → AEQ/tUSD तरलता प्रदाताओं को, उनके LP हिस्से के अनुपात में। गहरी तरलता = सभी के लिए कम मूल्य प्रभाव।',
  'ubi-pool':'UBI पूल','ubi-pool-desc':'100% ट्रांसफ़र शुल्क + 30% स्वैप शुल्क + 100% रुके पैसे की कटौती, निकासी कटौती और सीमा से ज़्यादा राशि → हर 24 घंटे सभी सत्यापित लोगों में बराबर।',
  'phases-title':'प्रोटोकॉल चरण',
  'demurrage-title':'रुके पैसे की कटौती: प्रवाह के लिए प्रोत्साहन',
  'demurrage-desc':'26 सितंबर 2026 से बेकार पड़े पैसे पर खाते के प्रकार के अनुसार एक छोटी लेवी लगती है। रोज़मर्रा का जीवन और सामान्य बचत अछूते रहते हैं, और लेवी 100% बुनियादी आय में जाती है।',
  'dem-rate-k':'दरें','dem-rate-v':'लोग: 5,000 AEQ से ऊपर 0.5%/महीना · व्यवसाय: 1.5 महीने के कारोबार से ऊपर 0.5%/महीना, 3 महीने के कारोबार से ऊपर 1% · अन्य पते: 1%/महीना',
  'dem-grace-k':'मुक्त राशि','dem-grace-v':'लोग: 5,000 AEQ बचत · व्यवसाय: 1.5 महीने का कारोबार, कम से कम 2,000 AEQ; पहले छह महीनों में कभी भी किसी व्यक्ति से ज़्यादा नहीं (25,000 AEQ तक), हर व्यक्ति के लिए साल में एक बार',
  'dem-reset-k':'कारोबार','dem-reset-v':'पिछले 90 दिनों का औसत, या पिछले 12 महीनों का, अगर वह ज़्यादा हो (मौसमी व्यवसाय)। ख़रीदारी प्रति व्यक्ति प्रति तिमाही 9,000 AEQ तक गिनी जाती है; व्यवसायों के बीच केवल अधिशेष गिना जाता है, इसलिए घुमावदार लेन-देन से कुछ नहीं मिलता; वेतन, अपने भुगतान और AEQ में विनिमय नहीं गिने जाते',
  'dem-dest-k':'क्षयित AEQ जाता है','dem-dest-v':'UBI पूल (100%) — सभी मनुष्यों में बराबर बँटता है',
  'dem-warn-k':'पारदर्शिता','dem-warn-v':'हर पते के लिए अनुमानित मासिक कटौती दिखाई जाती है (/api/wirtschaft/konto); इसे दिन में एक बार, बुनियादी आय देने से पहले निपटाया जाता है',
  'story-title':'Aequitas की कहानी',
  'nodes-title':'सक्रिय नोड्स — वर्तमान नेटवर्क टोपोलॉजी',
  'nodes-desc':'Aequitas नेटवर्क वर्तमान में कई भौगोलिक रूप से वितरित नोड्स पर चलता है (वर्तमान संख्या ऊपर)। सभी ब्लॉक उत्पादन, स्टेट सिंक्रोनाइज़ेशन और API सेवा में भाग लेते हैं।',
  'run-node-title':'अपना नोड चलाएं','run-node-desc':'हर पंजीकृत व्यक्ति Aequitas नोड चला सकता है — कोई स्टेक नहीं, क्रिप्टो का ज्ञान नहीं, बस एक कमांड। नोड पूरी चेन रखता है और हर ब्लॉक ख़ुद जाँचता है। आप ऐप में एक पुष्टि से इसे अपने से जोड़ते हैं; आपके वॉलेट की निजी कुंजी कभी सर्वर पर नहीं जाती। <strong style="color:var(--text)">एक व्यक्ति, एक वैलिडेटर:</strong> जिस नोड का संचालक पंजीकृत व्यक्ति नहीं है, उसे अस्वीकार किया जाता है। जब तक हर नोड ब्लॉक का हर मान ख़ुद दोबारा नहीं गिनता, ब्लॉक उत्पादकों को आज संचालक हाथ से शामिल करता है। उन्हें रोज़ वैलिडेटर पूल (सभी स्वैप शुल्कों का 40%) से हिस्सा मिलता है, जिसका भार केवल दिन के उन मिनटों से तय होता है जिनमें उनका नोड शामिल था।',
  'bootstrap-title':'नया नोड कनेक्ट करें','bootstrap-desc':'कोई एंट्री पॉइंट कॉन्फ़िगर नहीं करना है — वैलिडेटर पते अंतर्निहित हैं। आपका नोड स्वयं रजिस्टर होता है, पूरी चेन स्थिति सिंक करता है और ब्लॉक उत्पादन में भाग लेता है। PRIMARY_NODE_URL केवल तभी सेट करें जब आप जानबूझकर एक विशिष्ट एंट्री पॉइंट तय करना चाहते हों।',
  'tech-title':'तकनीकी विशिष्टताएं','mm-config':'MetaMask कॉन्फ़िगरेशन',
  'k-lang':'भाषा','k-src':'स्रोत','evm-yes':'हाँ — JSON-RPC /rpc · MetaMask संगत',
  'proto-label':'Aequitas V8 प्रोटोकॉल — तकनीकी दस्तावेज़ीकरण',
  'ca-title':'अनुबंध पते',
  'ca-text':'चेन: Aequitas Chain (Chain ID: <span class="aeq-cid-voll">—</span>)<br>RPC: __RPC__<br><br>BioVerifier: 0xc369D27b49DE017d113Bbcb9A1884a9e745B6BE2<br>AequitasV8: 0x20D271028f32577FCd07b4583A8e0E4eBBdB4F78',
  'ca-desc':'AequitasV8 मनुष्यों का रजिस्टर रखता है: हर nullifier और हर commitment ठीक एक बार, और कौन पंजीकृत मनुष्य है। साथ ही यह वॉलेट को शेष राशि दिखाता है (ERC-20 दृश्य)। बाकी सब — शेष राशि, बुनियादी आय, संपत्ति सीमा, लेवी, शुल्क — चेन खुद दर्ज करती है (Go L1): अनुबंध को भेजा गया ट्रांसफ़र EVM से पहले रोका जाता है और वहीं दर्ज होता है, एक सेकंड से कम में, बिना EVM गैस, 0.1% शुल्क के साथ।<br><br>एक पंजीकरण के लिए तीन चीज़ें चाहिए: फ़ोन पर बना Groth16 शून्य-ज्ञान प्रमाण, चेहरा जाँच के हस्ताक्षरित प्रमाणपत्र, और इसी प्रमाण, इसी नेटवर्क और एक समय-सीमा पर व्यक्ति का अपना हस्ताक्षर (EIP-712)। BioVerifier अनुबंध चेन पर लगभग 10 ms में प्रमाण जाँचता है, और चेन पहले देखा गया हर nullifier अस्वीकार करती है — कभी कोई नाम, पहचान या बायोमेट्रिक डेटा जाने बिना।<br><br>यहाँ नया क्या है: रजिस्टर का कोई मालिक, कोई एडमिन फ़ंक्शन और कोई अपग्रेड मार्ग नहीं है, और उसे चलाने वाला कोड खुला है और इस रिपॉज़िटरी से दोबारा बनाया जा सकता है। भरोसा अब भी नोड्स के संचालन पर चाहिए, और उसे घटाने का ईमानदार तरीका अधिक स्वतंत्र वैलिडेटर और वेरिफ़ायर हैं, यहाँ कोई ज़्यादा ज़ोरदार वाक्य नहीं।',
  'poa-title':'1. जीवन का प्रमाण','poa-text':'<p>जब लोग मरते हैं, उनका AEQ धीरे-धीरे UBI पूल के माध्यम से समुदाय को वापस जाता है, बजाय Bitcoin की तरह हमेशा के लिए खोने के।</p>',
  'poa-box':'वर्ष 0–2: सामान्य उपयोग<br>वर्ष 2: चेतावनी 1 — Guardian जवाब दे सकता है<br>वर्ष 2+60 दिन: चेतावनी 2<br>वर्ष 2+120 दिन: चेतावनी 3<br>वर्ष 2+180 दिन: AEQ व्यक्तिगत एस्क्रो में<br>वर्ष 4: निष्क्रिय रहने पर — UBI पूल में वापस',
  'guard-text':'<p>एक विश्वसनीय Guardian (दूसरा सत्यापित मानव) पुष्टि कर सकता है कि कोई अभी भी जीवित है, बिना किसी वित्तीय अधिकार के।</p>',
  'guard-box':'प्रति मानव 1 Guardian · दूसरा सत्यापित मानव होना चाहिए<br>Guardian केवल confirmAlive() कॉल कर सकता है · शून्य वित्तीय अधिकार<br>Guardian धन नहीं हिला सकता · अधिकतम 3 · Timelock 7 दिन',
  'dem-title':'3. रुके पैसे की कटौती: जमाखोरी-रोधी तंत्र',
  'dem-box':'लोग: सिर्फ़ 5,000 AEQ से ऊपर वाले हिस्से पर 0.5%/महीना; रोज़मर्रा का जीवन और बचत अछूते रहते हैं<br>व्यवसाय: 1.5 महीने के कारोबार तक मुफ़्त (कम से कम 2,000 AEQ), फिर 0.5%/महीना, 3 महीने के कारोबार से ऊपर 1%/महीना<br>अन्य पते: 1%/महीना, अधिकतम 250 AEQ<br>रोज़ाना निपटाया जाता है, 100% बुनियादी आय में (जलाया नहीं जाता)',
  'dem-text':'<p>ऐतिहासिक उदाहरण: वर्गल प्रयोग (ऑस्ट्रिया, 1932) ने डेमरेज मुद्रा का उपयोग किया और एक साल में बेरोज़गारी 25% घटाई। कीमगाउअर (जर्मनी, 2003) इसी तरह के तंत्र के साथ 20 से ज़्यादा वर्षों से सफलता से चल रहा है।</p><p>ये नियम 26 सितंबर 2026 से लागू हैं और 30 सितंबर 2026 को फिर से शुरू हुए नेटवर्क पर बिना बदलाव के लागू होते हैं।</p>',
  'cap-title':'4. धन सीमा — गणितीय निष्पक्षता','cap-box':'लोगों की सीमा: max(5,min(N,25))× उचित हिस्सा (1,000 AEQ)<br>1–4 लोग: 5× · प्रति व्यक्ति +1× · 25 से: हमेशा 25×<br>अतिरिक्त राशि तुरंत बाँटी जाती है · व्यवसाय: कोई तय सीमा नहीं, रुके पैसे की कटौती · अन्य पते: अधिकतम 250 AEQ',
  'ubi-title':'5. यूनिवर्सल बेसिक इनकम','ubi-box':'स्रोत: ट्रांसफ़र शुल्क (100%) · स्वैप शुल्क (30%) · रुके पैसे की कटौती · निकासी कटौती (2%) · सीमा से ज़्यादा राशि · निष्क्रियता एस्क्रो<br><br>रोज़: UBI पूल सभी पंजीकृत लोगों में बराबर बाँटा जाता है। हर वितरण के बाद वह शून्य हो जाता है और लगातार फिर भरता है।',
  'inf-title':'6. कोई एल्गोरिदमिक मुद्रास्फीति नहीं','inf-box':'नया AEQ बनाने वाला एकमात्र नियम: एक नया सत्यापित मनुष्य पंजीकरण करता है।<br><br>कुल आपूर्ति = सत्यापित मनुष्य × 1,000 AEQ<br><br>ईमानदारी से, बीटा के दौरान: यह नियम ब्लॉक बनाने वाला नोड लागू करता है, और आज वह संचालक का एक ही नोड है, एक ही मिलान सेवा के साथ। दूसरे नोड अभी खुद नहीं जाँच सकते कि किसी पंजीकरण ने चेहरा जाँच पास की। जब तक यह जाँच सर्वसम्मति का हिस्सा नहीं बनती, संचालक AEQ बना सकता है। संस्थापकों को कोई आवंटन नहीं मिला।',
  'btn-download-app':'AEQUITAS ऐप डाउनलोड करें',
  'swap-title':'🔄 AEQ ↔ tUSD स्वैप करें','swap-sub':'नेटिव लिक्विडिटी पूल के माध्यम से AEQ को tUSD (सिमुलेटेड टेस्ट डॉलर) से बदलें। स्वैप पर 0.1% शुल्क; सामान्य AEQ ट्रांसफर भी 0.1% प्रोटोकॉल शुल्क देते हैं, जो पूरा बुनियादी आय में जाता है (कोई EVM गैस नहीं)।',
  'swap-priv-bar':'🔒 0.1% स्वैप शुल्क · AEQ ट्रांसफर पर 0.1% प्रोटोकॉल (बिना EVM गैस) · tUSD टेस्ट मुद्रा',
  'swap-your-aeq':'आपका AEQ','swap-your-tusd':'आपका tUSD',
  'swap-fee-est':'प्रोटोकॉल शुल्क (0.1%)','swap-details-hdr':'स्वैप विवरण',
  'swap-out-lbl':'आप प्राप्त करेंगे (अनुमानित)','swap-impact-lbl':'मूल्य प्रभाव','swap-rate-lbl':'विनिमय दर',
  'swap-depth-lbl':'पूल संरचना','amm-title':'x × y = k — कॉन्स्टेंट प्रोडक्ट AMM',
  'amm-text':'AEQ स्वैप करते समय AEQ रिजर्व बढ़ता है और tUSD रिजर्व घटता है — उनका गुणनफल हमेशा k के बराबर रहता है। बड़े स्वैप से मूल्य पर अधिक प्रभाव।',
  'swap-btn-go':'🔄 स्वैप करें',
  'swap-log-hint':'// स्वैप करने के लिए वॉलेट कनेक्ट करें...',
  'swap-no-liquidity':'अभी tUSD नहीं है?','swap-faucet-desc':'पंजीकृत मनुष्य एक बार टेस्ट tUSD का दावा कर सकते हैं','swap-btn-faucet':'💧 टेस्ट tUSD का दावा करें',
  'swap-addliq-title':'लिक्विडिटी प्रदान करें','swap-addliq-desc':'पहले डिपॉजिट करें — आपका अनुपात प्रारंभिक मूल्य तय करता है।','swap-btn-addliq':'💧 लिक्विडिटी जोड़ें',
  'swap-lp-title':'आपकी LP स्थिति','swap-lp-share':'पूल हिस्सा','swap-lp-withdrawable':'निकालने योग्य',
  'swap-lp-pct-label':'आपकी स्थिति का %','swap-lp-youget':'आप प्राप्त करेंगे','swap-btn-removeliq':'🔥 लिक्विडिटी हटाएं',
  'swap-pool-title':'AEQ / tUSD — पूल स्थिति',
  'swap-pool-aeq':'AEQ रिजर्व','swap-pool-tusd':'tUSD रिजर्व','swap-pool-price':'स्पॉट मूल्य',
  'swap-fee-bps':'स्वैप शुल्क',
  'swap-pools-addr-title':'टोकनोमिक्स पूल पते',
  'swap-validators':'वैलिडेटर (40%)','swap-lps':'लिक्विडिटी प्रदाता (30%)','swap-ubi':'UBI पूल (30%)','swap-treasury':'ट्रेजरी (0%)',
  'ubi-hero-title':'यूनिवर्सल बेसिक इनकम — UBI पूल',
  'ubi-hero-sub':'जमा हो रहा है — अगला भुगतान सभी सत्यापित मनुष्यों को समान रूप से वितरित:',
  'ubi-hero-sub-empty':'पिछले 20:00 भुगतान के बाद से पूल खाली है। यह ट्रांसफ़र शुल्क, स्वैप शुल्क (0.1% का 30%), रुके पैसे की कटौती, निकासी कटौती और सीमा से ज़्यादा राशि से भरता है।',
  'ubi-time-bar-lbl':'दैनिक भुगतान तक का समय (बर्लिन समय 20:00)',
  'ubi-bal-lbl':'वर्तमान पूल बैलेंस','ubi-hero-desc':'समान रूप से विभाजित · हर 24 घंटे भुगतान · पूल शून्य होता है · न्यूनतम बैलेंस की जरूरत नहीं',
  'ubi-how-fills':'UBI पूल कैसे भरता है',
  'ubi-src-swap':'स्वैप शुल्क','ubi-src-swap-d':'प्रत्येक AEQ↔tUSD स्वैप अपने 0.1% शुल्क का 30% योगदान देता है।',
  'ubi-src-dem':'रुके पैसे की कटौती','ubi-src-dem-d':'5,000 AEQ से ऊपर लोग (0.5%/महीना), 1.5 महीने के कारोबार से ऊपर व्यवसाय (0.5–1%/महीना) और अन्य पते (1%/महीना)। रोज़ाना निपटाया जाता है, 100% बुनियादी आय में जाता है। 26 सितंबर 2026 से।',
  'ubi-src-cap':'सीमा अधिशेष','ubi-src-cap-d':'सीमा से ऊपर वाले व्यक्तियों (उचित हिस्से का 25 गुना = 25,000 AEQ; जब तक 25 से कम मनुष्य पंजीकृत हैं तब तक कम: प्रति मनुष्य 1,000 AEQ, कम से कम 5,000) का अतिरिक्त तुरंत पुनर्वितरित होता है। 100% मूल आय में जाता है। व्यवसायों की कोई निश्चित सीमा नहीं है।',
  'pools4-header':'तीन पुनर्वितरण पूल',
  'ubi-see-above':'ऊपर काउंटडाउन देखें','ubi-timer-above':'⏰ काउंटडाउन ऊपर दिखाया गया',
  'usp-headline':'इतिहास में पहली बार — सब एक समान से शुरू करते हैं',
  'usp-sub':'अगर आपके पास Android स्मार्टफोन है तो आप पात्र हैं। बिना बैंक, बिना क्रिप्टो ज्ञान, बिना निवेश।',
  'usp-c1-title':'0.1% शुल्क · कोई EVM गैस नहीं','usp-c1-desc':'पंजीकरण के लिए ETH/MATIC गैस नहीं चाहिए। ट्रांसफ़र पर 0.1% प्रोटोकॉल शुल्क लगता है (नोड से लाइव) — «हमेशा मुफ़्त» नहीं।',
  'usp-c2-title':'प्रत्येक मानव के लिए 1,000 AEQ','usp-c2-desc':'अरबपति हो या निर्वाह किसान — हर किसी को ठीक 1,000 AEQ मिलते हैं। न ज़्यादा, न कम। सबके लिए एक जैसी शुरुआत, कोड में तय।',
  'usp-c3-title':'सभी के लिए सुलभ','usp-c3-desc':'कोई बैंक खाता नहीं, कोई क्रेडिट कार्ड नहीं, कोई सरकारी पहचान नहीं, खरीदने के लिए कोई अतिरिक्त हार्डवेयर नहीं — बस वह कैमरा जो आपके एंड्रॉइड फोन में पहले से है।',
  'usp-c4-title':'हमेशा के लिए दैनिक UBI','usp-c4-desc':'पंजीकरण के बाद आप बिना कुछ किए दैनिक बुनियादी आय वितरण में अपने आप शामिल होते हैं। वही बाँटा जाता है जो शुल्क और संपत्ति-सीमा ने साझा कोष में डाला है — शांत दिनों में यह बहुत कम या शून्य हो सकता है।',
  'v7-intro-title':'AequitasV8 क्या है?',
  'v7-intro-text':'AequitasV8 के ठीक दो काम हैं: मनुष्यों का रजिस्टर और वॉलेट के लिए शेष राशि का ERC-20 दृश्य। हर पंजीकरण में व्यक्ति का अपना हस्ताक्षर (EIP-712) होता है, जो इस नेटवर्क, इस प्रमाण और एक समय-सीमा से बँधा है — 30 सितंबर 2026 के पुनः आरंभ से पहले का हस्ताक्षर यहाँ मान्य नहीं। कोई मालिक नहीं, कोई एडमिन फ़ंक्शन नहीं, कोई अपग्रेड नहीं। शेष राशि, बुनियादी आय और शुल्क चेन खुद दर्ज करती है (Go L1), ट्रांसफ़र भी (कोई EVM गैस नहीं, 0.1% शुल्क)।',
  'swap-sell-label':'बेचें','swap-receive-label':'प्राप्त करें',
  'guard-title':'🛡 गार्जियन सिस्टम','guard-my-lbl':'मेरा गार्जियन','guard-none':'कोई नहीं',
  'guard-set-lbl':'गार्जियन सेट / बदलें','guard-set-hint':'Aequitas का पंजीकृत मानव होना आवश्यक · 7-दिन का टाइम लॉक · गार्जियन केवल आपकी जीवितता की पुष्टि कर सकता है, फंड तक नहीं पहुंच सकता · प्रति गार्जियन अधिकतम 3 वार्ड',
  'guard-confirm-lbl':'जीवित होने की पुष्टि करें (गार्जियन के रूप में)','guard-confirm-hint':'यदि आपका वार्ड अपने वॉलेट तक नहीं पहुंच सकता, तो 910 दिनों की निष्क्रियता के बाद उनके फंड एस्क्रो में जाने से रोकने के लिए उनकी जीवितता की पुष्टि करें।','guard-recover-btn':'🔓 एस्क्रो से वापस लें',
  'faq-title':'❓ सामान्य प्रश्न','faq-q1':'क्या मेरा बायोमेट्रिक डेटा सुरक्षित है?','faq-a1':'आपका चेहरा कैप्चर करके स्वतंत्र मिलान सेवाओं (अभी एक) को भेजा जाता है — “एक व्यक्ति, एक खाता” जाँचने का यही एकमात्र तरीका है। फ़ोटो और चेहरे का पूरा विवरण कुछ ही सेकंड में हटा दिए जाते हैं; वे संग्रहीत नहीं होते। जो रखा जाता है वह 64 बाइट का एक अंश है (512 हाँ/ना मान): इससे चेहरा दोबारा नहीं बनाया जा सकता, पर यह लौटकर आए व्यक्ति को पहचान लेता है, इसलिए इसे बायोमेट्रिक डेटा माना जाता है। एक ईमानदार सीमा, जो बताई जाती है, छिपाई नहीं जाती: हर सेवा पूरा अंश रखती है। एक विभाजित मोड, जिसमें कोई भी सेवा उसे पूरा नहीं रखती, बनाया और परखा गया है, पर अभी बाध्यकारी जाँच नहीं है।',
  'faq-q1b':'क्या पंजीकरण साबित करता है कि मैं एक अद्वितीय वास्तविक व्यक्ति हूं?','faq-a1b':'किसी डिवाइस कुंजी से कभी जितना हो सकता था उससे बेहतर, और अभी संख्या के रूप में सिद्ध नहीं। चेहरे की तुलना स्वतंत्र मिलान सेवाएँ करती हैं, जिनका बहुमत सहमत होना चाहिए (3 अक्टूबर 2026 से केवल एक चल रही है, प्रतिदिन अधिकतम 25 नए पंजीकरण), और प्रूफ़ सर्वर उनके हस्ताक्षरित सत्यापन के बिना पंजीकरण अस्वीकार करता है — इसलिए दूसरे फ़ोन पर वही व्यक्ति पकड़ा जाता है, जो कोई डिवाइस कुंजी कभी नहीं कर सकी। 30 सितंबर 2026 के पुनः आरंभ के बाद से यह हर खाते पर लागू है। बताई गई सीमा: त्रुटि दर तय नहीं है — सीमा असली कैप्चर पर कैलिब्रेट नहीं हुई है, जिसके लिए लगभग 1,000 नकली जोड़े चाहिए। जीवंतता: आज केवल नज़र वाला कार्य बाध्यकारी है; अधिक मज़बूत संकेत मापे और कैलिब्रेट किए जा रहे हैं। दीर्घकाल में Aequitas वास्तव में एक व्यक्ति, एक पंजीकरण सुनिश्चित करने के लिए आइरिस स्कैन पर निर्भर करेगा। इसे भरोसेमंद और निजता की रक्षा करते हुए कैसे लागू किया जाए, इस पर अभी काम चल रहा है; हार्डवेयर और समय-सीमा अभी तय नहीं हैं।',
  'faq-q2':'क्या मैं बाद में अलग वॉलेट से रजिस्टर कर सकता/सकती हूं?','faq-a2':'दोबारा पंजीकरण नहीं, लेकिन स्थानांतरण संभव है। एक पंजीकरण ठीक एक वॉलेट का होता है: आपके चेहरे से बना nullifier केवल एक बार खर्च होता है। वॉलेट खो जाने पर आप ऐप में अपने चेहरे से अपनी मानव-पहचान नए वॉलेट पर ले जाते हैं („खाता वापस पाएँ“): रिकवरी कोड के साथ तुरंत, अन्यथा 14 दिन बाद, जिनमें पुराना वॉलेट आपत्ति कर सकता है। शेष राशि पुराने वॉलेट में रहती है और दूसरा प्रारंभिक अनुदान नहीं मिलता।',
  'faq-q3':'अगर मैं अपना फोन खो दूं तो क्या होगा?','faq-a3':'आपके AEQ आपकी निजी कुंजी से जुड़े हैं, फ़ोन से नहीं: सीड फ़्रेज़ से आप किसी भी डिवाइस पर अपना वॉलेट खोल सकते हैं। अगर सीड फ़्रेज़ भी खो गया है, तो अपने चेहरे से अपनी मानव-पहचान नए वॉलेट पर ले जाएँ: रिकवरी कोड के साथ तुरंत (ऐप पंजीकरण के तुरंत बाद इसे देता है; हर वॉलेट का ठीक एक, बदला नहीं जा सकता), अन्यथा 14 दिन बाद। हालाँकि पुराने वॉलेट की राशि तब खो जाती है।',
  'path-title':'अपना रास्ता चुनें','path-human-title':'मैं एक मानव हूं','path-human-desc':'मैं पंजीकरण करना, 1,000 AEQ प्राप्त करना और बेसिक इनकम नेटवर्क में शामिल होना चाहता/चाहती हूं।','path-human-steps':'1. Aequitas Android ऐप डाउनलोड करें<br>2. ऐप में छोटी लाइव चेहरा जाँच करें<br>3. MetaMask कनेक्ट करें<br>4. जाँच पास होते ही 1,000 AEQ पाएँ',
  'path-node-title':'मैं एक नोड ऑपरेटर हूं','path-node-desc':'मैं पूर्ण नोड चलाना, ब्लॉक उत्पादन में भाग लेना और 40% वैलिडेटर पूल से कमाना चाहता/चाहती हूं।','path-node-steps':'1. ऐप में मनुष्य के रूप में पंजीकरण करें (आवश्यक)<br>2. एक छोटा Linux सर्वर किराये पर लें<br>3. एक कमांड चिपकाएँ — यह केवल आपका वॉलेट पता पूछती है<br>4. ऐप में अनुरोध की पुष्टि करें (नोड टैब)<br>5. ब्लॉक उत्पादक के रूप में शामिल होने के बाद: वैलिडेटर पूल से रोज़ाना हिस्सा',
  'path-dev-title':'मैं एक डेवलपर हूं','path-dev-desc':'मैं Aequitas पर निर्माण करना, API को एकीकृत करना या प्रोटोकॉल में योगदान देना चाहता/चाहती हूं।','path-dev-steps':'1. EVM-संगत JSON-RPC<br>2. Chain ID: <span class="aeq-cid">—</span> · RPC: /rpc<br>3. OpenAPI: /api/* एंडपॉइंट<br>4. मेट्रिक्स: /metrics (Prometheus)',
  'story-flow-title':'AEQ टोकन प्रवाह आरेख','story-topo-title':'नेटवर्क टोपोलॉजी — वर्तमान स्थिति',
  'swap-price-title':'AEQ / tUSD — लाइव मूल्य','swap-price-desc':'पूल रिज़र्व से रियल-टाइम मूल्य (x·y=k)। हर 8 सेकंड में नए पूल डेटा के साथ अपडेट।','swap-price-empty':'अभी पूल डेटा नहीं — मूल्य चार्ट देखने के लिए लिक्विडिटी जोड़ें।',
  'k-zkp':'ZKP सिस्टम','k-hash':'हैश सिस्टम','k-sybil-prot':'Sybil सुरक्षा',
  
  
  's-validators':'सक्रिय वैलिडेटर',
  'expl-heading':'ब्लॉक एक्सप्लोरर'}
};

function showStab(parentId, stabId, el) {
  const parent = document.getElementById(parentId);
  parent.querySelectorAll('.stab-panel').forEach(p => p.classList.remove('active'));
  parent.querySelectorAll('.stab').forEach(s => s.classList.remove('active'));
  document.getElementById(stabId).classList.add('active');
  el.classList.add('active');
  if (stabId === 'eqi-score') { setTimeout(function(){ drawGiniHistoryChart(); }, 30); }
  if (stabId === 'eqi-lorenz') { setTimeout(drawLorenzCurve, 30); }
  if (stabId === 'eqi-economy') { setTimeout(drawWcapSlideChart, 30); }
  // Push sub-route URL
  // FIX (2026-07-21): this map must have one entry per real stab-panel id
  // (see the <div id="..." class="stab-panel"> list in explorer.html) or a
  // reload silently loses the sub-tab — a panel missing here isn't visibly
  // broken while clicking around (showStab above already switched the
  // visible panel), it only surfaces on refresh, when activateTabFromPath
  // has no URL slug to restore and falls back to the tab's first panel.
  // 'eqi-charts' never matched any real id (the panel is 'eqi-story');
  // 'net-consensus'/'net-story' were missing outright — both silently
  // broken sub-tabs, reported live as "refresh jumps back to Overview or
  // Run a Node" for the Network tab specifically.
  const tabSlugMap = {'tab-register':'register','tab-explorer':'explorer','tab-index':'index','tab-network':'network','tab-exchange':'exchange'};
  const stabSlugMap = {'sep-blocks':'blocks','sep-humans':'humans','eqi-score':'score','eqi-lorenz':'distribution','eqi-economy':'economy','eqi-story':'story','net-overview':'overview','net-consensus':'consensus','net-story':'story','net-runnode':'node','net-verifier':'verifier','net-protocol':'protocol','exch-swap':'swap','exch-liquidity':'liquidity'};
  const tabSlug = tabSlugMap[parentId];
  const stabSlug = stabSlugMap[stabId];
  if (tabSlug && stabSlug) history.pushState(null, '', '/' + tabSlug + '/' + stabSlug);
  syncActiveAria();
}

function showTab(name, el) {
  document.querySelectorAll('.tab-content').forEach(function(t) {
    t.classList.remove('active');
    t.style.display = ''; // clear any server-injected inline style
  });
  document.querySelectorAll('.tab').forEach(function(t) { t.classList.remove('active'); });
  const tabContent = document.getElementById('tab-' + name);
  if (!tabContent) return;
  tabContent.classList.add('active');
  el.classList.add('active');
  // Always activate first stab-panel when switching tabs
  var panels2 = tabContent.querySelectorAll('.stab-panel');
  var stabs2 = tabContent.querySelectorAll('.stab');
  panels2.forEach(function(p){p.classList.remove('active');});
  stabs2.forEach(function(s){s.classList.remove('active');});
  if (panels2.length) panels2[0].classList.add('active');
  if (stabs2.length) stabs2[0].classList.add('active');
  if (name === 'exchange') { loadPoolStatus(); preloadPriceHistory(); }
  history.pushState(null, '', '/' + name);
  syncActiveAria();
}

function goTab(name, stabId) {
  let el = null;
  document.querySelectorAll('.tab').forEach(t => {
    if ((t.getAttribute('data-args') || '').includes('"' + name + '"')) el = t;
  });
  if (el) showTab(name, el);
  if (stabId) {
    const stabEl = document.querySelector(`#tab-${name} .stab[data-args*='"${stabId}"']`);
    if (stabEl) showStab('tab-' + name, stabId, stabEl);
  }
}

// The chosen language has to outlive the page view. Every tab in the bar is a
// real URL served as its own document (/register, /network, ...), and the
// landing page at / is a separate document again — so "switching language"
// only ever applied to whatever was on screen at that second, and the next
// click put everything back to English. Storing the choice is what makes the
// selector mean anything at all.
const LANG_KEY = 'aeq_lang';

function setLang(lang) {
  if (!T[lang]) return;
  curLang = lang;
  const sel = document.getElementById('lang-sel');
  if (sel) sel.value = lang;
  document.documentElement.dir = lang === 'ar' ? 'rtl' : 'ltr';
  document.documentElement.lang = lang;
  try { localStorage.setItem(LANG_KEY, lang); } catch (e) { /* private mode — language then lasts this page view only */ }
  const t = T[lang];
  document.querySelectorAll('[data-i18n]').forEach(el => {
    const key = el.getAttribute('data-i18n');
    // Translation strings may contain safe HTML (bold, emphasis) — this is intentional.
    // Never allow user-supplied content to flow into the T object.
    if (t[key] !== undefined) el.innerHTML = t[key];
  });
  showRegistrationText(); // "ALREADY REGISTERED" und "PROOF READY" bleiben
  // Re-apply the live block-time value into any translated string that
  // still has the __BT__ placeholder (see applyBlockTime's own comment) —
  // setLang() just overwrote innerHTML from the raw T[lang] dictionary
  // entry, which always contains the literal token, not a resolved value.
  applyBlockTime(lastKnownBlockTime);
  applyChainId(lastKnownChainId);
  applyRpcUrl(); // same reasoning, see applyRpcUrl's own comment — no API data needed, so no guard to trip on
  if (typeof zeigeQuantengeld === 'function') zeigeQuantengeld();
}

// lastKnownBlockTime + applyBlockTime: __BT__ is a placeholder embedded in
// every locale's blocks-desc string (and k-btime-val's plain text) instead
// of a hardcoded number — see this file's own 2026-07-05 audit fix history:
// BLOCK_TIME changed 4 times in one night and a hardcoded "~6 seconds"
// stayed wrong in 9 of 12 languages for hours because nothing ever
// re-checked it. Always reflects /api/status's own block_time field
// (loadStatus, called every 6s) instead of a number baked in at whatever
// moment this page happened to be written — this can never go stale again
// regardless of how many more times BLOCK_TIME changes.
let lastKnownBlockTime = null;
const BLOCKTIME_PHRASE = {
  en: n => '~' + n + ' second' + (n === 1 ? '' : 's'),
  de: n => '~' + n + ' Sekunde' + (n === 1 ? '' : 'n'),
  es: n => '~' + n + ' segundo' + (n === 1 ? '' : 's'),
  pt: n => '~' + n + ' segundo' + (n === 1 ? '' : 's'),
  fr: n => '~' + n + ' seconde' + (n === 1 ? '' : 's'),
  it: n => '~' + n + ' second' + (n === 1 ? 'o' : 'i'),
  ru: n => '~' + n + ' секунд' + (n === 1 ? 'а' : (n >= 2 && n <= 4 ? 'ы' : '')),
  tr: n => '~' + n + ' saniye',
  id: n => '~' + n + ' detik',
  zh: n => '约' + n + '秒',
  ar: n => '~' + n + ' ثانية',
  hi: n => '~' + n + ' सेकंड'};
function applyBlockTime(blockTimeSeconds) {
  if (blockTimeSeconds === undefined || blockTimeSeconds === null) return;
  lastKnownBlockTime = blockTimeSeconds;
  const f = BLOCKTIME_PHRASE[curLang] || BLOCKTIME_PHRASE.en;
  const phrase = f(blockTimeSeconds);
  document.querySelectorAll('[data-i18n]').forEach(function(el) {
    if (el.innerHTML.indexOf('__BT__') !== -1) {
      el.innerHTML = el.innerHTML.split('__BT__').join(phrase);
    }
  });
  const specEl = document.getElementById('k-btime-val');
  if (specEl) specEl.textContent = phrase + ' average';
}

// FIX (audit 2026-08-16): the Protocol V7 docs card's RPC address was
// hardcoded per-locale to https://aequitas.digital/rpc, which doesn't
// resolve to this network until the 2026-08-18 domain switch — before that,
// every visitor reading the docs card saw an RPC endpoint that doesn't work.
// __RPC__ is the same placeholder mechanism as __BT__ above, but substituted
// in its OWN pass rather than folded into applyBlockTime: that function
// returns early whenever lastKnownBlockTime is still null (true on first
// load, before any /api/status response has arrived), which would have left
// __RPC__ sitting there as literal, visible text — unlike the block-time
// phrase, this value needs no API data at all, so it must not share that
// guard.
// Chain-ID in Texten: <span class="aeq-cid"> / <span class="aeq-cid-voll">
// (mit Hex) in den Uebersetzungen und in explorer.html. Gefuellt mit der ID,
// die /api/status meldet (loadStatus) -- nur 1926 oder 19260930, sonst "—".
// Nach dem Wechsel zeigt die Seite so von selbst die neue ID.
let lastKnownChainId = null;
function applyChainId(id) {
  lastKnownChainId = AEQ_CHAIN_IDS.includes(id) ? id : null;
  const kurz = lastKnownChainId ? String(lastKnownChainId) : '—';
  const voll = lastKnownChainId ? lastKnownChainId + ' · ' + aeqChainHex(lastKnownChainId) : '—';
  document.querySelectorAll('.aeq-cid').forEach(function(el) { el.textContent = kurz; });
  document.querySelectorAll('.aeq-cid-voll').forEach(function(el) { el.textContent = voll; });
}

function applyRpcUrl() {
  const rpcUrl = window.location.origin + '/rpc';
  document.querySelectorAll('[data-i18n]').forEach(function(el) {
    if (el.innerHTML.indexOf('__RPC__') !== -1) {
      el.innerHTML = el.innerHTML.split('__RPC__').join(rpcUrl);
    }
  });
}

function fmt(n) {
  if (n === undefined || n === null) return '—';
  if (typeof n === 'number') return n.toLocaleString();
  return n;
}

function timeAgo(ts) {
  const d = Math.floor(Date.now() / 1000) - ts;
  if (d < 60) return d + 's ago';
  if (d < 3600) return Math.floor(d / 60) + 'm ago';
  return Math.floor(d / 3600) + 'h ago';
}

function short(h, s, e) {
  s = s || 8; e = e || 6;
  return h ? h.slice(0, s) + '...' + h.slice(-e) : '—';
}

function avatarColor(a) {
  const c = ['#4FC3F7', '#00E676', '#FFB300', '#CE93D8', '#EF5350', '#4DD0E1'];
  return c[parseInt((a || '0x00').slice(2, 4), 16) % c.length];
}

async function addToMetaMask(bekannt) {
  if (!window.ethereum) { addLog('🦊 MetaMask not found — <a href="https://metamask.io/download/" target="_blank" style="color:var(--gold)">install MetaMask</a> to use this feature.', 'warn', true); return; }
  // Die Chain-ID, die der Knoten jetzt meldet (CHAIN-ID-Block oben).
  let id = bekannt;
  try {
    if (!AEQ_CHAIN_IDS.includes(id)) id = await aeqChainId();
  } catch (e) { addLog(e.message, 'err'); return; }
  const cidHex = aeqChainHex(id);
  try {
    await window.ethereum.request({
      method: 'wallet_addEthereumChain',
      params: [{
        chainId: cidHex,
        chainName: 'Aequitas Chain',
        // AEQ is declared here as the chain's native currency (like ETH on
        // Ethereum) — MetaMask shows this automatically in the main
        // account balance display once eth_getBalance returns real
        // values, no further setup needed. We previously ALSO called
        // wallet_watchAsset below to add AEQ again as a separate ERC20
        // custom token. That meant AEQ showed up twice in MetaMask: once
        // correctly as the native balance, and once as an ERC20 entry
        // whose balance came from the V7 contract's balanceOf() mapping
        // instead — two numbers for "your AEQ" that could drift apart
        // (e.g. after a native transfer, only the native number changes,
        // while the ERC20 entry still shows the contract's value). Now
        // that registration and transfers write to the native balance,
        // the ERC20 entry no longer reflects the real, current state and
        // has been removed.
        nativeCurrency: { name: 'AEQ', symbol: 'AEQ', decimals: 18 },
        // FIX (audit 2026-08-16): hardcoded to https://aequitas.digital,
        // which does not resolve to this network until the 2026-08-18
        // domain switch (docs/LAUNCH_2026-08-18.md) — today it resolves to a
        // different, near-empty chain. Every visitor clicking "Add to
        // MetaMask" before that date got a wallet configured against a host
        // that answers with someone else's chain. window.location.origin is
        // whatever host actually served this page — the temporary IP today,
        // the real domain from 2026-08-18 onward — so this is correct on
        // both sides of the switch with no revert needed.
        rpcUrls: [window.location.origin + '/rpc'],
        blockExplorerUrls: [window.location.origin]
      }]
    });
  } catch (e) { console.error('MetaMask error:', e); }
  // FIX (P2, beta-launch audit 2026-07-05): wallet_addEthereumChain only
  // switches the active network when the chain is being added for the
  // FIRST time — a returning user who already added Aequitas Chain in a
  // previous session but is currently active on a different network (the
  // common case: they used MetaMask for something else since) got no
  // prompt at all, then hit confusing failures deep into registration/swap
  // flows instead of a clear, immediate "switch network" prompt. Explicitly
  // request the switch regardless of whether the add above was a no-op.
  try {
    await window.ethereum.request({
      method: 'wallet_switchEthereumChain',
      params: [{ chainId: cidHex }]
    });
  } catch (e) { console.error('MetaMask network switch error:', e); }
}

// UBI countdown timer — counts down to the next daily distribution.
// secsRemaining comes from the server (uptime modulo 86400 subtracted from 86400).
// Once it reaches zero it resets to 24h and keeps ticking, since the
// distribution just ran and the next one is 24h away again.
let ubiTimerInterval = null;
function startUBITimer(secsRemaining) {
  if (ubiTimerInterval) clearInterval(ubiTimerInterval);
  let secs = secsRemaining;
  const els = [
    document.getElementById('ubi-timer'),
    document.getElementById('validators-timer'),
    document.getElementById('lp-timer'),
  ].filter(Boolean);
  if (!els.length) return;

  const fmt = s => {
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    const sec = s % 60;
    return String(h).padStart(2,'0') + 'h ' + String(m).padStart(2,'0') + 'm ' + String(sec).padStart(2,'0') + 's';
  };

  els.forEach(el => el.textContent = fmt(secs));
  ubiTimerInterval = setInterval(() => {
    secs--;
    if (secs <= 0) {
      secs = 86400;
      els.forEach(el => { el.style.color = 'var(--green)'; });
      setTimeout(() => { els.forEach(el => { el.style.color = ''; }); }, 3000);
      // Refresh only pool balances after distribution — do NOT call loadStatus()
      // here because loadStatus() calls startUBITimer() which would restart the
      // timer from 0 again if next_ubi_at hasn't been written yet → 2s reset loop.
      setTimeout(() => { if (typeof loadPoolStatus === 'function') loadPoolStatus(); }, 3000);
    }
    els.forEach(el => el.textContent = fmt(secs));
  }, 1000);
}

// loadTopology renders the "Active Nodes" grid and the network topology
// SVG from live data (/api/status + /api/peers) instead of the 3 hardcoded
// node boxes/SVG rects this page used to ship with — beta-launch audit
// 2026-07-05. The project's own design explicitly invites any registered
// human to run an additional validator node (see nodes-desc), so hardcoding
// exactly 3 specific node names/URLs meant every new node required another
// manual edit here, and the page would keep claiming "three nodes" forever
// even after a 4th joined. Peer roles beyond "is this node itself the
// primary" aren't derivable from a single fetch (ActivePeers returns bare
// URLs, not each peer's own is_primary flag), so non-self nodes are
// labeled generically as "Node" rather than guessing a role we can't verify.
let loadTopologySeq = 0;
async function loadTopology() {
  const grid = document.getElementById('node-grid');
  const badge = document.getElementById('node-count-badge');
  const svg = document.getElementById('topology-svg');
  if (!grid && !badge && !svg) return;
  const mySeq = ++loadTopologySeq;
  try {
    const [statusRes, peersRes] = await Promise.all([
      fetch('/api/status').then(function(r) { return r.json(); }).catch(function() { return {}; }),
      fetch('/api/peers').then(function(r) { return r.json(); }).catch(function() { return { peers: [] }; }),
    ]);
    if (mySeq !== loadTopologySeq) return;

    const selfUrl = window.location.origin;
    const norm = function(u) { return (u || '').replace(/\/+$/, ''); };
    const peerUrls = Array.isArray(peersRes.peers) ? peersRes.peers : [];
    const dedupedPeers = peerUrls.filter(function(u) { return u && norm(u) !== norm(selfUrl); });
    const nodes = [{ url: selfUrl, isPrimary: !!statusRes.is_primary, self: true, roleKnown: typeof statusRes.is_primary === 'boolean', gitCommit: statusRes.git_commit }]
      .concat(dedupedPeers.map(function(u) { return { url: u, isPrimary: false, self: false, roleKnown: false, gitCommit: null }; }));

    if (badge) badge.textContent = '(' + nodes.length + ')';

    // FIX (2026-07-21): fetch each PEER's own /api/status too, not just this
    // node's — /api/status sets Access-Control-Allow-Origin: * specifically
    // so this cross-origin read works. The one real question this whole
    // session kept running into ("is every node actually on the same
    // commit?") used to require checking each node's CI/deploy history by
    // hand; now it's answerable at a glance right here. Best-effort: an
    // HTTPS page fetching a peer that's only reachable over plain HTTP (a
    // bare-IP node with no TLS cert) gets blocked by the browser as mixed
    // content — gitCommit just stays null for that peer, rendered as "—"
    // rather than breaking the rest of the grid.
    // FIX (2026-08-16, reported live): this used to fetch each peer's
    // /api/status straight from the browser, and every one of those reads was
    // refused by this page's OWN Content-Security-Policy —
    //   "Connecting to 'http://173.249.37.118:8080/api/status' violates the
    //    following Content Security Policy directive: connect-src 'self' …"
    // So the primary showed up on a secondary's Network tab as a node whose
    // role could not be verified, and the commit column was permanently "—".
    // Widening connect-src to arbitrary peer origins would be the wrong trade,
    // and would not help anyway once this page is served over HTTPS on
    // 2026-08-18 while the validators answer on plain HTTP (mixed content).
    // The node has no such restriction and already talks to its peers, so it
    // asks on our behalf: one same-origin call, /api/peers/status.
    const peerInfo = {};
    try {
      const ps = await fetch('/api/peers/status');
      if (ps.ok) {
        const pj = await ps.json();
        (pj.peers || []).forEach(function(p) { peerInfo[norm(p.url)] = p; });
      }
    } catch (e) { /* leave every peer unverified rather than guessing */ }
    if (mySeq !== loadTopologySeq) return;

    nodes.filter(function(n) { return !n.self; }).forEach(function(n) {
      const info = peerInfo[norm(n.url)];
      if (info && info.reachable) {
        n.gitCommit = info.git_commit && info.git_commit !== 'unknown' ? info.git_commit : null;
        n.roleKnown = typeof info.is_primary === 'boolean';
        n.isPrimary = !!info.is_primary;
      } else {
        n.gitCommit = null;
        n.roleKnown = false;
      }
    });
    if (mySeq !== loadTopologySeq) return;

    if (grid) {
      const cols = Math.max(1, Math.min(nodes.length, 4));
      grid.style.gridTemplateColumns = 'repeat(' + cols + ', 1fr)';
      const commits = nodes.map(function(n) { return n.gitCommit; }).filter(Boolean);
      const allSame = commits.length > 1 && commits.every(function(c) { return c === commits[0]; });
      grid.innerHTML = nodes.map(function(n) {
        let host;
        try { host = new URL(n.url).host; } catch (e) { host = n.url; }
        // Unreachable peer: say so, never assert a role that was never read.
        const role = n.roleKnown ? (n.isPrimary ? 'Primary' : 'Secondary') : 'Node (role unverified)';
        const tag = n.self ? ' (this node)' : '';
        // FIX (2026-08-16, reported live): every card used to be tagged
        // "⚠ differs from other nodes" whenever the builds were not all
        // identical — so with two nodes on two commits, BOTH were marked as
        // the odd one out, which cannot be true of both at once. A short
        // SHA carries no ordering either, so the page cannot tell which node
        // is behind; claiming per-node fault was inventing information it
        // does not have. Each card now simply states its own build, and the
        // fleet-level observation is made ONCE, below the grid.
        const commitLine = '<div class="ndesc" style="color:var(--muted)" title="Build commit this node is running">'
          + (n.gitCommit ? ('commit ' + sanitize(n.gitCommit)) : 'commit — (not reported by this node)')
          + '</div>';
        return '<div class="nbox">' +
          '<div class="nstat"><span class="ndot"></span>' + sanitize(role + tag) + '</div>' +
          '<div class="nurl">' + sanitize(host) + '</div>' +
          '<div class="ndesc">API &middot; Block producer &middot; P2P peer &middot; Own PostgreSQL state</div>' +
          commitLine +
          '</div>';
      }).join('');

      // One fleet-level statement, made once. Two nodes on two builds is the
      // normal look of a rollout in progress — each box is deployed in turn —
      // so this reports the fact without calling it a fault. It only becomes
      // one if it stays that way, and a human reading this line can tell the
      // difference; the page cannot, because a short SHA has no ordering.
      const fleetNote = document.getElementById('fleet-build-note');
      if (fleetNote) {
        if (commits.length > 1 && !allSame) {
          const distinct = [];
          commits.forEach(function(c) { if (distinct.indexOf(c) === -1) distinct.push(c); });
          fleetNote.textContent = distinct.length + ' different builds across ' + commits.length +
            ' nodes (' + distinct.join(', ') + ') — expected while a deploy rolls from one box to the next.';
          fleetNote.style.display = '';
        } else {
          fleetNote.style.display = 'none';
        }
      }
    }

    if (svg) renderTopologySVG(svg, nodes);
  } catch (e) {
    if (mySeq !== loadTopologySeq) return;
    if (badge) badge.textContent = '';
  }
}

// renderTopologySVG lays out nodes.length boxes in a single row (the
// same visual style the old hardcoded 3-box version used), each connected
// by a dashed line to the central P2P/libp2p hub, which in turn connects up
// to a static MetaMask/Users box. Pure string-built SVG (no interactivity
// needed here, unlike the DAG view's createElementNS-based approach).
function renderTopologySVG(svg, nodes) {
  const W = 500, H = 230;
  const n = Math.max(nodes.length, 1);
  const gap = 8;
  const boxW = Math.max(70, (W - gap * (n + 1)) / n);
  const boxH = 70;
  const boxY = 150;
  const hubX = W / 2, hubY = 97;
  const colors = ['#047857', '#0891B2', '#6B46C1', '#B45309', '#BE185D', '#4338CA'];

  let svgHtml = '<rect width="' + W + '" height="' + H + '" fill="rgba(255,255,255,0.03)" rx="10"/>' +
    '<rect x="' + (W / 2 - 75) + '" y="10" width="150" height="38" rx="8" fill="rgba(146,64,14,0.06)" stroke="#92400E" stroke-width="1"/>' +
    '<text x="' + hubX + '" y="27" text-anchor="middle" font-size="9" font-weight="700" fill="rgba(240,180,41,0.9)">MetaMask / Users</text>' +
    '<text x="' + hubX + '" y="41" text-anchor="middle" font-size="7.5" fill="rgba(136,146,164,0.9)">JSON-RPC' + (lastKnownChainId ? ' &#183; Chain ID ' + lastKnownChainId : '') + '</text>' +
    '<ellipse cx="' + hubX + '" cy="' + hubY + '" rx="70" ry="28" fill="rgba(107,70,193,0.08)" stroke="rgba(107,70,193,0.3)" stroke-width="1" stroke-dasharray="4,3"/>' +
    '<text x="' + hubX + '" y="' + (hubY - 4) + '" text-anchor="middle" font-size="9" fill="rgba(155,114,246,0.9)">P2P libp2p</text>' +
    '<text x="' + hubX + '" y="' + (hubY + 10) + '" text-anchor="middle" font-size="8" fill="rgba(136,146,164,0.9)">BlockDAG sync &#183; GHOSTDAG merge</text>' +
    '<line x1="' + hubX + '" y1="48" x2="' + hubX + '" y2="69" stroke="#6B46C1" stroke-width="1.5" stroke-dasharray="4,3"/>';

  nodes.forEach(function(node, i) {
    const x = gap + i * (boxW + gap);
    const cx = x + boxW / 2;
    const color = colors[i % colors.length];
    let host;
    try { host = new URL(node.url).host; } catch (e) { host = node.url; }
    const roleLine = (node.roleKnown ? (node.isPrimary ? 'Primary' : 'Secondary') : 'role unverified') + (node.self ? ' (this node)' : '');
    svgHtml += '<rect x="' + x + '" y="' + boxY + '" width="' + boxW + '" height="' + boxH + '" rx="8" fill="' + color + '22" stroke="' + color + '" stroke-width="1.5"/>' +
      '<text x="' + cx + '" y="' + (boxY + 22) + '" text-anchor="middle" font-size="9" font-weight="700" fill="' + color + '">' + sanitize(host.length > 22 ? host.slice(0, 20) + '…' : host) + '</text>' +
      '<text x="' + cx + '" y="' + (boxY + 36) + '" text-anchor="middle" font-size="7.5" fill="rgba(136,146,164,0.9)">' + sanitize(roleLine) + '</text>' +
      '<text x="' + cx + '" y="' + (boxY + 51) + '" text-anchor="middle" font-size="7" fill="' + color + '">&#9679; API &#183; own PostgreSQL</text>' +
      '<text x="' + cx + '" y="' + (boxY + 61) + '" text-anchor="middle" font-size="7" fill="' + color + '">&#9679; Block producer</text>' +
      '<line x1="' + cx + '" y1="' + boxY + '" x2="' + hubX + '" y2="' + (hubY + 28) + '" stroke="#6B46C1" stroke-width="1.5" stroke-dasharray="4,3"/>';
  });

  svgHtml += '<text x="' + hubX + '" y="228" text-anchor="middle" font-size="7" fill="rgba(136,146,164,0.7)">any additional registered human can run a validator node — no application, no shared secret</text>';

  svg.innerHTML = svgHtml;
}

// loadHealth polls /api/health/combined and reflects the node's real
// sync/consensus health on the header badge — surfacing the same signals
// (degraded state, synthetic-checkpoint trust mode, StateRoot mismatches)
// an operator would otherwise only see in server logs.
// FIX (P2, beta-launch audit 2026-07-05): every setInterval-driven poller in
// this file (loadStatus/loadBlocks/loadHumans/loadHealth/loadValidatorLabels/
// loadPoolStatus) had no request-sequencing guard — if a slow response from
// tick N resolved after tick N+1's already landed, tick N's .then() would
// unconditionally overwrite the DOM with older data, visibly reverting
// stats/blocks/health to a stale snapshot for one interval. Each poller now
// grabs a sequence number before its fetch and bails before touching the DOM
// if a newer call for the same poller has already started.
let loadHealthSeq = 0;
async function loadHealth() {
  const badge = document.getElementById('health-badge');
  if (!badge) return;
  const mySeq = ++loadHealthSeq;
  try {
    const r = await fetch('/api/health/combined');
    const d = await r.json();
    if (mySeq !== loadHealthSeq) return;
    const c = d.chain || {};
    const status = c.status || 'healthy';
    badge.classList.remove('badge-health-healthy', 'badge-health-warn', 'badge-health-unhealthy');
    badge.classList.add('badge-health-' + status);
    const label = status === 'healthy' ? '● GHOSTDAG' : (status === 'warn' ? '● GHOSTDAG ⚠' : '● GHOSTDAG ✕');
    badge.textContent = label;
    const notes = Array.isArray(c.notes) && c.notes.length ? c.notes.join(' · ') : 'All systems nominal — height ' + fmt(c.height) + ', ' + fmt(c.dag_tips_count) + ' active tip(s)';
    badge.title = notes;
  } catch (e) {
    if (mySeq !== loadHealthSeq) return;
    badge.classList.remove('badge-health-healthy', 'badge-health-warn');
    badge.classList.add('badge-health-unhealthy');
    badge.textContent = '● GHOSTDAG ✕';
    badge.title = 'Could not reach /api/health/combined';
  }
}

// stand_veraltet: the node is busy and answers with its last good state. Every
// figure except the height and the time to the next payout is old then: grey it
// out and say how old.
function markOldFigures(d) {
  const ids = ['chrome-humans', 'chrome-supply', 'chrome-gini', 'stat-humans', 'stat-supply', 'idx-score', 'idx-gini',
    'idx-bar', 'idx-phase', 'idx-phase-desc', 'idx-humans2', 'idx-supply2', 'pool-v', 'pool-l', 'pool-u', 'pool-t', 's-uptime',
    'live-cap-aeq'];
  const note = !d.stand_veraltet ? '' : typeof d.stand_alter_sekunden === 'number'
    ? 'Node busy — this figure is ' + d.stand_alter_sekunden + ' s old' : 'Node busy — figure not ready yet';
  for (const id of ids) {
    const el = document.getElementById(id);
    if (!el) continue;
    el.style.opacity = note ? '0.45' : '';
    el.title = note;
  }
}

let loadStatusSeq = 0;
async function loadStatus() {
  const mySeq = ++loadStatusSeq;
  try {
    const d = await (await fetch('/api/status')).json();
    if (mySeq !== loadStatusSeq) return;
    markOldFigures(d);
    // Cache the true chain height so the block list's "N blocks" stat can
    // show it directly instead of a deduped count of whatever page of
    // blocks happens to be locally fetched (see loadBlocks).
    latestChainHeight = d.height;
    if (typeof d.knightdag_activation_height === 'number') {
      knightdagActivationHeight = d.knightdag_activation_height;
    }
    document.getElementById('s-height').textContent = fmt(d.height);
    const setChrome = (id, val) => { const el = document.getElementById(id); if (el) el.textContent = val; };
    setChrome('chrome-height', fmt(d.height));
    setChrome('chrome-humans', fmt(d.total_humans));
    setChrome('chrome-supply', d.total_supply || '—');
    setChrome('chrome-gini', typeof d.gini === 'number' ? d.gini.toFixed(4) : '—');
    // FIX (2026-07-05): this used to be a hardcoded "~6s" in the HTML —
    // BLOCK_TIME changed several times the same night without this text
    // ever being updated to match, silently going stale on every future
    // change too. Always reflect the server's own reported cadence
    // (block_time, kept in sync with cmd/aequitasd's BLOCK_TIME constant —
    // see api.go) instead of a number baked in at whatever moment this
    // page happened to be written.
    const heightSubEl = document.getElementById('s-height-sub');
    if (heightSubEl && d.block_time !== undefined) {
      heightSubEl.textContent = '~' + d.block_time + 's · BlockDAG · Parallel production';
    }
    // Also resolves every __BT__ placeholder (blocks-desc across all
    // locales, k-btime-val in the Technical Specifications table) — see
    // applyBlockTime's own comment.
    applyBlockTime(d.block_time);
    applyChainId(d.chain_evm_id);
    document.getElementById('s-humans').textContent = fmt(d.total_humans);
    document.getElementById('s-supply').textContent = d.total_supply || '—';
    document.getElementById('s-index').textContent = fmt(d.index);
    const up = d.uptime || 0;
    document.getElementById('s-uptime').textContent = Math.floor(up/3600) + 'h ' + Math.floor((up%3600)/60) + 'm';
    document.getElementById('idx-score').textContent = fmt(d.index);
    document.getElementById('idx-gini').textContent = typeof d.gini === 'number' ? d.gini.toFixed(4) : '—';
    const gniWarn = document.getElementById('gini-n-warn');
    if (gniWarn) gniWarn.style.display = (d.total_humans < 10) ? 'block' : 'none';
    document.getElementById('idx-supply2').textContent = d.total_supply || '—';
    document.getElementById('idx-phase').textContent = fmt(d.phase);
    document.getElementById('idx-humans2').textContent = fmt(d.total_humans);
    document.getElementById('stat-humans').textContent = fmt(d.total_humans);
    document.getElementById('stat-supply').textContent = d.total_supply || '—';

    // Pool balances: "0.0000" for an empty pool, "—" when the node could not read it (null)
    const fmtPool = v => v == null ? '—' : v + ' AEQ';
    document.getElementById('pool-v').textContent = fmtPool(d.pool_validators);
    document.getElementById('pool-l').textContent = fmtPool(d.pool_lp);
    document.getElementById('pool-u').textContent = fmtPool(d.pool_ubi);
    document.getElementById('pool-t').textContent = fmtPool(d.pool_treasury);

    // UBI countdown timer + fill bar
    // Only (re)start the timer when the server returns a positive value.
    // When ubi_next_payout_secs === 0 (IS_PRIMARY_NODE not set, or next_ubi_at
    // not yet written to DB), leave the running timer alone — restarting from 0
    // causes a reset loop because loadStatus fires every 6s.
    if (d.ubi_next_payout_secs > 0) {
      startUBITimer(d.ubi_next_payout_secs);
    }
    const fillSecs = d.ubi_next_payout_secs || 0;
    const fillPct = Math.min(100, Math.max(0, (86400 - fillSecs) / 86400 * 100));
    const fillBar = document.getElementById('ubi-fill-bar');
    if (fillBar && d.ubi_next_payout_secs != null) fillBar.style.width = fillPct.toFixed(1) + '%';
    // Honesty: bar is time-until-20:00-Berlin, not pool fill. Empty pool after
    // daily payout should not read as "Accumulating" under a half-full bar.
    const heroSub = document.getElementById('ubi-hero-sub');
    if (heroSub) {
      const empty = parseFloat(d.pool_ubi) === 0;
      const key = empty ? 'ubi-hero-sub-empty' : 'ubi-hero-sub';
      heroSub.setAttribute('data-i18n', key);
      const dict = (typeof T !== 'undefined' && T[curLang]) ? T[curLang] : (T && T.en);
      if (dict && dict[key]) heroSub.innerHTML = dict[key];
      else if (T && T.en && T.en[key]) heroSub.innerHTML = T.en[key];
    }

    if (d.index !== undefined) {
      document.getElementById('idx-bar').style.width = Math.min(d.index, 100) + '%';
      const phases = ['Phase 0: Bootstrap — sliding wealth cap 5×→25× (active)', 'Phase 1: Growth — 100+ humans (cap: 25×)', 'Phase 2: Stability — 10,000+ humans (cap: 25×)', 'Phase 3: Maturity — 1M+ humans and Gini < 0.30 (cap: 25×)'];
      document.getElementById('idx-phase-desc').textContent = phases[d.phase || 0] || 'Phase ' + (d.phase || 0);
    }
  } catch (e) {}
  // Populate live wealth-cap widget (non-blocking)
  try {
    const wc = await (await fetch('/api/wealth-cap')).json();
    if (mySeq !== loadStatusSeq) return;
    const capEl = document.getElementById('live-cap-aeq');
    const multEl = document.getElementById('live-cap-mult');
    const avgEl = document.getElementById('live-cap-avg');
    // Cap display at total supply — when only 1000 AEQ exist the theoretical
    // cap (5 × 1000 = 5000) is unreachable and confusing to show.
    // FIX 1: strip comma separators before parseFloat (e.g. "1,234.56" → 1234.56)
    const supplyText = (document.getElementById('s-supply') || {}).textContent || '0';
    const totalSupplyNum = parseFloat(supplyText.replace(/,/g, '')) || 0;
    // FIX 2: guard against NaN (e.g. when s-supply still shows "—")
    const displayCap = (wc.cap_aeq !== undefined && totalSupplyNum > 0 && !isNaN(totalSupplyNum))
      ? Math.min(wc.cap_aeq, totalSupplyNum)
      : wc.cap_aeq;
    if (capEl && displayCap !== undefined && !isNaN(displayCap)) capEl.textContent = displayCap.toFixed(2);
    else if (capEl && wc.cap_aeq !== undefined) capEl.textContent = wc.cap_aeq.toFixed(2);
    if (multEl && wc.multiplier !== undefined) multEl.textContent = wc.multiplier.toFixed(0) + '×';
    if (avgEl && wc.average_aeq !== undefined) avgEl.textContent = wc.average_aeq.toFixed(2);
  } catch(_) {}
}

async function drawGiniHistoryChart() {
  const canvas = document.getElementById('gini-history-chart');
  if (!canvas || !canvas.offsetParent) return;
  canvas.width = canvas.offsetWidth;
  const ctx = canvas.getContext('2d');
  const W = canvas.width, H = canvas.height;
  ctx.clearRect(0, 0, W, H);
  try {
    const d = await (await fetch('/api/gini/history')).json();
    // NOT reversed. The server already hands these over oldest-first:
    // GetGiniHistory queries `ORDER BY captured_at DESC` to take the newest N,
    // then reverses the rows itself ("Reverse to get chronological order").
    // Reversing again here put the NEWEST snapshot at x=0 and the OLDEST at the
    // right-hand edge, so the curve ran backwards in time — a chain growing
    // steadily less equal was drawn as one steadily improving — and
    // history[length-1], the point the latest-value label names, was the very
    // first snapshot ever taken. Nothing on the canvas dates the x axis, so the
    // only visible symptom was the trend pointing the wrong way.
    const history = (d.history || []).slice();
    const emptyEl = document.getElementById('gini-history-empty');
    if (!history.length) {
      if (emptyEl) { emptyEl.style.display = 'block'; canvas.style.display = 'none'; } return;
    }
    if (emptyEl) { emptyEl.style.display = 'none'; canvas.style.display = 'block'; }
    // Single data point — draw a gauge/meter visualization
    if (history.length === 1) {
      var g0 = history[0].gini || (history[0].idx/100); // 0-1 scale
      // Background
      ctx.fillStyle='rgba(8,10,22,0.7)'; ctx.fillRect(0,0,W,H);
      // Horizontal bar gauge
      var bx=40, by=H/2-18, bw=W-80, bh=28, r=6;
      // Track
      ctx.fillStyle='rgba(255,255,255,0.06)';
      ctx.beginPath(); ctx.roundRect(bx,by,bw,bh,r); ctx.fill();
      // Zone colors: green 0-0.30, amber 0.30-0.70, red 0.70-1.0 (Gini 0–1 scale)
      var zones=[[0,0.30,'rgba(0,255,100,0.5)'],[0.30,0.70,'rgba(245,158,11,0.5)'],[0.70,1.0,'rgba(239,68,68,0.5)']];
      zones.forEach(function(z){
        var x1=bx+bw*z[0], x2=bx+bw*z[1];
        ctx.fillStyle=z[2]; ctx.fillRect(x1,by,x2-x1,bh);
      });
      // Fill up to current value
      var fill=bw*g0/1.0;
      var grd=ctx.createLinearGradient(bx,0,bx+fill,0);
      grd.addColorStop(0,'rgba(0,255,200,0.9)'); grd.addColorStop(0.5,'rgba(245,158,11,0.9)'); grd.addColorStop(1,'rgba(239,68,68,0.9)');
      ctx.fillStyle=grd; ctx.beginPath(); ctx.roundRect(bx,by,fill,bh,r); ctx.fill();
      // Target marker at 0.30 (Gini target)
      var tx=bx+bw*0.30;
      ctx.strokeStyle='rgba(0,255,209,0.9)'; ctx.lineWidth=2;
      ctx.beginPath(); ctx.moveTo(tx,by-6); ctx.lineTo(tx,by+bh+6); ctx.stroke();
      ctx.fillStyle='rgba(0,255,209,0.9)'; ctx.font='bold 9px JetBrains Mono,monospace'; ctx.textAlign='center';
      ctx.fillText('0.30', tx, by-10);
      // Pointer
      var px=bx+bw*g0/1.0;
      ctx.fillStyle='#fff'; ctx.beginPath(); ctx.moveTo(px,by-2); ctx.lineTo(px-5,by-10); ctx.lineTo(px+5,by-10); ctx.fill();
      // Labels: 0, 0.30, 0.70, 1.0 (Gini 0–1 scale)
      [[0,'0'],[0.30,'0.30'],[0.70,'0.70'],[1,'1.0']].forEach(function(l){
        ctx.fillStyle='rgba(200,168,76,0.5)'; ctx.font='9px JetBrains Mono,monospace'; ctx.textAlign='center';
        ctx.fillText(l[1], bx+bw*l[0], by+bh+14);
      });
      // Big value
      ctx.fillStyle='rgba(200,168,76,0.95)'; ctx.font='bold 28px JetBrains Mono,monospace'; ctx.textAlign='center';
      ctx.fillText('Gini: ' + g0.toFixed(4), W/2, by-26);
      // Description (g0 is 0–1 Gini scale, target is < 0.30)
      var label;
      if(g0<0.30) label='Below target — excellent equality';
      else if(g0<0.70) label='Above target — redistribution active';
      else label='Critical — protocol at maximum intervention';
      ctx.font='11px Inter,sans-serif'; ctx.fillStyle='rgba(200,200,200,0.6)';
      ctx.fillText(label, W/2, by+bh+28);
      ctx.font='10px Inter,sans-serif'; ctx.fillStyle='rgba(0,255,209,0.5)';
      ctx.fillText('History chart grows after each daily UBI distribution', W/2, H-10);
      return;
    }
    const pad = {l:48,r:24,t:36,b:32};
    const cW = W-pad.l-pad.r, cH = H-pad.t-pad.b;
    const toX = (i) => pad.l + cW*i/Math.max(history.length-1,1);
    const toY = (v) => pad.t + cH*(1-v/100);
    // danger zone (>70) subtle red tint
    const dg = ctx.createLinearGradient(0,toY(100),0,toY(70));
    dg.addColorStop(0,'rgba(248,113,113,0.06)'); dg.addColorStop(1,'rgba(248,113,113,0)');
    ctx.fillStyle=dg; ctx.fillRect(pad.l,toY(100),cW,toY(70)-toY(100));
    // grid lines
    for (let i=0;i<=4;i++) {
      const v=i*25, y=toY(v);
      ctx.strokeStyle = v===0?'rgba(139,92,246,0.2)':'rgba(139,92,246,0.08)';
      ctx.lineWidth = v===0?1.5:1;
      ctx.beginPath(); ctx.moveTo(pad.l,y); ctx.lineTo(W-pad.r,y); ctx.stroke();
      ctx.fillStyle='rgba(200,168,76,0.75)'; ctx.font='10px JetBrains Mono,monospace'; ctx.textAlign='right';
      ctx.fillText(v+'', pad.l-6, y+4);
    }
    // target 0.30 line (idx = gini*100, so toY(30) = Gini 0.30)
    const targetY = toY(30);
    ctx.save(); ctx.shadowColor='rgba(0,255,209,0.7)'; ctx.shadowBlur=5;
    ctx.strokeStyle='rgba(0,255,209,0.55)'; ctx.lineWidth=1.5; ctx.setLineDash([6,5]);
    ctx.beginPath(); ctx.moveTo(pad.l,targetY); ctx.lineTo(W-pad.r,targetY); ctx.stroke();
    ctx.setLineDash([]); ctx.restore();
    // Names both scales. This axis is the Index (0-100); the surrounding copy
    // and the whole project talk in Gini (0-1). Printing only "0.30" beside an
    // Index axis is what let the point label below be read on the wrong scale.
    //
    // Anchored LEFT: the latest-value label sits at the right, beside the final
    // data point, so putting both on the same side made them overlap each other
    // and the curve on a phone-width canvas.
    ctx.fillStyle='rgba(4,120,87,0.85)'; ctx.font='bold 9px JetBrains Mono,monospace'; ctx.textAlign='left';
    var tgtLong='TARGET  INDEX 30 = GINI 0.30', tgtShort='TARGET 30';
    var tgtTxt = ctx.measureText(tgtLong).width <= (W-pad.l-pad.r)*0.62 ? tgtLong : tgtShort;
    ctx.fillText(tgtTxt, pad.l+2, targetY-5);
    // bezier path helper
    var pathBez = function(pts) {
      ctx.moveTo(toX(0), toY(pts[0].idx));
      if (pts.length<3) { for(var k=1;k<pts.length;k++) ctx.lineTo(toX(k),toY(pts[k].idx)); return; }
      for (var k=1;k<pts.length-1;k++) {
        var mx=(toX(k)+toX(k+1))/2, my=(toY(pts[k].idx)+toY(pts[k+1].idx))/2;
        ctx.quadraticCurveTo(toX(k),toY(pts[k].idx),mx,my);
      }
      ctx.lineTo(toX(pts.length-1), toY(pts[pts.length-1].idx));
    };
    // gradient fill
    var fg=ctx.createLinearGradient(0,pad.t,0,H-pad.b);
    fg.addColorStop(0,'rgba(200,168,76,0.28)'); fg.addColorStop(0.7,'rgba(200,168,76,0.07)'); fg.addColorStop(1,'rgba(200,168,76,0.01)');
    ctx.beginPath(); pathBez(history);
    ctx.lineTo(toX(history.length-1),H-pad.b); ctx.lineTo(toX(0),H-pad.b); ctx.closePath();
    ctx.fillStyle=fg; ctx.fill();
    // glowing line
    ctx.save(); ctx.shadowColor='rgba(200,168,76,0.6)'; ctx.shadowBlur=10;
    ctx.strokeStyle='#C9A84C'; ctx.lineWidth=2.5;
    ctx.beginPath(); pathBez(history); ctx.stroke(); ctx.restore();
    // dots
    history.forEach(function(pt,i){
      var x=toX(i), y=toY(pt.idx);
      ctx.save(); ctx.shadowColor='rgba(200,168,76,0.9)'; ctx.shadowBlur=12;
      ctx.beginPath(); ctx.arc(x,y,4.5,0,2*Math.PI); ctx.fillStyle='#C9A84C'; ctx.fill(); ctx.restore();
      ctx.beginPath(); ctx.arc(x,y,2,0,2*Math.PI); ctx.fillStyle='#fff'; ctx.fill();
    });
    // latest value label
    // FIX: this printed lpt.idx — the Aequitas Index, the 0-100 value this
    // whole chart is plotted on — under the label "Gini", the 0-1 value.
    // On screen that read "Gini: 9.581" directly beside "TARGET 0.30",
    // i.e. thirty-two times over target, when the chain was actually at
    // Gini 0.096, comfortably under it. The chart was stating the exact
    // opposite of the one number this project is built on. Both scales are
    // now shown, so neither can be read as the other.
    var lpt=history[history.length-1], lx=toX(history.length-1), ly=toY(lpt.idx);
    var lgini = (typeof lpt.gini === 'number') ? lpt.gini : lpt.idx/100;
    ctx.fillStyle='rgba(200,168,76,0.95)'; ctx.font='bold 11px JetBrains Mono,monospace';
    // Drop the parenthetical Gini on a canvas too narrow to hold it rather
    // than letting it run over the curve.
    var lLong='Index '+lpt.idx.toFixed(1)+'  (Gini '+lgini.toFixed(3)+')';
    var lShort='Index '+lpt.idx.toFixed(1);
    var llabel = ctx.measureText(lLong).width <= (W-pad.l-pad.r)*0.55 ? lLong : lShort;
    var lw = ctx.measureText(llabel).width;
    // Right-align once the label would otherwise run off the canvas, and clamp
    // so it can never start left of the plot area.
    var lright = lx + 8 + lw > W - pad.r;
    ctx.textAlign = lright ? 'right' : 'left';
    var lxPos = lright ? Math.max(lx-8, pad.l+lw) : lx+8;
    // The target line is a fixed horizontal at Index 30. When the latest point
    // sits close to it the label collides with the dashes, so flip below.
    var lyPos = (Math.abs(ly-targetY) < 18) ? ly+18 : ly-9;
    ctx.fillText(llabel, lxPos, lyPos);
    // title
    // The long form does not fit a phone-width canvas — it was being cut
    // mid-sentence at the right edge ("... 100 ="). Canvas does not wrap or
    // ellipsize, so pick the form that fits.
    ctx.fillStyle='rgba(107,70,193,0.55)'; ctx.font='10px Inter,sans-serif'; ctx.textAlign='left';
    var tLong = 'GINI INDEX HISTORY  —  0 = perfect equality  ·  100 = max inequality';
    var tShort = 'GINI INDEX HISTORY  —  0 = equal  ·  100 = unequal';
    var avail = W - pad.l - pad.r;
    var title = ctx.measureText(tLong).width <= avail ? tLong
              : (ctx.measureText(tShort).width <= avail ? tShort : 'GINI INDEX HISTORY');
    ctx.fillText(title, pad.l, 20);
  } catch(e) {}
}

// Guards the one self-scheduled redraw after a 429 (see the fetch below), so a
// visitor flipping between sub-tabs cannot stack timers.
var drawLorenzRetryPending = false;
// FIX (2026-08-15): drawLorenzCurve is reached from five places — sub-tab
// clicks, direct-URL activation, the IntersectionObserver, the retry above and
// resize — and it awaits a network call in the middle while drawing to a single
// shared canvas. Two overlapping runs therefore interleaved: one cleared the
// canvas and went to the network, the other finished drawing the curve, and the
// first then printed its placeholder ON TOP of that finished chart. That is
// visible in the report this fix came from: a fully drawn Lorenz curve with
// 'Need 2+ registered humans' floating in the middle of it. Same sequence guard
// loadHumans and loadTopology already use — the newest run wins, older ones
// return without touching the canvas.
var drawLorenzSeq = 0;
async function drawLorenzCurve() {
  var mySeq = ++drawLorenzSeq;
  var canvas = document.getElementById('lorenz-chart');
  if (!canvas || !canvas.offsetParent) return;
  canvas.width = canvas.offsetWidth;
  var W = canvas.width;
  // Mobile: legend goes below chart → taller canvas; desktop: legend right
  var isMobile = W < 480;
  // mLegH = space below the chart area reserved for the 2-column legend (8 items = 4 rows × 26 + 20 padding)
  var mLegH = isMobile ? 130 : 0;
  // H = chart drawing height; canvas.height = H + legend space (mobile) or just H (desktop)
  var H = isMobile ? 420 : 460;
  canvas.height = H + mLegH;
  var ctx = canvas.getContext('2d');
  ctx.clearRect(0, 0, W, canvas.height);
  ctx.fillStyle = '#070B16'; ctx.fillRect(0, 0, W, canvas.height);

  // Mobile layout: no right panel, legend drawn below chart
  // Desktop layout: 252px right legend panel, 82px top header
  var legendW = isMobile ? 0 : 252;
  var pad = isMobile
    ? {l:36, r:8,  t:54, b:44}   // mobile: full-width chart
    : {l:62, r:legendW, t:82, b:62}; // desktop
  var cW = W - pad.l - pad.r;
  var cH = H - pad.t - pad.b;
  function px(f) { return pad.l + cW * f; }
  function py(f) { return pad.t + cH * (1 - f); }
  function rr(x,y,w,h,r) { if(ctx.roundRect)ctx.roundRect(x,y,w,h,r); else ctx.rect(x,y,w,h); }

  try {
    // NOTE (fresh Monster Audit 2026-07-12, P2): no limit param here means
    // the server's default cap applies (500, address-sorted — see
    // handleHumans in api.go). Below that population this curve is exact;
    // beyond it, it's drawn from a fixed subset (the first 500 addresses
    // alphabetically) rather than the true population, which is not a
    // representative sample. Not worth a client-side pagination loop for a
    // decorative curve — the authoritative Score-tab Gini is computed
    // server-side over every account, not from this fetch, so the number
    // that actually matters stays correct regardless; only this
    // supplementary visual would start drawing an approximation once
    // registrations pass 500.
    // FIX (2026-08-15, reported live with a screenshot): this read the JSON
    // without looking at the HTTP status — the identical defect loadHumans had
    // fixed on 2026-07-27, left standing at this second call site. /api/humans
    // allows one request per 3s per IP, and THIS PAGE CALLS IT TWICE: the
    // 10s-poll loadHumans and this curve. Opening the Distribution tab lands
    // both inside one window, so the loser gets a 429 whose body has no
    // "humans" key, `humans` becomes [], and the canvas states "Need 2+
    // registered humans" — a claim that the chain has almost no humans, on a
    // node whose /api/status right above it reads 15. Reproduced against
    // production: two calls 0.3s apart return 200 then 429.
    var resp = await fetchHumansShared();
    if (mySeq !== drawLorenzSeq) return;
    if (!resp.ok) {
      ctx.fillStyle = 'rgba(155,114,246,0.6)'; ctx.font = '13px Inter'; ctx.textAlign = 'center';
      ctx.fillText(resp.status === 429
        ? 'Too many requests just now — redrawing in a moment…'
        : 'Could not load the distribution (HTTP ' + resp.status + ').', W / 2, H / 2);
      // A 429 clears in three seconds. Come back once on our own rather than
      // leaving a wrong-looking chart until the visitor happens to switch tabs.
      if (resp.status === 429 && !drawLorenzRetryPending) {
        drawLorenzRetryPending = true;
        setTimeout(function () { drawLorenzRetryPending = false; drawLorenzCurve(); }, 3500);
      }
      return;
    }
    var d = resp.data;
    var humans = d.humans || [];
    if (humans.length < 2) {
      ctx.fillStyle='rgba(155,114,246,0.6)'; ctx.font='13px Inter'; ctx.textAlign='center';
      ctx.fillText('Need 2+ registered humans', W/2, H/2); return;
    }

    // Use total AEQ wealth (liquid + LP value), the SAME number the server's
    // Gini uses (humanAEQWealthLocked / total_value_aeq). Reading h.balance here
    // counted LP providers as holding 0, making this curve disagree with the
    // Score Gini (0.72 vs 0.15). Fall back to balance for older API responses.
    var bals = humans.map(function(h){ return parseFloat(h.total_value_aeq != null ? h.total_value_aeq : h.balance)||0; }).sort(function(a,b){return a-b;});
    var n = bals.length, total = bals.reduce(function(s,b){return s+b;},0);

    var lorenz = [{x:0,y:0}]; var cum=0;
    for(var i=0;i<n;i++){cum+=bals[i];lorenz.push({x:(i+1)/n,y:total>0?cum/total:(i+1)/n});}

    var area=0;
    for(var i=1;i<lorenz.length;i++){area+=(lorenz[i].x-lorenz[i-1].x)*(lorenz[i].y+lorenz[i-1].y)/2;}
    var gini=Math.max(0,1-2*area);
    // FIX (2026-08-15, reported live): this used to multiply by n/(n-1), added
    // deliberately to match what the server published. The server's own copy of
    // that factor was removed the same day: it is the correction for estimating
    // a large population's Gini from a SAMPLE, and this chain samples nothing —
    // it knows every registered human, so these balances are the whole
    // population. Keeping it here after the server dropped it recreated exactly
    // the discrepancy it was written to remove, in the opposite direction: the
    // curve printed 0.1324 while /api/status beside it reported 0.1236 — the
    // same 15/14 at the 15 humans then live, and a full 2x at n=2. The Lorenz
    // area below IS the population Gini; nothing further is applied to it.

    var gEl=document.getElementById('lorenz-gini-val');
    if(gEl){gEl.textContent=gini.toFixed(4);gEl.style.color=gini<0.30?'#34D399':'#F0B429';}

    // Interpolate at exactly x=0.5 between the two bracketing Lorenz points
    // (nearest-point snap was biased by data density near 50%).
    var aqY50 = (function(){
      for(var i=1;i<lorenz.length;i++){
        if(lorenz[i].x>=0.5){
          var t=(0.5-lorenz[i-1].x)/(lorenz[i].x-lorenz[i-1].x);
          return lorenz[i-1].y+t*(lorenz[i].y-lorenz[i-1].y);
        }
      }
      return lorenz[lorenz.length-1].y;
    })();
    var gC = gini<0.30?'#34D399':'#F0B429';

    // ── HEADER ─────────────────────────────────────────────────────────────
    if(isMobile) {
      // Mobile: compact single-line header + one info bar
      ctx.fillStyle='rgba(232,237,245,0.85)'; ctx.font='bold 10px Inter'; ctx.textAlign='left';
      ctx.fillText('LORENZ CURVE', pad.l, 13);
      ctx.fillStyle='rgba(136,146,164,0.55)'; ctx.font='8px Inter';
      ctx.fillText('Diagonal = perfect equality. Below = inequality.', pad.l, 25);
      // Single compact bar: Aequitas vs World
      var barW = W - pad.l - pad.r - 2;
      ctx.fillStyle='rgba(7,11,22,0.97)'; ctx.strokeStyle=gC; ctx.lineWidth=1;
      ctx.beginPath(); rr(pad.l, 30, barW, 20, 4); ctx.fill(); ctx.stroke();
      ctx.font='bold 9px JetBrains Mono'; ctx.textAlign='left';
      ctx.fillStyle=gC; ctx.fillText('Aequitas: '+gini.toFixed(4), pad.l+8, 43);
      ctx.fillStyle='rgba(167,139,250,0.85)'; ctx.fillText('| World avg: 0.38', pad.l+100, 43);
    } else {
      // Desktop: full title + two info boxes
      ctx.fillStyle='rgba(232,237,245,0.88)'; ctx.font='bold 11px Inter'; ctx.textAlign='left';
      ctx.fillText('LORENZ CURVE — WEALTH DISTRIBUTION', pad.l, 14);
      ctx.fillStyle='rgba(136,146,164,0.6)'; ctx.font='8.5px Inter';
      ctx.fillText('Diagonal = perfect equality.  Curves bowing down = more inequality.  Shaded area = size of inequality gap.', pad.l, 27);
      var bw=Math.min(180, Math.floor((cW - 12) / 2)), bh=40;
      ctx.fillStyle='rgba(7,11,22,0.97)'; ctx.strokeStyle=gC; ctx.lineWidth=1.5;
      ctx.beginPath(); rr(pad.l, 34, bw, bh, 5); ctx.fill(); ctx.stroke();
      ctx.fillStyle='rgba(136,146,164,0.6)'; ctx.font='7px JetBrains Mono'; ctx.textAlign='center';
      ctx.fillText('AEQUITAS GINI COEFFICIENT', pad.l+bw/2, 46);
      ctx.fillStyle=gC; ctx.font='bold 17px JetBrains Mono';
      ctx.fillText(gini.toFixed(4), pad.l+58, 65);
      ctx.fillStyle='rgba(200,200,200,0.65)'; ctx.font='9px JetBrains Mono'; ctx.textAlign='left';
      ctx.fillText('= '+gini.toFixed(4), pad.l+105, 65);
      var b2x=pad.l+bw+12;
      ctx.fillStyle='rgba(7,11,22,0.97)'; ctx.strokeStyle='rgba(167,139,250,0.7)'; ctx.lineWidth=1.5;
      ctx.beginPath(); rr(b2x, 34, bw, bh, 5); ctx.fill(); ctx.stroke();
      ctx.fillStyle='rgba(136,146,164,0.6)'; ctx.font='7px JetBrains Mono'; ctx.textAlign='center';
      ctx.fillText('WORLD AVERAGE GINI 2024', b2x+bw/2, 46);
      ctx.fillStyle='rgba(167,139,250,0.9)'; ctx.font='bold 17px JetBrains Mono';
      ctx.fillText('38.0%', b2x+58, 65);
      ctx.fillStyle='rgba(200,200,200,0.65)'; ctx.font='9px JetBrains Mono'; ctx.textAlign='left';
      ctx.fillText('= 0.380', b2x+108, 65);
    }

    // ── GRID ──────────────────────────────────────────────────────────────
    ctx.strokeStyle='rgba(255,255,255,0.04)'; ctx.lineWidth=1;
    for(var i=1;i<4;i++){
      ctx.beginPath();ctx.moveTo(pad.l,py(i/4));ctx.lineTo(pad.l+cW,py(i/4));ctx.stroke();
      ctx.beginPath();ctx.moveTo(px(i/4),pad.t);ctx.lineTo(px(i/4),pad.t+cH);ctx.stroke();
    }

    // ── AXIS ──────────────────────────────────────────────────────────────
    var axFontSz = isMobile ? 8 : 10;
    ctx.fillStyle='rgba(136,146,164,0.7)'; ctx.font=axFontSz+'px JetBrains Mono';
    // On mobile only show 0%, 50%, 100% to save space
    var tl = isMobile ? ['0%','50%','100%'] : ['0%','25%','50%','75%','100%'];
    var tlIdx = isMobile ? [0,2,4] : [0,1,2,3,4];
    for(var i=0;i<tl.length;i++){
      ctx.textAlign='center'; ctx.fillText(tl[i],px(tlIdx[i]/4),pad.t+cH+16);
      ctx.textAlign='right';  ctx.fillText(tl[i],pad.l-(isMobile?4:6),py(tlIdx[i]/4)+4);
    }
    if(!isMobile) {
      ctx.save();ctx.translate(12,pad.t+cH/2);ctx.rotate(-Math.PI/2);
      ctx.fillStyle='rgba(155,114,246,0.7)';ctx.font='10px Inter';ctx.textAlign='center';
      ctx.fillText('Cumulative % of AEQ wealth',0,0);ctx.restore();
      ctx.fillStyle='rgba(155,114,246,0.6)';ctx.font='10px Inter';ctx.textAlign='center';
      ctx.fillText('% of Population (poorest left → richest right)',px(0.5),pad.t+cH+36);
    } else {
      ctx.fillStyle='rgba(155,114,246,0.5)';ctx.font='8px Inter';ctx.textAlign='center';
      ctx.fillText('Population % →',px(0.5),pad.t+cH+30);
    }

    // ── 50% GUIDE LINE ─────────────────────────────────────────────────────
    ctx.beginPath();ctx.moveTo(px(0.5),pad.t);ctx.lineTo(px(0.5),pad.t+cH);
    ctx.strokeStyle='rgba(255,255,255,0.09)';ctx.lineWidth=1;ctx.setLineDash([4,3]);ctx.stroke();ctx.setLineDash([]);
    ctx.fillStyle='rgba(136,146,164,0.45)';ctx.font='8px JetBrains Mono';ctx.textAlign='center';
    ctx.fillText('50% mark',px(0.5),pad.t-4);

    // ── REFERENCE COUNTRIES (most unequal first → fills stack correctly) ───
    var refs = [
      {label:'South Africa', g:0.63, lc:'#F87171', fc:'rgba(239,68,68,0.18)', tag:'Extreme inequality'},
      {label:'Brazil',       g:0.53, lc:'#FB923C', fc:'rgba(251,146,60,0.14)', tag:'High inequality'},
      {label:'USA',          g:0.41, lc:'#FCD34D', fc:'rgba(252,211,77,0.11)', tag:'Moderate'},
      {label:'World Avg',    g:0.38, lc:'#A78BFA', fc:'rgba(167,139,250,0.09)', tag:'Global average'},
      {label:'Germany',      g:0.31, lc:'#34D399', fc:'rgba(52,211,153,0.08)', tag:'Low inequality'},
      {label:'Scandinavia',  g:0.27, lc:'#60A5FA', fc:'rgba(96,165,250,0.07)', tag:'Very low — target'}
    ];

    refs.forEach(function(ref){
      var rpts=[];
      for(var j=0;j<=120;j++){var xf=j/120;rpts.push({x:xf,y:Math.pow(xf,1+2*ref.g)});}
      ctx.beginPath();ctx.moveTo(px(0),py(0));
      rpts.forEach(function(p){ctx.lineTo(px(p.x),py(p.y));});
      for(var j=120;j>=0;j--){ctx.lineTo(px(j/120),py(j/120));}
      ctx.closePath();ctx.fillStyle=ref.fc;ctx.fill();

      ctx.beginPath();
      rpts.forEach(function(p,i){if(i===0)ctx.moveTo(px(p.x),py(p.y));else ctx.lineTo(px(p.x),py(p.y));});
      ctx.strokeStyle=ref.lc;
      ctx.lineWidth=ref.label==='World Avg'?1.9:1.2;
      ctx.setLineDash(ref.label==='World Avg'?[7,3]:[5,4]);ctx.stroke();ctx.setLineDash([]);
    });

    // ── EQUALITY DIAGONAL ──────────────────────────────────────────────────
    var diag=ctx.createLinearGradient(px(0),py(0),px(1),py(1));
    diag.addColorStop(0,'rgba(155,114,246,0.9)');diag.addColorStop(1,'rgba(34,211,238,0.9)');
    ctx.beginPath();ctx.moveTo(px(0),py(0));ctx.lineTo(px(1),py(1));
    ctx.strokeStyle=diag;ctx.lineWidth=2;ctx.setLineDash([8,5]);ctx.stroke();ctx.setLineDash([]);

    // ── AEQUITAS CURVE ─────────────────────────────────────────────────────
    ctx.beginPath();
    lorenz.forEach(function(p,i){if(i===0)ctx.moveTo(px(p.x),py(p.y));else ctx.lineTo(px(p.x),py(p.y));});
    for(var j=lorenz.length-1;j>=0;j--){ctx.lineTo(px(lorenz[j].x),py(lorenz[j].x));}
    ctx.closePath();
    var aqFill=ctx.createLinearGradient(0,py(0.5),0,py(0));
    aqFill.addColorStop(0,'rgba(240,180,41,0.48)');aqFill.addColorStop(1,'rgba(240,180,41,0.04)');
    ctx.fillStyle=aqFill;ctx.fill();

    ctx.beginPath();
    lorenz.forEach(function(p,i){if(i===0)ctx.moveTo(px(p.x),py(p.y));else ctx.lineTo(px(p.x),py(p.y));});
    ctx.save();ctx.shadowColor='rgba(240,180,41,0.8)';ctx.shadowBlur=12;
    ctx.strokeStyle='#F0B429';ctx.lineWidth=3;ctx.stroke();ctx.restore();
    lorenz.slice(1).forEach(function(p){
      ctx.beginPath();ctx.arc(px(p.x),py(p.y),4,0,2*Math.PI);
      ctx.fillStyle='#F0B429';ctx.fill();
      ctx.strokeStyle='rgba(0,0,0,0.6)';ctx.lineWidth=1;ctx.stroke();
    });

    // ── LEGEND ────────────────────────────────────────────────────────────
    var legendItems = [
      {label:'Aequitas',         gStr:gini.toFixed(4), color:'#F0B429', bold:true},
      {label:'Perfect Equality', gStr:'0.00',          color:'rgba(155,114,246,0.9)', bold:false}
    ];
    refs.slice().sort(function(a,b){return a.g-b.g;}).forEach(function(ref){
      legendItems.push({label:ref.label, gStr:ref.g.toFixed(2), color:ref.lc, bold:false});
    });

    // Dots at x=50% in chart (both mobile and desktop)
    legendItems.forEach(function(item){
      var dotY;
      if(item.bold) { dotY = py(aqY50); }
      else if(item.label==='Perfect Equality') { dotY = py(0.5); }
      else {
        var rm = refs.filter(function(r){return r.label===item.label;})[0];
        dotY = rm ? py(Math.pow(0.5,1+2*rm.g)) : null;
      }
      if(dotY != null) {
        ctx.beginPath(); ctx.arc(px(0.5), dotY, item.bold?5:3, 0, 2*Math.PI);
        ctx.fillStyle=item.color; ctx.fill();
        if(item.bold){ctx.strokeStyle='rgba(0,0,0,0.7)';ctx.lineWidth=1;ctx.stroke();}
      }
    });

    if(isMobile) {
      // ── MOBILE LEGEND: compact 2-column grid below chart ──────────────
      var legTop = pad.t + cH + 44;
      var colW = Math.floor((W - pad.l - pad.r) / 2);
      var rowH = 26;
      legendItems.forEach(function(item, idx){
        var col = idx % 2, row = Math.floor(idx / 2);
        var lx2 = pad.l + col * colW;
        var ly2 = legTop + row * rowH;
        // color dot
        ctx.beginPath(); ctx.arc(lx2+6, ly2+7, 5, 0, 2*Math.PI);
        ctx.fillStyle = item.color; ctx.fill();
        // label
        ctx.fillStyle = item.bold ? item.color : 'rgba(232,237,245,0.85)';
        ctx.font = (item.bold ? 'bold ' : '') + '9px Inter';
        ctx.textAlign='left';
        ctx.fillText(item.label, lx2+16, ly2+8);
        // gini
        ctx.fillStyle = 'rgba(136,146,164,0.7)';
        ctx.font = '8.5px JetBrains Mono';
        ctx.fillText('G='+item.gStr, lx2+16, ly2+19);
      });
    } else {
      // ── DESKTOP LEGEND: stacked right panel ───────────────────────────
      var lx = pad.l + cW + 14;
      var lw = pad.r - 20;
      var itemH = Math.min(40, cH / legendItems.length);
      var totalH = itemH * legendItems.length;
      var startY = pad.t + (cH - totalH) / 2 + itemH / 2;
      legendItems.forEach(function(item, idx){
        var cy = startY + idx * itemH;
        ctx.globalAlpha = item.bold ? 1.0 : 0.85;
        ctx.fillStyle = item.color;
        ctx.fillRect(lx, cy - Math.min(itemH*0.38,14), 3, Math.min(itemH*0.76,28));
        ctx.globalAlpha = 1.0;
        ctx.fillStyle = item.color;
        ctx.font = (item.bold?'bold ':'')+' 11px Inter'; ctx.textAlign='left';
        ctx.fillText(item.label, lx+9, cy-2);
        ctx.fillStyle = item.bold ? item.color : 'rgba(232,237,245,0.88)';
        ctx.font = (item.bold?'bold ':'')+' 11.5px JetBrains Mono';
        ctx.fillText('G='+item.gStr, lx+9, cy+11);
        if(itemH>=32){
          ctx.fillStyle='rgba(136,146,164,0.5)'; ctx.font='8px Inter';
          var rm2 = refs.filter(function(r){return r.label===item.label;})[0];
          var owns = item.bold ? '50% own '+(aqY50*100).toFixed(1)+'%'
            : item.label==='Perfect Equality' ? '50% own 50%'
            : rm2 ? '50% own '+Math.round(Math.pow(0.5,1+2*rm2.g)*100)+'%' : '';
          if(owns) ctx.fillText(owns, lx+9, cy+22);
        }
      });
    }

    // ── BOTTOM NOTE ────────────────────────────────────────────────────────
    var noteY = pad.t + cH + 50;
    if(noteY < H - 4) {
      ctx.fillStyle = gini<0.10 ? 'rgba(52,211,153,0.8)' : 'rgba(136,146,164,0.5)';
      ctx.font = (gini<0.10?'bold ':'') + 'italic 8.5px Inter'; ctx.textAlign='center';
      var noteText = gini<0.10
        ? 'Aequitas Gini '+gini.toFixed(4)+' — 4.5x below world average (0.38) — near-perfect equality!'
        : 'Aequitas target: Gini < 0.30  ·  World average: 0.38  •  World average: 38%';
      ctx.fillText(noteText, px(0.5), noteY);
    }

  } catch(e){ console.error('Lorenz error:',e); }
}


function drawWcapSlideChart() {
  const canvas = document.getElementById('wcap-slide-chart');
  if (!canvas || !canvas.offsetParent) return;
  canvas.width = canvas.offsetWidth;
  const ctx = canvas.getContext('2d');
  const W = canvas.width, H = canvas.height;
  ctx.clearRect(0,0,W,H);
  const pad = {l:44,r:20,t:36,b:32};
  const cW = W-pad.l-pad.r, cH = H-pad.t-pad.b;
  const maxN = 28;
  const bw = cW/maxN;
  // horizontal reference lines
  [5,10,15,20,25].forEach(function(v){
    var y=H-pad.b-cH*(v/25);
    ctx.strokeStyle=v===25?'rgba(0,255,209,0.2)':'rgba(139,92,246,0.08)'; ctx.lineWidth=1;
    ctx.beginPath(); ctx.moveTo(pad.l,y); ctx.lineTo(W-pad.r,y); ctx.stroke();
    ctx.fillStyle='rgba(200,168,76,0.7)'; ctx.font='10px JetBrains Mono,monospace'; ctx.textAlign='right';
    ctx.fillText(v+'x', pad.l-5, y+4);
  });
  // bars
  for (var n=1;n<=maxN;n++) {
    var mult=Math.max(5,Math.min(n,25));
    // Math.max(0, ...): auf schmalen Bildschirmen (vor dem ersten Layout)
    // wird bw < 2, dann waere der Radius negativ -- arcTo wirft, und das
    // ganze Diagramm bricht ab.
    var bh=cH*(mult/25), bx=pad.l+(n-1)*bw+1, bw2=Math.max(0,bw-2);
    var y=H-pad.b-bh, r=Math.max(0,Math.min(3,bw2/2));
    var barGrad;
    if (n>25) { barGrad='rgba(255,255,255,0.06)'; }
    else if (n===25) { var g=ctx.createLinearGradient(0,y,0,H-pad.b); g.addColorStop(0,'rgba(0,255,209,0.8)'); g.addColorStop(1,'rgba(0,255,209,0.25)'); barGrad=g; }
    else if (n>=20) { var g2=ctx.createLinearGradient(0,y,0,H-pad.b); g2.addColorStop(0,'rgba(200,168,76,0.85)'); g2.addColorStop(1,'rgba(200,168,76,0.28)'); barGrad=g2; }
    else { var g3=ctx.createLinearGradient(0,y,0,H-pad.b); g3.addColorStop(0,'rgba(200,168,76,0.6)'); g3.addColorStop(1,'rgba(200,168,76,0.18)'); barGrad=g3; }
    // rounded top bar
    ctx.beginPath();
    ctx.moveTo(bx+r,y); ctx.lineTo(bx+bw2-r,y);
    ctx.arcTo(bx+bw2,y,bx+bw2,y+r,r);
    ctx.lineTo(bx+bw2,H-pad.b); ctx.lineTo(bx,H-pad.b); ctx.lineTo(bx,y+r);
    ctx.arcTo(bx,y,bx+r,y,r); ctx.closePath();
    if (n===25){ctx.save();ctx.shadowColor='rgba(0,255,209,0.55)';ctx.shadowBlur=8;}
    ctx.fillStyle=barGrad; ctx.fill();
    if (n===25) ctx.restore();
    // labels at key N values
    if (n===1||n===5||n===10||n===15||n===20||n===25) {
      ctx.fillStyle=n===25?'rgba(0,255,209,0.9)':'rgba(200,168,76,0.85)';
      ctx.font='bold 9px JetBrains Mono,monospace'; ctx.textAlign='center';
      ctx.fillText(mult+'x', bx+bw2/2, y-4);
      ctx.fillStyle='rgba(255,255,255,0.4)'; ctx.font='8px JetBrains Mono,monospace';
      ctx.fillText('N='+n, bx+bw2/2, H-pad.b+13);
    }
  }
  // lock line at N=25
  var lockY=H-pad.b-cH;
  ctx.save(); ctx.shadowColor='rgba(0,255,209,0.5)'; ctx.shadowBlur=5;
  ctx.strokeStyle='rgba(0,255,209,0.55)'; ctx.lineWidth=1.5; ctx.setLineDash([5,4]);
  ctx.beginPath(); ctx.moveTo(pad.l+(25-1)*bw,lockY); ctx.lineTo(W-pad.r,lockY); ctx.stroke();
  ctx.setLineDash([]); ctx.restore();
  ctx.fillStyle='rgba(0,255,209,0.8)'; ctx.font='bold 9px JetBrains Mono,monospace'; ctx.textAlign='left';
  ctx.fillText('LOCKED AT 25x', pad.l+25*bw+4, lockY-4);
  // title
  ctx.fillStyle='rgba(200,168,76,0.35)'; ctx.font='10px Inter,sans-serif'; ctx.textAlign='left';
  ctx.fillText('WEALTH CAP  —  BOOTSTRAP MULTIPLIER  ·  max(5, min(N, 25))×', pad.l, 20);
}

// ── PRICE CHART (TradingView Lightweight Charts, DexScreener-style) ──────────
// The interval buttons are the CANDLE TIMEFRAME (like DexScreener), not a
// time-window filter. Each button = one candle's duration in ms; the chart
// shows the FULL history at that resolution and is scrollable/zoomable.
var lwChart = null, lwCandleSeries = null, lwVolSeries = null;

// buildOHLC aggregates every price point into candles of tfMs each — no window
// filter, so all recorded history is shown at the selected resolution.
function buildOHLC(pts, tfMs) {
  var data = pts.filter(function(p){return p.p>0;});
  if (!data.length) return [];
  var buckets = {};
  var vorige = null;
  data.forEach(function(pt) {
    var b = Math.floor(pt.t/tfMs)*tfMs;
    // ECHTES VOLUMEN, nicht die Zahl der Abfragen.
    //
    // Hier stand frueher vol:1 und vol++ -- gezaehlt wurden also die
    // Preis-Schnappschuesse. Ein Balken, der "Volumen" heisst und in
    // Wahrheit sagt, wie oft der Browser gepollt hat, ist keine
    // Ungenauigkeit, sondern eine falsche Auskunft: er waechst, wenn
    // NICHTS passiert, und ein Chart, der wie DexScreener aussieht, wird
    // auch so gelesen.
    //
    // In einem x*y=k-Pool aendert nur ein Tausch die Reserven. Der Betrag
    // der Aenderung der tUSD-Reserve zwischen zwei Schnappschuessen ist
    // also der gehandelte Wert. Ohne Handel ist er null -- und ein leerer
    // Volumenbereich ist die richtige Auskunft, wenn nicht gehandelt wurde.
    var gehandelt = 0;
    if (vorige && typeof pt.u === 'number' && typeof vorige.u === 'number') {
      gehandelt = Math.abs(pt.u - vorige.u);
    }
    if (!buckets[b]) {
      buckets[b] = {time:Math.floor(b/1000), open:pt.p, high:pt.p, low:pt.p, close:pt.p, vol:gehandelt};
    } else {
      buckets[b].high = Math.max(buckets[b].high, pt.p);
      buckets[b].low  = Math.min(buckets[b].low,  pt.p);
      buckets[b].close = pt.p;
      buckets[b].vol += gehandelt;
    }
    vorige = pt;
  });
  return Object.values(buckets).sort(function(a,b){return a.time-b.time;});
}

function initPriceChart() {
  var el = document.getElementById('price-chart');
  if (!el || lwChart || !window.LightweightCharts) return;
  lwChart = LightweightCharts.createChart(el, {
    width:el.clientWidth, height:260,
    layout:{background:{color:'#0A0C16'},textColor:'#8892A4',fontSize:11,fontFamily:'JetBrains Mono,monospace'},
    grid:{vertLines:{color:'rgba(255,255,255,0.03)'},horzLines:{color:'rgba(255,255,255,0.03)'}},
    crosshair:{mode:LightweightCharts.CrosshairMode.Normal,
      vertLine:{color:'rgba(155,114,246,0.55)',width:1,style:0,labelBackgroundColor:'#9B72F6'},
      horzLine:{color:'rgba(155,114,246,0.55)',width:1,style:0,labelBackgroundColor:'#9B72F6'}},
    rightPriceScale:{borderColor:'rgba(255,255,255,0.07)'},
    timeScale:{borderColor:'rgba(255,255,255,0.07)',timeVisible:true,secondsVisible:false,rightOffset:4},
    handleScroll:true, handleScale:true});
  lwCandleSeries = lwChart.addCandlestickSeries({
    upColor:'#34D399',downColor:'#F87171',
    borderUpColor:'#34D399',borderDownColor:'#F87171',
    wickUpColor:'#34D399',wickDownColor:'#F87171',
    priceFormat:{type:'price',precision:6,minMove:0.000001}});
  lwVolSeries = lwChart.addHistogramSeries({
    priceFormat:{type:'volume'},priceScaleId:'vol',
    scaleMargins:{top:0.78,bottom:0}});
  try { lwChart.priceScale('vol').applyOptions({scaleMargins:{top:0.78,bottom:0},autoScale:false}); } catch(_){}
  new ResizeObserver(function(e){ if(lwChart&&e[0]) lwChart.applyOptions({width:e[0].contentRect.width}); }).observe(el);
}

function updatePriceDisplay(candles) {
  var pEl=document.getElementById('price-current'), cEl=document.getElementById('price-change');
  if (!pEl) return;
  if (!candles.length) { pEl.textContent='—'; return; }
  var last=candles[candles.length-1], first=candles[0];
  var chg = first.open>0 ? (last.close-first.open)/first.open*100 : 0;
  pEl.textContent = last.close.toFixed(6)+' tUSD';
  if (cEl) { cEl.textContent=(chg>=0?'▲ +':'▼ ')+Math.abs(chg).toFixed(2)+'%'; cEl.style.color=chg>=0?'var(--neon)':'var(--red)'; }
}

function drawPriceChart() {
  var el=document.getElementById('price-chart');
  if (!el||!el.offsetParent) return;
  if (!lwChart) initPriceChart();
  if (!lwChart) return;
  var candles = buildOHLC(priceHistory, chartIntervalMs);
  updatePriceDisplay(candles);
  if (!candles.length) {
    if (lwCandleSeries) lwCandleSeries.setData([]);
    if (lwVolSeries) lwVolSeries.setData([]);
    return;
  }
  // FLACHER MARKT: ehrlich aussehen statt kaputt.
  //
  // Hat sich der Preis nie bewegt -- am 26.08.2026 gemessen: 5.022 Punkte
  // ueber 42 Stunden, min = max, 100 % Doji --, dann skaliert die
  // Bibliothek die Achse auf die verbleibende Fliesskomma-Streuung. Das
  // ergibt eine Beschriftung wie 25,901354 bis 25,901366: sechs
  // Nachkommastellen Nichts, die aussehen, als sei der Chart defekt.
  //
  // Er ist es nicht -- es wurde schlicht nicht gehandelt. Also wird die
  // Achse aufgespannt (+/- 2 %) und der Zustand benannt, statt Rauschen zu
  // vergroessern. Ein Chart, der Stillstand als Bewegung zeichnet, luegt in
  // die andere Richtung.
  var alleGleich = candles.every(function(c){ return c.high === c.low && c.open === c.close; });
  var hinweis = document.getElementById('price-chart-flat');
  if (alleGleich && candles.length) {
    var kurs = candles[candles.length-1].close;
    lwCandleSeries.applyOptions({ autoscaleInfoProvider: function() {
      return { priceRange: { minValue: kurs * 0.98, maxValue: kurs * 1.02 } };
    }});
    if (hinweis) hinweis.style.display = 'block';
  } else {
    lwCandleSeries.applyOptions({ autoscaleInfoProvider: null });
    if (hinweis) hinweis.style.display = 'none';
  }

  lwCandleSeries.setData(candles.map(function(c){return {time:c.time,open:c.open,high:c.high,low:c.low,close:c.close};}));
  lwVolSeries.setData(candles.map(function(c){return {time:c.time,value:c.vol,color:c.close>=c.open?'rgba(52,211,153,0.22)':'rgba(248,113,113,0.22)'};}));
  // DexScreener behaviour: on a timeframe switch (or first draw) snap to the
  // most recent ~120 candles, scrollable back for older history. Live 8s
  // updates leave the view alone so the user's scroll position is preserved
  // (LightweightCharts auto-follows only when already at the right edge).
  if (chartRefitPending) {
    chartRefitPending = false;
    var N = 120;
    if (candles.length > N) {
      lwChart.timeScale().setVisibleLogicalRange({from: candles.length - N, to: candles.length + 1});
    } else {
      lwChart.timeScale().fitContent();
    }
  }
}

let allBlocks = [];
let latestChainHeight = 0;
// latestTipBlueScore backs openBlock()'s confirmation-confidence estimate —
// see its own comment. Updated on every loadBlocks() poll from the newest
// canonical block, exactly like latestChainHeight above.
let latestTipBlueScore = 0;
let dagAutoScrolled = false;
let validatorLabels = {};

// GHOSTDAG-verdict state shared between renderDagView (which computes it
// fresh every poll) and openBlock's detail modal (which has no reason to
// recompute the same sets just to answer "was this block blue or red?" for
// whichever block a mobile user — no hover, so no DAG-view tooltip — just
// tapped open). Always reflects the most recent render.
let lastBlueSet = new Set();
let lastReferencedSet = new Set();
let lastCanonicalHashSet = new Set();

// previousDagHashes tracks which block hashes were already on screen at the
// last renderDagView call, so a live poll can tell "genuinely new since a
// moment ago" apart from "already here" — only the former gets the
// dag-node-new entrance animation; re-rendering everything on every poll
// (the previous behavior) would otherwise replay it for the whole DAG each
// time.
let previousDagHashes = new Set();

// blueRatioHistory is a short rolling window of "% of the visible merge
// window GHOSTDAG counted as blue" samples, one per renderDagView call —
// real data already being computed for dag-verdict-stat, just kept around
// long enough to draw a trend instead of a single snapshot number.
const BLUE_RATIO_HISTORY_MAX = 40;
let blueRatioHistory = [];

// sparklineSVG builds a minimal inline SVG sparkline (no axes, no libs) —
// values in [0,1], most-recent last. Stroke color comes from the
// .dag-spark path CSS rule (explorer.css), not an inline attribute — SVG
// presentation attributes don't reliably resolve CSS custom properties
// across every browser the way an actual stylesheet rule does.
function sparklineSVG(values, width, height) {
  if (!values.length) return '';
  if (values.length === 1) values = [values[0], values[0]];
  const stepX = width / (values.length - 1);
  const pts = values.map(function(v, i) {
    const x = i * stepX;
    const y = height - v * height;
    return x.toFixed(1) + ',' + y.toFixed(1);
  });
  return '<svg class="dag-spark" width="' + width + '" height="' + height + '" viewBox="0 0 ' + width + ' ' + height + '">' +
    '<path d="M' + pts.join(' L') + '"/></svg>';
}

// loadValidatorLabels fetches the registration-order ordinal for every
// known signing address (see GetValidatorOrdinals' own comment, state.go,
// for why this is registration order, not a hardcoded per-node name).
// Called once at page load and refreshed alongside loadBlocks — cheap,
// and a newly-joined validator's first label should show up without a
// page reload.
// FIX (P3-e, audit 2026-07-06): mySeq guard, matching every sibling poller
// (loadStatus/loadHealth/loadBlocks/loadHumans/etc.) — without it, an
// overtaken (out-of-order-arriving) response could overwrite validatorLabels
// with stale data after a newer request already resolved.
let loadValidatorLabelsSeq = 0;
async function loadValidatorLabels() {
  const mySeq = ++loadValidatorLabelsSeq;
  try {
    const d = await (await fetch('/api/validator-labels')).json();
    if (mySeq !== loadValidatorLabelsSeq) return;
    validatorLabels = d.labels || {};
    validatorOperators = d.operators || {};
  } catch (e) {}
}

// validatorOperators: Signieradresse -> Betreiber-Wallet (handleValidatorLabels).
// Ein Knoten mit eigenem Signierschluessel unterschreibt mit einer Adresse,
// die niemand kennt; angezeigt wird deshalb der Mensch, dem er gehoert, und
// die Signieradresse nur klein dahinter.
let validatorOperators = {};
function validatorOperator(address) {
  const a = (address || '').toLowerCase();
  const op = validatorOperators[a];
  return op && op !== a ? op : null;
}

// proposerHTML: "Validator #1 · 0x0be8…d016" -- die Betreiber-Wallet, wenn
// eine bekannt ist, sonst die Signieradresse. Die Signieradresse steht nicht
// mehr zusaetzlich darunter (26.09.2026, auf Wunsch des Betreibers).
function proposerHTML(address) {
  if (!address) return '—';
  const label = validatorLabel(address);
  const op = validatorOperator(address);
  const wer = sanitize(short(op || address, 6, 4));
  let html = label ? ('<strong>' + sanitize(label) + '</strong> · ' + wer) : wer;
  return html;
}

// validatorLabel returns the ready-to-display label for a known signing
// address (e.g. "Primary", "Validator #2" — computed server-side by
// handleValidatorLabels, see its own comment for why: VALIDATOR_LABELS
// overrides take precedence over the per-node GetValidatorOrdinals fallback
// there), or null if this address has no label yet (labels haven't loaded,
// or a very-just-joined validator nothing here knows about yet).
function validatorLabel(address) {
  return validatorLabels[(address || '').toLowerCase()] || null;
}

// DAG_MAX_HEIGHTS/DAG_MAX_ROWS bound the rendered window so a wild
// concurrent-production burst (many siblings at one height) can't blow up
// the SVG into something unreadable or slow to render — same reasoning as
// maxParentsPerBlock/maxMergeVisits on the backend (block.go).
const DAG_MAX_HEIGHTS = 24;
const DAG_MAX_ROWS = 5;
const DAG_COL_W = 56;
const DAG_ROW_H = 34;
const DAG_PAD = 26;

// knightdagActivationHeight is read from /api/status ("knightdag_activation_height",
// the backend's own authoritative KNIGHTDAG_ACTIVATION_HEIGHT — see that
// field's own comment in api.go). ONLY used for the informational "activates
// at #X" header text below; it is never guessed or hardcoded here, and it is
// NEVER used to decide whether an individual block gets the KnightDAG
// diamond — that decision always reads block.k_eff directly (set by the
// backend's own computeGHOSTDAGState for that exact block), so a block's
// marker can never disagree with what the chain that produced it actually
// did, regardless of what this node's local copy of the activation height
// says. Starts at Infinity (nothing "activates" until the real value loads)
// so a page freshly opened before the first /api/status response can't
// flash an incorrect "already active" or "activates at 0" message.
let knightdagActivationHeight = Infinity;

// renderDagView draws the actual GHOSTDAG parent/merge structure: one
// column per block height, one row per concurrent block at that height
// (deduplicated across every sibling — not just the canonical winner), and
// a curved edge for every real parent_hashes reference that lands on
// another block still in the visible window. This is what makes the DAG
// (not a linear chain) visible — a merge block literally has multiple
// incoming edges converging on it.
//
// Beyond structure, this renders GHOSTDAG's actual verdict wherever it can
// be determined from data already fetched: the selected-parent edge (the
// real chain link a block's blue_score is built on) is drawn thick and
// glowing purple, distinct from ordinary merge edges. Every node gets a
// colored ring in GHOSTDAG's own vocabulary — blue (counted toward
// blue_score) or red (excluded — too much concurrency in its anticone) —
// derived by unioning every visible block's own `blues` list against every
// hash any visible block references as a parent. A block whose classifying
// child hasn't arrived in the visible window yet (normally just the newest
// column) is left "pending" rather than guessed. Every block carrying
// k_eff (backend-computed — see Block.KEff) gets a gold diamond frame:
// GHOSTDAG's fixed per-epoch K didn't apply to it — it inferred its own
// from the DAG around it (see the Network → Consensus tab).
function renderDagView(rawBlocks, canonicalHashSet) {
  const svg = document.getElementById('dag-svg');
  const wrap = document.getElementById('dag-wrap');
  const tip = document.getElementById('dag-tip');
  if (!svg || !rawBlocks || !rawBlocks.length) return;
  const svgNS = 'http://www.w3.org/2000/svg';

  const byHash = {};
  rawBlocks.forEach(function(b) { if (b && b.hash) byHash[b.hash] = b; });

  const blueSet = new Set();
  const referencedSet = new Set();
  rawBlocks.forEach(function(b) {
    (b.blues || []).forEach(function(h) { blueSet.add(h); });
    (b.parent_hashes || []).forEach(function(h) { referencedSet.add(h); });
  });
  lastBlueSet = blueSet;
  lastReferencedSet = referencedSet;
  lastCanonicalHashSet = canonicalHashSet;

  let heights = Array.from(new Set(Object.keys(byHash).map(function(h) { return byHash[h].height; })));
  heights.sort(function(a, b) { return a - b; });
  if (heights.length > DAG_MAX_HEIGHTS) heights = heights.slice(heights.length - DAG_MAX_HEIGHTS);
  const colOf = {};
  heights.forEach(function(h, i) { colOf[h] = i; });

  const byHeight = {};
  Object.keys(byHash).forEach(function(hash) {
    const b = byHash[hash];
    if (!(b.height in colOf)) return;
    (byHeight[b.height] = byHeight[b.height] || []).push(b);
  });

  const nodePos = {};
  let maxRows = 1;
  heights.forEach(function(h) {
    let blocksAtH = (byHeight[h] || []).slice();
    blocksAtH.sort(function(a, b) {
      const aC = canonicalHashSet.has(a.hash) ? 0 : 1;
      const bC = canonicalHashSet.has(b.hash) ? 0 : 1;
      if (aC !== bC) return aC - bC;
      return (b.blue_score || 0) - (a.blue_score || 0);
    });
    if (blocksAtH.length > DAG_MAX_ROWS) blocksAtH = blocksAtH.slice(0, DAG_MAX_ROWS);
    maxRows = Math.max(maxRows, blocksAtH.length);
    const col = colOf[h];
    blocksAtH.forEach(function(b, row) {
      nodePos[b.hash] = {
        x: DAG_PAD + col * DAG_COL_W,
        y: DAG_PAD + row * DAG_ROW_H,
        block: b,
        canonical: canonicalHashSet.has(b.hash)
      };
    });
  });

  const width = DAG_PAD * 2 + Math.max(0, heights.length - 1) * DAG_COL_W;
  const height = DAG_PAD * 2 + Math.max(0, maxRows - 1) * DAG_ROW_H;
  svg.setAttribute('viewBox', '0 0 ' + width + ' ' + height);
  svg.setAttribute('width', width);
  svg.setAttribute('height', height);
  while (svg.firstChild) svg.removeChild(svg.firstChild);

  // Glow filter for the selected-parent path and the canonical chain's own
  // nodes — this is the chain the whole network actually agreed on, so it
  // should read as the one thread everything else is measured against.
  const defs = document.createElementNS(svgNS, 'defs');
  defs.innerHTML = '<filter id="dagGlow" x="-80%" y="-80%" width="260%" height="260%">' +
    '<feGaussianBlur stdDeviation="2" result="blur"/>' +
    '<feMerge><feMergeNode in="blur"/><feMergeNode in="SourceGraphic"/></feMerge>' +
    '</filter>';
  svg.appendChild(defs);

  const edgeGroup = document.createElementNS(svgNS, 'g');
  Object.keys(nodePos).forEach(function(hash) {
    const n = nodePos[hash];
    (n.block.parent_hashes || []).forEach(function(ph) {
      const p = nodePos[ph];
      if (!p) return;
      const isSelected = !!n.block.selected_parent && ph === n.block.selected_parent;
      const midX = (n.x + p.x) / 2;
      const path = document.createElementNS(svgNS, 'path');
      path.setAttribute('d', 'M' + p.x + ',' + p.y + ' C ' + midX + ',' + p.y + ' ' + midX + ',' + n.y + ' ' + n.x + ',' + n.y);
      path.setAttribute('class', isSelected ? 'dag-edge dag-edge-selected' : 'dag-edge');
      if (isSelected) path.setAttribute('filter', 'url(#dagGlow)');
      edgeGroup.appendChild(path);
    });
  });
  svg.appendChild(edgeGroup);

  const nodeGroup = document.createElementNS(svgNS, 'g');
  Object.keys(nodePos).forEach(function(hash) {
    const n = nodePos[hash];
    // GHOSTDAG's own vocabulary drives the ring color: on the accepted
    // selected-parent chain, explicitly blue-classified by some visible
    // block, explicitly excluded (red) by some visible block, or not yet
    // classified by anything in the window (pending — normally just the
    // newest column).
    const status = n.canonical ? 'selected' : (blueSet.has(hash) ? 'blue' : (referencedSet.has(hash) ? 'red' : 'pending'));
    // Authoritative: k_eff is only ever set by the backend for a block whose
    // OWN computeGHOSTDAGState actually ran the adaptive-K path — see
    // knightdagActivationHeight's own comment above for why this must never
    // be re-derived from a height comparison client-side.
    const isKnight = n.block.k_eff != null;
    const isNew = !previousDagHashes.has(hash);
    const g = document.createElementNS(svgNS, 'g');
    g.setAttribute('class', 'dag-node dag-node-' + status + (n.canonical ? '' : ' dag-sibling') + (isNew ? ' dag-node-new' : ''));
    g.setAttribute('transform', 'translate(' + n.x + ',' + n.y + ')');
    // KnightDAG frame goes in FIRST so the verdict-colored circle sits on
    // top of it — a gold diamond outline around the whole node, not a tiny
    // satellite glyph nobody could see at this scale.
    if (isKnight) {
      const half = n.canonical ? 7.4 : 6;
      const frame = document.createElementNS(svgNS, 'rect');
      frame.setAttribute('x', -half);
      frame.setAttribute('y', -half);
      frame.setAttribute('width', half * 2);
      frame.setAttribute('height', half * 2);
      frame.setAttribute('transform', 'rotate(45)');
      frame.setAttribute('class', 'dag-knight-frame');
      g.appendChild(frame);
    }
    const circle = document.createElementNS(svgNS, 'circle');
    circle.setAttribute('r', n.canonical ? 7 : 5.5);
    // Encoding swap (launch feedback): the FILL now carries GHOSTDAG's own
    // verdict (via the dag-node-<status> CSS class — purple chain, blue
    // counted, red excluded, dark pending), because the verdict is the whole
    // point of this view. Proposer identity moves to the thin ring, where it
    // stays readable without drowning out the consensus story the way the
    // old bright per-proposer fills did.
    circle.style.stroke = avatarColor(n.block.proposer || '0x00');
    if (n.canonical) circle.setAttribute('filter', 'url(#dagGlow)');
    g.appendChild(circle);
    g.addEventListener('click', function() { openBlock(hash); });
    g.addEventListener('mousemove', function(ev) {
      if (!tip) return;
      tip.style.display = 'block';
      tip.style.left = (ev.clientX + 14) + 'px';
      tip.style.top = (ev.clientY + 14) + 'px';
      while (tip.firstChild) tip.removeChild(tip.firstChild);
      const statusLabel = {
        selected: '★ selected parent chain',
        blue: '● GHOSTDAG blue (counted)',
        red: '● GHOSTDAG red (excluded, still merged)',
        pending: '○ not yet classified'
      }[status];
      [
        '#' + n.block.height + ' · ' + statusLabel,
        'proposer: ' + short(validatorOperator(n.block.proposer) || n.block.proposer || '', 8, 4) + (validatorLabel(n.block.proposer) ? ' (' + validatorLabel(n.block.proposer) + ')' : ''),
        'blue_score: ' + (n.block.blue_score != null ? n.block.blue_score : '—'),
        'parents: ' + ((n.block.parent_hashes || []).length)
      ].concat(isKnight ? [
        (n.block.k_eff != null)
          ? '◆ KnightDAG: inferred k=' + n.block.k_eff + ' (adaptive — smallest k covering a merge-set majority)'
          : '◆ KnightDAG: adaptive K active for this block'
      ] : [])
      .forEach(function(line) {
        const div = document.createElement('div');
        div.textContent = line;
        tip.appendChild(div);
      });
    });
    g.addEventListener('mouseleave', function() { if (tip) tip.style.display = 'none'; });
    nodeGroup.appendChild(g);
  });
  svg.appendChild(nodeGroup);
  previousDagHashes = new Set(Object.keys(nodePos));

  // KnightDAG activation boundary: when the handover height falls INSIDE the
  // visible window, draw a dashed gold line between the last pure-GHOSTDAG
  // column and the first adaptive-K column — the exact place the consensus
  // rule changes. A window entirely on one side draws nothing (a permanent
  // line would be noise, and the header status below already says which
  // regime the chain is in).
  let firstKnightCol = -1;
  for (let ci = 0; ci < heights.length; ci++) {
    // Authoritative per-column check: does ANY block at this height carry
    // k_eff? (Same reasoning as isKnight above — never a height guess.)
    const blocksHere = byHeight[heights[ci]] || [];
    if (blocksHere.some(function(b) { return b.k_eff != null; })) { firstKnightCol = ci; break; }
  }
  if (firstKnightCol > 0) {
    const bx = DAG_PAD + firstKnightCol * DAG_COL_W - DAG_COL_W / 2;
    const line = document.createElementNS(svgNS, 'line');
    line.setAttribute('x1', bx); line.setAttribute('x2', bx);
    line.setAttribute('y1', 4); line.setAttribute('y2', height - 4);
    line.setAttribute('class', 'dag-knight-boundary');
    svg.appendChild(line);
    const lbl = document.createElementNS(svgNS, 'text');
    lbl.setAttribute('x', bx + 5);
    lbl.setAttribute('y', 11);
    lbl.setAttribute('class', 'dag-knight-boundary-label');
    lbl.textContent = '◆ KNIGHTDAG →';
    svg.appendChild(lbl);
  }
  const knightStatusEl = document.getElementById('dag-knight-status');
  if (knightStatusEl && heights.length) {
    // Authoritative: "active" means at least one VISIBLE block actually
    // carries k_eff, not a height guess — see isKnight's own comment above.
    const ks = [];
    Object.keys(nodePos).forEach(function(h2) {
      const ke = nodePos[h2].block.k_eff;
      if (ke != null) ks.push(ke);
    });
    if (ks.length) {
      // Median inferred k across the visible window — the one number that
      // shows the adaptive layer actually working.
      ks.sort(function(a, b) { return a - b; });
      knightStatusEl.textContent = '· ◆ KnightDAG active · median k=' + ks[Math.floor(ks.length / 2)];
    } else if (isFinite(knightdagActivationHeight)) {
      // knightdagActivationHeight (from /api/status) is only used for this
      // informational text — never to decide a per-block marker.
      knightStatusEl.textContent = '· KnightDAG activates at #' + knightdagActivationHeight.toLocaleString();
    } else {
      knightStatusEl.textContent = '';
    }
  }

  const countEl = document.getElementById('dag-node-count');
  if (countEl) countEl.textContent = Object.keys(nodePos).length + ' blocks · ' + heights.length + ' heights';

  // Live blue/red split, computed the same way the node rings are colored —
  // a real, honest number (not a fabricated K_eff) that shows GHOSTDAG's
  // classification actually happening across the visible window. The
  // sparkline plots blueRatioHistory — the same ratio sampled on every
  // poll — so the panel shows a trend, not just a snapshot.
  const verdictEl = document.getElementById('dag-verdict-stat');
  if (verdictEl) {
    let blues = 0, reds = 0;
    Object.keys(nodePos).forEach(function(hash) {
      if (nodePos[hash].canonical) return;
      if (blueSet.has(hash)) blues++;
      else if (referencedSet.has(hash)) reds++;
    });
    const total = blues + reds;
    if (total > 0) {
      const ratio = blues / total;
      blueRatioHistory.push(ratio);
      if (blueRatioHistory.length > BLUE_RATIO_HISTORY_MAX) blueRatioHistory.shift();
      verdictEl.innerHTML = '<span style="color:var(--dag-blue)">' + blues + ' blue</span> / <span style="color:var(--dag-red)">' + reds + ' red</span> (' + Math.round(100 * ratio) + '% counted)'
        + sparklineSVG(blueRatioHistory, 56, 16);
    } else {
      verdictEl.innerHTML = '';
    }
  }

  // Snap to the newest column on first render only — later live refreshes
  // must not fight a user who scrolled back to look at older history.
  if (wrap && !dagAutoScrolled) {
    dagAutoScrolled = true;
    wrap.scrollLeft = wrap.scrollWidth;
  }
}

let loadBlocksSeq = 0;
// Blaettern durch die ganze Kette (/api/blocks/canonical?bis=H): null = die
// neuesten (laufend aktualisiert), sonst die Seite unter dieser Hoehe.
let blockSeiteBis = null;
const BLOCK_SEITE = 30;
function blockSeiteSetzen(bis) {
  blockSeiteBis = bis;
  const hinweis = document.getElementById('block-seite-stand');
  if (hinweis) hinweis.textContent = bis === null ? '' : ('< #' + bis);
  loadBlocks();
}
function blockSeiteNeueste() { blockSeiteSetzen(null); }
function blockSeiteAelter() {
  const unterste = Number(document.getElementById('blocks-list').getAttribute('data-unterste') || '0');
  if (unterste > 0) blockSeiteSetzen(unterste);
}
function blockSeiteNeuer() {
  if (blockSeiteBis === null) return;
  const bis = blockSeiteBis + BLOCK_SEITE;
  blockSeiteSetzen(latestChainHeight && bis > latestChainHeight ? null : bis);
}
function blockSeiteGehe() {
  const feld = document.getElementById('block-seite-hoehe');
  const h = parseInt(feld && feld.value, 10);
  if (!(h >= 0)) return;
  blockSeiteSetzen(h + 1);
}
async function loadBlocks() {
  const mySeq = ++loadBlocksSeq;
  try {
    // FIX (durable fix, 2026-07-04 — "the explorer must show the same thing
    // on every node"): the table's rows now come from /api/blocks/canonical,
    // which walks the authoritative SelectedParent chain server-side (the
    // exact same logic GetBlockByHeight uses for cross-node divergence
    // checks) instead of guessing a "winner" per height client-side from
    // whatever raw siblings this node's own in-memory window happened to
    // hold at request time. That guess was confirmed live to disagree
    // node-to-node (different proposer, ~23,000-point blue_score gap at
    // neighbouring heights between the primary and Contabo 1) even when the
    // real canonical chain already agreed — see handleCanonicalBlocks'
    // comment (api.go). /api/blocks is still fetched, but now only to count
    // siblings-per-height for the "⟁N parallel blocks" badge and to back
    // search/detail lookups in allBlocks, which intentionally need every
    // sibling, not just the canonical one.
    const [canonicalBlocks, rawBlocks] = await Promise.all([
      fetch('/api/blocks/canonical?limit=' + BLOCK_SEITE + (blockSeiteBis === null ? '' : '&bis=' + blockSeiteBis)).then(function(r) { return r.json(); }),
      fetch('/api/blocks').then(function(r) { return r.json(); })
    ]);
    if (mySeq !== loadBlocksSeq) return;
    const list = document.getElementById('blocks-list');
    const txList = document.getElementById('txns-list');
    if (!canonicalBlocks || !canonicalBlocks.length) {
      if (list) list.innerHTML = '<tr><td colspan="5" class="exp-empty">No blocks yet</td></tr>';
      if (txList) txList.innerHTML = '<tr><td colspan="4" class="exp-empty">No transactions yet</td></tr>';
      return;
    }
    allBlocks = rawBlocks || [];
    // siblingsAt[h] = total count of blocks at that height (for DAG sibling display) —
    // purely cosmetic now, no longer used to pick which block represents the height.
    const siblingsAt = {};
    const txCountAt = {};
    (rawBlocks || []).forEach(function(b) {
      siblingsAt[b.height] = (siblingsAt[b.height] || 0) + 1;
      // tx_count: der Server liefert je Block nur die letzten 30 Ueberweisungen
      // (block_listen_ansicht.go), die echte Zahl steht hier.
      txCountAt[b.height] = (txCountAt[b.height] || 0) + (b.tx_count != null ? b.tx_count : (b.transactions || []).length);
    });
    // DAG view needs every sibling (rawBlocks) plus the authoritative
    // canonical set (to mark which one is the real selected-parent chain) —
    // merge canonical blocks into allBlocks too, since a canonical block can
    // in principle fall just outside /api/blocks' last-50 raw window.
    const canonicalHashSet = new Set();
    (canonicalBlocks || []).forEach(function(b) {
      canonicalHashSet.add(b.hash);
      if (!allBlocks.some(function(x) { return x.hash === b.hash; })) allBlocks.push(b);
    });
    renderDagView(allBlocks, canonicalHashSet);
    // Active Validators: distinct proposers seen across the raw sibling
    // window (not just the canonical chain, which only ever shows ONE
    // winner per height) — this is the real, live GHOSTDAG parallelism
    // number, computed from data already being fetched rather than a
    // hardcoded network-size claim that goes stale the moment a validator
    // joins or drops (see s-height-sub's own 2026-07-05 fix for the exact
    // failure mode a static number here would repeat).
    const validatorsEl = document.getElementById('s-validators');
    if (validatorsEl && rawBlocks && rawBlocks.length) {
      // Der Genesis-Block hat keinen Erzeuger (proposer "genesis") -- er
      // zaehlte nach dem Neustart bei null als zweiter Validator mit, solange
      // er im Fenster der juengsten Bloecke lag (15.11.2026).
      const distinctProposers = new Set(rawBlocks
        .filter(function(b) { return !b.is_genesis && b.proposer && b.proposer !== 'genesis'; })
        .map(function(b) { return b.proposer.toLowerCase(); }));
      validatorsEl.textContent = distinctProposers.size;
    }
    const dedupedBlocks = canonicalBlocks.slice().sort(function(a, b) { return b.height - a.height; });
    if (dedupedBlocks.length && dedupedBlocks[0].blue_score != null) {
      latestTipBlueScore = dedupedBlocks[0].blue_score;
    }
    // FIX: this used to show dedupedBlocks.length — the deduped count of
    // whatever page of blocks was just fetched (capped at 50), not the
    // true chain height. Once the chain passed 50 blocks that number
    // stopped meaning anything ("47 blocks" forever while the real height
    // climbed into the thousands). Prefer the real height from loadStatus().
    document.getElementById('block-count').textContent =
      (latestChainHeight || dedupedBlocks.length) + ' blocks';
    // Populate block table rows (latest 30)
    if (list) {
      const unterste = dedupedBlocks.length ? dedupedBlocks[dedupedBlocks.length - 1].height : 0;
      list.setAttribute('data-unterste', String(unterste));
      list.innerHTML = dedupedBlocks.slice(0, BLOCK_SEITE).map(function(b) {
        const merge = b.parent_hashes && b.parent_hashes.length > 1;
        // Count transactions across EVERY block at this height, not just the
        // canonical one. Same reason the transaction list below reads siblings:
        // GHOSTDAG merges them, so a transfer in a sibling really was included
        // at this height — showing "0" while the list underneath displays that
        // very transfer is how a user concludes their transaction vanished.
        const txCount = txCountAt[b.height] != null ? txCountAt[b.height] : (b.tx_count != null ? b.tx_count : (b.transactions || []).length);
        const sibCount = siblingsAt[b.height] || 1;
        const sibBadge = sibCount > 1 ? ' <span style="font-size:0.48rem;color:var(--gold);vertical-align:middle" title="' + sibCount + ' parallel blocks at this height (GHOSTDAG DAG)">⟁' + sibCount + '</span>' : '';
        const typeBadge = merge
          ? '<span class="exp-badge exp-badge-merge">MERGE</span>'
          : '<span class="exp-badge exp-badge-std">STD</span>';
        // PQ-Stempel (pq_stempel.go): jeder 60. Block traegt eine ML-DSA-65-
        // Unterschrift des Erzeugers -- als Abzeichen sichtbar machen.
        const pqTitel = (T[curLang] && T[curLang]['x-pq-stempel']) || T.en['x-pq-stempel'];
        const pqBadge = b.pq_stempel ? ' <span class="exp-badge exp-badge-pq" title="' + attrEscape(pqTitel) + '">PQ</span>' : '';
        const txBadge = txCount > 0
          ? '<span class="exp-badge exp-badge-tx">' + txCount + '</span>'
          : '<span class="exp-muted">0</span>';
        const blueScore = b.blue_score != null ? sanitize(String(b.blue_score)) : '<span class="exp-muted">—</span>';
        return '<tr class="exp-tr" data-act="openBlock" data-args="' + attrEscape(JSON.stringify([b.hash])) + '">' +
          '<td style="color:var(--purple);font-weight:700">#' + sanitize(String(b.height)) + sibBadge + '</td>' +
          '<td class="exp-muted" style="font-size:0.6rem">' + sanitize(timeAgo(b.timestamp)) + '</td>' +
          '<td>' + txBadge + '</td>' +
          '<td class="exp-addr" style="font-size:0.6rem">' + proposerHTML(b.proposer) + '</td>' +
          '<td>' + typeBadge + pqBadge + '</td>' +
          '<td style="color:var(--teal);font-size:0.6rem">' + blueScore + '</td>' +
          '</tr>';
      }).join('');
    }
    // Collect all transactions across blocks, newest first.
    //
    // FIX (2026-07-27, reported live): this walked dedupedBlocks — the
    // CANONICAL chain — and therefore missed every transaction that landed in a
    // merged sibling. In a BlockDAG several validators produce at the same
    // height; GHOSTDAG selects one as canonical and MERGES the rest, so a
    // transaction in a sibling is fully valid, executed and reflected in state.
    // It simply is not in the selected-parent block.
    //
    // Confirmed on the live chain: a user's 20 AEQ transfer sat in one of three
    // blocks at height 2023173. eth_getTransactionReceipt returned it correctly
    // and chain_tx_block_index recorded it — but the explorer showed "No
    // transactions yet", because the canonical block at that height was one of
    // the two empty siblings. From the user's side a successful transfer had
    // simply vanished.
    //
    // rawBlocks (/api/blocks) already carries every sibling; it was being
    // fetched only to count them for the parallel-blocks badge. Reading the
    // transaction list from it costs nothing extra and shows what actually
    // happened on the chain.
    if (txList) {
      const allTxs = [];
      const txSource = (rawBlocks && rawBlocks.length) ? rawBlocks : dedupedBlocks;
      const seenTx = new Set();
      txSource.slice().sort(function(a, b) { return b.height - a.height; }).forEach(function(b) {
        (b.transactions || []).forEach(function(tx) {
          // The same transaction can legitimately appear in more than one
          // sibling at a height — show it once, attributed to the first block
          // seen, rather than listing an apparent duplicate transfer.
          const key = tx.tx_hash || (b.hash + '|' + (tx.wallet || '') + '|' + (tx.to || '') + '|' + (tx.amount || ''));
          if (seenTx.has(key)) return;
          seenTx.add(key);
          allTxs.push({ tx: tx, blockHeight: b.height, blockHash: b.hash });
        });
      });
      const txCountEl = document.getElementById('tx-count');
      if (txCountEl) txCountEl.textContent = allTxs.length + ' txns';
      if (allTxs.length === 0) {
        txList.innerHTML = '<tr><td colspan="4" class="exp-empty">No transactions yet</td></tr>';
      } else {
        txList.innerHTML = allTxs.slice(0, 30).map(function(item) {
          const tx = item.tx;
          const ref = tx.tx_hash || tx.wallet || '—';
          const shortRef = ref.length > 14 ? ref.slice(0, 8) + '…' + ref.slice(-4) : ref;
          const amt = (tx.amount && parseFloat(tx.amount) > 0) ? sanitize((+tx.amount).toFixed(4)) + ' AEQ' : '<span class="exp-muted">—</span>';
          const typeColor = tx.type === 'register_human' ? 'var(--gold)' : tx.type === 'transfer' ? 'var(--teal)' : tx.type === 'swap' ? 'var(--purple)' : 'var(--muted)';
          return '<tr class="exp-tr" data-act="openBlock" data-args="' + attrEscape(JSON.stringify([item.blockHash])) + '">' +
            '<td style="color:var(--teal);font-size:0.59rem">' + sanitize(shortRef) + '</td>' +
            '<td style="color:var(--purple);font-weight:700">#' + sanitize(String(item.blockHeight)) + '</td>' +
            '<td style="color:' + typeColor + ';font-size:0.59rem">' + sanitize(tx.type || '—') + '</td>' +
            '<td style="font-size:0.62rem">' + amt + '</td>' +
            '</tr>';
        }).join('');
      }
    }
  } catch (e) {}
}

function expSearchFail() {
  const msgEl = document.getElementById('exp-search-input');
  if (msgEl) { msgEl.style.borderColor = 'var(--red)'; setTimeout(function() { msgEl.style.borderColor = ''; }, 1500); }
}

// FIX: this used to only search allBlocks — whatever ~50 most recent blocks
// happened to be cached client-side from the live list. The chain has no
// upper bound on height, so searching for anything older than the last 50
// blocks silently found nothing, with no indication that the block might
// simply not have been fetched yet (as opposed to not existing at all).
// Now falls back to a direct server lookup (/api/block?height=/?hash=) for
// anything not already cached, so search works for the entire chain
// history without the live list itself needing to grow.
async function expSearch() {
  const q = ((document.getElementById('exp-search-input') || {}).value || '').trim();
  if (!q) return;
  const byNum = allBlocks.find(function(b) { return String(b.height) === q; });
  if (byNum) { openBlock(byNum.hash); return; }
  const ql = q.toLowerCase();
  const byHash = allBlocks.find(function(b) { return b.hash && b.hash.toLowerCase().startsWith(ql); });
  if (byHash) { openBlock(byHash.hash); return; }

  try {
    const isHeight = /^\d+$/.test(q);
    const url = isHeight ? ('/api/block?height=' + encodeURIComponent(q)) : ('/api/block?hash=' + encodeURIComponent(q));
    const resp = await fetch(url);
    if (!resp.ok) { expSearchFail(); return; }
    const block = await resp.json();
    if (!block || !block.hash) { expSearchFail(); return; }
    allBlocks.push(block);
    openBlock(block.hash);
  } catch (e) {
    expSearchFail();
  }
}

function openBlock(hash) {
  const b = allBlocks.find(function(x) { return x.hash === hash; });
  if (!b) return;
  document.getElementById('bdc-title').textContent = 'Block #' + b.height;
  const ts = new Date(b.timestamp * 1000);
  const isMerge = b.parent_hashes && b.parent_hashes.length > 1;
  // All peer-supplied block fields go through sanitize() before innerHTML
  // to prevent XSS — an authorized validator can sign arbitrary content.
  const parentList = (b.parent_hashes || []).map(function(h) {
    const pb = allBlocks.find(function(x) { return x.hash === h; });
    const pProp = pb && pb.proposer ? ' <span style="color:var(--purple);font-size:0.5rem">(' + sanitize(short(pb.proposer, 6, 4)) + ')</span>' : '';
    return '<div style="margin-bottom:3px;font-size:0.54rem;word-break:break-all">' + sanitize(h) + pProp + '</div>';
  }).join('') || '<span style="color:var(--muted)">None (genesis)</span>';
  const txs = b.transactions || [];
  let html = '';
  html += '<div class="bdc-row"><div class="bdc-k">Height</div><div class="bdc-v">'
    + '<span style="color:var(--purple);font-weight:700">#' + sanitize(String(b.height)) + '</span>'
    + (b.is_genesis ? ' <span class="bm">GENESIS</span>' : '')
    + (isMerge ? ' <span class="bm">MERGE</span>' : '') + '</div></div>';
  html += '<div class="bdc-row"><div class="bdc-k">Timestamp</div><div class="bdc-v">'
    + sanitize(ts.toUTCString()) + ' <span style="color:var(--muted)">(' + sanitize(timeAgo(b.timestamp)) + ')</span></div></div>';
  html += '<div class="bdc-row"><div class="bdc-k">Transactions</div><div class="bdc-v"><span style="color:var(--neon);font-weight:700">'
    + (b.tx_count != null ? b.tx_count : txs.length) + '</span> in this block'
    + (b.tx_gekuerzt ? ' <span style="color:var(--muted)">(latest ' + txs.length + ' shown)</span>' : '') + '</div></div>';
  html += '<div class="bdc-row"><div class="bdc-k">Humans in Chain</div><div class="bdc-v">' + sanitize(String(b.humans || 0)) + '</div></div>';
  html += '<div class="bdc-row"><div class="bdc-k">Type</div><div class="bdc-v">'
    + (isMerge
      ? '<span class="exp-badge exp-badge-merge">MERGE BLOCK</span> &mdash; ' + sanitize(String(b.parent_hashes.length)) + ' parents merged'
      : '<span class="exp-badge exp-badge-std">STANDARD</span> &mdash; 1 parent') + '</div></div>';
  if (b.blue_score != null) {
    html += '<div class="bdc-row"><div class="bdc-k">GHOSTDAG Blue Score</div><div class="bdc-v" style="color:var(--teal);font-weight:700">'
      + sanitize(String(b.blue_score)) + ' <span style="color:var(--muted);font-weight:400;font-size:0.55rem">canonical ordering key</span></div></div>';
  }
  // GHOSTDAG verdict + KnightDAG flag — the DAG view's hover tooltip shows
  // this too, but hover doesn't exist on touch devices; this block detail
  // modal (reachable by tap, same as desktop click) is the one place every
  // device can see it. Reuses the exact same classification the DAG view
  // just rendered (lastBlueSet/lastReferencedSet/lastCanonicalHashSet),
  // not a re-derivation that could disagree with what's on screen.
  const verdict = lastCanonicalHashSet.has(b.hash) ? 'selected'
    : lastBlueSet.has(b.hash) ? 'blue'
    : lastReferencedSet.has(b.hash) ? 'red' : 'pending';
  const verdictColor = { selected: 'var(--purple)', blue: 'var(--dag-blue)', red: 'var(--dag-red)', pending: 'var(--muted)' }[verdict];
  const verdictText = {
    selected: '★ selected parent chain',
    blue: '● GHOSTDAG blue — counted toward blue_score',
    red: '● GHOSTDAG red — excluded, still merged into the DAG',
    pending: '○ not yet classified (its classifying block hasn\'t arrived)'
  }[verdict];
  html += '<div class="bdc-row"><div class="bdc-k">GHOSTDAG Verdict</div><div class="bdc-v" style="color:' + verdictColor + ';font-weight:700">' + verdictText + '</div></div>';
  if (b.k_eff != null) {
    html += '<div class="bdc-row"><div class="bdc-k">KnightDAG</div><div class="bdc-v" style="color:var(--gold);font-weight:700">'
      + sanitize('◆ inferred k=' + b.k_eff + ' (adaptive)') + '</div></div>';
  }
  // Confirmation confidence: a real number derived from GHOSTDAG's own
  // blue-weight accumulation (DAGKNIGHT's actual contribution — confidence
  // grows with confirmed weight, not with a fixed block-count heuristic),
  // computed entirely client-side from data already on screen. Depth =
  // how much blue_score has piled up on the canonical chain since this
  // block. Only meaningful for a block GHOSTDAG has actually accepted
  // (selected or blue); a pending/red block never gains confidence this way.
  if (b.blue_score != null && latestTipBlueScore > 0 && (verdict === 'selected' || verdict === 'blue')) {
    const depth = Math.max(0, latestTipBlueScore - b.blue_score);
    let confLabel, confColor;
    if (depth < 1) { confLabel = 'just landed'; confColor = 'var(--muted)'; }
    else if (depth < 3) { confLabel = 'low — still settling'; confColor = 'var(--gold)'; }
    else if (depth < 10) { confLabel = 'medium'; confColor = 'var(--teal)'; }
    else { confLabel = 'high — deeply buried under blue weight'; confColor = 'var(--dag-blue)'; }
    html += '<div class="bdc-row"><div class="bdc-k">Confirmation Confidence</div><div class="bdc-v" style="color:' + confColor + ';font-weight:700">'
      + sanitize(confLabel) + ' <span style="color:var(--muted);font-weight:400;font-size:0.55rem">(' + depth + ' blue_score behind tip)</span></div></div>';
  }
  const bLabel = validatorLabel(b.proposer);
  const bOp = validatorOperator(b.proposer);
  html += '<div class="bdc-row"><div class="bdc-k">Proposer</div><div class="bdc-v" style="color:var(--teal);word-break:break-all;font-size:0.54rem">'
    + (bLabel ? ('<strong>' + sanitize(bLabel) + '</strong> &mdash; ') : '') + sanitize(bOp || b.proposer || '—') + '</div></div>';
  if (bOp) {
    html += '<div class="bdc-row"><div class="bdc-k">Signing key</div><div class="bdc-v" style="color:var(--muted);word-break:break-all;font-size:0.52rem">'
      + sanitize(b.proposer) + ' <span style="font-size:0.9em">(the server\'s own key, bound to the operator above)</span></div></div>';
  }
  html += '<div class="bdc-row"><div class="bdc-k">Block Hash</div><div class="bdc-v" style="font-size:0.52rem;word-break:break-all">'
    + sanitize(b.hash || '') + '</div></div>';
  if (b.state_root) {
    html += '<div class="bdc-row"><div class="bdc-k">State Root</div><div class="bdc-v" style="font-size:0.52rem;word-break:break-all">'
      + sanitize(b.state_root) + '</div></div>';
  }
  html += '<div class="bdc-row"><div class="bdc-k">Parent Hash(es)</div><div class="bdc-v">' + parentList + '</div></div>';
  if (txs.length > 0) {
    html += '<div class="bdc-tx-hdr">Transactions (' + txs.length + ')</div>';
    txs.forEach(function(tx) {
      const typeColor = tx.type === 'register_human' ? 'var(--gold)' : tx.type === 'transfer' ? 'var(--teal)' : tx.type === 'swap' ? 'var(--purple)' : 'var(--neon)';
      html += '<div class="bdc-tx">'
        + '<div style="display:flex;justify-content:space-between;margin-bottom:5px">'
        + '<span style="color:' + typeColor + ';font-weight:700;font-family:var(--font-body);font-size:0.65rem">' + sanitize(tx.type || '?') + '</span>'
        + (tx.amount && parseFloat(tx.amount) > 0 ? '<span style="color:var(--neon)">' + sanitize((+tx.amount).toFixed(6)) + ' AEQ</span>' : '')
        + '</div>'
        + (tx.wallet ? '<div style="color:var(--muted)">WALLET: <span style="color:var(--text)">' + sanitize(tx.wallet) + '</span></div>' : '')
        + (tx.to ? '<div style="color:var(--muted)">TO: <span style="color:var(--teal)">' + sanitize(tx.to) + '</span></div>' : '')
        + (tx.tx_hash ? '<div style="color:var(--muted)">TX: <span style="color:var(--purple)">' + sanitize(tx.tx_hash) + '</span></div>' : '')
        + '</div>';
    });
  } else {
    html += '<div class="bdc-row"><div class="bdc-k">Transactions</div><div class="bdc-v" style="color:var(--muted)">Empty block</div></div>';
  }
  document.getElementById('bdc-content').innerHTML = html;
  document.getElementById('block-detail-overlay').classList.add('open');
  document.body.style.overflow = 'hidden';
}

function closeBlock() {
  document.getElementById('block-detail-overlay').classList.remove('open');
  document.body.style.overflow = '';
}

// ── GUARDIAN SYSTEM ──────────────────────────────────────────────────────────
function guardianLog(msg, type) {
  const el = document.getElementById('guardian-log');
  if (!el) return;
  el.textContent = msg;
  el.style.color = type === 'ok' ? 'var(--neon)' : type === 'err' ? 'var(--red)' : 'var(--muted)';
}

async function loadGuardianStatus() {
  const wallet = waddr;
  if (!wallet) return;
  // Always show the panel for registered humans — regardless of whether a
  // guardian is already set (404 from /api/guardian = no guardian yet = show "None")
  const panel = document.getElementById('guardian-panel');
  if (panel) panel.style.display = 'block';
  let guardian = '';
  try {
    const resp = await fetch('/api/guardian?wallet=' + wallet);
    if (resp.ok) guardian = (await resp.json()).guardian;
  } catch(_) {}
  if (wallet !== waddr) return; // inzwischen gewechselt
  const addrEl = document.getElementById('guardian-addr-display');
  if (addrEl) addrEl.textContent = guardian || (T[curLang] && T[curLang]['guard-none']) || 'None';
  try {
    const resp = await fetch('/api/escrow?wallet=' + wallet);
    if (resp.ok) {
      const d = await resp.json();
      if (wallet !== waddr) return;
      const warn = document.getElementById('escrow-warning');
      const amtEl = document.getElementById('escrow-amount-display');
      if (warn) warn.style.display = 'block';
      if (amtEl) amtEl.textContent = (d.amount || 0).toFixed(4) + ' AEQ';
    }
  } catch(_) {}
}

async function doSetGuardian() {
  if (!waddr || !activeProvider()) { guardianLog('Connect wallet first.', 'err'); return; }
  const guardian = (document.getElementById('guardian-input').value || '').trim().toLowerCase();
  if (!guardian.startsWith('0x') || guardian.length !== 42) {
    guardianLog('Enter a valid guardian address (0x... 42 chars).', 'err'); return;
  }
  try {
    guardianLog('Sign in your wallet to set guardian...', 'info');
    // Mit Zeitpunkt: die Unterschrift gilt eine Stunde (vormund_kette.go).
    const ts = Math.floor(Date.now() / 1000);
    const msg = 'Aequitas: set guardian ' + guardian + ' ts:' + ts;
    const sig = await activeProvider().request({ method: 'personal_sign', params: [msg, waddr] });
    const resp = await fetch('/api/set-guardian', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ wallet: waddr, guardian, signature: sig, ts })
    });
    const d = await resp.json();
    if (d.guardian) {
      guardianLog('✓ Guardian set: ' + sanitize(d.guardian), 'ok');
      const addrEl = document.getElementById('guardian-addr-display');
      if (addrEl) addrEl.textContent = d.guardian;
      // FIX 5: clear input after successful set
      const inputEl = document.getElementById('guardian-input');
      if (inputEl) inputEl.value = '';
    } else {
      guardianLog('✗ ' + sanitize(d.error || 'Failed'), 'err');
    }
  } catch(e) { guardianLog('✗ ' + sanitize(e.message), 'err'); }
}

async function doGuardianConfirmAlive() {
  if (!waddr || !activeProvider()) { guardianLog('Connect wallet first.', 'err'); return; }
  const ward = (document.getElementById('ward-input').value || '').trim().toLowerCase();
  if (!ward.startsWith('0x') || ward.length !== 42) {
    guardianLog('Enter a valid ward address (0x... 42 chars).', 'err'); return;
  }
  // FIX 9: prevent self-confirmation — user cannot confirm themselves as alive
  if (ward === waddr.toLowerCase()) {
    guardianLog('You cannot confirm yourself — enter your ward\'s address.', 'err');
    return;
  }
  try {
    guardianLog('Sign in your wallet as guardian...', 'info');
    const ts = Math.floor(Date.now() / 1000);
    const msg = 'Aequitas: confirm alive ' + ward + ' ts:' + ts;
    const sig = await activeProvider().request({ method: 'personal_sign', params: [msg, waddr] });
    const resp = await fetch('/api/confirm-alive', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ wallet: ward, guardian: waddr, signature: sig, ts })
    });
    const d = await resp.json();
    if (d.success) {
      guardianLog('✓ Activity confirmed for ' + sanitize(ward), 'ok');
    } else {
      guardianLog('✗ ' + sanitize(d.error || 'Failed'), 'err');
    }
  } catch(e) { guardianLog('✗ ' + sanitize(e.message), 'err'); }
}

async function doRecoverEscrow() {
  if (!waddr || !activeProvider()) { guardianLog('Connect wallet first.', 'err'); return; }
  try {
    guardianLog('Sign in your wallet to recover escrow...', 'info');
    // Form 2 (auftrag_v2.go, Audit B8): mit Kette und Zeit -- eine einmal
    // gesehene Unterschrift laesst sich nicht spaeter erneut einreichen.
    const ts = Math.floor(Date.now() / 1000);
    const msg = 'aequitas-treuhand-zurueck-v2|chain:1926|' + String(waddr).toLowerCase() + '|ts:' + ts;
    const sig = await activeProvider().request({ method: 'personal_sign', params: [msg, waddr] });
    const resp = await fetch('/api/recover-escrow', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ wallet: waddr, signature: sig, form: AUFTRAG_FORM, timestamp: ts })
    });
    const d = await resp.json();
    if (d.success) {
      guardianLog('✓ Escrow recovered! New balance: ' + sanitize(String((d.new_balance || 0).toFixed(4))) + ' AEQ', 'ok');
      const warn = document.getElementById('escrow-warning');
      if (warn) warn.style.display = 'none';
    } else {
      guardianLog('✗ ' + sanitize(d.error || 'Failed'), 'err');
    }
  } catch(e) { guardianLog('✗ ' + sanitize(e.message), 'err'); }
}

// /api/humans allows one request per 3s per IP, and this page asks for it
// from four places: page load, the 10s poll, every new block (SSE) and the
// Lorenz curve. Uncoordinated, they collided and the loser got a 429 (seen
// live 2026-09-24: three 429s on every visit to /explorer). One shared fetch:
// callers inside the window get the same answer instead of a second request.
const HUMANS_MIN_GAP_MS = 3200;
let humansShared = null; // {at, promise}
function fetchHumansShared() {
  const now = Date.now();
  if (humansShared && now - humansShared.at < HUMANS_MIN_GAP_MS) return humansShared.promise;
  const promise = fetch('/api/humans').then(async function (resp) {
    const data = resp.ok ? await resp.json() : null;
    return { ok: resp.ok, status: resp.status, data: data };
  });
  humansShared = { at: now, promise: promise };
  // A failed request must not be served to the next caller as a cached answer.
  promise.then(function (r) { if (!r.ok && humansShared && humansShared.promise === promise) humansShared = null; },
               function () { if (humansShared && humansShared.promise === promise) humansShared = null; });
  return promise;
}

let loadHumansSeq = 0;
async function loadHumans() {
  const mySeq = ++loadHumansSeq;
  try {
    // FIX (2026-07-27, reported live): this read the JSON without ever looking
    // at the HTTP status. /api/humans is rate limited to one request per 3s per
    // IP, and a 429 body is {"error":"rate limited, try again shortly"} — no
    // "humans" key. The check below then concluded the registry was empty and
    // rendered "No humans registered yet", while the very same page showed
    // "Total Humans 14" from /api/status right beside it.
    //
    // A transient rate limit was therefore making the strongest possible
    // negative claim about the chain: that nobody has ever registered. Reload
    // the page twice quickly, or keep a second tab open, and that is what a
    // visitor saw.
    const resp = await fetchHumansShared();
    if (mySeq !== loadHumansSeq) return;
    const listEl = document.getElementById('humans-list');
    if (!resp.ok) {
      // Say what actually happened and keep whatever is already on screen
      // rather than replacing it with a claim about the registry.
      // Only replace a placeholder, never a list that is already showing real
      // entries — a transient 429 must not wipe a correct registry off screen.
      if (listEl && (!listEl.children.length || listEl.querySelector('.empty'))) {
        listEl.innerHTML = '<div class="empty">' +
          (resp.status === 429
            ? 'Too many requests just now — the list will refresh in a moment.'
            : 'Could not load the registry (HTTP ' + resp.status + '). Retrying shortly.') +
          '</div>';
      }
      return;
    }
    const d = resp.data;
    document.getElementById('h-count').textContent = fmt(d.total);
    const list = listEl;
    if (!d.humans || !d.humans.length) { list.innerHTML = '<div class="empty">No humans registered yet.<br><br>Download the Aequitas Android App and be the first!</div>'; return; }
    list.innerHTML = d.humans.map(h => {
      const color = avatarColor(h.address || '0x00');
      const init = (h.address || '??').slice(2, 4).toUpperCase();
      // Show TOTAL AEQ wealth (liquid + LP), not just the liquid balance — a
      // human who added all their AEQ as liquidity has balance 0 but is not
      // broke. When part of it is in the pool, note it so the number is clear.
      const total = (h.total_value_aeq != null) ? h.total_value_aeq : h.balance;
      const lpVal = h.lp_value_aeq || 0;
      const lpNote = lpVal > 0.000001
        ? '<span style="font-size:0.7em;color:var(--muted);font-weight:500"> · incl. ' + sanitize(fmt(lpVal)) + ' in LP</span>'
        : '';
      return '<div class="hi"><div class="hav" style="background:' + color + '20;color:' + color + ';border-color:' + color + '50">' + init + '</div><div style="flex:1;min-width:0"><div class="hbal">' + sanitize(fmt(total)) + ' AEQ' + lpNote + '</div><div class="hadr">' + sanitize(h.address || '—') + '</div></div><div class="hbdg">HUMAN</div></div>';
    }).join('');
  } catch (e) {}
}

// ── SWAP TAB ─────────────────────────────────────────────────────────────
let swapWaddr = null;
let swapDirection = 'aeq_to_tusd';
let currentPoolAEQ = 0;
let currentPoolTUSD = 0;
let myAEQBalance = 0;
let myTUSDBalance = 0;
let balancesKnown = false; // die beiden Guthaben gehoeren zu shownWallet und sind gelesen
let shownWallet = null;    // fuer diese Wallet zeigt der Swap-Tab Guthaben und LP-Anteil
var priceHistory = [];
var chartIntervalMs = 900000; // default candle timeframe: 15m (DexScreener-style)
var chartRefitPending = true;  // snap view to recent candles on next draw (tf change / first load)
var priceHistoryLoaded = false;
// Widest history window fetched so far (minutes), so switching to a range
// button already covered by what's loaded doesn't refetch needlessly.
// Matches preloadPriceHistory's own initial fetch window below.
var chartRangeMinutesLoaded = 14400;
// Max points kept client-side before the oldest are dropped. Long-range
// buttons (1y/all) can legitimately pull thousands of real DB points across
// priceHistoryRetentionDays (see evm_storage.go) — the old cap of 1000
// eroded exactly that preloaded long history a few points at a time as live
// 8s polling appended new ones during a long-open tab (launch audit
// 2026-07-03). 20000 comfortably covers a year of snapshots even under
// heavy swap activity while still bounding worst-case memory/redraw cost.
var priceHistoryMaxPoints = 20000;

// CHART_RANGES backs the long-range buttons (3d/1w/2w/1M/3M/1Y/ALL): unlike
// the short-timeframe buttons above (pure candle-size selectors over
// whatever's already in priceHistory), each of these also widens the actual
// fetched window via loadPriceRange, since the default preload only covers
// 10 days — nowhere near enough for "1y" or "all" to show real data. candleMs
// is chosen so the resulting candle COUNT stays chart-readable at that span
// (e.g. ~365 daily candles for 1y, not 525,600 one-minute candles).
var CHART_RANGES = {
  '3d':  { candleMs: 14400000,        minutes: 3   * 1440 },
  '1w':  { candleMs: 86400000,        minutes: 7   * 1440 },
  '2w':  { candleMs: 86400000,        minutes: 14  * 1440 },
  '1mo': { candleMs: 86400000,        minutes: 30  * 1440 },
  '3mo': { candleMs: 4 * 86400000,    minutes: 90  * 1440 },
  '1y':  { candleMs: 7 * 86400000,    minutes: 366 * 1440 },
  // "all" = as much as the server retains (priceHistoryRetentionDays in
  // evm_storage.go, 366 days) — there is no unbounded "since genesis" option
  // once a retention policy exists, so this asks for exactly that ceiling
  // rather than an arbitrarily large number that would just get clamped.
  'all': { candleMs: 7 * 86400000,    minutes: 366 * 1440 }};
var ALL_CHART_BTN_IDS = ['ci-1m','ci-5m','ci-15m','ci-1h','ci-4h','ci-1d',
  'ci-3d','ci-1w','ci-2w','ci-1mo','ci-3mo','ci-1y','ci-all'];

function highlightChartBtn(activeId) {
  ALL_CHART_BTN_IDS.forEach(function(id) {
    var el = document.getElementById(id);
    if (el) el.className = 'ci-btn' + (id === activeId ? ' ci-active' : '');
  });
}

// Preload price history from DB so interval buttons show real historical
// data. Fetches the last 10 days of price snapshots saved after each
// swap/liquidity (enough for every short-timeframe button; long-range
// buttons widen this further on demand via loadPriceRange).
async function preloadPriceHistory() {
  if (priceHistoryLoaded) return;
  try {
    var d = await (await fetch('/api/price-history?minutes=' + chartRangeMinutesLoaded + '&limit=5000')).json();
    var hist = d.history || [];
    if (hist.length > 0) {
      // Merge DB history with any in-memory points, de-duplicate by timestamp
      var existing = new Set(priceHistory.map(function(p){ return p.t; }));
      hist.forEach(function(pt) {
        if (!existing.has(pt.t)) priceHistory.push({t: pt.t, p: pt.p, u: pt.u});
      });
      priceHistory.sort(function(a,b){ return a.t - b.t; });
      priceHistoryLoaded = true;
      drawPriceChart();
    }
  } catch(_) {}
}

// loadPriceRange widens priceHistory to cover at least minutesBack, fetching
// from the server only if not already covered by a previous load. Shared by
// setChartRange (explicit long-range buttons) below.
async function loadPriceRange(minutesBack) {
  if (minutesBack <= chartRangeMinutesLoaded) return;
  try {
    var d = await (await fetch('/api/price-history?minutes=' + minutesBack + '&limit=5000')).json();
    var hist = d.history || [];
    var existing = new Set(priceHistory.map(function(p){ return p.t; }));
    hist.forEach(function(pt) {
      if (!existing.has(pt.t)) priceHistory.push({t: pt.t, p: pt.p, u: pt.u});
    });
    priceHistory.sort(function(a,b){ return a.t - b.t; });
    chartRangeMinutesLoaded = minutesBack;
  } catch(_) {}
}

function setChartInterval(ms) {
  chartIntervalMs = ms;
  chartRefitPending = true; // snap to recent candles for the newly-selected timeframe
  var btnIds = ['ci-1m','ci-5m','ci-15m','ci-1h','ci-4h','ci-1d'];
  var btnVals = [60000,300000,900000,3600000,14400000,86400000];
  var activeId = null;
  for (var bi = 0; bi < btnIds.length; bi++) {
    if (btnVals[bi] === ms) { activeId = btnIds[bi]; break; }
  }
  highlightChartBtn(activeId);
  drawPriceChart();
}

// setChartRange handles the long-range buttons (3d/1w/2w/1M/3M/1Y/ALL): sets
// an appropriately coarser candle size for the span, widens priceHistory to
// cover it (fetching more from the server if needed), then redraws.
async function setChartRange(key) {
  var r = CHART_RANGES[key];
  if (!r) return;
  chartIntervalMs = r.candleMs;
  chartRefitPending = true;
  highlightChartBtn('ci-' + key);
  await loadPriceRange(r.minutes);
  drawPriceChart();
}

function swapLog(msg, type, allowHTML) {
  const el = document.getElementById('swap-log');
  if (!el) return;
  const row = document.createElement('div');
  const span = document.createElement('span');
  span.className = (type || 'info');
  if (allowHTML) {
    // only for explicit HTML content (e.g. MetaMask deep-links) — never pass server messages here
    span.innerHTML = msg;
  } else {
    span.textContent = msg; // default: treat as plain text
  }
  row.appendChild(span);
  el.appendChild(row);
  el.scrollTop = el.scrollHeight;
}

function sanitize(s) {
  const d = document.createElement('div');
  d.textContent = String(s);
  return d.innerHTML;
}

// Meldung nach einer Antwort ohne success. "outcome unknown" schickt der Knoten,
// wenn er die Anfrage weitergeleitet, aber keine Antwort bekommen hat: Sie kann
// gebucht sein, darum steht dort nicht "failed".
function ablehnungText(was, grund) {
  const g = sanitize(grund);
  return g.startsWith('outcome unknown') ? '⚠ ' + was + ': ' + g : '✗ ' + was + ' failed: ' + g;
}

let loadPoolStatusSeq = 0;
async function loadPoolStatus() {
  const mySeq = ++loadPoolStatusSeq;
  try {
    const d = await (await fetch('/api/pool')).json();
    if (mySeq !== loadPoolStatusSeq) return;
    currentPoolAEQ = d.reserve_aeq;
    currentPoolTUSD = d.reserve_tusd;
    document.getElementById('pool-reserve-aeq').textContent = fmt(d.reserve_aeq) + ' AEQ';
    document.getElementById('pool-reserve-tusd').textContent = fmt(d.reserve_tusd) + ' tUSD';
    document.getElementById('pool-price').textContent = d.reserve_aeq > 0
      ? ('1 AEQ ≈ ' + d.price_aeq_in_tusd.toFixed(4) + ' tUSD')
      : 'No liquidity yet';
    const total = (d.reserve_aeq || 0) + (d.reserve_tusd || 0);
    if (total > 0) {
      const aeqPct = (d.reserve_aeq / total * 100).toFixed(1);
      const depthFill = document.getElementById('depth-aeq-fill');
      const aeqPctEl = document.getElementById('depth-aeq-pct');
      const tusdPctEl = document.getElementById('depth-tusd-pct');
      if (depthFill) depthFill.style.width = aeqPct + '%';
      if (aeqPctEl) aeqPctEl.textContent = aeqPct + '%';
      if (tusdPctEl) tusdPctEl.textContent = (100 - parseFloat(aeqPct)).toFixed(1) + '%';
    }
    const desc = document.getElementById('swap-addliq-desc');
    if (desc) {
      desc.textContent = d.reserve_aeq > 0
        ? ('Pool ratio: 1 AEQ ≈ ' + d.price_aeq_in_tusd.toFixed(4) + ' tUSD — match this ratio when depositing')
        : 'Be the first to deposit — your ratio sets the starting price.';
    }
    if (d.reserve_aeq > 0 && d.price_aeq_in_tusd > 0) {
      priceHistory.push({ t: Date.now(), p: d.price_aeq_in_tusd, u: d.reserve_tusd });
      if (priceHistory.length > priceHistoryMaxPoints) priceHistory.shift();
      drawPriceChart();
    }
    updateFeeEstimate();
  } catch (e) {}
}

function setSwapDirection(dir) {
  swapDirection = dir;
  const fromIcon = document.getElementById('swap-from-icon');
  const fromSym = document.getElementById('swap-from-sym');
  const toIcon = document.getElementById('swap-to-icon');
  const toSym = document.getElementById('swap-to-sym');
  if (dir === 'aeq_to_tusd') {
    if (fromIcon) fromIcon.textContent = '🔶'; if (fromSym) fromSym.textContent = 'AEQ';
    if (toIcon) toIcon.textContent = '💵'; if (toSym) toSym.textContent = 'tUSD';
  } else {
    if (fromIcon) fromIcon.textContent = '💵'; if (fromSym) fromSym.textContent = 'tUSD';
    if (toIcon) toIcon.textContent = '🔶'; if (toSym) toSym.textContent = 'AEQ';
  }
  // Sync balance labels in the from/to panels
  showPanelBalances();
  updateFeeEstimate();
}

function reverseSwapDir() {
  setSwapDirection(swapDirection === 'aeq_to_tusd' ? 'tusd_to_aeq' : 'aeq_to_tusd');
  document.getElementById('swap-amount').value = '';
  updateFeeEstimate();
}

// Mirrors the same constant-product math the server uses (see swapLocked
// in state.go), so the UI can warn BEFORE asking for a signature instead
// of after a wasted MetaMask popup. This is just for live feedback —
// the server still re-validates for real when the swap actually submits,
// since the pool could change between typing and submitting.
function estimateSwapOutput(amountIn, aeqToTusd) {
  if (amountIn <= 0 || currentPoolAEQ <= 0 || currentPoolTUSD <= 0) return null;
  const fee = amountIn * 0.001;
  const amountInAfterFee = amountIn - fee;
  let amountOut, reserveOut;
  if (aeqToTusd) {
    amountOut = (currentPoolTUSD * amountInAfterFee) / (currentPoolAEQ + amountInAfterFee);
    reserveOut = currentPoolTUSD;
  } else {
    amountOut = (currentPoolAEQ * amountInAfterFee) / (currentPoolTUSD + amountInAfterFee);
    reserveOut = currentPoolAEQ;
  }
  return { amountOut, fee, tooLarge: amountOut >= reserveOut };
}

function updateFeeEstimate() {
  const amt = parseFloat(document.getElementById('swap-amount').value || '0');
  const aeqToTusd = swapDirection === 'aeq_to_tusd';
  const unit = aeqToTusd ? 'AEQ' : 'tUSD';
  const outUnit = aeqToTusd ? 'tUSD' : 'AEQ';
  const fee = amt * 0.001;
  const feeEl = document.getElementById('swap-fee-est');
  if (feeEl) feeEl.textContent = fee > 0 ? (fee.toFixed(6) + ' ' + unit) : '—';

  const panel = document.getElementById('swap-details-panel');
  const goBtn = document.getElementById('swap-btn-go');
  const warnEl = document.getElementById('swap-warn');

  if (amt <= 0) {
    if (panel) panel.style.display = 'none';
    warnEl.style.display = 'none';
    const od = document.getElementById('swap-out-est-dex'); if (od) od.textContent = '—';
    if (swapWaddr) goBtn.disabled = false;
    return;
  }
  if (currentPoolAEQ <= 0 || currentPoolTUSD <= 0) {
    if (panel) panel.style.display = 'none';
    warnEl.textContent = '⚠ Pool has no liquidity yet — deposit some below before swapping.';
    warnEl.style.display = 'block';
    if (swapWaddr) goBtn.disabled = true;
    return;
  }
  const est = estimateSwapOutput(amt, aeqToTusd);
  if (est && est.tooLarge) {
    if (panel) panel.style.display = 'none';
    // Binary-search the largest input that stays safely under the
    // reserve, so the warning can suggest a concrete number instead of
    // just saying "too much" — 99% of the output reserve as a safety
    // margin, since the pool could shift slightly before this submits.
    let lo = 0, hi = amt;
    for (let i = 0; i < 30; i++) {
      const mid = (lo + hi) / 2;
      const midEst = estimateSwapOutput(mid, aeqToTusd);
      if (midEst && midEst.amountOut < (aeqToTusd ? currentPoolTUSD : currentPoolAEQ) * 0.99) lo = mid;
      else hi = mid;
    }
    warnEl.textContent = '⚠ Too large for current pool liquidity. Try up to ~' + lo.toFixed(4) + ' ' + unit + '.';
    warnEl.style.display = 'block';
    if (swapWaddr) goBtn.disabled = true;
  } else if (est) {
    // Show swap details panel with price impact calculation
    if (panel) {
      panel.style.display = 'block';
      const outEl = document.getElementById('swap-out-est');
      const outDex = document.getElementById('swap-out-est-dex');
      const outStr = est.amountOut.toFixed(6) + ' ' + outUnit;
      if (outEl) outEl.textContent = outStr;
      if (outDex) outDex.textContent = outStr;
      // Price impact = how far execution price deviates from spot price
      const spotPrice = aeqToTusd ? (currentPoolTUSD / currentPoolAEQ) : (currentPoolAEQ / currentPoolTUSD);
      const amtAfterFee = amt - est.fee;
      const execPrice = amtAfterFee > 0 ? est.amountOut / amtAfterFee : 0;
      const impact = spotPrice > 0 ? Math.max(0, (1 - execPrice / spotPrice) * 100) : 0;
      const impEl = document.getElementById('swap-price-impact');
      if (impEl) {
        impEl.textContent = impact.toFixed(2) + '%';
        impEl.style.color = impact < 1 ? 'var(--neon)' : impact < 3 ? 'var(--gold)' : 'var(--red)';
      }
      const rateEl = document.getElementById('swap-rate-display');
      if (rateEl) rateEl.textContent = aeqToTusd
        ? ('1 AEQ = ' + (amtAfterFee > 0 ? est.amountOut / amtAfterFee : 0).toFixed(4) + ' tUSD')
        : ('1 tUSD = ' + (amtAfterFee > 0 ? est.amountOut / amtAfterFee : 0).toFixed(4) + ' AEQ');
      if (impact >= 5) {
        warnEl.textContent = '⚠ High price impact (' + impact.toFixed(2) + '%). Consider a smaller amount.';
        warnEl.style.display = 'block';
      } else {
        warnEl.style.display = 'none';
      }
    } else {
      warnEl.textContent = 'You will receive ≈ ' + est.amountOut.toFixed(6) + ' ' + outUnit;
      warnEl.style.display = 'block';
    }
    if (swapWaddr) goBtn.disabled = false;
  }
}

async function connectSwapWallet() {
  if (!window.ethereum) {
    const _isMobS = /iPhone|iPad|iPod|Android/i.test(navigator.userAgent);
    if (_isMobS) { const _dl = 'https://metamask.app.link/dapp/' + window.location.host; swapLog('🦊 Mobile: <a href="' + _dl + '" style="color:var(--gold)">In MetaMask App öffnen</a>', 'warn', true); } else { swapLog('🦊 MetaMask not found — <a href="https://metamask.io/download/" target="_blank" style="color:var(--gold)">install MetaMask</a>', 'warn', true); }
    return;
  }
  try {
    await addToMetaMask();
    const accounts = await window.ethereum.request({ method: 'eth_requestAccounts' });
    swapWaddr = accounts[0];
    waddr = swapWaddr;
    localStorage.setItem('aeq_wallet', swapWaddr);
    document.getElementById('swap-wbox').style.display = 'block';
    document.getElementById('swap-wadr').textContent = swapWaddr;
    const btn = document.getElementById('swap-btn-conn');
    btn.textContent = swapWaddr.slice(0, 10) + '...' + swapWaddr.slice(-4);
    btn.style.background = 'var(--green)';
    btn.style.color = '#050A14';
    const swapDBtn = document.getElementById('swap-btn-disconnect');
    if (swapDBtn) swapDBtn.style.display = 'block';
    const swapWcBtn = document.getElementById('swap-btn-wc');
    if (swapWcBtn) swapWcBtn.style.display = 'none';
    // Sync register tab wallet display
    const regBox = document.getElementById('wbox');
    const regAdr = document.getElementById('wadr');
    const regBtn = document.getElementById('btn-conn');
    const regDBtn = document.getElementById('btn-disconnect');
    const regWcBtn = document.getElementById('btn-wc');
    if (regBox) regBox.style.display = 'block';
    if (regAdr) regAdr.textContent = swapWaddr;
    if (regBtn) { regBtn.textContent = swapWaddr.slice(0, 10) + '...' + swapWaddr.slice(-4); regBtn.style.background = 'var(--green)'; regBtn.style.color = '#050A14'; }
    if (regDBtn) regDBtn.style.display = 'block';
    if (regWcBtn) regWcBtn.style.display = 'none';
    await refreshSwapBalances();
    await loadLPPosition();
    document.getElementById('swap-btn-go').disabled = false;
    document.getElementById('swap-btn-faucet').disabled = false;
    document.getElementById('swap-btn-addliq').disabled = false;
    setSwapDirection('aeq_to_tusd');
    // FIX 4: load guardian status for registered humans connecting via Exchange tab
    try {
      const balData = await kontostandHolen(accounts[0]);
      if (waddr !== accounts[0]) return; // inzwischen gewechselt
      showRegistration(balData);
      if (balData.is_human) loadGuardianStatus();
    } catch(_) {}
  } catch (e) {
    swapLog('Connection failed: ' + sanitize(e.message), 'err');
  }
}

// /api/balance einer Wallet. Jede Antwort ausser 2xx (503: das Konto war gerade
// nicht zu lesen; 429) ist ein Fehler, kein Guthaben 0 und kein "nicht
// registriert".
async function kontostandHolen(wallet) {
  const r = await fetch('/api/balance?wallet=' + wallet);
  if (!r.ok) throw new Error('HTTP ' + r.status);
  return r.json();
}

// Guthaben neben "from" und "to". Sind sie nicht gelesen, steht dort "—", nicht 0.
function showPanelBalances() {
  const aeq = balancesKnown ? fmt(myAEQBalance) + ' AEQ' : '—';
  const tusd = balancesKnown ? fmt(myTUSDBalance) + ' tUSD' : '—';
  const fromBal = document.getElementById('swap-from-bal');
  const toBal = document.getElementById('swap-to-bal');
  if (fromBal) fromBal.textContent = swapDirection === 'aeq_to_tusd' ? aeq : tusd;
  if (toBal) toBal.textContent = swapDirection === 'aeq_to_tusd' ? tusd : aeq;
}

// Guthaben von shownWallet in beiden Anzeigen des Swap-Tabs.
function showBalances(aeq, tusd) {
  myAEQBalance = aeq || 0;
  myTUSDBalance = tusd || 0;
  balancesKnown = true;
  document.getElementById('swap-bal-aeq').textContent = fmt(aeq) + ' AEQ';
  document.getElementById('swap-bal-tusd').textContent = fmt(tusd) + ' tUSD';
  showPanelBalances();
}

// Knopf "Registrieren": gesperrt fuer einen Menschen und ohne Beweis oder ohne
// Wallet. bd: Antwort von /api/balance; null, wenn sie fehlt, dann gilt, was
// von der Wallet schon bekannt ist.
function showRegistration(bd) {
  if (bd) knownHuman = bd.is_human === true;
  const btn = document.getElementById('btn-reg');
  if (btn) btn.disabled = !registrationReady();
  showRegistrationText();
}

function registrationReady() { return !knownHuman && !!proofData && !!waddr; }

function showRegistrationText() {
  const btn = document.getElementById('btn-reg');
  const idle = (T[curLang] && T[curLang]['btn-reg']) || 'REGISTER ON-CHAIN';
  if (btn) btn.textContent = knownHuman ? 'ALREADY REGISTERED' : registrationReady() ? 'PROOF READY — CLICK TO REGISTER' : idle;
}

// Eine andere Wallet: Guthaben, LP-Anteil, Hinweis, Guardian und "ALREADY
// REGISTERED" der vorigen verschwinden sofort. Scheitert danach das Lesen,
// steht neben der neuen Adresse "—", nicht das Guthaben der alten.
function forgetPreviousWallet(wallet) {
  if (wallet === shownWallet) return;
  shownWallet = wallet;
  balancesKnown = false;
  myAEQBalance = myTUSDBalance = 0;
  myLPShares = myFullWithdrawableAEQ = myFullWithdrawableTUSD = 0;
  for (const id of ['swap-bal-aeq', 'swap-bal-tusd', 'guardian-addr-display']) {
    const el = document.getElementById(id);
    if (el) el.textContent = '—';
  }
  for (const id of ['demurrage-notice', 'lp-position-box', 'guardian-panel', 'escrow-warning']) {
    const el = document.getElementById(id);
    if (el) el.style.display = 'none';
  }
  showPanelBalances();
  knownHuman = false;
  showRegistration(null);
}

// Jeder Weg, der eine Wallet setzt, ruft danach refreshSwapBalances, bevor er
// etwas anderes liest.
async function refreshSwapBalances() {
  const wallet = swapWaddr;
  if (!wallet) return;
  forgetPreviousWallet(wallet);
  try {
    const bd = await kontostandHolen(wallet);
    if (wallet !== swapWaddr) return; // inzwischen gewechselt
    showBalances(bd.balance, bd.tusd_balance);
    showDemurrageNotice(bd);
  } catch (e) {}
}

// Surfaces the demurrage warning at "login" time (i.e. whenever the
// wallet connects/refreshes its balance) per the two-stage design: a
// one-time notice once the account enters the 14-day window (the server
// tracks whether this has already fired and won't repeat it), and a
// notice on every check once inside the final 7 days before decay
// actually starts. Once decay is active, a different, ongoing message
// is shown instead of either warning.
function showDemurrageNotice(bd) {
  const box = document.getElementById('demurrage-notice');
  if (!box) return;
  if (bd.demurrage_active) {
    box.style.display = 'block';
    box.textContent = '⏳ Part of your idle AEQ balance is now slowly decaying (0.5%/month) because it hasn\'t been used in over 3 months. Send, swap, or deposit any amount to reset the clock.';
  } else if (bd.show_7_day_notice) {
    box.style.display = 'block';
    box.textContent = '⏳ Your AEQ balance will start decaying in ' + (bd.demurrage_days_until_start || 0).toFixed(1) + ' days. Tip: transfer or swap to reset your activity timer.';
  } else if (bd.show_14_day_notice) {
    box.style.display = 'block';
    box.textContent = '💡 Heads up: if this balance stays untouched, it will start slowly decaying in about 2 weeks. Any transfer, swap, or deposit resets the countdown.';
  } else {
    box.style.display = 'none';
  }
}

// Fills the AddLiquidity input for side ('aeq' or 'tusd') with pct of
// the user's own balance for that currency (0.25/0.5/0.75/1 = 25/50/75/
// 100%). Triggers the existing ratio-matching logic afterward so the
// OTHER field auto-fills too, exactly as if the user had typed it
// themselves — same behavior, just one click instead of a calculator.
function setPctAmount(side, pct) {
  if (side === 'aeq') {
    const floored = Math.floor(myAEQBalance * pct * 1e6) / 1e6;
    document.getElementById('addliq-aeq').value = floored > 0 ? floored : '';
    updateLiquidityRatio('aeq');
  } else {
    const floored = Math.floor(myTUSDBalance * pct * 1e6) / 1e6;
    document.getElementById('addliq-tusd').value = floored > 0 ? floored : '';
    updateLiquidityRatio('tusd');
  }
}

function setSwapPct(pct) {
  const bal = swapDirection === 'aeq_to_tusd' ? myAEQBalance : myTUSDBalance;
  const amt = bal * pct;
  document.getElementById('swap-amount').value = amt > 0 ? amt.toFixed(6) : '';
  updateFeeEstimate();
}

// Signs a fixed, human-readable message describing exactly what's being
// authorized — the wallet owner sees this in MetaMask's signing prompt
// before approving, and the server checks the signature matches both the
// claimed wallet AND this exact message (see verifyPersonalSign in swap.go).
// Nachrichtenform 2 fuer Tausch und Liquiditaet (auftrag_v2.go, Audit B15):
// Kette (eingefroren 1926), Wallet und beim Tausch die Mindestgrenze stehen
// in der Unterschrift. Betraege vorher auf 8 Stellen, damit toFixed(8) und
// Go "%.8f" dieselben Ziffern ergeben; die Grenze abgerundet.
const AUFTRAG_FORM = 2;
function achtStellen(x) { return (isFinite(x) && x > 0) ? Math.round(x * 1e8) / 1e8 : 0; }
function mindestAchtStellen(x) { return (isFinite(x) && x > 0) ? Math.floor(x * 1e8) / 1e8 : 0; }
function tauschNachrichtV2(w, richtung, betrag, min, nonce, ts) {
  return 'aequitas-tausch-v2|chain:1926|' + String(w).toLowerCase() + '|' + richtung + '|' + betrag.toFixed(8) + '|min:' + min.toFixed(8) + '|nonce:' + nonce + '|ts:' + ts;
}
function liquiditaetNachrichtV2(w, aeq, tusd, nonce, ts) {
  return 'aequitas-liquiditaet-v2|chain:1926|' + String(w).toLowerCase() + '|' + aeq.toFixed(8) + '|' + tusd.toFixed(8) + '|nonce:' + nonce + '|ts:' + ts;
}
function liquiditaetAbNachrichtV2(w, anteile, nonce, ts) {
  return 'aequitas-liquiditaet-ab-v2|chain:1926|' + String(w).toLowerCase() + '|' + anteile.toFixed(8) + '|nonce:' + nonce + '|ts:' + ts;
}

// wallet: fuer sie wurden Nonce und Nachricht gebildet, auch wenn die Person
// inzwischen gewechselt hat.
async function signMessage(message, wallet) {
  return await activeProvider().request({
    method: 'personal_sign',
    params: [message, wallet]
  });
}

// Naechste Auftrags-Nonce der Wallet. Ist sie nicht zu bekommen (503, 429),
// gibt es nichts zu unterschreiben.
async function nonceHolen(wallet) {
  const r = await fetch('/api/nonce?wallet=' + wallet);
  if (!r.ok) throw new Error('could not read the next order number (HTTP ' + r.status + '), please retry');
  return (await r.json()).nonce;
}

async function doSwap() {
  const wallet = swapWaddr, direction = swapDirection;
  if (!wallet) return;
  const amount = parseFloat(document.getElementById('swap-amount').value || '0');
  if (amount <= 0) { swapLog('Enter a valid amount', 'err'); return; }
  // FIX 7: guard against sub-precision amounts rounding to zero
  const preciseAmount = achtStellen(amount);
  if (preciseAmount <= 0) { swapLog('Amount too small (minimum precision: 0.00000001)', 'err'); document.getElementById('swap-btn-go').disabled = false; return; }

  document.getElementById('swap-btn-go').disabled = true;
  try {
    const nonce = await nonceHolen(wallet);
    const timestamp = Math.floor(Date.now() / 1000);
    // Slippage protection: 1% below the last on-screen estimate. Form 2
    // signs this floor, so it is fixed BEFORE signing.
    const aeqToTusd = direction === 'aeq_to_tusd';
    const est = estimateSwapOutput(preciseAmount, aeqToTusd);
    const minAmountOut = mindestAchtStellen(est && !est.tooLarge ? est.amountOut * 0.99 : 0);
    const message = tauschNachrichtV2(wallet, direction, preciseAmount, minAmountOut, nonce, timestamp);
    swapLog('Sign the message in MetaMask to confirm this swap...', 'info');
    const signature = await signMessage(message, wallet);

    const resp = await fetch('/api/swap', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ wallet: wallet, direction: direction, amount: preciseAmount, nonce, timestamp, signature, min_amount_out: minAmountOut, form: AUFTRAG_FORM })
    });
    const data = await resp.json();
    if (data.success) {
      swapLog('✓ Swapped! Received ' + data.amount_out.toFixed(6) + ' ' + (direction === 'aeq_to_tusd' ? 'tUSD' : 'AEQ'), 'ok');
      if (wallet === swapWaddr) showBalances(data.new_aeq_balance, data.new_tusd_balance);
      loadPoolStatus();
    } else {
      swapLog(ablehnungText('Swap', data.message), 'err');
    }
  } catch (e) {
    swapLog('✗ Error: ' + sanitize(e.message), 'err');
  }
  document.getElementById('swap-btn-go').disabled = false;
}

async function claimFaucet() {
  const wallet = swapWaddr;
  if (!wallet) return;
  document.getElementById('swap-btn-faucet').disabled = true;
  try {
    const faucetTs = Math.floor(Date.now() / 1000);
    const message = 'Aequitas tUSD Faucet Claim: ' + wallet.toLowerCase() + ' ts:' + faucetTs;
    swapLog('Sign the message in MetaMask to claim test-tUSD...', 'info');
    const signature = await signMessage(message, wallet);

    const resp = await fetch('/api/faucet', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ wallet: wallet, signature, timestamp: faucetTs })
    });
    const data = await resp.json();
    if (data.success) {
      swapLog('✓ Claimed ' + data.granted + ' test-tUSD', 'ok');
      await refreshSwapBalances();
    } else {
      swapLog(ablehnungText('Faucet claim', data.message), 'err');
      document.getElementById('swap-btn-faucet').disabled = false;
    }
  } catch (e) {
    swapLog('✗ Error: ' + sanitize(e.message), 'err');
    document.getElementById('swap-btn-faucet').disabled = false;
  }
}

// When the pool already has liquidity, typing one amount auto-fills the
// other at the pool's current ratio — matches what AddLiquidity itself
// requires (within 1% tolerance), so users don't have to calculate it
// by hand and then get rejected for a slightly-off ratio.
function updateLiquidityRatio(changed) {
  if (currentPoolAEQ <= 0 || currentPoolTUSD <= 0) return;
  const aeqInput = document.getElementById('addliq-aeq');
  const tusdInput = document.getElementById('addliq-tusd');
  if (changed === 'aeq') {
    const aeq = parseFloat(aeqInput.value || '0');
    if (aeq > 0) tusdInput.value = Math.floor(aeq * (currentPoolTUSD / currentPoolAEQ) * 1e6) / 1e6;
  } else {
    const tusd = parseFloat(tusdInput.value || '0');
    if (tusd > 0) aeqInput.value = Math.floor(tusd * (currentPoolAEQ / currentPoolTUSD) * 1e6) / 1e6;
  }
}

async function doAddLiquidity() {
  const wallet = swapWaddr;
  if (!wallet) return;
  const amountAEQ = achtStellen(parseFloat(document.getElementById('addliq-aeq').value || '0'));
  const amountTUSD = achtStellen(parseFloat(document.getElementById('addliq-tusd').value || '0'));
  if (amountAEQ <= 0 || amountTUSD <= 0) { swapLog('Enter both AEQ and tUSD amounts', 'err'); return; }

  document.getElementById('swap-btn-addliq').disabled = true;
  try {
    const nonce_l = await nonceHolen(wallet);
    const timestamp = Math.floor(Date.now() / 1000);
    const message = liquiditaetNachrichtV2(wallet, amountAEQ, amountTUSD, nonce_l, timestamp);
    swapLog('Sign the message in MetaMask to confirm this deposit...', 'info');
    const signature = await signMessage(message, wallet);

    const resp = await fetch('/api/add-liquidity', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ wallet: wallet, amount_aeq: amountAEQ, amount_tusd: amountTUSD, nonce: nonce_l, timestamp, signature, form: AUFTRAG_FORM })
    });
    const data = await resp.json();
    if (data.success) {
      swapLog('✓ Liquidity added: ' + amountAEQ + ' AEQ + ' + amountTUSD + ' tUSD', 'ok');
      document.getElementById('addliq-aeq').value = '';
      document.getElementById('addliq-tusd').value = '';
      await refreshSwapBalances();
      await loadPoolStatus();
      await loadLPPosition();
    } else {
      swapLog(ablehnungText('Add liquidity', data.message), 'err');
    }
  } catch (e) {
    swapLog('✗ Error: ' + sanitize(e.message), 'err');
  }
  document.getElementById('swap-btn-addliq').disabled = false;
}

// ── LP POSITION / REMOVE LIQUIDITY ──────────────────────────────────────
let myLPShares = 0;
let myFullWithdrawableAEQ = 0;
let myFullWithdrawableTUSD = 0;

async function loadLPPosition() {
  const wallet = swapWaddr;
  if (!wallet) return;
  try {
    const r = await fetch('/api/lp-position?wallet=' + wallet);
    if (!r.ok) return; // 429, 503: kein "keine Anteile"
    const d = await r.json();
    if (wallet !== swapWaddr) return; // inzwischen gewechselt
    myLPShares = d.shares || 0;
    myFullWithdrawableAEQ = d.withdrawable_aeq || 0;
    myFullWithdrawableTUSD = d.withdrawable_tusd || 0;
    const box = document.getElementById('lp-position-box');
    if (myLPShares > 0) {
      box.style.display = 'block';
      document.getElementById('lp-share-pct').textContent = d.pool_share_pct.toFixed(4) + '%';
      document.getElementById('lp-withdrawable').textContent =
        d.withdrawable_aeq.toFixed(4) + ' AEQ + ' + d.withdrawable_tusd.toFixed(4) + ' tUSD';
      updateRemovePreview();
    } else {
      box.style.display = 'none';
    }
  } catch (e) {}
}

// Recomputes "you will receive" from the currently selected removePct —
// called whenever removePct changes, whether from a percentage button or
// the manual input field, so both paths stay in sync with the same preview.
function updateRemovePreview() {
  var aeq = myFullWithdrawableAEQ * removePct;
  var tusd = myFullWithdrawableTUSD * removePct;
  var preview = aeq.toFixed(4) + ' AEQ + ' + tusd.toFixed(4) + ' tUSD';
  document.getElementById('lp-remove-preview').textContent = preview;
  // Also update the prominent inline preview
  var inline = document.getElementById('lp-remove-inline');
  if (inline) {
    inline.style.display = removePct > 0 ? 'block' : 'none';
    var aeqEl = document.getElementById('lp-inline-aeq');
    var tusdEl = document.getElementById('lp-inline-tusd');
    if (aeqEl) aeqEl.textContent = fmt(aeq);
    if (tusdEl) tusdEl.textContent = fmt(tusd);
  }
}

// Manual percentage input — lets someone type e.g. "37.5" instead of only
// having the 25/50/75/100 quick buttons. Clears the active button
// highlighting since a manual value generally won't match one exactly.
function setRemovePctManual(value) {
  const pct = parseFloat(value || '0');
  if (pct < 0 || pct > 100 || isNaN(pct)) return;
  removePct = pct / 100;
  document.querySelectorAll('#lp-position-box .pctbtn').forEach(b => { b.style.background = ''; b.style.color = ''; });
  updateRemovePreview();
}

// Stores the chosen withdrawal fraction (set by the 25/50/75/MAX buttons)
// so doRemoveLiquidity knows how many shares to burn without needing a
// raw share-count input field — most people think in "withdraw half my
// position", not in the underlying share units.
let removePct = 1;
function setRemovePct(pct, btn) {
  removePct = pct;
  document.querySelectorAll('#lp-position-box .pctbtn').forEach(b => { b.style.background = ''; b.style.color = ''; });
  if (btn) { btn.style.background = 'var(--gold)'; btn.style.color = '#050A14'; }
  document.getElementById('remove-pct-input').value = (pct * 100).toString();
  updateRemovePreview();
}

async function doRemoveLiquidity() {
  const wallet = swapWaddr;
  if (!wallet || myLPShares <= 0) return;
  const sharesToBurn = mindestAchtStellen(myLPShares * removePct); // nie mehr als vorhanden

  document.getElementById('swap-btn-removeliq').disabled = true;
  try {
    const nonce_r = await nonceHolen(wallet);
    const timestamp = Math.floor(Date.now() / 1000);
    const message = liquiditaetAbNachrichtV2(wallet, sharesToBurn, nonce_r, timestamp);
    swapLog('Sign the message in MetaMask to confirm this withdrawal...', 'info');
    const signature = await signMessage(message, wallet);

    const resp = await fetch('/api/remove-liquidity', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ wallet: wallet, shares: sharesToBurn, nonce: nonce_r, timestamp, signature, form: AUFTRAG_FORM })
    });
    const data = await resp.json();
    if (data.success) {
      swapLog('✓ Removed liquidity: received ' + data.amount_aeq.toFixed(4) + ' AEQ + ' + data.amount_tusd.toFixed(4) + ' tUSD', 'ok');
      await refreshSwapBalances();
      await loadPoolStatus();
      await loadLPPosition();
    } else {
      swapLog(ablehnungText('Remove liquidity', data.message), 'err');
    }
  } catch (e) {
    swapLog('✗ Error: ' + sanitize(e.message), 'err');
  }
  document.getElementById('swap-btn-removeliq').disabled = false;
}

function activateTabFromPath(path) {
  const tabNames = ['register','explorer','index','network','exchange'];
  const parts = (path || '').replace(/^\//, '').split('/');
  let name = parts[0];
  const stabSlug = parts[1] || '';
  // Backwards-compat: /swap -> /exchange
  if (name === 'swap') name = 'exchange';
  if (!name || !tabNames.includes(name)) name = 'register'; // default to register tab for root path
  let tabEl = null;
  document.querySelectorAll('.tab').forEach(t => {
    if ((t.getAttribute('data-args') || '').includes('"' + name + '"')) tabEl = t;
  });
  if (!tabEl) return;
  document.querySelectorAll('.tab-content').forEach(function(t) {
    t.classList.remove('active');
    t.style.display = ''; // clear any server-injected inline style
  });
  document.querySelectorAll('.tab').forEach(function(t) { t.classList.remove('active'); });
  const tabContent = document.getElementById('tab-' + name);
  if (!tabContent) return;
  tabContent.classList.add('active');
  tabEl.classList.add('active');
  // Activate stab-panel: use URL slug if present, otherwise first panel.
  // Must mirror showStab's stabSlugMap above (own FIX comment there) —
  // 'consensus'/'story' were missing for network, which is what made a
  // reload on those two sub-tabs fall through to the first panel instead.
  const stabMap = {
    explorer:  {blocks:'sep-blocks', humans:'sep-humans'},
    index:     {score:'eqi-score', distribution:'eqi-lorenz', economy:'eqi-economy', story:'eqi-story'},
    network:   {overview:'net-overview', consensus:'net-consensus', story:'net-story', node:'net-runnode', verifier:'net-verifier', protocol:'net-protocol'},
    exchange:  {swap:'exch-swap', liquidity:'exch-liquidity'}
  };
  const panels = tabContent.querySelectorAll('.stab-panel');
  const stabs  = tabContent.querySelectorAll('.stab');
  if (panels.length) {
    panels.forEach(p => p.classList.remove('active'));
    stabs.forEach(s => s.classList.remove('active'));
    const targetId = stabSlug && stabMap[name] && stabMap[name][stabSlug];
    const targetEl = targetId ? document.getElementById(targetId) : panels[0];
    if (targetEl) targetEl.classList.add('active');
    // Activate matching stab button
    const stabBtn = targetId
      ? tabContent.querySelector(`.stab[data-args*='"${targetId}"']`)
      : stabs[0];
    if (stabBtn) stabBtn.classList.add('active');
    else if (stabs[0]) stabs[0].classList.add('active');
  }
  if (name === 'exchange') { loadPoolStatus(); preloadPriceHistory(); }
  if (name === 'index') {
    setTimeout(function() {
      const active = tabContent.querySelector('.stab-panel.active');
      if (!active) return;
      // FIX (2026-07-21): this only ever special-cased eqi-score and
      // eqi-economy — a direct load/reload landing on eqi-lorenz
      // (Distribution) via activateTabFromPath (as opposed to a click,
      // which goes through showStab and already handles it, line ~1961)
      // never called drawLorenzCurve, so the chart stayed on its "Need 2+
      // registered humans" placeholder forever regardless of actual human
      // count. Exactly the class of bug the Consensus/Story sub-tab
      // routing fix above this function was written to close — reload
      // landing directly on a sub-tab is the one path click-driven
      // handlers don't cover.
      if (active.id === 'eqi-score') { drawGiniHistoryChart(); drawLorenzCurve(); }
      else if (active.id === 'eqi-lorenz') drawLorenzCurve();
      else if (active.id === 'eqi-economy') drawWcapSlideChart();
    }, 50);
  }
}

// Activate the correct tab immediately — runs synchronously before first paint
// because this script tag is at the bottom of <body> (HTML already parsed).
activateTabFromPath(window.location.pathname);

document.addEventListener('DOMContentLoaded', function() {
  // Offer the browser extension when there IS one.
  //
  // FIX (2026-07-27, reported live): both "CONNECT METAMASK" buttons ship with
  // style="display:none" in explorer.html and nothing in this file ever
  // unhid them. Only the WalletConnect button was reachable, so a visitor with
  // the MetaMask extension installed and already connected to this very site
  // was still pushed into the QR-code flow to pair a phone. The extension was
  // never "not detected" — the path to it simply was not offered.
  //
  // window.ethereum is the injected provider every extension wallet exposes;
  // if it is absent (a plain browser, or mobile without an in-app browser)
  // nothing changes and WalletConnect remains the only option, which is
  // correct for those cases.
  if (window.ethereum) {
    ['btn-conn', 'swap-btn-conn'].forEach(function(id) {
      const b = document.getElementById(id);
      if (b) b.style.display = '';
    });
    // WalletConnect stays available — pairing a phone wallet is a legitimate
    // choice — but it no longer looks like the only one.
    ['btn-wc', 'swap-btn-wc'].forEach(function(id) {
      const b = document.getElementById(id);
      if (b) b.style.background = 'transparent', b.style.border = '1px solid rgba(59,153,252,0.5)', b.style.color = '#3b99fc';
    });
  }
  const amtInput = document.getElementById('swap-amount');
  if (amtInput) amtInput.addEventListener('input', updateFeeEstimate);
  const addliqAeq = document.getElementById('addliq-aeq');
  if (addliqAeq) addliqAeq.addEventListener('input', function() { updateLiquidityRatio('aeq'); });
  const addliqTusd = document.getElementById('addliq-tusd');
  if (addliqTusd) addliqTusd.addEventListener('input', function() { updateLiquidityRatio('tusd'); });
  const removePctInput = document.getElementById('remove-pct-input');
  if (removePctInput) removePctInput.addEventListener('input', function() { setRemovePctManual(this.value); });
  const langSel = document.getElementById('lang-sel');
  if (langSel) langSel.addEventListener('change', function() { setLang(this.value); });
  // IMMER anwenden, auch fuer Englisch -- und das ist der Kern.
  //
  // Vorher lief setLang() nur, wenn schon eine Sprache gespeichert war. Ein
  // Erstbesucher bekam also nie das Woerterbuch zu sehen, sondern den rohen
  // Text aus dem HTML. Der ist eine ZWEITE Kopie jeder Zeichenkette, und
  // Kopien driften: am 26.08.2026 gemessen wichen 138 von 462 Stellen vom
  // gepflegten englischen Woerterbuch ab.
  //
  // Das war nicht kosmetisch. Die Abweichungen stammten fast alle aus der
  // alten, geraetegebundenen Beschreibung und sagten dem Besucher das
  // Gegenteil dessen, was geschieht:
  //
  //   "One identity per device, not yet body-bound"  -> tatsaechlich
  //                                                     gesichtsgebunden
  //   "Once per device"                              -> einmal pro MENSCH
  //   "Data never leaves device"                     -> Gesichtspruefung per
  //                                                     Quorum, Bilder danach
  //                                                     verworfen
  //
  // Jemandem zu sagen, sein Koerper werde nicht geprueft, waehrend eine
  // Gesichtspruefung zwingend ist (BIO_ATTESTATION_MODE=required auf beiden
  // Proof-Servern), ist keine veraltete Marketingzeile, sondern eine falsche
  // Grundlage fuer seine Einwilligung.
  //
  // Das Woerterbuch ist die gepflegte Quelle -- dort landet jede Uebersetzung
  // und jede Korrektur. Es unbedingt anzuwenden macht die Drift wirkungslos,
  // statt sie einmalig hinterherzuraeumen.
  //
  // Gefahrlos: genau dieser Pfad laeuft heute schon bei jedem wiederkehrenden
  // Besucher, und setLang() zieht dynamische Werte danach selbst wieder nach
  // (applyBlockTime, applyRpcUrl).
  var storedLang = null;
  try { storedLang = localStorage.getItem(LANG_KEY); } catch (e) { /* private mode */ }
  // Noch keine Wahl: die Sprache des Browsers (wie auf der Startseite).
  if (!(storedLang && T[storedLang])) {
    storedLang = 'en';
    var wuensche = (navigator.languages && navigator.languages.length) ? navigator.languages : [navigator.language || ''];
    for (var wi = 0; wi < wuensche.length; wi++) {
      var wl = String(wuensche[wi]).slice(0, 2).toLowerCase();
      if (T[wl]) { storedLang = wl; break; }
    }
  }
  setLang(storedLang);
  // Mirror whatever the markup shipped as active before anyone clicks.
  syncActiveAria();
  const expSearchInput = document.getElementById('exp-search-input');
  if (expSearchInput) expSearchInput.addEventListener('keydown', function(ev) { if (ev.key === 'Enter') expSearch(); });
  // Resolve __RPC__ once at load. setLang() also calls this, but setLang only
  // runs when the user CHANGES language — a visitor who never touches the
  // selector would otherwise read the literal token "__RPC__" in the docs
  // card. (__BT__ has no equivalent line because its value genuinely isn't
  // known until the first /api/status response arrives; the RPC URL is known
  // immediately.)
  applyRpcUrl();
});

// Back/forward navigation: restore the tab that matches the URL
window.addEventListener('popstate', () => activateTabFromPath(window.location.pathname));

// ── DELEGATED CLICK HANDLING ─────────────────────────────────────────────────
// FIX (Monster Audit 2026-07-12, P2): CSP hardening removes 'unsafe-inline'
// from script-src, so none of this page's onclick="..." attributes can
// execute anymore (inline event handler attributes are governed by
// script-src same as <script> tags). Every click target now carries
// data-act (+ optional data-args, a JSON array) instead; this single
// delegated listener resolves data-act through an explicit allow-list
// (CLICK_ACTIONS) rather than a dynamic window[name] lookup, so a data-act
// value can never be used to invoke an arbitrary global. The clicked
// element and the raw event are appended after the JSON args on every call
// — most handlers ignore the extras, a few (showTab, showStab, copyAddr,
// setRemovePct, closeBlockOnBackdropClick) rely on the element exactly as
// the old onclick="...,this" pattern did.
function showTabAndPriceChart(name, el) { showTab(name, el); setTimeout(drawPriceChart, 50); }
function showStabAndPriceChart(parentId, stabId, el) { showStab(parentId, stabId, el); setTimeout(drawPriceChart, 50); }
function showStabAndLorenzChart(parentId, stabId, el) { showStab(parentId, stabId, el); setTimeout(drawLorenzCurve, 60); }
function closeBlockOnBackdropClick(el, ev) { if (ev.target === el) closeBlock(); }

const CLICK_ACTIONS = {
  showTab: showTab,
  showTabAndPriceChart: showTabAndPriceChart,
  showStab: showStab,
  showStabAndPriceChart: showStabAndPriceChart,
  showStabAndLorenzChart: showStabAndLorenzChart,
  goTab: goTab,
  copyAddr: copyAddr,
  connectWallet: connectWallet,
  connectWalletConnect: connectWalletConnect,
  disconnectWallet: disconnectWallet,
  doRegister: doRegister,
  doRecoverEscrow: doRecoverEscrow,
  doSetGuardian: doSetGuardian,
  doGuardianConfirmAlive: doGuardianConfirmAlive,
  expSearch: expSearch,
  openBlock: openBlock,
  blockSeiteNeueste: blockSeiteNeueste,
  blockSeiteNeuer: blockSeiteNeuer,
  blockSeiteAelter: blockSeiteAelter,
  blockSeiteGehe: blockSeiteGehe,
  closeBlock: closeBlock,
  closeBlockOnBackdropClick: closeBlockOnBackdropClick,
  setChartInterval: setChartInterval,
  setChartRange: setChartRange,
  reverseSwapDir: reverseSwapDir,
  setSwapPct: setSwapPct,
  connectSwapWallet: connectSwapWallet,
  doSwap: doSwap,
  claimFaucet: claimFaucet,
  setPctAmount: setPctAmount,
  doAddLiquidity: doAddLiquidity,
  setRemovePct: setRemovePct,
  doRemoveLiquidity: doRemoveLiquidity,
  addToMetaMask: addToMetaMask,
  registerValidatorKey: registerValidatorKey};

// Activation is deliberately not click-only. 28 of the elements carrying
// data-act are <div>s — every tab in the section bar, every sub-tab, the
// explorer's shortcut cards — and a div takes neither focus nor Enter on its
// own. Until this handler existed, a visitor navigating by keyboard could
// reach the page and then go nowhere: the entire section bar was unreachable.
// The markup gives those divs tabindex/role; this gives them the key.
function dispatchAction(ev, el) {
  const fn = CLICK_ACTIONS[el.getAttribute('data-act')];
  if (typeof fn !== 'function') return;
  let args = [];
  const raw = el.getAttribute('data-args');
  if (raw) {
    try { args = JSON.parse(raw); } catch (e) { args = []; }
  }
  fn.apply(null, args.concat([el, ev]));
}

document.addEventListener('click', function (ev) {
  const el = ev.target.closest('[data-act]');
  if (el) dispatchAction(ev, el);
});

document.addEventListener('keydown', function (ev) {
  if (ev.key !== 'Enter' && ev.key !== ' ' && ev.key !== 'Spacebar') return;
  const el = ev.target.closest('[data-act]');
  if (!el) return;
  // Native controls already do this themselves; intercepting them would
  // double-fire the action and, on <button>, swallow the browser's own
  // handling.
  const tag = el.tagName;
  if (tag === 'BUTTON' || tag === 'A' || tag === 'INPUT' || tag === 'SELECT' || tag === 'TEXTAREA') return;
  // Space scrolls the page by default, which is exactly what must not happen
  // when the thing under the cursor is being activated.
  ev.preventDefault();
  dispatchAction(ev, el);
});

// The .active class is the single source of truth for which section is
// showing; this mirrors it into the accessibility tree. These elements change
// the URL via pushState, so aria-current="page" describes them accurately —
// they navigate, they do not merely toggle.
function syncActiveAria() {
  document.querySelectorAll('.tab[data-act], .stab[data-act]').forEach(function (el) {
    if (el.classList.contains('active')) el.setAttribute('aria-current', 'page');
    else el.removeAttribute('aria-current');
  });
}

// HTML-attribute-safe escaping for values spliced into data-args="..." when
// building table rows via innerHTML (block hashes are validator-controlled,
// not raw user input, but this is the same defense-in-depth this whole CSP
// pass is about — don't rely on "it's not user input today" staying true).
function attrEscape(s) {
  return String(s).replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

function checkProofParams() {
  const p = new URLSearchParams(window.location.search);
  const proofId = p.get('proofId');
  const proof = p.get('proof');
  // FIX (Monster Audit 2026-07-12, P1): this function used to also accept a
  // raw ?bioHash=<value> query param (a hand-off from the now-retired
  // AequitasBio app's MetaMask deep link) and feed it straight into the
  // wallet-connect-then-prove flow. A raw bioHash in a URL lands in browser
  // history, the MetaMask dapp-link, reverse-proxy logs, and referrers —
  // exactly the kind of durable identity-linkable leak this endpoint's own
  // POST-only /api/check-registration-by-biohash handler was already hardened
  // against (see that handler's comment). No current client constructs this
  // link (AequitasBio is retired; aequitas-app registers fully in-app via
  // /api/prove, no browser hop at all; aequitas-dapp.html never built this
  // link either) — removed rather than kept as unused attack surface.
  if (proofId) {
    if (!/^[a-zA-Z0-9_-]{1,64}$/.test(proofId)) {
      console.warn('Invalid proof ID format');
      return;
    }
    fetch('/api/prove/get/' + proofId).then(r => {
      if (!r.ok) throw Object.assign(new Error('proof not available (HTTP ' + r.status + ')'), { status: r.status });
      return r.json();
    }).then(pd => {
      proofData = pd;
      showRegistration(null);
      document.getElementById('pbox').style.display = 'block';
      document.getElementById('pval').textContent = 'Proof ID: ' + proofId + ' — Connect wallet to register';
      document.querySelectorAll('.tab')[0].click();
      setTimeout(() => connectWallet(), 600);
    }).catch(e => {
      console.error(e);
      document.getElementById('pbox').style.display = 'block';
      document.getElementById('pval').textContent = 'Proof ID: ' + proofId +
        (e.status === 404 ? ' — not found or expired, please start the registration again' : ' — could not be loaded, please reload the page');
    });
  } else if (proof) {
    if (proof.length > 10000) {
      console.warn('Proof param too large');
      return;
    }
    try {
      proofData = JSON.parse(decodeURIComponent(proof));
      showRegistration(null);
      document.getElementById('pbox').style.display = 'block';
      document.getElementById('pval').textContent = 'Proof received — Connect wallet to register';
      document.querySelectorAll('.tab')[0].click();
      setTimeout(() => connectWallet(), 600);
    } catch (e) {}
  }
}

async function connectWallet() {
  if (!window.ethereum) {
    const _isMobW = /iPhone|iPad|iPod|Android/i.test(navigator.userAgent);
    if (_isMobW) { const _dl = 'https://metamask.app.link/dapp/' + window.location.host; addLog('🦊 Mobile: <a href="' + _dl + '" style="color:var(--gold)">In MetaMask App öffnen</a>', 'warn', true); } else { addLog('🦊 MetaMask not found — <a href="https://metamask.io/download/" target="_blank" style="color:var(--gold)">install MetaMask</a>', 'warn', true); }
    return;
  }
  try {
    await addToMetaMask();
    const accounts = await window.ethereum.request({ method: 'eth_requestAccounts' });
    waddr = accounts[0];
    swapWaddr = waddr;
    localStorage.setItem('aeq_wallet', waddr);
    document.getElementById('wbox').style.display = 'block';
    document.getElementById('wadr').textContent = waddr;
    const btn = document.getElementById('btn-conn');
    btn.textContent = waddr.slice(0, 10) + '...' + waddr.slice(-4);
    btn.style.background = 'var(--green)';
    btn.style.color = '#050A14';
    const dBtn = document.getElementById('btn-disconnect');
    if (dBtn) dBtn.style.display = 'block';
    const wcBtn = document.getElementById('btn-wc');
    if (wcBtn) wcBtn.style.display = 'none';
    // Sync swap tab wallet display
    const swapBox = document.getElementById('swap-wbox');
    const swapAdr = document.getElementById('swap-wadr');
    const swapBtn = document.getElementById('swap-btn-conn');
    const swapDBtn = document.getElementById('swap-btn-disconnect');
    const swapWcBtn = document.getElementById('swap-btn-wc');
    if (swapBox) swapBox.style.display = 'block';
    if (swapAdr) swapAdr.textContent = waddr;
    if (swapBtn) { swapBtn.textContent = waddr.slice(0, 10) + '...' + waddr.slice(-4); swapBtn.style.background = 'var(--green)'; swapBtn.style.color = '#050A14'; }
    if (swapDBtn) swapDBtn.style.display = 'block';
    if (swapWcBtn) swapWcBtn.style.display = 'none';
    refreshSwapBalances();
    loadLPPosition();
    try {
      const bd = await kontostandHolen(accounts[0]);
      if (waddr !== accounts[0]) return; // inzwischen gewechselt
      showRegistration(bd);
      if (bd.is_human) addLog('Already registered! Balance: ' + sanitize(String(bd.balance || 0)) + ' AEQ', 'ok');
    } catch (e) {
      if (waddr === accounts[0]) showRegistration(null);
    }
  } catch (e) {
    addLog('Connection failed: ' + sanitize(e.message), 'err');
  }
}

function copyAddr(id, btn) {
  const addr = document.getElementById(id).textContent;
  if (!addr || addr === '—') return;
  navigator.clipboard.writeText(addr).then(() => {
    const orig = btn.textContent;
    btn.textContent = '✓ Copied';
    setTimeout(() => { btn.textContent = orig; }, 1500);
  });
}

function addLog(msg, type, allowHTML) {
  const el = document.getElementById('rlog');
  if (!el) return;
  const row = document.createElement('div');
  const span = document.createElement('span');
  span.className = (type || 'info');
  if (allowHTML) {
    // only for explicit HTML content (e.g. MetaMask deep-links) — never pass server messages here
    span.innerHTML = msg;
  } else {
    span.textContent = msg; // default: treat as plain text
  }
  row.appendChild(span);
  el.appendChild(row);
  el.scrollTop = el.scrollHeight;
}

// Logs to both tabs' log boxes — connectWalletConnect() below can be
// triggered from either the Register or the Swap page, and whichever one
// isn't currently active still has its log box in the DOM (SPA tabs are
// hidden, not removed), just not visible to the user right now.
function walletLog(msg, type, allowHTML) {
  addLog(msg, type, allowHTML);
  swapLog(msg, type, allowHTML);
}

// Lazily creates (once) and returns the WalletConnect EthereumProvider —
// same EIP-1193 request()/on() surface as window.ethereum, so the existing
// personal_sign call sites just need a provider reference, not a rewrite.
// optionalChains (not chains) is used for the Aequitas chain id: making it
// a hard-required namespace would make many general-purpose mobile wallets
// reject the pairing outright since they don't pre-recognize the Aequitas
// chain. Both chain IDs of the network (1926 before, 19260930 from the
// switch on) are offered; which one is signed for is decided per request by
// the ID the node reports (CHAIN-ID block).
async function getWalletConnectProvider() {
  if (wcProvider) return wcProvider;
  if (!window.WalletConnectEthereumProvider) {
    throw new Error('WalletConnect script failed to load — check your connection and reload the page.');
  }
  wcProvider = await window.WalletConnectEthereumProvider.init({
    projectId: WC_PROJECT_ID,
    optionalChains: AEQ_CHAIN_IDS.slice(),
    // FIX (audit 2026-08-16): same fix as addToMetaMask above — see its
    // comment. window.location.origin is the node this page is actually
    // talking to, which is what WalletConnect should read chain state from
    // too.
    rpcMap: { 1926: window.location.origin + '/rpc', 19260930: window.location.origin + '/rpc' },
    showQrModal: true,
    metadata: {
      name: 'Aequitas',
      description: 'Proof of Humanity Chain',
      url: window.location.origin,
      icons: []
    }
  });
  wcProvider.on('accountsChanged', handleAccountsChanged);
  wcProvider.on('chainChanged', function() { window.location.reload(); });
  wcProvider.on('disconnect', function() { disconnectWallet(); });
  return wcProvider;
}

// WalletConnect counterpart to connectWallet()/connectSwapWallet(): shown on
// both the Register and Swap pages as an alternative to the MetaMask
// extension (mobile wallets, hardware wallets via a companion app, etc).
// Unlike those two, this single handler always syncs both tabs' UI and swap
// state, since either button can be the very first thing the user clicks.
async function connectWalletConnect() {
  try {
    const provider = await getWalletConnectProvider();
    const accounts = await provider.enable();
    if (!accounts || !accounts[0]) throw new Error('No account returned by wallet');
    waddr = accounts[0];
    swapWaddr = waddr;
    localStorage.setItem('aeq_wallet', waddr);
    localStorage.setItem('aeq_wallet_provider', 'walletconnect');

    document.getElementById('wbox').style.display = 'block';
    document.getElementById('wadr').textContent = waddr;
    const btn = document.getElementById('btn-conn');
    btn.textContent = waddr.slice(0, 10) + '...' + waddr.slice(-4);
    btn.style.background = 'var(--green)';
    btn.style.color = '#050A14';
    const dBtn = document.getElementById('btn-disconnect');
    if (dBtn) dBtn.style.display = 'block';
    const wcBtn = document.getElementById('btn-wc');
    if (wcBtn) wcBtn.style.display = 'none';

    const swapBox = document.getElementById('swap-wbox');
    const swapAdr = document.getElementById('swap-wadr');
    const swapBtn = document.getElementById('swap-btn-conn');
    const swapDBtn = document.getElementById('swap-btn-disconnect');
    const swapWcBtn = document.getElementById('swap-btn-wc');
    if (swapBox) swapBox.style.display = 'block';
    if (swapAdr) swapAdr.textContent = waddr;
    if (swapBtn) { swapBtn.textContent = waddr.slice(0, 10) + '...' + waddr.slice(-4); swapBtn.style.background = 'var(--green)'; swapBtn.style.color = '#050A14'; }
    if (swapDBtn) swapDBtn.style.display = 'block';
    if (swapWcBtn) swapWcBtn.style.display = 'none';

    await refreshSwapBalances();
    await loadLPPosition();
    try {
      const bd = await kontostandHolen(accounts[0]);
      if (waddr !== accounts[0]) throw new Error('inzwischen gewechselt');
      showRegistration(bd);
      if (bd.is_human) {
        walletLog('Already registered! Balance: ' + sanitize(String(bd.balance || 0)) + ' AEQ', 'ok');
        loadGuardianStatus();
      }
    } catch (e) {
      if (waddr === accounts[0]) showRegistration(null);
    }
    document.getElementById('swap-btn-go').disabled = false;
    document.getElementById('swap-btn-faucet').disabled = false;
    document.getElementById('swap-btn-addliq').disabled = false;
    setSwapDirection('aeq_to_tusd');
  } catch (e) {
    // Closing the QR modal, or clicking Connect a second time while a pairing
    // is still pending, makes the library reject the FIRST (now-aborted)
    // promise with "Connection request reset"/"Proposal expired"/a user-
    // rejection — none of these are real failures the user needs a red error
    // for; they just cancelled or restarted. Show those as a neutral hint and
    // drop the stale provider so the next click starts a clean pairing,
    // instead of the alarming "connection failed" the raw message produced.
    const msg = (e && e.message ? e.message : String(e)) || '';
    const benign = /reset|expired|rejected|closed|cancell?ed|user (?:denied|declined)|modal/i.test(msg);
    if (benign) {
      wcProvider = null; // force a fresh EthereumProvider.init() on retry
      walletLog('WalletConnect cancelled — tap CONNECT WALLETCONNECT again to retry.', 'info');
    } else {
      walletLog('WalletConnect connection failed: ' + sanitize(msg || 'unknown error'), 'err');
    }
  }
}

// V8-REGISTER-BEGIN -- Registrierung fuer den Registervertrag V8 (EIP-712).
// Gleiche Regeln wie die App (Aequitas-App src/domain/registerV8.ts) und
// der Knoten (vertrag_v8.go, pruefeRegistrierungV8): Domaene aus festen
// Werten + salt = keccak256(netz_kennung), Nonce 0, Frist 30 min (Knoten:
// hoechstens 1 Tag). Getestet in test/Explorer_registerV8.ts gegen den
// gemeinsamen Pruefvektor.
const V8_FRIST_S = 30 * 60;
const V8_FELD = 21888242871839275222246405745257275088548364400416034343698204186575808495617n;
const V8_HALBES_N = 0x7fffffffffffffffffffffffffffffff5d576e7357a4501ddfe92f46681b20a0n;
const V8_TYPES = {
  Register: [
    { name: 'human', type: 'address' },
    { name: 'commitment', type: 'uint256' },
    { name: 'nullifier', type: 'uint256' },
    { name: 'nonce', type: 'uint256' },
    { name: 'deadline', type: 'uint256' },
  ],
};

// "v7"/"v8" aus /api/status; fehlt das Feld: aelterer Knoten = v7. Alles
// andere: null (nicht unterschreiben).
function v8RegisterVertrag(status) {
  if (!status || typeof status !== 'object') return null;
  const v = status.register_vertrag;
  if (v === undefined || v === null) return 'v7';
  return v === 'v7' || v === 'v8' ? v : null;
}

function v8Feldwert(name, s) {
  if (typeof s !== 'string' || !/^[0-9]{1,80}$/.test(s)) throw new Error(name + ': not a decimal field element');
  const x = BigInt(s);
  if (x <= 0n || x >= V8_FELD) throw new Error(name + ': outside the field');
  return x;
}

// chainId: die ID, die der Knoten jetzt meldet (aeqChainId), nur 1926 oder
// 19260930. Die 1926 in der Netzkennung ist EINGEFROREN und bleibt.
function v8TypedData(kennung, human, pubSignals, deadline, chainId) {
  if (typeof kennung !== 'string' || !/^aequitas-1926-\d{1,12}$/.test(kennung)) throw new Error('network id missing or invalid');
  if (!AEQ_CHAIN_IDS.includes(chainId)) throw new Error('chain id not in the Aequitas network');
  if (!ethers.isAddress(human)) throw new Error('wallet invalid');
  if (!Array.isArray(pubSignals) || pubSignals.length < 2) throw new Error('public signals missing');
  if (!Number.isSafeInteger(deadline) || deadline <= 0) throw new Error('deadline invalid');
  return {
    domain: {
      name: 'Aequitas',
      version: '8',
      chainId,
      verifyingContract: V7_CONTRACT, // V8 liegt an der V7-Adresse
      salt: ethers.keccak256(ethers.toUtf8Bytes(kennung)),
    },
    types: V8_TYPES,
    message: {
      human: ethers.getAddress(human),
      commitment: v8Feldwert('commitment', pubSignals[0]),
      nullifier: v8Feldwert('nullifier', pubSignals[1]),
      nonce: 0n,
      deadline: BigInt(deadline),
    },
  };
}

// Eine Wallet kann v als 0/1 liefern -> 27/28. Hohes s, falsche Laenge oder
// ein anderer Unterzeichner schliessen ab: dieselbe Pruefung wie am Knoten.
function v8Signatur(td, roh) {
  if (typeof roh !== 'string' || !/^0x[0-9a-fA-F]{130}$/.test(roh)) throw new Error('signature must be 65 bytes');
  const b = ethers.getBytes(roh);
  if (b[64] === 0 || b[64] === 1) b[64] += 27;
  if (b[64] !== 27 && b[64] !== 28) throw new Error('signature: invalid v');
  const r = BigInt(ethers.hexlify(b.slice(0, 32)));
  const s = BigInt(ethers.hexlify(b.slice(32, 64)));
  if (r === 0n || s === 0n || s > V8_HALBES_N) throw new Error('signature: invalid r/s or high s');
  const sig = ethers.hexlify(b);
  const digest = ethers.TypedDataEncoder.hash(td.domain, td.types, td.message);
  if (ethers.recoverAddress(digest, sig) !== td.message.human) throw new Error('signature is not from this wallet');
  return sig;
}

async function v8Unterschreiben(provider, kennung, human, pubSignals, deadline, chainId) {
  const td = v8TypedData(kennung, human, pubSignals, deadline, chainId);
  const payload = ethers.TypedDataEncoder.getPayload(td.domain, td.types, td.message);
  const roh = await provider.request({ method: 'eth_signTypedData_v4', params: [human, JSON.stringify(payload)] });
  return v8Signatur(td, roh);
}
// V8-REGISTER-END

async function doRegister() {
  if (!waddr || !proofData) return;
  try {
    addLog('Preparing signature...', 'info');
    document.getElementById('btn-reg').disabled = true;

    // commitment is pubSignals[0] — must match exactly what the contract reads
    const commitment = proofData.pubSignals[0];

    // Nullifier must be the ZK-circuit-derived value (pubSignals[1] from the
    // v2 circuit) — it is the only value cryptographically attested by the
    // proof. The chain contract (v7.6+) hard-rejects any registration whose
    // nullifier isn't this ZK-bound value, so a client-side SHA256-derived
    // "v1" fallback would always fail server-side anyway; it used to exist
    // here and silently waste a MetaMask signature round-trip before failing.
    if (!proofData.zkNullifier) {
      addLog('Error: proof server did not return a ZK-bound nullifier (circuit v3 is required) — try generating the proof again', 'err');
      document.getElementById('btn-reg').disabled = false;
      return;
    }
    // FIX (fresh Monster Audit 2026-07-12, P1-5): register.go hard-requires
    // circuitVersion === 3 (v7.6+, ZK-bound nullifier only). This used to
    // fall back to `proofData.circuitVersion || 2` when the field was
    // missing/falsy and send that — 2 is not 3, so the backend would always
    // reject it anyway, just later and less clearly (after the MetaMask
    // signature round-trip below) than catching it here alongside the
    // zkNullifier check above.
    if (proofData.circuitVersion !== 3) {
      addLog('Error: proof server returned circuit v' + (proofData.circuitVersion ?? 'unknown') + ', but v3 is required — try generating the proof again', 'err');
      document.getElementById('btn-reg').disabled = false;
      return;
    }
    const zkN = BigInt(proofData.zkNullifier);
    const nullifier = zkN.toString(16).padStart(64, '0');
    addLog('Using ZK-bound nullifier (circuit v3)', 'info');

    // Welche Unterschrift verlangt dieser Knoten? Fail-closed: unbekannt
    // oder V8 ohne Netzkennung -> nicht unterschreiben.
    const st = await (await fetch('/api/status')).json();
    const vertrag = v8RegisterVertrag(st);
    if (!vertrag) {
      addLog('Error: this node expects an unknown registration format — reload the page', 'err');
      document.getElementById('btn-reg').disabled = false;
      return;
    }

    // Chain-ID live vom Knoten, direkt vor der Unterschrift (CHAIN-ID-Block).
    let chainId;
    try {
      chainId = await aeqChainId();
    } catch (e) {
      addLog('Error: ' + e.message, 'err');
      document.getElementById('btn-reg').disabled = false;
      return;
    }
    // MetaMask unterschreibt EIP-712 nur fuer ihr aktives Netz.
    if (activeProvider() === window.ethereum && window.ethereum) {
      const ist = await window.ethereum.request({ method: 'eth_chainId' });
      if (String(ist).toLowerCase() !== aeqChainHex(chainId)) await addToMetaMask(chainId);
    }

    let signature;
    let deadline;
    if (vertrag === 'v8') {
      // V8 nimmt den Nullifier nur aus pubSignals[1].
      if (!proofData.pubSignals[1] || BigInt(proofData.pubSignals[1]) !== zkN) {
        addLog('Error: the proof\'s nullifier does not match its public signals — generate the proof again', 'err');
        document.getElementById('btn-reg').disabled = false;
        return;
      }
      deadline = Math.floor(Date.now() / 1000) + V8_FRIST_S;
      addLog('Please sign the registration in your wallet (EIP-712, valid 30 min, no gas, no cost)...', 'info');
      signature = await v8Unterschreiben(activeProvider(), st.netz_kennung, waddr, proofData.pubSignals, deadline, chainId);
    } else {
      // Build the EXACT same hash the contract computes:
      // keccak256(abi.encodePacked(block.chainid, address(this), "register", commitment, nullifier))
      // block.chainid = die ID, die jetzt gilt (register.go, chainIDFuer(nowUnix())).
      const messageHash = ethers.solidityPackedKeccak256(
        ['uint256', 'address', 'string', 'uint256', 'bytes32'],
        [chainId, V7_CONTRACT, 'register', commitment, '0x' + nullifier]
      );

      addLog('Please sign the message in your wallet to prove this wallet is yours (no gas, no cost)...', 'info');
      // personal_sign automatically adds the "\x19Ethereum Signed Message:\n32" prefix
      signature = await activeProvider().request({
        method: 'personal_sign',
        params: [messageHash, waddr]
      });
    }

    addLog('Registering on Aequitas ' + vertrag.toUpperCase() + '...', 'info');
    const r = await fetch('/api/register', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        wallet: waddr,
        pA: proofData.pA, pB: proofData.pB, pC: proofData.pC, pubSignals: proofData.pubSignals,
        signature: signature,
        bioHash: '',
        bioHashKey: proofData.bioHashKey || '',
        nullifier: nullifier,
        circuitVersion: proofData.circuitVersion,
        zkNullifier: proofData.zkNullifier || null,
        ...(deadline !== undefined ? { deadline: deadline } : {})
      })
    });
    const d = await r.json();
    if (!d.success) { addLog('Error: ' + sanitize(d.message || ''), 'err'); document.getElementById('btn-reg').disabled = false; return; }
    addLog('Registered! ' + sanitize(d.message || ''), 'ok');
    loadGuardianStatus();
    setTimeout(() => { window.location.href = '/registered?wallet=' + waddr; }, 1500);
  } catch (e) { addLog('Error: ' + sanitize(e.message), 'err'); document.getElementById('btn-reg').disabled = false; }
}

// FIX (P2, beta-launch audit 2026-07-05): this handler used to update only
// waddr and the Register tab. swapWaddr (the address every swap/
// liquidity/faucet action in the Exchange tab actually signs and submits
// with — see signMessage()) was never reassigned, so switching the active
// account directly in MetaMask's own UI left the two tabs pointing at two
// different wallets with no visible indication anything had changed. It
// also silently did nothing when every account was disconnected (a === []),
// leaving stale "connected" UI displayed indefinitely. Now mirrors the same
// dual-tab sync connectWallet()/connectSwapWallet() already do, and fully
// resets via disconnectWallet() when nothing is connected anymore.
// Named (not inline) so both window.ethereum and the WalletConnect provider
// (see getWalletConnectProvider()) can register the same handler.
function handleAccountsChanged(a) {
  const newAddr = a[0] || '';
  if (!newAddr) { disconnectWallet(); return; }
  waddr = newAddr;
  swapWaddr = newAddr;
  localStorage.setItem('aeq_wallet', newAddr);

  document.getElementById('wbox').style.display = 'block';
  document.getElementById('wadr').textContent = waddr;
  const btn = document.getElementById('btn-conn');
  btn.textContent = waddr.slice(0, 10) + '...' + waddr.slice(-4);
  btn.style.background = 'var(--green)';
  btn.style.color = '#050A14';
  const dBtn = document.getElementById('btn-disconnect');
  if (dBtn) dBtn.style.display = 'block';
  const wcBtn = document.getElementById('btn-wc');
  if (wcBtn) wcBtn.style.display = 'none';

  const swapBox = document.getElementById('swap-wbox');
  const swapAdr = document.getElementById('swap-wadr');
  const swapBtn = document.getElementById('swap-btn-conn');
  const swapDBtn = document.getElementById('swap-btn-disconnect');
  const swapWcBtn = document.getElementById('swap-btn-wc');
  if (swapBox) swapBox.style.display = 'block';
  if (swapAdr) swapAdr.textContent = swapWaddr;
  if (swapBtn) { swapBtn.textContent = swapWaddr.slice(0, 10) + '...' + swapWaddr.slice(-4); swapBtn.style.background = 'var(--green)'; swapBtn.style.color = '#050A14'; }
  if (swapDBtn) swapDBtn.style.display = 'block';
  if (swapWcBtn) swapWcBtn.style.display = 'none';
  if (typeof refreshSwapBalances === 'function') refreshSwapBalances().catch(function() {});
  if (typeof loadLPPosition === 'function') loadLPPosition().catch(function() {});

  kontostandHolen(newAddr).then(function(bd) {
    if (waddr !== newAddr) return; // inzwischen gewechselt
    showRegistration(bd);
    if (bd.is_human) {
      addLog('Already registered! Balance: ' + sanitize(String(bd.balance || 0)) + ' AEQ', 'ok');
      loadGuardianStatus();
    }
  }).catch(function() { if (waddr === newAddr) showRegistration(null); });
}
window.ethereum && window.ethereum.on('accountsChanged', handleAccountsChanged);

// FIX (P2, beta-launch audit 2026-07-05): no chainChanged listener existed
// at all — a user connected while MetaMask was on any other network saw
// every part of the UI behave as if connected normally (no warning, no
// forced switch), then hit confusing failures deep into a registration or
// swap flow instead of a clear, immediate explanation. Reloading on
// chainChanged is MetaMask's own documented recommendation: it guarantees
// every piece of page state (wallet address, balances, chain-dependent
// constants) is re-derived fresh against whatever network is now active,
// rather than trying to patch each of them in place.
window.ethereum && window.ethereum.on('chainChanged', function() {
  window.location.reload();
});

function disconnectWallet() {
  const wasWalletConnect = localStorage.getItem('aeq_wallet_provider') === 'walletconnect';
  waddr = '';
  swapWaddr = '';
  forgetPreviousWallet('');
  localStorage.removeItem('aeq_wallet');
  localStorage.removeItem('aeq_wallet_provider');
  // Reset register tab
  const wbox = document.getElementById('wbox');
  const wadr = document.getElementById('wadr');
  const bConn = document.getElementById('btn-conn');
  const bDisc = document.getElementById('btn-disconnect');
  const bWc = document.getElementById('btn-wc');
  if (wbox) wbox.style.display = 'none';
  if (wadr) wadr.textContent = '—';
  if (bConn) { bConn.textContent = '🦊 CONNECT METAMASK'; bConn.style.background = ''; bConn.style.color = ''; }
  if (bDisc) bDisc.style.display = 'none';
  if (bWc) bWc.style.display = '';
  // Reset swap tab
  const swapBox = document.getElementById('swap-wbox');
  const swapAdr = document.getElementById('swap-wadr');
  const swapConn = document.getElementById('swap-btn-conn');
  const swapDisc = document.getElementById('swap-btn-disconnect');
  const swapGo = document.getElementById('swap-btn-go');
  const swapWc = document.getElementById('swap-btn-wc');
  if (swapBox) swapBox.style.display = 'none';
  if (swapAdr) swapAdr.textContent = '—';
  if (swapConn) { swapConn.textContent = '🦊 CONNECT METAMASK'; swapConn.style.background = ''; swapConn.style.color = ''; }
  if (swapDisc) swapDisc.style.display = 'none';
  if (swapGo) swapGo.disabled = true;
  if (swapWc) swapWc.style.display = '';
  if (wasWalletConnect && wcProvider) {
    wcProvider.disconnect().catch(function() {});
    wcProvider = null;
  }
  addLog(wasWalletConnect ? '✓ Wallet disconnected.' : '✓ Wallet disconnected locally. To fully revoke, open MetaMask → Connected Sites.', 'info');
}

// Shared by both restore paths below (MetaMask's silent eth_accounts check
// and WalletConnect's persisted-session check) — applies an already-known,
// already-authorized address to both tabs' UI without prompting the user.
async function applyRestoredWallet(addr) {
  waddr = addr;
  swapWaddr = addr;
  // Restore register tab UI
  const wbox = document.getElementById('wbox');
  const wadr = document.getElementById('wadr');
  const bConn = document.getElementById('btn-conn');
  const bDisc = document.getElementById('btn-disconnect');
  if (wbox) wbox.style.display = 'block';
  if (wadr) { wadr.textContent = addr; wadr.title = addr; }
  if (bConn) { bConn.textContent = addr.slice(0,10)+'...'+addr.slice(-4); bConn.style.background='var(--green)'; bConn.style.color='#050A14'; }
  if (bDisc) bDisc.style.display = 'block';
  // Restore swap tab UI
  const swapBox = document.getElementById('swap-wbox');
  const swapAdr = document.getElementById('swap-wadr');
  const swapConn = document.getElementById('swap-btn-conn');
  const swapDBtn = document.getElementById('swap-btn-disconnect');
  if (swapBox) swapBox.style.display = 'block';
  if (swapAdr) { swapAdr.textContent = addr; swapAdr.title = addr; }
  if (swapConn) { swapConn.textContent = addr.slice(0,10)+'...'+addr.slice(-4); swapConn.style.background='var(--green)'; swapConn.style.color='#050A14'; }
  if (swapDBtn) swapDBtn.style.display = 'block';
  const goBtn = document.getElementById('swap-btn-go');
  const faucetBtn = document.getElementById('swap-btn-faucet');
  const addliqBtn = document.getElementById('swap-btn-addliq');
  if (goBtn) goBtn.disabled = false;
  if (faucetBtn) faucetBtn.disabled = false;
  if (addliqBtn) addliqBtn.disabled = false;
  setSwapDirection('aeq_to_tusd');
  refreshSwapBalances();
  loadLPPosition();
  // Check registration status silently — no popup
  try {
    const bd = await kontostandHolen(addr);
    if (waddr !== addr) return; // inzwischen gewechselt
    showRegistration(bd);
    if (bd.is_human) {
      addLog('✓ Wallet restored. Balance: ' + (bd.balance || 0).toFixed(4) + ' AEQ · Already registered.', 'ok');
      loadGuardianStatus();
    }
  } catch(_) {}
}

async function restoreWalletFromStorage() {
  const saved = localStorage.getItem('aeq_wallet');
  if (!saved) return;
  if (localStorage.getItem('aeq_wallet_provider') === 'walletconnect') {
    try {
      const provider = await getWalletConnectProvider();
      const restored = provider.session && provider.accounts && provider.accounts[0];
      if (restored && provider.accounts[0].toLowerCase() === saved.toLowerCase()) {
        await applyRestoredWallet(provider.accounts[0]);
        const wcBtn = document.getElementById('btn-wc');
        if (wcBtn) wcBtn.style.display = 'none';
        const swapWcBtn = document.getElementById('swap-btn-wc');
        if (swapWcBtn) swapWcBtn.style.display = 'none';
      } else {
        localStorage.removeItem('aeq_wallet');
        localStorage.removeItem('aeq_wallet_provider');
      }
    } catch (e) {}
    return;
  }
  if (!window.ethereum) return;
  try {
    const accounts = await window.ethereum.request({ method: 'eth_accounts' });
    if (accounts && accounts[0] && accounts[0].toLowerCase() === saved.toLowerCase()) {
      await applyRestoredWallet(accounts[0]);
    } else {
      localStorage.removeItem('aeq_wallet');
    }
  } catch(e) {}
}

// Dezentrales Quantengeld (quanten_geld.go): Stand aus /api/quanten/stand.
// Nur Zahlen und die Topf-Adresse werden eingesetzt (textContent, nie HTML).
// Letzte Antwort von /api/quanten/stand: setLang() zeichnet damit neu, sonst
// bliebe der Status in der Sprache, die beim ersten Laden galt (vor dem
// gespeicherten Sprachwechsel war das immer Englisch).
let qgLetzter = null;
async function loadQuantengeld() {
  try {
    const q = await aeqHoleJson('/api/quanten/stand');
    if (!q || typeof q !== 'object') return;
    qgLetzter = q;
    zeigeQuantengeld();
  } catch (e) {}
}
function zeigeQuantengeld() {
  const q = qgLetzter;
  if (!q) return;
  const t = (T[curLang] || T.en);
  const tx = function (k) { return t[k] || T.en[k]; };
  const keineSaetze = Array.isArray(q.saetze) && q.saetze.length === 0;
  const st = document.getElementById('qg-status');
  if (st) {
    st.textContent = '';
    const zeile = document.createElement('div');
    if (q.aktiv) {
      zeile.textContent = '● ' + tx('x-qg-aktiv');
      st.className = 'qg-wert qg-an';
    } else if (typeof q.ab === 'number') {
      const d = new Date(q.ab * 1000);
      zeile.textContent = tx('x-qg-ab') + ' ' + d.toLocaleString(curLang, {dateStyle: 'medium', timeStyle: 'short'});
      st.className = 'qg-wert qg-bald';
    }
    st.appendChild(zeile);
    if (keineSaetze) {
      const w = document.createElement('div');
      w.className = 'qg-wartet';
      w.textContent = tx('x-qg-wartet');
      st.appendChild(w);
    }
  }
  const s = document.getElementById('qg-saetze');
  if (s && Array.isArray(q.saetze)) s.textContent = q.saetze.length ? q.saetze.map(function (x) { return String(x.name) + ' (≈2^' + Number(x.ordnung_bits) + ')'; }).join(', ') : '0';
  const n = document.getElementById('qg-noten');
  if (n && typeof q.noten === 'number') n.textContent = fmt(q.noten);
  const g = document.getElementById('qg-gedeckt');
  if (g && typeof q.gedeckt_aeq === 'number') g.textContent = fmt(q.gedeckt_aeq) + ' AEQ';
  const tp = document.getElementById('qg-topf');
  if (tp && typeof q.topf === 'string' && /^0x[0-9a-f]{40}$/.test(q.topf)) tp.textContent = q.topf;
}

// Block-Details direkt unter <body>: im Explorer-Reiter (position:relative;
// z-index:1, eine eigene Ebene) lag das Overlay trotz z-index:1000 UNTER der
// Kopfzeile -- auf dem Handy war "Close" verdeckt und nicht erreichbar.
(function () {
  const ov = document.getElementById('block-detail-overlay');
  if (ov && ov.parentElement !== document.body) document.body.appendChild(ov);
})();

checkProofParams();
loadQuantengeld();
restoreWalletFromStorage();
loadValidatorLabels();
loadStatus();
loadHealth();
loadBlocks();
loadHumans();
loadTopology();
// FIX (Monster Audit 2026-07-12, P3): these 7 intervals used to poll
// unconditionally, including in background/minimized tabs — a dashboard
// left open overnight in an unfocused tab was hitting the server exactly
// as hard as one someone was actively watching. pollWhenVisible() skips
// the fetch entirely while the tab is hidden (Page Visibility API); the
// visibilitychange listener below does one immediate refresh of
// everything on return so data isn't stale for up to a full interval
// period after re-focusing.
function pollWhenVisible(fn) {
  return function() { if (!document.hidden) fn(); };
}
// FIX (fresh Monster Audit 2026-07-12, P2): loadHumans (tab-explorer's
// h-count/humans-list) and loadTopology (tab-network) were polling every
// 10s/60s even while some OTHER tab was active — pollWhenVisible only
// covers the whole-browser-tab-hidden case, not "this in-page tab isn't
// the one showing this data." The default landing tab is tab-register,
// which shows neither, so a visitor who never clicks Explorer/Network
// still generated the full steady-state polling load for both. Only
// gating the RECURRING poll here, not the one-shot calls a few lines up —
// those still fire unconditionally on page load so every tab's data is
// already populated (not blank) the moment someone switches to it.
function pollWhenTabActive(tabContentId, fn) {
  return function() {
    if (!document.hidden && document.getElementById(tabContentId).classList.contains('active')) fn();
  };
}
setInterval(pollWhenVisible(loadStatus), 6000);
setInterval(pollWhenVisible(loadQuantengeld), 30000);
setInterval(pollWhenVisible(loadHealth), 30000);
setInterval(pollWhenVisible(loadBlocks), 6000);
setInterval(pollWhenTabActive('tab-explorer', loadHumans), 10000);
setInterval(pollWhenVisible(loadValidatorLabels), 60000);
setInterval(pollWhenVisible(loadPoolStatus), 8000);
setInterval(pollWhenTabActive('tab-network', loadTopology), 60000);
document.addEventListener('visibilitychange', function() {
  if (!document.hidden) {
    loadStatus(); loadHealth(); loadBlocks(); loadHumans();
    loadValidatorLabels(); loadPoolStatus(); loadTopology();
  }
});

// Live push (scaling roadmap 2026-07-21): /api/events (SSE) wakes these same
// refreshers the instant a new block lands, instead of waiting for the next
// setInterval tick above — real block-to-screen latency drops from "up to
// 6s" to "as fast as the network round trip". Deliberately NOT a replacement
// for the polling above, which stays exactly as-is: EventSource reconnects
// on its own after a drop, but if it's ever unavailable (proxy strips SSE,
// older browser, transient failure) the existing interval polling still
// covers everything on its own, unaffected — this is a latency improvement
// layered on top of an already-correct fallback, not a new single point of
// failure.
(function() {
  if (typeof EventSource === 'undefined') return;
  let es = null;
  let reconnectDelay = 2000;
  function connect() {
    try { es = new EventSource('/api/events'); } catch (e) { return; }
    es.addEventListener('block', function() {
      if (document.hidden) return; // hidden-tab refreshers already skip via pollWhenVisible; skip the SSE-triggered call too
      reconnectDelay = 2000; // a working message resets backoff
      loadStatus(); loadBlocks();
      if (document.getElementById('tab-explorer').classList.contains('active')) loadHumans();
      loadPoolStatus();
    });
    es.onerror = function() {
      // EventSource retries on its own for ordinary drops; only tear down
      // and back off manually if the browser gave up (readyState CLOSED),
      // e.g. after repeated failures or a server that doesn't support SSE.
      if (es.readyState === EventSource.CLOSED) {
        es.close();
        setTimeout(connect, reconnectDelay);
        reconnectDelay = Math.min(reconnectDelay * 2, 30000);
      }
    };
  }
  connect();
})();

// Observe each canvas individually so charts redraw when they become visible.
// We observe the canvas containers, not document.body (which fires on every
// DOM change and would cause constant redraws killing performance).
(function() {
  if (typeof ResizeObserver === 'undefined') return;
  function observeCanvas(canvasId, drawFn) {
    var canvas = document.getElementById(canvasId);
    if (!canvas) return;
    var ro = new ResizeObserver(function(entries) {
      for (var e of entries) {
        if (e.contentRect.width > 0) drawFn();
      }
    });
    ro.observe(canvas);
  }
  observeCanvas('gini-history-chart', drawGiniHistoryChart);
  observeCanvas('lorenz-chart', drawLorenzCurve);
  observeCanvas('price-chart', drawPriceChart);
})();

async function registerValidatorKey() {
  var statusEl = document.getElementById('vk-status');
  var signingAddr = document.getElementById('vk-signing-addr').value.trim().toLowerCase();
  if (!signingAddr.startsWith('0x') || signingAddr.length !== 42) {
    statusEl.textContent = 'Enter a valid signing address (0x... 42 chars)';
    statusEl.style.color = '#f87171'; return;
  }
  if (!window.ethereum) { statusEl.textContent = 'MetaMask not found'; statusEl.style.color = '#f87171'; return; }
  try {
    // Step 1: Connect wallet
    statusEl.textContent = 'Connecting wallet...'; statusEl.style.color = 'var(--gold)';
    var accs = await window.ethereum.request({ method: 'eth_requestAccounts' });
    var humanWallet = accs[0].toLowerCase();

    // Step 2: Fetch signing key challenge from primary node automatically
    // This replaces the manual curl command — the node signs the challenge server-side
    statusEl.textContent = 'Fetching challenge from node...'; statusEl.style.color = 'var(--gold)';
    var challengeResp = await fetch('/api/peers/challenge?signing_address=' + encodeURIComponent(signingAddr));
    var challengeData = await challengeResp.json();
    var signingKeySig = challengeData.signature || challengeData.signed_challenge || '';
    // If the node returned an unsigned challenge (no auto-signing), use empty string
    // — the server will still accept the registration based on human wallet proof alone
    if (!signingKeySig && challengeData.error) {
      // Challenge fetch failed — proceed without signing key proof
      console.warn('[VK] Could not auto-fetch signing key signature:', challengeData.error);
      signingKeySig = '';
    }

    // Step 3: Human wallet signs to prove they own this wallet
    statusEl.textContent = 'Sign with your human wallet in MetaMask...'; statusEl.style.color = 'var(--gold)';
    var humanMsg = 'Aequitas: authorize validator ' + signingAddr; // P1-05: matches peer-registration message
    var humanSig = await window.ethereum.request({ method: 'personal_sign', params: [humanMsg, humanWallet] });

    // Step 4: Submit registration
    statusEl.textContent = 'Registering...'; statusEl.style.color = 'var(--gold)';
    var resp = await fetch('/api/register-validator-key', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        signing_address: signingAddr,
        human_wallet: humanWallet,
        human_signature: humanSig,
        signing_key_signature: signingKeySig
      })
    });
    var data = await resp.json();
    if (data.success) {
      statusEl.textContent = '✓ Validator key registered! Your node will now earn rewards.';
      statusEl.style.color = 'var(--neon)';
    } else {
      statusEl.textContent = '✗ ' + sanitize(data.error || 'Registration failed');
      statusEl.style.color = '#f87171';
    }
  } catch(e) {
    statusEl.textContent = '✗ ' + sanitize(e.message);
    statusEl.style.color = '#f87171';
  }
}

window.addEventListener('resize', () => {
  const gd = document.getElementById('gini-history-chart');
  if (gd && gd._data) drawGiniHistoryChart(gd._data);
  const n = parseInt(document.getElementById('idx-humans2')?.textContent || '0');
  if (n > 0) drawWcapSlideChart(n);
});

