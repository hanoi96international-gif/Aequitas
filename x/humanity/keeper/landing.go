package keeper

const landingQuelle = `<!DOCTYPE html>
<html lang="en">
<head>
<!-- Keine externen Schriften (Audit 2026-10-21): jede Besucher-IP ging an fonts.bunny.net. Inter, wenn installiert, sonst die Systemschrift. -->
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<meta name="google" content="notranslate">
<title>Aequitas — Money, because people exist</title>
<meta name="description" content="Beta: one human, one account, 1,000 AEQ start — every new registration passes a live face check by independent matching services. Live Gini on chain.">
<meta name="theme-color" content="#0B0D14">
<link rel="canonical" href="https://aequitas.digital/">
<link rel="icon" href="/favicon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="/apple-touch-icon.png">
<meta property="og:type" content="website">
<meta property="og:site_name" content="Aequitas">
<meta property="og:url" content="https://aequitas.digital/">
<meta property="og:title" content="Aequitas — money that belongs to every human equally">
<meta property="og:description" content="Beta: one human, one account, 1,000 AEQ start. Live face check at registration. Live on-chain Gini.">
<meta property="og:image" content="https://aequitas.digital/og-image.png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:image:alt" content="Aequitas — money that belongs to every human equally. 1,000 AEQ per verified human, Gini measured on chain, 0.1% protocol fee on transfers.">
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:site" content="@AequitasMoney">
<meta name="twitter:title" content="Aequitas — money that belongs to every human equally">
<meta name="twitter:description" content="Beta: one human, one account, 1,000 AEQ start. Live face check at registration. Live on-chain Gini.">
<meta name="twitter:image" content="https://aequitas.digital/og-image.png">
<style>
*{box-sizing:border-box;margin:0;padding:0;min-width:0}
:root{
  --bg:#0B0D14;--card:#12151F;--card2:#181C28;
  --accent:#5B8CFF;--teal:#5B8CFF;--gold:#F5A524;--green:#3DDC97;
  --text:#E8EAF0;--muted:#9AA3B5;--border:rgba(255,255,255,0.08);--red:#FF6B6B;--warn:#F5A524;
  --radius:16px;--radius-pill:999px;
  --grad:linear-gradient(135deg,#5B8CFF,#3DDC97);
  --shadow:0 8px 32px rgba(0,0,0,.35);
}
html{scroll-behavior:smooth}
section[id]{scroll-margin-top:122px}
body{background:var(--bg);color:var(--text);font-family:Inter,system-ui,-apple-system,sans-serif;line-height:1.55;font-size:17px;overflow-x:hidden;overflow-wrap:break-word}

/* ── NAV ─────────────────────────────────────────────────────── */
nav{position:fixed;top:0;left:0;right:0;z-index:100;background:rgba(11,13,20,0.92);backdrop-filter:blur(14px);border-bottom:1px solid var(--border);display:flex;flex-direction:column}
nav::before{content:'';position:absolute;top:0;left:0;right:0;height:2px;background:var(--grad);opacity:0.85}
.nav-top{padding:0 20px;height:60px;display:flex;align-items:center;justify-content:space-between;gap:10px}
.logo-wrap{display:flex;align-items:center;gap:12px;flex-shrink:0;text-decoration:none;position:relative;z-index:1}
.logo-icon{width:34px;height:34px;border-radius:10px;background:var(--grad);display:flex;align-items:center;justify-content:center;font-size:17px;box-shadow:0 0 20px rgba(91,140,255,0.22)}
.logo-text{font-size:1.06rem;font-weight:900;letter-spacing:3px;background:var(--grad);-webkit-background-clip:text;background-clip:text;-webkit-text-fill-color:transparent}
.logo-sub{font-size:0.69rem;color:var(--muted);letter-spacing:2.5px;text-transform:uppercase}
.lang-sel{background:rgba(255,255,255,0.06);color:var(--muted);border:1px solid rgba(255,255,255,0.1);border-radius:var(--radius-pill);padding:6px 12px;font-family:inherit;font-size:0.79rem;outline:none;cursor:pointer;flex-shrink:0}
.header-right{display:flex;gap:8px;align-items:center;position:relative;z-index:1;min-width:0;overflow-x:auto;-webkit-overflow-scrolling:touch;scrollbar-width:none}
.header-right::-webkit-scrollbar{display:none}
.header-right .badge,.header-right .phase0-badge,.header-right .nav-cta{flex-shrink:0}
.badge{display:flex;align-items:center;gap:5px;padding:5px 11px;border-radius:var(--radius-pill);font-size:0.76rem;letter-spacing:0.5px;font-weight:600}
.badge-live{background:rgba(61,220,151,0.1);border:1px solid rgba(61,220,151,0.3);color:var(--green)}
.badge-health{cursor:help;transition:background 0.3s,border-color 0.3s,color 0.3s}
.badge-health-healthy{background:rgba(61,220,151,0.1);border:1px solid rgba(61,220,151,0.3);color:var(--green)}
.badge-health-unhealthy{background:rgba(255,107,107,0.1);border:1px solid rgba(255,107,107,0.35);color:var(--red);animation:healthPulse 1.6s infinite}
@keyframes healthPulse{0%,100%{opacity:1}50%{opacity:0.55}}
.phase0-badge{display:inline-flex;align-items:center;gap:6px;padding:5px 12px;border-radius:var(--radius-pill);font-size:0.74rem;font-weight:700;letter-spacing:0.3px;background:rgba(245,165,36,0.12);border:1px solid rgba(245,165,36,0.4);color:var(--warn)}
.nav-cta{display:inline-flex;align-items:center;padding:8px 16px;border-radius:var(--radius-pill);background:var(--accent);color:#fff;font-size:0.78rem;font-weight:700;text-decoration:none;transition:opacity 0.2s}
.nav-cta:hover{opacity:0.9}
.tabs{border-top:1px solid var(--border);padding:8px 18px;display:flex;overflow-x:auto;-webkit-overflow-scrolling:touch;scrollbar-width:none;gap:6px}
.tabs::-webkit-scrollbar{display:none}
.tab{padding:10px 16px;font-size:0.81rem;color:var(--muted);text-decoration:none;border-radius:var(--radius-pill);letter-spacing:0.5px;font-weight:600;white-space:nowrap;transition:all 0.2s;flex-shrink:0;border:1px solid transparent}
.tab:hover{color:var(--text);background:rgba(255,255,255,0.04)}
.tab.active{color:#fff;background:var(--grad);box-shadow:0 0 24px rgba(91,140,255,0.2);border-color:transparent}
@media(max-width:700px){
.nav-top{padding:0 12px;height:56px}
.logo-icon{width:30px;height:30px;font-size:15px}
.logo-text{font-size:0.95rem;letter-spacing:2px}
.logo-sub{display:none}
.badge-health{display:none}
.tabs{padding:6px 10px;gap:4px}
.tab{padding:9px 13px}
}

/* ── HERO ────────────────────────────────────────────────────── */
.hero{min-height:0;display:flex;flex-direction:column;align-items:center;justify-content:center;text-align:center;padding:170px 20px 64px;position:relative;overflow:hidden}
.hero::before{content:'';position:absolute;inset:0;background:radial-gradient(ellipse 80% 50% at 50% 0%,rgba(91,140,255,0.14) 0%,transparent 60%),radial-gradient(ellipse 55% 40% at 85% 100%,rgba(61,220,151,0.06) 0%,transparent 60%);pointer-events:none}
.hero-q{display:flex;align-items:center;gap:10px;width:fit-content;max-width:100%;background:linear-gradient(90deg,rgba(91,140,255,0.22),rgba(61,220,151,0.14));border:1.5px solid rgba(91,140,255,0.7);border-radius:var(--radius-pill);padding:10px 18px;margin:-8px 0 22px;color:#fff;font-weight:800;font-size:0.95rem;text-decoration:none;box-shadow:0 0 24px rgba(91,140,255,0.35)}
.hero-q .ico{width:20px;height:20px;flex:none;color:var(--accent)}
.hero-q:hover{transform:translateY(-1px)}
.hero-badge{display:inline-flex;align-items:center;gap:8px;background:rgba(245,165,36,0.12);border:1px solid rgba(245,165,36,0.35);border-radius:var(--radius-pill);padding:7px 16px;font-size:0.75rem;color:var(--warn);font-weight:700;letter-spacing:0.4px;margin-bottom:24px}
.pulse{width:7px;height:7px;border-radius:50%;background:var(--green);animation:pulse 2s infinite}
@keyframes pulse{0%,100%{opacity:1;transform:scale(1)}50%{opacity:0.5;transform:scale(0.85)}}
h1{font-family:Inter,system-ui,sans-serif;font-size:clamp(2.5rem,6vw,3rem);line-height:1.1;font-weight:800;max-width:720px;margin-bottom:18px;letter-spacing:-0.02em}
h1 span{background:var(--grad);-webkit-background-clip:text;-webkit-text-fill-color:transparent}
.hero-sub{font-size:clamp(1rem,2.5vw,1.125rem);color:var(--muted);max-width:540px;margin-bottom:28px;font-weight:400;line-height:1.55}
.hero-btns{display:flex;flex-wrap:wrap;gap:12px;justify-content:center;margin-bottom:28px}
.btn-primary{display:inline-flex;align-items:center;justify-content:center;gap:8px;background:var(--accent);color:#fff;padding:14px 28px;border-radius:var(--radius-pill);font-size:0.95rem;font-weight:700;text-decoration:none;transition:opacity 0.2s,transform 0.15s;letter-spacing:0.2px;box-shadow:var(--shadow)}
.btn-primary:hover{opacity:0.92;transform:translateY(-1px)}
.btn-secondary{display:inline-flex;align-items:center;justify-content:center;gap:8px;background:rgba(255,255,255,0.04);border:1px solid var(--border);color:var(--text);padding:14px 28px;border-radius:var(--radius-pill);font-size:0.95rem;font-weight:600;text-decoration:none;transition:all 0.2s}
.btn-secondary:hover{background:rgba(91,140,255,0.1);border-color:rgba(91,140,255,0.4)}
.hero-pills{display:flex;flex-wrap:wrap;gap:8px;justify-content:center;margin-bottom:8px}
.pill{display:inline-flex;align-items:center;padding:6px 14px;border-radius:var(--radius-pill);font-size:0.75rem;font-weight:600;color:var(--muted);background:rgba(255,255,255,0.04);border:1px solid var(--border)}
.pill strong{color:var(--text);font-weight:700;margin-right:4px}

/* ── STATS BAR ───────────────────────────────────────────────── */
.stats-bar{background:transparent;border:none;padding:20px 20px 8px;display:flex;justify-content:center;gap:12px;flex-wrap:wrap}
.stat-item{text-align:center;padding:18px 16px;border:1px solid var(--border);border-radius:var(--radius);background:var(--card);flex:1;max-width:220px;min-width:140px;box-shadow:var(--shadow)}
.stat-item:last-child{border-right:1px solid var(--border)}
.stat-num{font-size:clamp(1.4rem,3vw,1.85rem);font-weight:800;font-variant-numeric:tabular-nums}
.stat-lbl{font-size:0.7rem;color:var(--muted);text-transform:uppercase;letter-spacing:1px;margin-top:6px;font-weight:600}
@media(max-width:700px){.stats-bar{padding:12px 12px 4px;gap:8px}.stat-item{flex:calc(50% - 8px);max-width:none;min-width:calc(50% - 8px);padding:16px 12px}}
@media(max-width:380px){.stat-item{flex:100%;min-width:100%}}
.stats-live{padding:18px 20px 0;text-align:center;font-size:0.78rem;color:var(--muted)}
.stats-live strong{color:var(--gold);font-weight:700}

/* ── SECTION ─────────────────────────────────────────────────── */
section{padding:72px 20px}
.section-inner{max-width:1100px;margin:0 auto}
.section-label{font-size:0.72rem;color:var(--accent);letter-spacing:3px;text-transform:uppercase;font-weight:700;margin-bottom:12px}
h2{font-family:Inter,system-ui,sans-serif;font-size:clamp(1.6rem,4vw,2.2rem);line-height:1.2;font-weight:800;margin-bottom:14px;letter-spacing:-0.02em}
.section-sub{font-size:1.05rem;color:var(--muted);max-width:560px;margin-bottom:40px;line-height:1.55}

.steps{display:grid;grid-template-columns:repeat(3,1fr);gap:16px}
.step{background:var(--card);border:1px solid var(--border);border-radius:var(--radius);padding:24px;position:relative;transition:border-color 0.2s,box-shadow 0.2s;box-shadow:var(--shadow)}
.step:hover{border-color:rgba(91,140,255,0.35)}
.step-num{width:40px;height:40px;border-radius:50%;background:var(--grad);display:flex;align-items:center;justify-content:center;font-weight:800;font-size:1rem;margin-bottom:14px;color:#fff}
.step h3{font-size:1.05rem;font-weight:700;margin-bottom:8px}
.step p{font-size:0.92rem;color:var(--muted);line-height:1.55}
@media(max-width:700px){.steps{grid-template-columns:1fr}}

.sybil-blurb{margin-top:28px;padding:18px 20px;background:rgba(91,140,255,0.06);border:1px solid rgba(91,140,255,0.2);border-radius:var(--radius);font-size:0.92rem;color:var(--muted);line-height:1.55}
.sybil-blurb strong{color:var(--text)}
/* ── BUSINESSES ──────────────────────────────────────────────── */
.biz-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(230px,1fr));gap:14px}
.biz-card{background:var(--card);border:1px solid var(--border);border-radius:var(--radius);padding:22px;box-shadow:var(--shadow)}
.biz-card h3{font-size:1.02rem;margin-bottom:8px}
.biz-card p{font-size:0.92rem;color:var(--muted);line-height:1.5}
.biz-rules-h{font-size:1.1rem;font-weight:800;margin:34px 0 12px}
.biz-rules{border:1px solid var(--border);border-radius:var(--radius);overflow:hidden;background:var(--card)}
.biz-row{display:grid;grid-template-columns:230px 1fr;gap:16px;padding:14px 18px;border-top:1px solid var(--border)}
.biz-row:first-child{border-top:none}
.biz-k{font-weight:700;color:var(--text);font-size:0.92rem}
.biz-v{color:var(--muted);font-size:0.92rem;line-height:1.5}
.biz-live{margin-top:22px;display:flex;flex-wrap:wrap;gap:10px 22px;font-size:0.85rem;color:var(--muted)}
.biz-live strong{color:var(--gold);font-weight:700}
@media(max-width:700px){.biz-row{grid-template-columns:1fr;gap:4px}}
.eco-wrap{background:var(--card);border:1px solid var(--border);border-radius:var(--radius);padding:18px;box-shadow:var(--shadow)}
.eco-svg{width:100%;max-width:720px;display:block;margin:0 auto;font-family:Inter,system-ui,sans-serif}
.eco-svg-v{display:none;max-width:390px}
@media(max-width:600px){.eco-svg-h{display:none}.eco-svg-v{display:block}}
.eco-points{display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:14px;margin-top:16px}
.cmp-wrap{overflow-x:auto;border:1px solid var(--border);border-radius:var(--radius);background:var(--bg)}
.cmp-table{width:100%;border-collapse:collapse;min-width:640px;font-size:0.9rem}
.cmp-table th,.cmp-table td{padding:13px 14px;text-align:left;vertical-align:top;border-top:1px solid var(--border);line-height:1.45}
.cmp-table thead th{border-top:none;font-size:0.8rem;letter-spacing:0.5px;text-transform:uppercase;color:var(--muted)}
.cmp-table tbody th{font-weight:700;color:var(--text);width:22%}
.cmp-table td{color:var(--muted)}
.cmp-table thead .cmp-p{color:#5B8CFF}.cmp-table thead .cmp-b{color:#F5A524}.cmp-table thead .cmp-f{color:#9AA3B5}
.cmp-note{margin-top:14px;font-size:0.85rem;color:var(--muted)}
.ppl-list{list-style:none;counter-reset:ppl;display:grid;grid-template-columns:repeat(auto-fit,minmax(300px,1fr));gap:12px}
.ppl-list li{counter-increment:ppl;position:relative;background:var(--card);border:1px solid var(--border);border-radius:var(--radius);padding:18px 18px 18px 58px;color:var(--muted);font-size:0.93rem;line-height:1.5;box-shadow:var(--shadow)}
.ppl-list li::before{content:counter(ppl);position:absolute;left:16px;top:16px;width:30px;height:30px;border-radius:50%;background:var(--grad);color:#fff;font-weight:800;display:flex;align-items:center;justify-content:center;font-size:0.9rem}
.ppl-list li strong{color:var(--text)}

.toc{max-width:1100px;margin:0 auto;padding:18px 20px 0;display:flex;flex-wrap:wrap;gap:8px;align-items:center}
.toc-lbl{font-size:0.72rem;color:var(--muted);letter-spacing:2px;text-transform:uppercase;font-weight:700;margin-right:4px}
.toc a{font-size:0.82rem;color:var(--text);text-decoration:none;border:1px solid var(--border);border-radius:var(--radius-pill);padding:6px 12px;background:var(--card)}
.toc a:hover{border-color:var(--accent);color:var(--accent)}
.card-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(230px,1fr));gap:14px}
.ex-card{background:var(--card);border:1px solid var(--border);border-radius:var(--radius);padding:20px;box-shadow:var(--shadow);display:flex;flex-direction:column}
.ex-card h3{font-size:1rem;margin-bottom:8px}
.ex-card p{font-size:0.9rem;color:var(--muted);line-height:1.5;flex:1}
.ex-r{margin-top:12px;font-weight:800;font-size:0.92rem;color:var(--green)}
.ex-card.warn .ex-r{color:var(--gold)}
.note{margin-top:16px;font-size:0.88rem;color:var(--muted);line-height:1.55;max-width:760px}
.fee-wrap{max-width:520px}
.fee-table{min-width:0}
.cmp-table.fee-table tbody th,.cmp-table.fee-table thead th{width:auto;white-space:nowrap}
.lh-list{list-style:none;display:grid;gap:10px}
.lh-list li{background:var(--card);border:1px solid var(--border);border-left:3px solid var(--gold);border-radius:var(--radius);padding:14px 16px;color:var(--muted);font-size:0.92rem;line-height:1.5}
.lh-list li strong,.op-list li strong{color:var(--text)}
.rm-list{list-style:none;border-left:2px solid var(--border);margin-left:8px;display:grid;gap:18px}
.rm-list li{position:relative;padding-left:22px}
.rm-list li::before{content:"";position:absolute;left:-7px;top:6px;width:12px;height:12px;border-radius:50%;background:var(--border)}
.rm-list li.now::before{background:var(--green)}
.rm-list h3{font-size:1rem;margin-bottom:4px}
.rm-list p{font-size:0.9rem;color:var(--muted);line-height:1.5;max-width:720px}
.op-list{list-style:disc;padding-left:20px;display:grid;gap:8px;color:var(--muted);font-size:0.92rem;line-height:1.5;max-width:820px}
.faq details{background:var(--card);border:1px solid var(--border);border-radius:var(--radius);padding:14px 18px;margin-bottom:10px}
.faq summary{cursor:pointer;font-weight:700;font-size:0.96rem;color:var(--text)}
.faq details p{margin-top:10px;color:var(--muted);font-size:0.92rem;line-height:1.55}
.alt{background:var(--card);border-top:1px solid var(--border);border-bottom:1px solid var(--border)}
.ov-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(230px,1fr));gap:14px}
.ov-card{display:flex;flex-direction:column;background:var(--card);border:1px solid var(--border);border-radius:var(--radius);padding:22px;box-shadow:var(--shadow);text-decoration:none;color:inherit;transition:border-color 0.2s,transform 0.2s}
.ov-card:hover{border-color:var(--accent);transform:translateY(-2px)}
.ov-icon{font-size:1.6rem;margin-bottom:10px}
.ov-card h3{font-size:1.08rem;margin-bottom:8px;color:var(--text)}
.ov-card p{font-size:0.9rem;color:var(--muted);line-height:1.5;flex:1}
.ov-more{margin-top:14px;font-size:0.86rem;font-weight:700;color:var(--accent)}
.page-head{padding:150px 20px 36px;border-bottom:1px solid var(--border)}
.page-head h1{font-size:clamp(1.9rem,5vw,2.8rem);line-height:1.15;font-weight:800;letter-spacing:-0.02em;margin:10px 0 12px}
.page-head .section-sub{margin-bottom:22px}
.pg-back{font-size:0.85rem;color:var(--accent);text-decoration:none;font-weight:600}
.page-head .toc{padding:0;margin:0}
.lh-details summary{cursor:pointer;margin:34px 0 12px}
.lh-details[open] summary{margin-bottom:12px}
@media(max-width:600px){.page-head{padding:128px 16px 28px}}
.section-link{display:inline-block;margin-top:28px;font-size:0.88rem;font-weight:600;color:var(--accent);text-decoration:none;border-bottom:1px solid rgba(91,140,255,0.35);padding-bottom:2px;transition:color 0.2s,border-color 0.2s}
.section-link:hover{color:var(--green);border-color:rgba(61,220,151,0.5)}

.explore-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(280px,1fr));gap:14px;text-align:left}
.explore-card{display:flex;flex-direction:column;gap:6px;background:var(--card);border:1px solid var(--border);border-radius:var(--radius);padding:22px;text-decoration:none;transition:border-color 0.2s,background 0.2s,transform 0.2s;box-shadow:var(--shadow)}
.explore-card:hover{border-color:rgba(91,140,255,0.4);background:var(--card2);transform:translateY(-2px)}
.explore-icon{font-size:1.3rem;line-height:1}
.explore-name{font-size:0.95rem;font-weight:700;color:var(--text)}
.explore-desc{font-size:0.82rem;color:var(--muted);line-height:1.55}

.gini-compact{max-width:560px}
.gini-row{display:flex;align-items:center;gap:12px;margin-bottom:10px}
.gini-label{font-size:0.85rem;min-width:110px;color:var(--muted)}
.gini-bar-wrap{flex:1;height:8px;background:rgba(255,255,255,0.06);border-radius:4px;overflow:hidden}
.gini-bar{height:100%;border-radius:4px}
.gini-val{font-size:0.8rem;font-weight:700;min-width:40px;text-align:right}
.gini-row.aeq .gini-label{color:var(--gold);font-weight:700}
.gini-row.aeq .gini-bar{background:var(--gold)}

/* Phase-0 disclaimer — full width, warn-tint border */
.disclaimer-card{max-width:1100px;margin:0 auto;background:rgba(245,165,36,0.07);border:1px solid rgba(245,165,36,0.38);border-radius:var(--radius);padding:22px 24px;box-shadow:var(--shadow)}
.disclaimer-card h3{font-size:0.95rem;font-weight:800;color:var(--warn);margin-bottom:10px;letter-spacing:0.2px}
.disclaimer-card p{font-size:0.92rem;color:var(--muted);line-height:1.55}
.oss-line{margin-top:14px;font-size:0.82rem;color:var(--muted)}
.oss-line strong{color:var(--text)}

footer{border-top:1px solid var(--border);padding:40px 20px;text-align:center}
.footer-links{display:flex;flex-wrap:wrap;justify-content:center;gap:20px;margin-bottom:20px}
.footer-links a{color:var(--muted);text-decoration:none;font-size:0.82rem;transition:color 0.2s}
.footer-links a:hover{color:var(--text)}
.social{display:inline-flex;align-items:center;gap:7px}
.social svg{width:15px;height:15px;flex:none;fill:currentColor}
.social-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(260px,1fr));gap:16px;margin-top:32px;max-width:760px;margin-left:auto;margin-right:auto}
.social-card{background:var(--card2);border:1px solid var(--border);border-radius:var(--radius);padding:32px 24px;display:flex;flex-direction:column;align-items:center;text-align:center;gap:10px;text-decoration:none;transition:transform 0.2s,border-color 0.2s,background 0.2s;box-shadow:var(--shadow)}
.social-card:hover{border-color:rgba(91,140,255,0.45);background:var(--card);transform:translateY(-3px)}
.social-card svg{width:56px;height:56px;fill:var(--text);transition:fill 0.2s}
.social-card:hover svg{fill:var(--accent)}
.social-name{font-size:1.1rem;font-weight:700;color:var(--text);line-height:1.2}
.social-handle{font-size:0.85rem;font-weight:600;color:var(--accent)}
.social-desc{font-size:0.8rem;color:var(--muted);line-height:1.55;max-width:260px}
@media(max-width:600px){.social-card{padding:26px 18px}.social-card svg{width:48px;height:48px}}
footer p{font-size:0.78rem;color:var(--muted)}
footer p span{color:var(--accent)}

:focus-visible{outline:2px solid var(--accent);outline-offset:3px;border-radius:4px}
a:focus-visible,button:focus-visible,select:focus-visible,
[role="button"]:focus-visible,[tabindex]:focus-visible{outline:2px solid var(--accent);outline-offset:3px}
.tab.active:focus-visible{outline-color:#fff}

@media(max-width:480px){
.btn-primary,.btn-secondary{padding:16px 22px;font-size:0.95rem;width:100%;border-radius:var(--radius-pill)}
.hero-btns{flex-direction:column;width:100%;max-width:340px}
h1{font-size:2.5rem}
.hero{padding:140px 16px 44px}
section{padding:56px 16px}
.nav-cta{padding:7px 12px;font-size:0.72rem}
.disclaimer-card{padding:18px 16px}
}

/* ── NEUER AUFBAU (25.09.2026) ───────────────────────────────── */
.tab-biz{color:var(--gold);border-color:rgba(245,165,36,0.35)}
.tab-biz:hover{color:var(--gold);background:rgba(245,165,36,0.08)}
.tab-biz.active{background:linear-gradient(135deg,#F5A524,#F57C24);box-shadow:0 0 24px rgba(245,165,36,0.2)}
.tab-sep{flex:0 0 1px;align-self:stretch;margin:6px 6px;background:var(--border)}
.tab-tool{font-weight:500;font-size:0.76rem;padding:10px 12px}
.btn-biz{border-color:rgba(245,165,36,0.45);color:var(--gold)}
.btn-biz:hover{background:rgba(245,165,36,0.1);border-color:var(--gold)}
.band-q{background:linear-gradient(180deg,rgba(91,140,255,0.16),rgba(91,140,255,0.04));border-top:2px solid rgba(91,140,255,0.55);border-bottom:2px solid rgba(91,140,255,0.35)}
.band-q .section-label{color:var(--accent)}
.band-q h2{max-width:820px;font-size:clamp(1.7rem,4.2vw,2.6rem)}
.band-q .band-btns .btn-primary{background:var(--accent);color:#fff}
.band-biz{background:linear-gradient(180deg,rgba(245,165,36,0.07),rgba(245,165,36,0.02));border-top:1px solid rgba(245,165,36,0.25);border-bottom:1px solid rgba(245,165,36,0.25)}
.band-biz .section-label{color:var(--gold)}
.band-biz h2{max-width:760px}
.band-biz .biz-card{border-color:rgba(245,165,36,0.2)}
.fb-example{margin-top:22px;max-width:760px}
.fb-ex-lbl{font-size:0.72rem;color:var(--gold);letter-spacing:2px;text-transform:uppercase;font-weight:700;margin-bottom:8px}
.ex-inline{border-left:3px solid var(--gold)}
.band-btns{display:flex;flex-wrap:wrap;gap:12px;margin-top:28px}
.band-btns .btn-primary{background:var(--gold);color:#1a1205}
.steps-4{grid-template-columns:repeat(4,1fr)}
@media(max-width:1000px){.steps-4{grid-template-columns:repeat(2,1fr)}}
@media(max-width:700px){.steps-4{grid-template-columns:1fr}}
.status-card{max-width:none;background:var(--card);border:1px solid var(--border);border-left:3px solid var(--warn);border-radius:var(--radius);padding:26px 26px 22px;box-shadow:var(--shadow)}
.status-card h2{font-size:clamp(1.3rem,3vw,1.6rem)}
.status-card p{color:var(--muted);font-size:0.95rem;line-height:1.6}
.status-card .section-label{color:var(--warn)}
.status-card .section-link{margin-top:16px}
.page-head .pg-btns{display:flex;flex-wrap:wrap;gap:12px;margin:4px 0 22px}
.page-biz{background:linear-gradient(180deg,rgba(245,165,36,0.08),transparent)}
.page-biz .section-label,.page-biz .pg-back{color:var(--gold)}
.page-biz .btn-primary{background:var(--gold);color:#1a1205}
@media(max-width:480px){.band-btns{flex-direction:column}.page-head .pg-btns{flex-direction:column}}
#business .section-label,#join .section-label,#bexamples .section-label,#rules .section-label,#loopholes .section-label{color:var(--gold)}
#join .step-num{background:linear-gradient(135deg,#F5A524,#F57C24)}
.age-details summary{cursor:pointer;list-style-position:outside}

/* ── DESIGN 2 (26.09.2026): mehr Luft, Grafiken, zwei Spalten ─── */
.section-inner{max-width:1200px}
section{padding:96px 24px}
.section-sub{max-width:640px}
h2{font-size:clamp(1.8rem,4vw,2.6rem)}
.ico{width:22px;height:22px;flex:none}
.center-head{text-align:center;display:flex;flex-direction:column;align-items:center}
.center-head .section-sub{margin-left:auto;margin-right:auto}
.center-head .btn-primary{margin-top:36px}
.mt{margin-top:18px}
.hero{padding:150px 24px 64px;text-align:left;align-items:stretch}
.hero::before{background:radial-gradient(ellipse 60% 55% at 78% 30%,rgba(91,140,255,0.18) 0%,transparent 60%),radial-gradient(ellipse 50% 45% at 10% 90%,rgba(61,220,151,0.08) 0%,transparent 60%)}
.hero-grid{max-width:1200px;width:100%;margin:0 auto;display:grid;grid-template-columns:1.15fr 0.85fr;gap:56px;align-items:center;position:relative}
.hero h1{max-width:none;font-size:clamp(2.4rem,5.2vw,3.9rem);margin-bottom:20px}
.hero-sub{max-width:560px;font-size:clamp(1.02rem,2vw,1.2rem);margin-bottom:30px}
.hero .hero-btns{justify-content:flex-start}
.trust{list-style:none;display:flex;flex-wrap:wrap;gap:10px 22px;color:var(--muted);font-size:0.9rem}
.trust li{display:flex;align-items:center;gap:8px}
.trust .ico,.checks .ico{color:var(--green);width:20px;height:20px}
.hero-art{position:relative;display:flex;justify-content:center;padding:20px 0}
.phone{width:min(300px,78vw);height:auto;filter:drop-shadow(0 30px 60px rgba(0,0,0,0.55)) drop-shadow(0 0 60px rgba(91,140,255,0.18))}
.float{position:absolute;display:flex;align-items:center;gap:12px;background:rgba(24,28,40,0.92);backdrop-filter:blur(10px);border:1px solid rgba(255,255,255,0.12);border-radius:16px;padding:12px 16px;box-shadow:0 16px 40px rgba(0,0,0,0.45);animation:schweben 6s ease-in-out infinite}
.float div{display:flex;flex-direction:column;line-height:1.25}
.float strong{font-size:0.9rem}
.float span{font-size:0.78rem;color:var(--muted)}
.float .ico{width:26px;height:26px}
.f1{left:-2%;top:0}.f1 .ico{color:var(--green)}
.f2{right:-2%;bottom:0;animation-delay:-3s}.f2 .ico{color:var(--gold)}
@keyframes schweben{0%,100%{transform:translateY(0)}50%{transform:translateY(-10px)}}
.live{max-width:1200px;margin:0 auto;padding:0 24px 24px}
.live-grid{display:grid;grid-template-columns:repeat(4,1fr);gap:14px}
.live-card{display:flex;align-items:center;gap:16px;background:var(--card);border:1px solid var(--border);border-radius:18px;padding:20px;box-shadow:var(--shadow)}
.live-card .stat-num{font-size:clamp(1.3rem,2.4vw,1.7rem);color:var(--text)}
.live-card .stat-lbl{margin-top:2px}
.live-ico{width:48px;height:48px;border-radius:14px;display:grid;place-items:center;flex:none}
.live-ico .ico{width:24px;height:24px}
.li-g{background:rgba(61,220,151,0.12);color:var(--green)}.li-b{background:rgba(91,140,255,0.14);color:var(--accent)}
.li-o{background:rgba(245,165,36,0.13);color:var(--gold)}.li-m{background:rgba(255,255,255,0.06);color:var(--muted)}
.stats-live{display:flex;align-items:center;justify-content:center;gap:6px;flex-wrap:wrap;padding:18px 0 0}
.live-dot{width:8px;height:8px;border-radius:50%;background:var(--green);box-shadow:0 0 0 4px rgba(61,220,151,0.15);animation:pulse 2s infinite;margin-right:4px}
.split{display:grid;grid-template-columns:1fr 1fr;gap:56px;align-items:center}
.split.top{align-items:start;gap:18px}
.split.rev>:first-child{order:2}
.stack{display:grid;gap:18px}
.ben{display:grid;gap:18px;margin:4px 0 8px}
.ben-item{display:flex;gap:16px;align-items:flex-start}
.ben-ico,.card-ico{width:46px;height:46px;border-radius:14px;display:grid;place-items:center;flex:none;background:rgba(245,165,36,0.12);color:var(--gold)}
.ben-item h3{font-size:1.02rem;margin-bottom:4px}
.ben-item p{font-size:0.93rem;color:var(--muted);line-height:1.5}
.card-ico{margin-bottom:14px;background:rgba(91,140,255,0.12);color:var(--accent)}
.band-biz .card-ico,#business .card-ico{background:rgba(245,165,36,0.12);color:var(--gold)}
#ubi .card-ico,#economy .card-ico{background:rgba(61,220,151,0.12);color:var(--green)}
.chart-card{background:linear-gradient(160deg,var(--card2),var(--card));border:1px solid var(--border);border-radius:22px;padding:26px;box-shadow:var(--shadow)}
.chart-h{font-weight:800;font-size:1.05rem;margin-bottom:20px}
.bar-row{margin-bottom:18px}
.bar-top{display:flex;justify-content:space-between;gap:12px;font-size:0.9rem;color:var(--muted);margin-bottom:8px}
.bar-top strong{color:var(--text);white-space:nowrap}
.bar-row.aeq .bar-top span,.bar-row.aeq .bar-top strong{color:var(--green);font-weight:800}
.bar{position:relative;height:14px;background:rgba(255,255,255,0.06);border-radius:99px;overflow:hidden}
.bar i{position:absolute;top:0;bottom:0;left:0;border-radius:99px;transition:transform 1.2s cubic-bezier(.2,.8,.2,1);transform-origin:left}
.bar .rng{opacity:0.35;border-radius:0 99px 99px 0}
.b-red{background:#FF6B6B}.b-orange{background:#FF9F5A}.b-green{background:var(--green);min-width:8px;box-shadow:0 0 12px rgba(61,220,151,0.6)}
.chart-note{font-size:0.8rem;color:var(--muted);line-height:1.5;margin-top:6px}
.flow-bar{display:flex;height:40px;border-radius:12px;overflow:hidden;gap:3px}
.flow-bar i{display:block;height:100%}
.fb1{background:#5B8CFF}.fb2{background:#F5A524}.fb3{background:#3DDC97}.fb4{background:#9AA3B5}
.flow-leg{list-style:none;display:grid;grid-template-columns:1fr 1fr;gap:10px 18px;margin-top:18px;font-size:0.88rem;color:var(--muted)}
.flow-leg li{display:flex;align-items:center;gap:8px}
.dot{width:10px;height:10px;border-radius:3px;flex:none}
.chart-res{margin-top:18px;padding-top:14px;border-top:1px solid var(--border);font-weight:800;color:var(--green)}
.checks{list-style:none;display:grid;gap:14px;margin-bottom:6px}
.checks li{display:flex;gap:12px;align-items:flex-start;color:var(--muted);font-size:0.97rem;line-height:1.5}
.checks li strong{color:var(--text)}
.checks .ico{margin-top:2px}
.tiles{display:grid;grid-template-columns:1fr 1fr;gap:16px}
.tile{background:linear-gradient(160deg,var(--card2),var(--card));border:1px solid var(--border);border-radius:22px;padding:26px 22px;box-shadow:var(--shadow);min-height:150px;display:flex;flex-direction:column;justify-content:space-between}
.tile-v{font-size:clamp(1.8rem,3.6vw,2.5rem);font-weight:900;letter-spacing:-0.02em;background:var(--grad);-webkit-background-clip:text;background-clip:text;-webkit-text-fill-color:transparent;line-height:1.1}
.tile-l{margin-top:12px;color:var(--muted);font-size:0.93rem;line-height:1.45}
.steps{gap:20px}
.step{padding:30px 26px}
.step .step-num{position:absolute;top:22px;right:22px;width:30px;height:30px;font-size:0.85rem;margin:0;background:rgba(255,255,255,0.07);color:var(--muted)}
.step-ico{width:56px;height:56px;border-radius:16px;display:grid;place-items:center;background:rgba(91,140,255,0.13);color:var(--accent);margin-bottom:18px}
.step-ico .ico{width:28px;height:28px}
#join .step-ico{background:rgba(245,165,36,0.13);color:var(--gold)}
#join .step-num{background:rgba(255,255,255,0.07)}
.steps.linked{position:relative}
.cd{display:flex;align-items:center;gap:22px;background:linear-gradient(90deg,rgba(245,165,36,0.14),rgba(91,140,255,0.08));border:1px solid rgba(245,165,36,0.32);border-radius:22px;padding:22px 26px;margin:8px 0 22px}
.cd-num{font-size:clamp(2.4rem,6vw,3.4rem);font-weight:900;color:var(--gold);line-height:1;font-variant-numeric:tabular-nums;min-width:1.6em;text-align:center}
.cd div{display:flex;flex-direction:column;gap:4px}
.cd strong{font-size:1.1rem}
.cd span{color:var(--muted);font-size:0.92rem;line-height:1.5}
.news{display:grid;grid-template-columns:repeat(4,1fr);gap:16px}
.news-card{background:var(--card);border:1px solid var(--border);border-top:3px solid var(--accent);border-radius:18px;padding:22px;box-shadow:var(--shadow)}
.news-card.next{border-top-color:var(--gold);background:linear-gradient(180deg,rgba(245,165,36,0.07),var(--card) 60%)}
.news-top{display:flex;justify-content:space-between;align-items:center;gap:8px;margin-bottom:12px}
.news-d{font-size:0.75rem;font-weight:800;letter-spacing:1px;text-transform:uppercase;color:var(--muted)}
.news-tag{font-size:0.7rem;font-weight:800;color:var(--gold);background:rgba(245,165,36,0.14);border-radius:99px;padding:3px 9px}
.news-card h3{font-size:1.02rem;margin-bottom:8px;line-height:1.3}
.news-card p{font-size:0.9rem;color:var(--muted);line-height:1.5}
.faq-2{display:grid;grid-template-columns:1fr 1fr;gap:14px;align-items:start;margin-top:10px;width:100%}
.faq-2 details{margin:0}
#cta{padding-top:40px}
.cta-band{max-width:1200px;margin:0 auto;border-radius:30px;padding:64px 32px;text-align:center;background:radial-gradient(ellipse 70% 90% at 50% 0%,rgba(91,140,255,0.28),transparent 70%),linear-gradient(135deg,rgba(91,140,255,0.14),rgba(61,220,151,0.10));border:1px solid rgba(91,140,255,0.3);box-shadow:var(--shadow)}
.cta-band h2{margin-bottom:12px}
.cta-band p{color:var(--muted);max-width:560px;margin:0 auto 28px;font-size:1.05rem}
.cta-band .hero-btns{justify-content:center;margin-bottom:22px}
.cta-soc{display:flex;flex-wrap:wrap;justify-content:center;gap:10px 26px;font-size:0.88rem}
.cta-soc a{color:var(--muted);text-decoration:none}.cta-soc a:hover{color:var(--text)}
.eco-wrap{padding:28px}
.eco-svg{max-width:820px}
.flow{stroke-dasharray:10 8;animation:fliessen 1.6s linear infinite}
.flow.slow{stroke-dasharray:5 6;animation-duration:2.6s}
@keyframes fliessen{to{stroke-dashoffset:-36}}
.page-head{position:relative;overflow:hidden;padding:160px 24px 56px}
.page-head::before{content:'';position:absolute;inset:0;background:radial-gradient(ellipse 50% 70% at 85% 20%,rgba(91,140,255,0.16),transparent 65%);pointer-events:none}
.page-biz::before{background:radial-gradient(ellipse 50% 70% at 85% 20%,rgba(245,165,36,0.16),transparent 65%)}
.page-head .section-inner{position:relative}
.page-head h1{font-size:clamp(2.2rem,5.5vw,3.4rem)}
.biz-card{padding:26px}
.js .reveal{opacity:0;transform:translateY(18px);transition:opacity .7s ease,transform .7s ease}
.js .reveal.in{opacity:1;transform:none}
.js .reveal .bar i{transform:scaleX(0)}
.js .reveal.in .bar i{transform:scaleX(1)}
@media (prefers-reduced-motion:reduce){.flow,.float,.pulse,.live-dot{animation:none}.js .reveal{opacity:1;transform:none}.js .reveal .bar i{transform:none}}
@media(max-width:1000px){
.hero-grid,.split{grid-template-columns:1fr;gap:40px}
.split.rev>:first-child{order:0}
.hero{padding-top:140px}
.live-grid{grid-template-columns:1fr 1fr}
.news{grid-template-columns:1fr 1fr}
.f1{left:0;top:0}.f2{right:0;bottom:0}
}
@media(max-width:640px){
section{padding:64px 16px}
.hero{padding:124px 16px 40px}
.hero h1{font-size:2.3rem}
.live{padding:0 16px 16px}
.live-card{padding:16px;gap:12px}
.live-ico{width:40px;height:40px}
.tiles{grid-template-columns:1fr 1fr;gap:12px}
.tile{padding:20px 16px;min-height:130px}.tile-v{font-size:1.55rem}
.news,.faq-2,.flow-leg{grid-template-columns:1fr}
.cd{flex-direction:column;align-items:flex-start;gap:10px}
.cta-band{padding:44px 20px;border-radius:24px}
.float{padding:10px 12px}.float strong{font-size:0.82rem}
.chart-card{padding:20px}
}
@media(max-width:340px){.live-grid{grid-template-columns:1fr}}
.phone,.eco-svg{direction:ltr}
.hero h1 br{display:none}
.pg-art{position:absolute;right:2%;top:50%;transform:translateY(-50%);width:230px;height:230px;border-radius:50%;display:grid;place-items:center;border:1px solid var(--pa-c,rgba(91,140,255,0.3));background:radial-gradient(circle,var(--pa-bg,rgba(91,140,255,0.2)),transparent 70%);box-shadow:0 0 0 18px rgba(255,255,255,0.015),0 0 0 40px rgba(255,255,255,0.01)}
.pg-art .ico{width:100px;height:100px;color:var(--pa-f,var(--accent));stroke-width:1.3}
.pa-g{--pa-c:rgba(61,220,151,0.3);--pa-bg:rgba(61,220,151,0.18);--pa-f:var(--green)}
.pa-o{--pa-c:rgba(245,165,36,0.35);--pa-bg:rgba(245,165,36,0.18);--pa-f:var(--gold)}
@media(max-width:1000px){.pg-art{display:none}}
.eco-cap-v{display:none;align-items:center;justify-content:center;gap:10px;margin-top:8px;font-size:0.85rem;color:var(--muted)}
@media(max-width:600px){.eco-cap-v{display:flex}.live-card{flex-direction:column;align-items:flex-start;gap:10px}.live-card .stat-lbl{font-size:0.68rem}}

/* ── STORY (26.09.2026) ─────────────────────────────────────── */
.big3{display:grid;grid-template-columns:repeat(3,1fr);gap:18px;margin-top:10px}
.big{background:linear-gradient(160deg,var(--card2),var(--card));border:1px solid var(--border);border-radius:22px;padding:30px 26px;box-shadow:var(--shadow);text-align:center}
.big-v{font-size:clamp(2.6rem,6vw,3.8rem);font-weight:900;letter-spacing:-0.03em;line-height:1;background:var(--grad);-webkit-background-clip:text;background-clip:text;-webkit-text-fill-color:transparent}
#problem .big-v{background:linear-gradient(135deg,#FF8F6B,#FF6B6B);-webkit-background-clip:text;background-clip:text}
.big-l{margin-top:14px;color:var(--muted);font-size:0.95rem;line-height:1.5}
.src{margin-top:18px;text-align:center;font-size:0.78rem;color:var(--muted)}
.vs{background:var(--card);border:1px solid var(--border);border-radius:22px;overflow:hidden;box-shadow:var(--shadow);margin-top:10px}
.vs-head,.vs-row{display:grid;grid-template-columns:1.1fr 1fr 1.3fr;gap:18px;padding:16px 24px;align-items:center}
.vs-head{font-size:0.78rem;font-weight:800;letter-spacing:1.5px;text-transform:uppercase;border-bottom:1px solid var(--border)}
.vs-head .vs-old{color:var(--muted)}.vs-head .vs-new{color:var(--green)}
.vs-row{border-top:1px solid var(--border);font-size:0.95rem}
.vs-row:nth-child(2){border-top:none}
.vs-q{display:flex;align-items:center;gap:12px;font-weight:700}
.vs-q .ico{color:var(--accent)}
.vs-row .vs-old{color:var(--muted);text-decoration:line-through;text-decoration-color:rgba(255,107,107,0.6)}
.vs-row .vs-new{color:var(--text);font-weight:600;background:rgba(61,220,151,0.07);border-radius:10px;padding:8px 12px}
.fn3{display:grid;grid-template-columns:repeat(3,1fr);gap:18px}
.fn{position:relative;background:var(--card);border:1px solid var(--border);border-radius:22px;padding:30px 26px;box-shadow:var(--shadow)}
.fn-ico{width:60px;height:60px;border-radius:18px;display:grid;place-items:center;background:var(--grad);color:#fff;margin-bottom:18px}
.fn-ico .ico{width:30px;height:30px}
.fn-n{position:absolute;top:18px;right:22px;font-size:3rem;font-weight:900;color:rgba(255,255,255,0.05);line-height:1}
.fn h3{font-size:1.15rem;margin-bottom:10px}
.fn p{color:var(--muted);font-size:0.95rem;line-height:1.55}
.mg-cols{display:grid;grid-template-columns:1fr 1fr;gap:18px}
.mg-t{font-weight:800;font-size:0.9rem;margin-bottom:12px;color:var(--muted)}
.mg-bars{display:flex;gap:18px;align-items:flex-end;height:190px;padding-top:24px}
.mg-bar{flex:1;height:100%;display:flex;flex-direction:column;justify-content:flex-end;align-items:center;position:relative}
.mg-bar i{display:block;width:100%;border-radius:10px 10px 4px 4px;background:rgba(255,255,255,0.18);transition:transform 1.2s cubic-bezier(.2,.8,.2,1);transform-origin:bottom}
.mg-bar i.hot{background:linear-gradient(180deg,#FF6B6B,#FF9F5A)}
.mg-bar span{font-size:0.82rem;font-weight:800;margin-top:8px}
.mg-bar b{font-size:0.75rem;color:var(--muted);font-weight:600}
.js .reveal .mg-bar i{transform:scaleY(0)}.js .reveal.in .mg-bar i{transform:scaleY(1)}
.mg-people{display:grid;grid-template-columns:1fr 1fr;gap:10px;padding-top:12px}
.mg-p{display:flex;flex-direction:column;align-items:center;gap:4px;background:rgba(61,220,151,0.08);border:1px solid rgba(61,220,151,0.25);border-radius:14px;padding:12px 6px}
.mg-p .ico{width:28px;height:28px;color:var(--green)}
.mg-p span{font-weight:800;font-size:0.9rem}
.mg-eq{text-align:center;margin-top:12px;font-weight:800;color:var(--green);font-size:0.9rem}
.calc-l{display:block;color:var(--muted);font-size:0.88rem}
.calc-big{font-size:2.2rem;font-weight:900;margin:4px 0 12px;font-variant-numeric:tabular-nums}
.calc input[type=range]{width:100%;accent-color:#5B8CFF;height:28px;cursor:pointer}
.calc-bar{display:flex;height:16px;border-radius:99px;overflow:hidden;background:rgba(255,255,255,0.06);margin-top:12px}
.calc-bar i{display:block;height:100%;transition:width .2s}
#calc-free{background:var(--green)}#calc-over{background:var(--gold)}
.calc-leg{display:flex;gap:18px;margin-top:10px;font-size:0.84rem;color:var(--muted)}
.calc-leg>span{display:flex;align-items:center;gap:6px}
.calc-res{display:flex;justify-content:space-between;align-items:baseline;margin-top:18px;padding-top:14px;border-top:1px solid var(--border);color:var(--muted)}
.calc-res strong{font-size:1.6rem;color:var(--text)}
.idw{display:flex;gap:20px;align-items:flex-start;margin-top:22px;background:linear-gradient(90deg,rgba(61,220,151,0.10),rgba(91,140,255,0.06));border:1px solid rgba(61,220,151,0.3);border-radius:22px;padding:24px 26px}
.idw-ico{width:56px;height:56px;border-radius:16px;display:grid;place-items:center;background:rgba(61,220,151,0.15);color:var(--green);flex:none}
.idw-ico .ico{width:28px;height:28px}
.idw h3{font-size:1.1rem;margin-bottom:6px}
.idw p{color:var(--muted);font-size:0.95rem;line-height:1.55}
.vision-sec{background:radial-gradient(ellipse 60% 80% at 50% 0%,rgba(91,140,255,0.16),transparent 70%)}
@media(max-width:1000px){.big3,.fn3{grid-template-columns:1fr}.vs-head{display:none}.vs-row{grid-template-columns:1fr;gap:6px;padding:16px 18px}.vs-row .vs-old{font-size:0.88rem}}
@media(max-width:640px){.mg-cols{grid-template-columns:1fr}.idw{flex-direction:column}}

/* ── NEUORDNUNG (26.09.2026) ────────────────────────────────── */
.pz3{display:grid;grid-template-columns:repeat(3,1fr);gap:22px;position:relative}
.pz{position:relative;text-align:center;background:var(--card);border:1px solid var(--border);border-radius:24px;padding:36px 26px 30px;box-shadow:var(--shadow)}
.pz-ico{width:76px;height:76px;margin:0 auto 18px;border-radius:50%;display:grid;place-items:center;background:var(--grad);color:#fff;box-shadow:0 0 40px rgba(91,140,255,0.3)}
.pz-ico .ico{width:36px;height:36px}
.pz-n{position:absolute;top:16px;left:20px;font-size:0.8rem;font-weight:800;color:var(--muted);letter-spacing:1px}
.pz h3{font-size:1.2rem;margin-bottom:10px}
.pz p{color:var(--muted);font-size:0.96rem;line-height:1.55}
.pz3 .pz:not(:last-child)::after{content:"→";position:absolute;right:-18px;top:62px;font-size:1.4rem;color:var(--accent);z-index:1}
[dir="rtl"] .pz3 .pz:not(:last-child)::after{content:"←";right:auto;left:-18px}
.warum-sec{background:linear-gradient(180deg,rgba(91,140,255,0.06),transparent)}
.wy6{display:grid;grid-template-columns:repeat(3,1fr);gap:18px}
.wy{background:var(--card);border:1px solid var(--border);border-radius:22px;padding:28px 24px;box-shadow:var(--shadow);transition:border-color .2s,transform .2s}
.wy:hover{border-color:rgba(91,140,255,0.4);transform:translateY(-3px)}
.wy-ico{width:52px;height:52px;border-radius:15px;display:grid;place-items:center;background:rgba(91,140,255,0.13);color:var(--accent);margin-bottom:16px}
.wy-ico .ico{width:26px;height:26px}
.wy h3{font-size:1.1rem;margin-bottom:8px}
.wy p{color:var(--muted);font-size:0.94rem;line-height:1.55}
.zg4{display:grid;grid-template-columns:repeat(4,1fr);gap:18px}
.zg{background:linear-gradient(160deg,rgba(61,220,151,0.08),var(--card) 55%);border:1px solid rgba(61,220,151,0.22);border-radius:22px;padding:26px 22px;box-shadow:var(--shadow)}
.zg-ico{width:52px;height:52px;border-radius:15px;display:grid;place-items:center;background:rgba(61,220,151,0.14);color:var(--green);margin-bottom:16px}
.zg-ico .ico{width:26px;height:26px}
.zg h3{font-size:1.05rem;margin-bottom:8px}
.zg p{color:var(--muted);font-size:0.92rem;line-height:1.55}
.gruender-sec{background:radial-gradient(ellipse 60% 90% at 50% 50%,rgba(245,165,36,0.08),transparent 70%)}
.letter{position:relative;max-width:820px;margin:0 auto;background:linear-gradient(160deg,var(--card2),var(--card));border:1px solid rgba(245,165,36,0.28);border-radius:28px;padding:48px 48px 40px;box-shadow:var(--shadow)}
.letter-q{position:absolute;top:-26px;left:40px;width:52px;height:52px;border-radius:50%;display:grid;place-items:center;background:linear-gradient(135deg,#F5A524,#F57C24);color:#1a1205}
.letter-q .ico{width:26px;height:26px;stroke-width:2.4}
.letter .section-label{color:var(--gold)}
.letter p{color:var(--text);font-size:1.08rem;line-height:1.75;margin-top:14px;opacity:0.92}
.letter .letter-sig{margin-top:22px;color:var(--gold);font-weight:800;font-size:0.95rem;opacity:1}
.letter-sig::before{content:"— "}
.tw-live{margin:10px 0 26px}
.tools{display:grid;grid-template-columns:repeat(5,1fr);gap:14px}
.tool{display:block;text-decoration:none;color:inherit;background:var(--card);border:1px solid var(--border);border-radius:20px;padding:22px 18px;box-shadow:var(--shadow);transition:border-color .2s,transform .2s}
.tool:hover{border-color:var(--accent);transform:translateY(-3px)}
.tool-ico{width:44px;height:44px;border-radius:13px;display:grid;place-items:center;background:rgba(91,140,255,0.13);color:var(--accent);margin-bottom:14px}
.tool h3{font-size:1rem;margin-bottom:6px}
.tool p{color:var(--muted);font-size:0.86rem;line-height:1.5}
@media(max-width:1100px){.tools{grid-template-columns:repeat(3,1fr)}.zg4{grid-template-columns:1fr 1fr}}
@media(max-width:1000px){.pz3,.wy6{grid-template-columns:1fr}.pz3 .pz:not(:last-child)::after{content:"↓";right:auto;left:50%;top:auto;bottom:-24px;transform:translateX(-50%)}.pz3{gap:30px}}
@media(max-width:640px){.zg4,.tools{grid-template-columns:1fr}.letter{padding:40px 22px 30px}.letter-q{left:22px}}
</style>
</head>
<body>
<svg width="0" height="0" style="position:absolute" aria-hidden="true"><symbol id="i-user" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="8" r="4"/><path d="M4 21c0-4 3.6-6 8-6s8 2 8 6"/></symbol><symbol id="i-users" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="9" cy="8" r="3.5"/><path d="M2 20c0-3.5 3-5.5 7-5.5s7 2 7 5.5"/><circle cx="17.5" cy="9" r="2.5"/><path d="M17.5 14c2.6 0 4.5 1.6 4.5 4.5"/></symbol><symbol id="i-store" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 9l1.6-5h14.8L21 9"/><path d="M3 9h18v1.5a3 3 0 0 1-6 0 3 3 0 0 1-6 0 3 3 0 0 1-6 0z"/><path d="M5 13v8h14v-8"/><path d="M10 21v-5h4v5"/></symbol><symbol id="i-coins" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><ellipse cx="9" cy="6.5" rx="6" ry="2.8"/><path d="M3 6.5v5c0 1.5 2.7 2.8 6 2.8"/><path d="M3 11.5v5c0 1.5 2.7 2.8 6 2.8"/><ellipse cx="15" cy="13.5" rx="6" ry="2.8"/><path d="M9 13.5v5c0 1.5 2.7 2.8 6 2.8s6-1.3 6-2.8v-5"/></symbol><symbol id="i-nocard" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="5" width="20" height="14" rx="2"/><path d="M2 10h20"/><path d="M3 3l18 18"/></symbol><symbol id="i-wallet" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7h15a3 3 0 0 1 3 3v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M3 7l11-4v4"/><circle cx="16.5" cy="14" r="1.4"/></symbol><symbol id="i-bolt" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M13 2L4 14h7l-1 8 9-12h-7z"/></symbol><symbol id="i-trend" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 17l6-6 4 4 8-8"/><path d="M15 7h6v6"/></symbol><symbol id="i-scan" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 8V5a1 1 0 0 1 1-1h3"/><path d="M16 4h3a1 1 0 0 1 1 1v3"/><path d="M20 16v3a1 1 0 0 1-1 1h-3"/><path d="M8 20H5a1 1 0 0 1-1-1v-3"/><circle cx="12" cy="10" r="2.6"/><path d="M8 17c1-2 2.4-3 4-3s3 1 4 3"/></symbol><symbol id="i-shield" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z"/><path d="M9 12l2 2 4-4"/></symbol><symbol id="i-coin" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 6.5v11"/><path d="M15 9c0-1.2-1.3-2-3-2s-3 .8-3 2 1.3 1.8 3 2.2 3 1 3 2.3-1.3 2-3 2-3-.8-3-2"/></symbol><symbol id="i-clock" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></symbol><symbol id="i-lock" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="10" width="16" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/></symbol><symbol id="i-check" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12l5 5 9-10"/></symbol><symbol id="i-code" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M8 7l-5 5 5 5"/><path d="M16 7l5 5-5 5"/></symbol><symbol id="i-bank" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 10l9-6 9 6"/><path d="M5 10v8M9.5 10v8M14.5 10v8M19 10v8"/><path d="M3 21h18"/><path d="M3 3l18 18"/></symbol><symbol id="i-chart" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 20h16"/><rect x="6" y="11" width="3" height="7"/><rect x="11" y="7" width="3" height="11"/><rect x="16" y="13" width="3" height="5"/></symbol><symbol id="i-layers" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l9 5-9 5-9-5z"/><path d="M3 13l9 5 9-5"/></symbol><symbol id="i-scale" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v18M7 21h10M4 7h16"/><path d="M6 7l-3 6a3 3 0 0 0 6 0z"/><path d="M18 7l-3 6a3 3 0 0 0 6 0z"/></symbol><symbol id="i-qr" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><path d="M14 14h3v3h-3zM20 14v3M14 20h3M20 20h1"/></symbol><symbol id="i-file" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M6 3h9l4 4v14H6z"/><path d="M14 3v5h5"/><path d="M9 13h7M9 17h5"/></symbol><symbol id="i-calendar" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M3 10h18M8 3v4M16 3v4"/></symbol><symbol id="i-rocket" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M5 15c-1.5 1.5-2 4.5-2 6 1.5 0 4.5-.5 6-2"/><path d="M9 15l-3-3c1-4 5-9 12-9 0 7-5 11-9 12z"/><circle cx="14.5" cy="9.5" r="1.8"/></symbol><symbol id="i-globe" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/></symbol><symbol id="i-arrow" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14M13 6l6 6-6 6"/></symbol><symbol id="i-refresh" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M20 11a8 8 0 0 0-14.5-4.5L3 9"/><path d="M3 4v5h5"/><path d="M4 13a8 8 0 0 0 14.5 4.5L21 15"/><path d="M21 20v-5h-5"/></symbol><symbol id="i-handshake" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12l4-4 4 2 3-2 3 1 6 5"/><path d="M6 8v6l5 5c.8.8 2 .8 2.8 0L20 13"/><path d="M11 13l2 2M13.5 11l2.5 2.5"/></symbol><symbol id="i-cpu" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="6" y="6" width="12" height="12" rx="2"/><rect x="9.5" y="9.5" width="5" height="5"/><path d="M9 2v4M15 2v4M9 18v4M15 18v4M2 9h4M2 15h4M18 9h4M18 15h4"/></symbol><symbol id="i-phone" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="7" y="2" width="10" height="20" rx="2.5"/><path d="M11 18h2"/></symbol><symbol id="i-quote" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M6 7h4v4c0 3-1.8 5-4 6"/><path d="M14 7h4v4c0 3-1.8 5-4 6"/></symbol><symbol id="i-heart" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20s-7-4.5-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.5-7 10-7 10z"/></symbol></svg>

<nav>
  <div class="nav-top">
    <a href="/" class="logo-wrap">
      <div class="logo-icon">⚖</div>
      <div><div class="logo-text">AEQUITAS</div><div class="logo-sub" data-i18n="logo-sub">The fairest money – from one person for all people</div></div>
    </a>
    <select class="lang-sel" id="lang-sel" aria-label="Language">
      <option value="en">🌐 EN</option>
      <option value="de">🌐 DE</option>
      <option value="es">🌐 ES</option>
      <option value="fr">🌐 FR</option>
      <option value="pt">🌐 PT</option>
      <option value="ru">🌐 RU</option>
      <option value="zh">🌐 ZH</option>
      <option value="ar">🌐 AR</option>
      <option value="hi">🌐 HI</option>
      <option value="id">🌐 ID</option>
      <option value="it">🌐 IT</option>
      <option value="tr">🌐 TR</option>
    </select>
    <div class="header-right">
      <a href="/register" class="nav-cta" data-i18n="nav-register">Register</a>
    </div>
  </div>
  <div class="tabs">
    <a href="/" class="tab active" data-i18n="nav-home">Home</a>
    <a href="/idee" class="tab" data-i18n="nav-why">Why Aequitas</a>
    <a href="/economy" class="tab" data-i18n="nav-how">How it works</a>
    <a href="/business" class="tab tab-biz" data-i18n="nav-biz">For businesses</a>
    <a href="/mitmachen" class="tab" data-i18n="nav-join">Join</a>
    <a href="/quanten" class="tab tab-q" data-i18n="nav-q">Counterfeit-proof</a>
    <a href="/transparenz" class="tab" data-i18n="nav-trans">Transparency</a>
    <span class="tab-sep" aria-hidden="true"></span>
    <a href="/explorer" class="tab tab-tool" data-i18n="nav-explorer">Explorer</a>
    <a href="/network" class="tab tab-tool" data-i18n="nav-network">Network</a>
    <a href="/index/score" class="tab tab-tool" data-i18n="nav-equality">Equality</a>
    <a href="/exchange" class="tab tab-tool" data-i18n="nav-exchange">Exchange</a>
  </div>
</nav>

<main>
<section class="hero">
  <div class="hero-grid">
    <div class="hero-text reveal">
      <div class="hero-badge">
        <span class="pulse"></span>
        <span data-i18n="hero-badge">Beta · public test</span>
      </div>
      <a href="/quanten" class="hero-q"><svg class="ico" aria-hidden="true"><use href="#i-shield"/></svg><span data-i18n="hero-q">Built to stay counterfeit-proof – even against quantum computers →</span></a>
      <h1 data-i18n="hero-h1">Money, because <span>people</span> exist.</h1>
      <p class="hero-sub" data-i18n="hero-sub">Every person receives the same share: 1,000 AEQ. Nobody can print more. No bank account, no ID needed.</p>
      <div class="hero-btns">
        <a href="/register" class="btn-primary" data-i18n="btn-register">Register now</a>
        <a href="/business" class="btn-secondary btn-biz" data-i18n="btn-biz">For businesses</a>
      </div>
      <ul class="trust">
        <li><svg class="ico" aria-hidden="true"><use href="#i-check"/></svg><span data-i18n="tr-1">No bank account needed</span></li>
        <li><svg class="ico" aria-hidden="true"><use href="#i-check"/></svg><span data-i18n="tr-2">No money printing</span></li>
        <li><svg class="ico" aria-hidden="true"><use href="#i-check"/></svg><span data-i18n="tr-3">One person, one account</span></li>
      </ul>
    </div>
    <div class="hero-art reveal" aria-hidden="true">
      <svg class="phone" viewBox="0 0 300 560" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id="ph-g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#5B8CFF"/><stop offset="1" stop-color="#3DDC97"/></linearGradient>
          <linearGradient id="ph-s" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#161A27"/><stop offset="1" stop-color="#0E1119"/></linearGradient>
        </defs>
        <rect x="4" y="4" width="292" height="552" rx="42" fill="#1C2130" stroke="rgba(255,255,255,0.14)" stroke-width="2"/>
        <rect x="16" y="16" width="268" height="528" rx="32" fill="url(#ph-s)"/>
        <rect x="112" y="26" width="76" height="20" rx="10" fill="#0B0D14"/>
        <text x="36" y="84" font-size="13" font-weight="800" letter-spacing="3" fill="#9AA3B5">AEQUITAS</text>
        <rect x="32" y="102" width="236" height="120" rx="20" fill="url(#ph-g)"/>
        <text x="50" y="134" font-size="13" font-weight="600" fill="rgba(255,255,255,0.85)" data-i18n="mk-bal">Balance</text>
        <text x="50" y="172" font-size="30" font-weight="900" fill="#fff" data-i18n="mk-bal-v">1,247.30</text>
        <text x="50" y="200" font-size="13" font-weight="700" fill="rgba(255,255,255,0.85)">AEQ</text>
        <circle cx="236" cy="136" r="16" fill="rgba(255,255,255,0.22)"/>
        <path d="M229 136h14M236 129v14" stroke="#fff" stroke-width="2.4" stroke-linecap="round"/>
        <text x="36" y="262" font-size="12" font-weight="700" letter-spacing="1.5" fill="#9AA3B5" data-i18n="mk-today">TODAY</text>
        <g>
          <rect x="32" y="276" width="236" height="58" rx="14" fill="rgba(61,220,151,0.08)"/>
          <circle cx="58" cy="305" r="15" fill="rgba(61,220,151,0.18)"/>
          <use href="#i-coins" x="49" y="296" width="18" height="18" color="#3DDC97"/>
          <text x="82" y="301" font-size="12.5" font-weight="700" fill="#E8EAF0" data-i18n="mk-t1">Basic income</text>
          <text x="82" y="319" font-size="11" fill="#9AA3B5" data-i18n="mk-t1-s">equal for everyone</text>
          <text x="256" y="320" text-anchor="end" font-size="13.5" font-weight="800" fill="#3DDC97" data-i18n="mk-t1-v">+3.20</text>
        </g>
        <g>
          <rect x="32" y="342" width="236" height="58" rx="14" fill="rgba(255,255,255,0.03)"/>
          <circle cx="58" cy="371" r="15" fill="rgba(245,165,36,0.16)"/>
          <use href="#i-store" x="49" y="362" width="18" height="18" color="#F5A524"/>
          <text x="82" y="367" font-size="12.5" font-weight="700" fill="#E8EAF0" data-i18n="mk-t2">Bakery</text>
          <text x="82" y="385" font-size="11" fill="#3DDC97" data-i18n="mk-fee">fee: 0.00</text>
          <text x="256" y="386" text-anchor="end" font-size="13.5" font-weight="800" fill="#E8EAF0" data-i18n="mk-t2-v">−4.50</text>
        </g>
        <g>
          <rect x="32" y="408" width="236" height="58" rx="14" fill="rgba(255,255,255,0.03)"/>
          <circle cx="58" cy="437" r="15" fill="rgba(91,140,255,0.18)"/>
          <use href="#i-wallet" x="49" y="428" width="18" height="18" color="#5B8CFF"/>
          <text x="82" y="433" font-size="12.5" font-weight="700" fill="#E8EAF0" data-i18n="mk-t3">Wages · Café</text>
          <text x="82" y="451" font-size="11" fill="#9AA3B5" data-i18n="mk-t3-s">free of charge</text>
          <text x="256" y="452" text-anchor="end" font-size="13.5" font-weight="800" fill="#3DDC97" data-i18n="mk-t3-v">+1,800.00</text>
        </g>
        <rect x="32" y="484" width="236" height="44" rx="22" fill="#5B8CFF"/>
        <use href="#i-qr" x="98" y="496" width="20" height="20" color="#fff"/>
        <text x="126" y="511" font-size="14" font-weight="800" fill="#fff" data-i18n="mk-pay">Pay</text>
      </svg>
      <div class="float f1"><svg class="ico" aria-hidden="true"><use href="#i-clock"/></svg><div><strong data-i18n="fl-1-h">Basic income</strong><span data-i18n="fl-1-p">every day at 20:00</span></div></div>
      <div class="float f2"><svg class="ico" aria-hidden="true"><use href="#i-nocard"/></svg><div><strong data-i18n="fl-2-h">0 % card fee</strong><span data-i18n="fl-2-p">for every shop</span></div></div>
    </div>
  </div>
</section>

<div class="live">
  <div class="live-grid">
    <div class="live-card"><div class="live-ico li-g"><svg class="ico" aria-hidden="true"><use href="#i-users"/></svg></div><div><div class="stat-num" id="stat-humans">—</div><div class="stat-lbl" data-i18n="stat-humans-lbl">Verified humans</div></div></div>
    <div class="live-card"><div class="live-ico li-b"><svg class="ico" aria-hidden="true"><use href="#i-coin"/></svg></div><div><div class="stat-num" id="stat-supply">—</div><div class="stat-lbl" data-i18n="stat-supply-lbl">AEQ in circulation</div></div></div>
    <div class="live-card"><div class="live-ico li-o"><svg class="ico" aria-hidden="true"><use href="#i-scale"/></svg></div><div><div class="stat-num" id="stat-gini">—</div><div class="stat-lbl" data-i18n="stat-gini-lbl">Gini</div></div></div>
    <div class="live-card"><div class="live-ico li-m"><svg class="ico" aria-hidden="true"><use href="#i-layers"/></svg></div><div><div class="stat-num" id="stat-blocks">—</div><div class="stat-lbl" data-i18n="stat-blocks-lbl">Blocks</div></div></div>
  </div>
  <div class="stats-live"><span class="live-dot"></span><span data-i18n="ubi-pre">Next equal split in</span> <strong id="ubi-next">—</strong> <span data-i18n="ubi-mid">· the pool holds</span> <strong id="ubi-pool">—</strong> AEQ</div>
</div>

<section id="qmarke" class="band-q">
  <div class="section-inner">
    <div class="reveal">
      <div class="section-label" data-i18n="nav-q">Counterfeit-proof</div>
      <h2 data-i18n="logo-sub">The fairest money – from one person for all people</h2>
      <p class="section-sub" data-i18n="qm-sub">Built to stay counterfeit-proof against quantum computers too: one person exists only once, wallets are protected against quantum computers, and the first quantum tokens run on the main network.</p>
      <div class="ben">
        <div class="ben-item"><span class="ben-ico"><svg class="ico" aria-hidden="true"><use href="#i-user"/></svg></span><div><p data-i18n="qm-1">Every person should exist only once: a face check blocks a second account. In the beta a single matching service does this. From the second independent verifier on, the operator alone can no longer register anyone – every node checks this.</p></div></div>
        <div class="ben-item"><span class="ben-ico"><svg class="ico" aria-hidden="true"><use href="#i-shield"/></svg></span><div><p data-i18n="qm-2">Your wallet can be protected against future quantum computers; new wallets are protected automatically.</p></div></div>
        <div class="ben-item"><span class="ben-ico"><svg class="ico" aria-hidden="true"><use href="#i-cpu"/></svg></span><div><p data-i18n="qm-3">Quantum tokens: on the main network since 17 Nov 2026 – the chain redeems each token only once and rejected a second presentation.</p></div></div>
      </div>
      <div class="band-btns">
        <a href="/quanten" class="btn-primary" data-i18n="qm-btn">How Aequitas stays counterfeit-proof →</a>
      </div>
    </div>
  </div>
</section>

<section id="prinzip">
  <div class="section-inner">
    <div class="center-head reveal">
      <div class="section-label" data-i18n="pz-label">The principle</div>
      <h2 data-i18n="pz-h2">As simple as money should be</h2>
      <p class="section-sub" data-i18n="pz-sub">Three rules, the same for every person on earth.</p>
    </div>
    <div class="pz3">
      <div class="pz reveal"><div class="pz-ico"><svg class="ico" aria-hidden="true"><use href="#i-user"/></svg></div><div class="pz-n">1</div><h3 data-i18n="pz-1-h">One person, one account</h3><p data-i18n="pz-1-p">Every person can register exactly once. Only real people: no bots, no duplicates.</p></div>
      <div class="pz reveal"><div class="pz-ico"><svg class="ico" aria-hidden="true"><use href="#i-coin"/></svg></div><div class="pz-n">2</div><h3 data-i18n="pz-2-h">1,000 AEQ for everyone</h3><p data-i18n="pz-2-p">Every person receives the same fair share. Apart from that, no money is ever created.</p></div>
      <div class="pz reveal"><div class="pz-ico"><svg class="ico" aria-hidden="true"><use href="#i-coins"/></svg></div><div class="pz-n">3</div><h3 data-i18n="pz-3-h">Basic income every day</h3><p data-i18n="pz-3-p">Fees and levies flow back every day, in equal shares, to all people.</p></div>
    </div>
    <div class="center-head"><a class="section-link" href="/economy" data-i18n="pz-link">How it works in detail →</a></div>
  </div>
</section>

<section id="warum" class="warum-sec">
  <div class="section-inner">
    <div class="center-head reveal">
      <div class="section-label" data-i18n="wy-label">Why the world needs it</div>
      <h2 data-i18n="wy-h2">Why Aequitas will be needed</h2>
      <p class="section-sub" data-i18n="wy-sub">Not an idea for a moment, but an answer to where the world is heading. The more it changes, the more it needs money that belongs to people.</p>
    </div>
    <div class="wy6">
      <div class="wy reveal"><span class="wy-ico"><svg class="ico" aria-hidden="true"><use href="#i-cpu"/></svg></span><h3 data-i18n="wy-1-h">Machines take over work</h3><p data-i18n="wy-1-p">Artificial intelligence and automation do more and more of the work. An income that does not depend on a job becomes essential. Aequitas pays every person a basic income every day, funded by the flow of money, not by taxes and not by printing.</p></div>
      <div class="wy reveal"><span class="wy-ico"><svg class="ico" aria-hidden="true"><use href="#i-shield"/></svg></span><h3 data-i18n="wy-2-h">Being human becomes valuable</h3><p data-i18n="wy-2-p">In a world full of bots and AI fakes, proof that someone is a real person becomes precious. Aequitas is built on exactly that: one person, one account.</p></div>
      <div class="wy reveal"><span class="wy-ico"><svg class="ico" aria-hidden="true"><use href="#i-trend"/></svg></span><h3 data-i18n="wy-3-h">Inequality keeps growing</h3><p data-i18n="wy-3-p">Since the 1990s the largest fortunes have grown about twice as fast as the wealth of the poorer half of humanity. Aequitas has a brake built in: hoarding costs, and everything flows back to everyone.</p></div>
      <div class="wy reveal"><span class="wy-ico"><svg class="ico" aria-hidden="true"><use href="#i-globe"/></svg></span><h3 data-i18n="wy-4-h">Billions are left out</h3><p data-i18n="wy-4-p">1.3 billion adults have no account. With Aequitas a smartphone is enough.</p></div>
      <div class="wy reveal"><span class="wy-ico"><svg class="ico" aria-hidden="true"><use href="#i-lock"/></svg></span><h3 data-i18n="wy-5-h">Money you can trust</h3><p data-i18n="wy-5-p">Governments and central banks can create money whenever they decide to. The rules of Aequitas are open and the same for everyone. During the beta the operator still runs the only block producer and could create money; taking that power away is the goal, not yet the state.</p></div>
      <div class="wy reveal"><span class="wy-ico"><svg class="ico" aria-hidden="true"><use href="#i-heart"/></svg></span><h3 data-i18n="wy-6-h">Money that serves people</h3><p data-i18n="wy-6-p">Money should flow to where people live and work, not pile up. Circulation keeps local businesses and communities alive.</p></div>
    </div>
    <div class="center-head"><a class="section-link" href="/idee" data-i18n="wy-link">The whole idea behind Aequitas →</a></div>
  </div>
</section>

<section id="zugang">
  <div class="section-inner">
    <div class="center-head reveal">
      <div class="section-label" data-i18n="zg-label">Access for everyone</div>
      <h2 data-i18n="zg-h2">Everyone has access</h2>
      <p class="section-sub" data-i18n="zg-sub">Aequitas is for every person on earth, whatever their country, income or bank.</p>
    </div>
    <div class="zg4">
      <div class="zg reveal"><span class="zg-ico"><svg class="ico" aria-hidden="true"><use href="#i-phone"/></svg></span><h3 data-i18n="zg-1-h">A smartphone is enough</h3><p data-i18n="zg-1-p">Register with a short live face check. No bank account, no paperwork.</p></div>
      <div class="zg reveal"><span class="zg-ico"><svg class="ico" aria-hidden="true"><use href="#i-scan"/></svg></span><h3 data-i18n="zg-2-h">Long term: the iris scan</h3><p data-i18n="zg-2-p">In the long run the iris scan is meant to guarantee 1 person = 1 registration, even among billions. It is being worked on; hardware and timing are not decided yet.</p></div>
      <div class="zg reveal"><span class="zg-ico"><svg class="ico" aria-hidden="true"><use href="#i-bank"/></svg></span><h3 data-i18n="zg-3-h">No bank, no credit check</h3><p data-i18n="zg-3-p">No address, no credit rating, no minimum income. Being a person is enough.</p></div>
      <div class="zg reveal"><span class="zg-ico"><svg class="ico" aria-hidden="true"><use href="#i-globe"/></svg></span><h3 data-i18n="zg-4-h">Worldwide, in 12 languages</h3><p data-i18n="zg-4-p">The same rules for every person, in every country.</p></div>
    </div>
    <p class="src" data-i18n="zg-note">Photos are deleted within seconds. The matching services keep only a 64-byte sketch from which the face cannot be reconstructed, and the chain stores only proof that you are a new person, not who you are.</p>
    <div class="center-head"><a class="btn-primary" href="/mitmachen" data-i18n="zg-btn">How to join →</a></div>
  </div>
</section>

<section id="problem">
  <div class="section-inner">
    <div class="center-head reveal">
      <div class="section-label" data-i18n="pr-label">The problem</div>
      <h2 data-i18n="pr-h2">Today's money is not fair</h2>
      <p class="section-sub" data-i18n="pr-sub">New money is created by banks and central banks, and it reaches those who are already close to it first. Everyone else pays for it through inflation, or is left out entirely.</p>
    </div>
    <div class="big3">
      <div class="big reveal"><div class="big-v" data-i18n="pr-1-v">×3.3</div><div class="big-l" data-i18n="pr-1">The euro money supply (M2) has more than tripled since 2001: from under €4.6 trillion to about €15.1 trillion.</div></div>
      <div class="big reveal"><div class="big-v">75 %</div><div class="big-l" data-i18n="pr-2">of all personal wealth in the world belongs to the richest 10 %. The poorer half of humanity owns about 2 %.</div></div>
      <div class="big reveal"><div class="big-v" data-i18n="pr-3-v">1.3 bn</div><div class="big-l" data-i18n="pr-3">adults worldwide have no bank account and are shut out of modern money.</div></div>
    </div>
    <p class="src" data-i18n="pr-src">Sources: ECB/Statista (M2 2001–2023), World Inequality Report, World Bank Global Findex 2025.</p>
  </div>
</section>

<section id="vergleich">
  <div class="section-inner">
    <div class="center-head reveal">
      <div class="section-label" data-i18n="vg-label">The revolution</div>
      <h2 data-i18n="vg-h2">Money that belongs to people, not to whoever prints it</h2>
      <p class="section-sub" data-i18n="vg-sub">Aequitas turns the rules around. Money is created only because a person exists, and it is shared out equally.</p>
    </div>
    <div class="vs reveal">
      <div class="vs-head"><span></span><span class="vs-old" data-i18n="vg-old">Money today</span><span class="vs-new">Aequitas</span></div>
      <div class="vs-row"><span class="vs-q"><svg class="ico" aria-hidden="true"><use href="#i-coin"/></svg><span data-i18n="vg-q1">Who creates money?</span></span><span class="vs-old" data-i18n="vg-o1">Banks and central banks, as credit</span><span class="vs-new" data-i18n="vg-n1">Every verified person receives 1,000 AEQ. Nobody else creates money.</span></div>
      <div class="vs-row"><span class="vs-q"><svg class="ico" aria-hidden="true"><use href="#i-chart"/></svg><span data-i18n="vg-q2">How much money is there?</span></span><span class="vs-old" data-i18n="vg-o2">Ever more, decided by a few</span><span class="vs-new" data-i18n="vg-n2">Always exactly people × 1,000 AEQ</span></div>
      <div class="vs-row"><span class="vs-q"><svg class="ico" aria-hidden="true"><use href="#i-users"/></svg><span data-i18n="vg-q3">Who gets new money first?</span></span><span class="vs-old" data-i18n="vg-o3">Those who already have access to credit</span><span class="vs-new" data-i18n="vg-n3">Each new person, the same amount</span></div>
      <div class="vs-row"><span class="vs-q"><svg class="ico" aria-hidden="true"><use href="#i-globe"/></svg><span data-i18n="vg-q4">Who can take part?</span></span><span class="vs-old" data-i18n="vg-o4">Whoever gets a bank account</span><span class="vs-new" data-i18n="vg-n4">Every person. No bank, no credit check, no address needed.</span></div>
      <div class="vs-row"><span class="vs-q"><svg class="ico" aria-hidden="true"><use href="#i-refresh"/></svg><span data-i18n="vg-q5">Where do fees go?</span></span><span class="vs-old" data-i18n="vg-o5">To banks and payment companies</span><span class="vs-new" data-i18n="vg-n5">100 % back to everyone as basic income</span></div>
      <div class="vs-row"><span class="vs-q"><svg class="ico" aria-hidden="true"><use href="#i-lock"/></svg><span data-i18n="vg-q6">What happens to hoarded money?</span></span><span class="vs-old" data-i18n="vg-o6">Large fortunes keep growing</span><span class="vs-new" data-i18n="vg-n6">Money that sits idle flows back to everyone</span></div>
    </div>
  </div>
</section>

<section id="funktionen">
  <div class="section-inner">
    <div class="center-head reveal">
      <div class="section-label" data-i18n="fn-label">What money has to do</div>
      <h2 data-i18n="fn-h2">The three functions of money, done fairly</h2>
      <p class="section-sub" data-i18n="fn-sub">Every money has to do three things. Aequitas does all three, and does them for every person equally.</p>
    </div>
    <div class="fn3">
      <div class="fn reveal"><div class="fn-ico"><svg class="ico" aria-hidden="true"><use href="#i-bolt"/></svg></div><div class="fn-n">1</div><h3 data-i18n="fn-1-h">Means of payment</h3><p data-i18n="fn-1-p">Pay anywhere in the world, without card fees. The first 1,000 AEQ you spend each month are free of fees, and the shop receives the full price.</p></div>
      <div class="fn reveal"><div class="fn-ico"><svg class="ico" aria-hidden="true"><use href="#i-lock"/></svg></div><div class="fn-n">2</div><h3 data-i18n="fn-2-h">Store of value</h3><p data-i18n="fn-2-p">New money only comes into being with a new person, 1,000 AEQ each — so there are always exactly 1,000 AEQ per person, and nobody can dilute that. Up to 5,000 AEQ your savings pay no levy.</p></div>
      <div class="fn reveal"><div class="fn-ico"><svg class="ico" aria-hidden="true"><use href="#i-scale"/></svg></div><div class="fn-n">3</div><h3 data-i18n="fn-3-h">Unit of account</h3><p data-i18n="fn-3-p">One fair share is always 1,000 AEQ: what the average person holds. Every rule is a multiple of it, understandable in every country.</p></div>
    </div>
  </div>
</section>

<section id="menge">
  <div class="section-inner split">
    <div class="reveal">
      <div class="section-label" data-i18n="mg-label">No inflation by printing</div>
      <h2 data-i18n="mg-h2">Money supply = people × 1,000</h2>
      <p class="section-sub" data-i18n="mg-sub">No government, no central bank and not even the founders can create AEQ. New money exists only when a new person joins, and then exactly 1,000 AEQ. Your share of all money stays the same.</p>
      <ul class="checks">
        <li><svg class="ico" aria-hidden="true"><use href="#i-check"/></svg><span data-i18n="mg-1"><strong>1 person = 1,000 AEQ.</strong> Nobody receives more at the start.</span></li>
        <li><svg class="ico" aria-hidden="true"><use href="#i-check"/></svg><span data-i18n="mg-2"><strong>The rules are open.</strong> They are in the public source code and apply to everyone equally.</span></li>
        <li><svg class="ico" aria-hidden="true"><use href="#i-check"/></svg><span data-i18n="mg-3"><strong>Measured live.</strong> Money supply and inequality are visible on the chain at any time.</span></li>
      </ul>
    </div>
    <div class="chart-card reveal">
      <div class="chart-h" data-i18n="mg-c-h">How much money there is</div>
      <div class="mg-cols">
        <div class="mg-col">
          <div class="mg-t" data-i18n="mg-c-eur">Euro (M2)</div>
          <div class="mg-bars">
            <div class="mg-bar"><i style="height:30%"></i><span data-i18n="mg-c-e1">4.6 tn</span><b>2001</b></div>
            <div class="mg-bar"><i class="hot" style="height:100%"></i><span data-i18n="mg-c-e2">15.1 tn</span><b>2023</b></div>
          </div>
        </div>
        <div class="mg-col">
          <div class="mg-t">Aequitas</div>
          <div class="mg-people">
            <div class="mg-p"><svg class="ico" aria-hidden="true"><use href="#i-user"/></svg><span data-i18n="mg-p-v">1,000</span></div>
            <div class="mg-p"><svg class="ico" aria-hidden="true"><use href="#i-user"/></svg><span data-i18n="mg-p-v">1,000</span></div>
            <div class="mg-p"><svg class="ico" aria-hidden="true"><use href="#i-user"/></svg><span data-i18n="mg-p-v">1,000</span></div>
            <div class="mg-p"><svg class="ico" aria-hidden="true"><use href="#i-user"/></svg><span data-i18n="mg-p-v">1,000</span></div>
          </div>
          <div class="mg-eq" data-i18n="mg-c-aeq">per person, always</div>
        </div>
      </div>
      <p class="chart-note" data-i18n="mg-c-note">Euro: amount of money in the euro area. Aequitas: the amount grows only with the number of people, so every person's share stays at 1,000 AEQ.</p>
    </div>
  </div>
</section>

<section id="umlauf">
  <div class="section-inner split rev">
    <div class="reveal">
      <div class="section-label" data-i18n="ul-label">Circulation incentive</div>
      <h2 data-i18n="ul-h2">Money should flow, not sit</h2>
      <p class="section-sub" data-i18n="ul-sub">Whoever holds far more than the fair share pays a small monthly levy on the part above. It never disappears: every AEQ goes back to all people as basic income. This keeps money moving, and wealth cannot pile up without limit.</p>
      <ul class="checks">
        <li><svg class="ico" aria-hidden="true"><use href="#i-check"/></svg><span data-i18n="ul-1"><strong>Your first 5,000 AEQ are untouchable.</strong> That is five times the fair share.</span></li>
        <li><svg class="ico" aria-hidden="true"><use href="#i-check"/></svg><span data-i18n="ul-2"><strong>Above that 0.5 % a month</strong> for people. Businesses keep 1.5 months' turnover free.</span></li>
        <li><svg class="ico" aria-hidden="true"><use href="#i-check"/></svg><span data-i18n="ul-3"><strong>Tested in history.</strong> In Wörgl (Austria, 1932) money with a circulation levy built roads and bridges in the middle of the Great Depression.</span></li>
      </ul>
    </div>
    <div class="chart-card calc reveal">
      <div class="chart-h" data-i18n="calc-h">Try it: what would you pay?</div>
      <label class="calc-l" for="calc-in" data-i18n="calc-l-bal">Your balance</label>
      <div class="calc-big"><span id="calc-bal">12,000</span> AEQ</div>
      <input type="range" id="calc-in" min="0" max="25000" step="250" value="12000">
      <div class="calc-bar"><i id="calc-free"></i><i id="calc-over"></i></div>
      <div class="calc-leg"><span><span class="dot fb3"></span><span data-i18n="calc-free">free</span></span><span><span class="dot fb2"></span><span data-i18n="calc-over">0.5 % a month</span></span></div>
      <div class="calc-res"><span data-i18n="calc-l-fee">Levy per month</span><strong><span id="calc-fee">35</span> AEQ</strong></div>
      <p class="chart-note" data-i18n="calc-note">Everything paid goes back to all people as basic income, so also to you.</p>
    </div>
  </div>
</section>


<section id="forbiz" class="band-biz">
  <div class="section-inner split">
    <div class="reveal">
      <div class="section-label" data-i18n="fb-label">Aequitas for businesses</div>
      <h2 data-i18n="fb-h2">Take payments without fees. Pay wages without deductions.</h2>
      <p class="section-sub" data-i18n="fb-sub">Every verified person receives a basic income every day and looks for places to spend it. Businesses that accept AEQ win these customers, pay nothing per payment and pass the money on as wages and purchases.</p>
      <div class="ben">
        <div class="ben-item"><span class="ben-ico"><svg class="ico" aria-hidden="true"><use href="#i-nocard"/></svg></span><div><h3 data-i18n="biz-b1-h">No card fees</h3><p data-i18n="biz-b1-p">A payment costs the business nothing. Customers spend their first 1,000 AEQ each month without any fee.</p></div></div>
        <div class="ben-item"><span class="ben-ico"><svg class="ico" aria-hidden="true"><use href="#i-wallet"/></svg></span><div><h3 data-i18n="biz-b2-h">Fee-free wages</h3><p data-i18n="biz-b2-p">Wages paid in AEQ cost nothing. Everyone can exchange up to 3,000 AEQ a month into euros or dollars without a levy.</p></div></div>
        <div class="ben-item"><span class="ben-ico"><svg class="ico" aria-hidden="true"><use href="#i-bolt"/></svg></span><div><h3 data-i18n="biz-b4-h">No chargebacks</h3><p data-i18n="biz-b4-p">Once a payment is final on the chain, nobody can take it back. In the beta, preparing one still takes minutes to hours.</p></div></div>
      </div>
      <div class="band-btns">
        <a href="/business" class="btn-primary" data-i18n="fb-btn">Everything for businesses →</a>
        <a href="/business#join" class="btn-secondary" data-i18n="fb-btn2">How to take part</a>
      </div>
    </div>
    <div class="stack">
      <div class="chart-card reveal">
        <div class="chart-h" data-i18n="bc-h">What a payment of €100 costs the shop</div>
        <div class="bar-row"><div class="bar-top"><span data-i18n="bc-card">Card payment (typical)</span><strong data-i18n="bc-card-v">€0.30–1.50</strong></div><div class="bar"><i class="b-red" style="width:10%"></i><i class="b-red rng" style="left:10%;width:40%"></i></div></div>
        <div class="bar-row"><div class="bar-top"><span data-i18n="bc-online">Online payment service (typical)</span><strong data-i18n="bc-online-v">€2.50–3.00</strong></div><div class="bar"><i class="b-orange" style="width:83%"></i><i class="b-orange rng" style="left:83%;width:17%"></i></div></div>
        <div class="bar-row aeq"><div class="bar-top"><span>Aequitas</span><strong data-i18n="bc-aeq-v">€0.00</strong></div><div class="bar"><i class="b-green" style="width:2%"></i></div></div>
        <p class="chart-note" data-i18n="bc-note">Typical merchant fees in Europe. At Aequitas the customer adds the 0.1 % fee on top, so the shop receives the full price. Exchanging AEQ into euros costs businesses 2 %, except for what they paid in themselves.</p>
      </div>
      <div class="chart-card reveal">
        <div class="chart-h" data-i18n="cf-h">Where a café's 3,000 AEQ go each month</div>
        <div class="flow-bar"><i class="fb1" style="width:50%"></i><i class="fb2" style="width:26.7%"></i><i class="fb3" style="width:20%"></i><i class="fb4" style="width:3.3%"></i></div>
        <ul class="flow-leg">
          <li><span class="dot fb1"></span><span data-i18n="cf-l1">Wages 1,500 · free</span></li>
          <li><span class="dot fb2"></span><span data-i18n="cf-l2">Supplier 800 · 0.1 % = 0.8</span></li>
          <li><span class="dot fb3"></span><span data-i18n="cf-l3">Owner 600 · free</span></li>
          <li><span class="dot fb4"></span><span data-i18n="cf-l4">Reserve 100 · no levy</span></li>
        </ul>
        <div class="chart-res" data-i18n="cf-r">Costs per month: 0.8 AEQ</div>
      </div>
    </div>
  </div>
</section>

<section id="forppl">
  <div class="section-inner split rev">
    <div class="reveal">
      <div class="section-label" data-i18n="ppl-label">For people</div>
      <h2 data-i18n="fp-h2">Your fair share, every day</h2>
      <p class="section-sub" data-i18n="fp-sub">Every verified person receives 1,000 AEQ once and then, every day, an equal share of everything the network collects.</p>
      <ul class="checks">
        <li><svg class="ico" aria-hidden="true"><use href="#i-check"/></svg><span data-i18n="ppl-1"><strong>Your fair share is untouchable.</strong> The first 1,000 AEQ never pay a levy.</span></li>
        <li><svg class="ico" aria-hidden="true"><use href="#i-check"/></svg><span data-i18n="ppl-2"><strong>Everyday life costs nothing.</strong> The first 1,000 AEQ you spend each month are free of fees.</span></li>
        <li><svg class="ico" aria-hidden="true"><use href="#i-check"/></svg><span data-i18n="ppl-4"><strong>Saving is allowed.</strong> Up to 5,000 AEQ your savings lose nothing.</span></li>
      </ul>
      <a class="section-link" href="/economy#people" data-i18n="fp-btn">All six promises, the basic income and examples →</a>
    </div>
    <div class="tiles">
        <div class="tile reveal"><div class="tile-v" data-i18n="pn-1-v">1,000 AEQ</div><div class="tile-l" data-i18n="pn-1-l">start for every verified person</div></div>
        <div class="tile reveal"><div class="tile-v" data-i18n="pn-2-v">0 %</div><div class="tile-l" data-i18n="pn-2-l">fee on the first 1,000 AEQ you spend each month</div></div>
        <div class="tile reveal"><div class="tile-v" data-i18n="pn-3-v">5,000 AEQ</div><div class="tile-l" data-i18n="pn-3-l">savings that lose nothing</div></div>
        <div class="tile reveal"><div class="tile-v">20:00</div><div class="tile-l" data-i18n="pn-4-l">basic income every day, equal for all</div></div>
      </div>
  </div>
</section>

<section id="how">
  <div class="section-inner">
    <div class="center-head reveal">
      <div class="section-label" data-i18n="how-label">How it works</div>
      <h2 data-i18n="how-h2">Three honest steps (Beta)</h2>
      <p class="section-sub" data-i18n="how-sub">Wallet on your phone, a short live face capture, and a one-time grant — no bank account required.</p>
    </div>
    <div class="steps linked">
      <div class="step reveal"><div class="step-num">1</div><div class="step-ico"><svg class="ico" aria-hidden="true"><use href="#i-scan"/></svg></div><h3 data-i18n="step1-h">Scan</h3><p data-i18n="step1-p">Install the wallet on your phone and take a short live face capture. An independent matching service (currently one) checks that you are not registered yet. The images are deleted.</p></div>
      <div class="step reveal"><div class="step-num">2</div><div class="step-ico"><svg class="ico" aria-hidden="true"><use href="#i-shield"/></svg></div><h3 data-i18n="step2-h">Prove</h3><p data-i18n="step2-p">Zero-knowledge proof to the chain that this face-bound identity is not yet registered (nullifier). The proof server accepts it only with the matching services' signed attestation.</p></div>
      <div class="step reveal"><div class="step-num">3</div><div class="step-ico"><svg class="ico" aria-hidden="true"><use href="#i-coins"/></svg></div><h3 data-i18n="step3-h">Receive</h3><p data-i18n="step3-p">1,000 AEQ once per successful registration.</p></div>
    </div>
    <div class="center-head"><a class="btn-primary" href="/register" data-i18n="how-link">Register and claim your 1,000 AEQ →</a></div>
  </div>
</section>

<section id="status">
  <div class="section-inner">
    <div class="status-card">
      <div class="section-label" data-i18n="op-label">Honestly</div>
      <h2 data-i18n="st-h2">Beta: a public test</h2>
      <p data-i18n="st-p">Aequitas runs, but it is not finished. AEQ can only be exchanged into the test currency tUSD, the legal review under the EU crypto regulation is still pending, and the face check has named limits. The economy rules take effect on 26 September 2026.</p>
      <a class="section-link" href="#roadmap" data-i18n="st-link">Roadmap and what is still open →</a>
    </div>
  </div>
</section>

<section id="vision" class="vision-sec">
  <div class="section-inner">
    <div class="center-head reveal">
      <div class="section-label" data-i18n="vi-label">The vision</div>
      <h2 data-i18n="vi-h2">If 8 billion people take part</h2>
      <p class="section-sub" data-i18n="vi-sub">A money that belongs to everyone equally, worldwide. Not through redistribution by force, but through rules that are the same for every person from the start.</p>
    </div>
    <div class="big3">
      <div class="big reveal"><div class="big-v" data-i18n="vi-1-v">8 bn</div><div class="big-l" data-i18n="vi-1">people, each with the same fair share of 1,000 AEQ</div></div>
      <div class="big reveal"><div class="big-v" data-i18n="vi-2-v">0</div><div class="big-l" data-i18n="vi-2">governments or banks that can print more</div></div>
      <div class="big reveal"><div class="big-v">100 %</div><div class="big-l" data-i18n="vi-3">of every fee and levy back to all people, every day</div></div>
    </div>
  </div>
</section>

<section id="news">
  <div class="section-inner">
    <div class="reveal">
      <div class="section-label" data-i18n="nw-label">Latest</div>
      <h2 data-i18n="nw-h2">What is happening right now</h2>
    </div>
    <div class="cd reveal" id="cd-box"><div class="cd-num" id="cd-days">—</div><div><strong data-i18n="nw-cd-h">days until the economy rules start</strong><span data-i18n="nw-cd-p">From 26 September 2026 businesses, people and other addresses each have their own rules. Every levy goes to the basic income.</span></div></div>
    <div class="news">
      <article class="news-card next reveal"><div class="news-top"><span class="news-d" data-i18n="nw-0-d">30 Sep 2026</span></div><h3 data-i18n="nw-0-h">Restart at zero</h3><p data-i18n="nw-0-p">The chain started again from zero with contract V8: every registration carries the person's own signature and passed the face check. Anyone registered before registers again in the app. Validators and verifiers now take one command.</p></article>
      <article class="news-card reveal"><div class="news-top"><span class="news-d" data-i18n="nw-1-d">26 Sep 2026</span><span class="news-tag" data-i18n="nw-soon">In force</span></div><h3 data-i18n="nw-1-h">Economy rules take effect</h3><p data-i18n="nw-1-p">Business accounts with an allowance based on turnover, fee-free monthly amounts for people, and the idle-money levy.</p></article>
      <article class="news-card reveal"><div class="news-top"><span class="news-d" data-i18n="nw-2-d">25 Sep 2026</span></div><h3 data-i18n="nw-2-h">Rules for businesses decided</h3><p data-i18n="nw-2-p">Turnover instead of the age of money: up to one and a half months' turnover stays free. Protection against circles, fake purchases and shell companies.</p></article>
      <article class="news-card reveal"><div class="news-top"><span class="news-d" data-i18n="nw-3-d">25 Aug 2026</span></div><h3 data-i18n="nw-3-h">Live face check for every registration</h3><p data-i18n="nw-3-p">Independent matching services (currently one) check every new person. A second phone no longer gives the same face a second account.</p></article>
      <article class="news-card reveal"><div class="news-top"><span class="news-d" data-i18n="nw-4-d">June 2026</span></div><h3 data-i18n="nw-4-h">The network starts</h3><p data-i18n="nw-4-p">Aequitas runs on its own chain with a daily basic income for every verified person.</p></article>
    </div>
    <a class="section-link" href="/transparenz" data-i18n="st-link">Roadmap and what is still open →</a>
  </div>
</section>

<section id="gruender" class="gruender-sec">
  <div class="section-inner">
    <div class="letter reveal">
      <div class="letter-q"><svg class="ico" aria-hidden="true"><use href="#i-quote"/></svg></div>
      <div class="section-label" data-i18n="gr-label">Why Aequitas exists</div>
      <h2 data-i18n="gr-h2">Made by one person, for all people</h2>
      <p data-i18n="gr-p1">Aequitas was not founded by a bank, a corporation or investors. It was started by a single person with one simple conviction: money should exist because people exist, and every person should have the same share of it.</p>
      <p data-i18n="gr-p2">That is why no money is created for the founder. Like everyone else, the founder receives 1,000 AEQ as a verified person. The source code is open, so anyone can check that the rules are the same for all.</p>
      <p class="letter-sig" data-i18n="gr-sig">The founder of Aequitas</p>
    </div>
  </div>
</section>

<section id="werkzeuge">
  <div class="section-inner">
    <div class="reveal">
      <div class="section-label" data-i18n="tw-label">Live and open</div>
      <h2 data-i18n="tw-h2">Everything is visible</h2>
      <p class="section-sub" data-i18n="tw-sub">Every block, every account and every rule can be checked by anyone, at any time.</p>
    </div>
    <div class="live-grid tw-live">
      <div class="live-card"><div class="live-ico li-g"><svg class="ico" aria-hidden="true"><use href="#i-users"/></svg></div><div><div class="stat-num" id="tw-humans">—</div><div class="stat-lbl" data-i18n="stat-humans-lbl">Verified humans</div></div></div>
      <div class="live-card"><div class="live-ico li-b"><svg class="ico" aria-hidden="true"><use href="#i-coin"/></svg></div><div><div class="stat-num" id="tw-supply">—</div><div class="stat-lbl" data-i18n="stat-supply-lbl">AEQ in circulation</div></div></div>
      <div class="live-card"><div class="live-ico li-o"><svg class="ico" aria-hidden="true"><use href="#i-scale"/></svg></div><div><div class="stat-num" id="tw-gini">—</div><div class="stat-lbl" data-i18n="stat-gini-lbl">Gini</div></div></div>
      <div class="live-card"><div class="live-ico li-m"><svg class="ico" aria-hidden="true"><use href="#i-layers"/></svg></div><div><div class="stat-num" id="tw-blocks">—</div><div class="stat-lbl" data-i18n="stat-blocks-lbl">Blocks</div></div></div>
    </div>
    <div class="tools">
      <a class="tool reveal" href="/explorer"><span class="tool-ico"><svg class="ico" aria-hidden="true"><use href="#i-layers"/></svg></span><h3 data-i18n="tw-ex-h">Block explorer</h3><p data-i18n="tw-ex-p">Every block, every transfer, every account.</p></a>
      <a class="tool reveal" href="/index/score"><span class="tool-ico"><svg class="ico" aria-hidden="true"><use href="#i-scale"/></svg></span><h3 data-i18n="tw-eq-h">Equality score</h3><p data-i18n="tw-eq-p">Gini and Lorenz curve, live from the chain.</p></a>
      <a class="tool reveal" href="/network"><span class="tool-ico"><svg class="ico" aria-hidden="true"><use href="#i-globe"/></svg></span><h3 data-i18n="tw-nw-h">Network</h3><p data-i18n="tw-nw-p">Active nodes and how the blocks are made.</p></a>
      <a class="tool reveal" href="/exchange"><span class="tool-ico"><svg class="ico" aria-hidden="true"><use href="#i-refresh"/></svg></span><h3 data-i18n="tw-xc-h">Exchange</h3><p data-i18n="tw-xc-p">Swap AEQ for the test currency tUSD.</p></a>
      <a class="tool reveal" href="https://github.com/hanoi96international-gif/Aequitas" rel="noopener"><span class="tool-ico"><svg class="ico" aria-hidden="true"><use href="#i-code"/></svg></span><h3 data-i18n="tw-gh-h">Source code</h3><p data-i18n="tw-gh-p">All rules in open source.</p></a>
    </div>
  </div>
</section>

<section id="faqkurz">
  <div class="section-inner">
    <div class="center-head reveal">
      <div class="section-label" data-i18n="faq-label">Questions</div>
      <h2 data-i18n="faq-h2">Frequently asked</h2>
    </div>
    <div class="faq faq-2">
      <details><summary data-i18n="faq-q3">Is anything burned?</summary><p data-i18n="faq-a3">No. Every fee and every levy goes 100 % to the basic income and returns to all verified people in equal shares.</p></details>
      <details><summary data-i18n="faq-q4">Can a business receive the basic income or vote?</summary><p data-i18n="faq-a4">No. Basic income, vote and the fair share belong only to verified people. Behind every business account stand one to ten verified people who are responsible for it.</p></details>
      <details><summary data-i18n="faq-q2">What changes for me as a person on 26 September 2026?</summary><p data-i18n="faq-a2">For most people nothing, or it gets cheaper: the first 1,000 AEQ you spend each month become free of fees, and the levy on idle money applies only above 5,000 AEQ.</p></details>
      <details><summary data-i18n="faq-q7">Has money like this ever worked?</summary><p data-i18n="faq-a7">Yes. Wörgl (Austria, 1932) had money that lost 1 % a month; it circulated so fast that the town built roads and bridges with it until the national bank banned it. The Chiemgauer (Bavaria, since 2003) has a circulation levy and hundreds of shops. The WIR Bank (Switzerland, since 1934) runs settlement money between businesses.</p></details>
    </div>
    <div class="center-head"><a class="section-link" href="/mitmachen#faq" data-i18n="faq-more">All questions →</a></div>
  </div>
</section>

<section id="cta" class="cta-sec">
  <div class="cta-band reveal">
    <h2 data-i18n="cta-h2">Be part of it from the start</h2>
    <p data-i18n="cta-p">Register as a person and receive 1,000 AEQ, or bring your business into the pilot.</p>
    <div class="hero-btns">
      <a href="/register" class="btn-primary" data-i18n="btn-register">Register now</a>
      <a href="https://t.me/aequitasmoney" class="btn-secondary" target="_blank" rel="noopener noreferrer" data-i18n="pg-biz-cta">Join the pilot</a>
    </div>
    <div class="cta-soc">
      <a href="https://x.com/AequitasMoney" target="_blank" rel="noopener noreferrer">X · @AequitasMoney</a>
      <a href="https://t.me/aequitasmoney" target="_blank" rel="noopener noreferrer">Telegram · t.me/aequitasmoney</a>
    </div>
  </div>
</section>

<section id="social">
  <div class="section-inner">
    <div class="section-label" style="text-align:center" data-i18n="soc-label">Social media</div>
    <h2 style="text-align:center" data-i18n="soc-h2">Where the network talks</h2>
    <p class="section-sub" style="text-align:center;margin-left:auto;margin-right:auto" data-i18n="soc-sub">Announcements, the state of the chain, and the awkward questions &mdash; in public, on both.</p>
    <div class="social-grid">
      <a class="social-card" href="https://x.com/AequitasMoney" target="_blank" rel="noopener noreferrer">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M18.244 2.25h3.308l-7.227 8.26 8.502 11.24H16.17l-5.214-6.817L4.99 21.75H1.68l7.73-8.835L1.254 2.25H8.08l4.713 6.231zm-1.161 17.52h1.833L7.084 4.126H5.117z"/></svg>
        <div class="social-name">X</div>
        <div class="social-handle" dir="ltr">@AequitasMoney</div>
        <div class="social-desc" data-i18n="soc-x-d">Announcements, and what the chain is actually doing. Short form.</div>
      </a>
      <a class="social-card" href="https://t.me/aequitasmoney" target="_blank" rel="noopener noreferrer">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M11.944 0A12 12 0 0 0 0 12a12 12 0 0 0 12 12 12 12 0 0 0 12-12A12 12 0 0 0 12 0a12 12 0 0 0-.056 0zm4.962 7.224c.1-.002.321.023.465.14a.506.506 0 0 1 .171.325c.016.093.036.306.02.472-.18 1.898-.962 6.502-1.36 8.627-.168.9-.499 1.201-.82 1.23-.696.065-1.225-.46-1.9-.902-1.056-.693-1.653-1.124-2.678-1.8-1.185-.78-.417-1.21.258-1.91.177-.184 3.247-2.977 3.307-3.23.007-.032.014-.15-.056-.212s-.174-.041-.249-.024c-.106.024-1.793 1.14-5.061 3.345-.48.33-.913.49-1.302.48-.428-.008-1.252-.241-1.865-.44-.752-.245-1.349-.374-1.297-.789.027-.216.325-.437.893-.663 3.498-1.524 5.83-2.529 6.998-3.014 3.332-1.386 4.025-1.627 4.476-1.635z"/></svg>
        <div class="social-name">Telegram</div>
        <div class="social-handle" dir="ltr">t.me/aequitasmoney</div>
        <div class="social-desc" data-i18n="soc-tg-d">The open group: questions, node operators, and help getting registered.</div>
      </a>
    </div>
  </div>
</section>

<section id="economy">
  <div class="section-inner">
    <div class="section-label" data-i18n="eco-label">The economy</div>
    <h2 data-i18n="eco-h2">One cycle, three roles</h2>
    <p class="section-sub" data-i18n="eco-sub">People receive the basic income and spend it. Businesses earn it and pass it on as wages and purchases. Whatever sits idle or leaves the network flows back into the basic income, and from there equally to everyone.</p>
` + ecoDiagramm + `    <div class="eco-points">
      <div class="biz-card"><span class="card-ico"><svg class="ico" aria-hidden="true"><use href="#i-users"/></svg></span><h3 data-i18n="eco-p1-h">Money is created only for people</h3><p data-i18n="eco-p1-p">Every verified person receives 1,000 AEQ once. Nobody else creates money: not businesses, not validators, not the founders.</p></div>
      <div class="biz-card"><span class="card-ico"><svg class="ico" aria-hidden="true"><use href="#i-refresh"/></svg></span><h3 data-i18n="eco-p2-h">Circulation is rewarded</h3><p data-i18n="eco-p2-p">Spending, paying wages and paying suppliers costs little or nothing. Money that sits idle beyond clear limits pays a small monthly levy.</p></div>
      <div class="biz-card"><span class="card-ico"><svg class="ico" aria-hidden="true"><use href="#i-coins"/></svg></span><h3 data-i18n="eco-p3-h">Every levy returns to everyone</h3><p data-i18n="eco-p3-p">Transfer fees, idle-money levies and exit levies go 100 % to the basic income, paid out every day in equal shares to every verified person.</p></div>
    </div>
  </div>
</section>

<section id="compare">
  <div class="section-inner">
    <div class="section-label" data-i18n="cmp-label">Person or business?</div>
    <h2 data-i18n="cmp-h2">Three kinds of account, one set of rules</h2>
    <p class="section-sub" data-i18n="cmp-sub">Nobody checks what you are. The rules make hoarding expensive in every form and passing money on cheap, so everyone chooses the account that really fits.</p>
    <div class="cmp-wrap">
      <table class="cmp-table">
        <thead><tr><th scope="col" data-i18n="cmp-col-rule">Rule</th><th scope="col" class="cmp-p">👤 <span data-i18n="cmp-col-person">Person</span></th><th scope="col" class="cmp-b">🏪 <span data-i18n="cmp-col-biz">Business</span></th><th scope="col" class="cmp-f">🔑 <span data-i18n="cmp-col-free">Other address</span></th></tr></thead>
        <tbody>
        <tr><th scope="row" data-i18n="cmp-r1">Basic income and vote</th><td data-i18n="cmp-yes">yes</td><td data-i18n="cmp-no">no</td><td data-i18n="cmp-no">no</td></tr>
        <tr><th scope="row" data-i18n="cmp-r2">Maximum holding</th><td data-i18n="cmp-v-25k">25,000 AEQ (25×)</td><td data-i18n="cmp-nolimit">no fixed limit</td><td data-i18n="cmp-v-1k">250 AEQ (0.25×)</td></tr>
        <tr><th scope="row" data-i18n="cmp-r3">Idle money</th><td data-i18n="cmp-r3-p">0.5 % a month, only above 5,000 AEQ</td><td data-i18n="cmp-r3-b">up to 1.5 months' turnover free, then 0.5 % a month; above 3 months' turnover 1 %; a person's first business never pays more than the person would</td><td data-i18n="cmp-r3-f">1 % a month</td></tr>
        <tr><th scope="row" data-i18n="cmp-r4">Sending money</th><td data-i18n="cmp-r4-p">first 1,000 AEQ a month free, then 0.1 %</td><td data-i18n="cmp-r4-b">to people free, otherwise 0.1 %</td><td data-i18n="cmp-r4-f">0.1 %</td></tr>
        <tr><th scope="row" data-i18n="cmp-r5">Exchange to euro or dollar</th><td data-i18n="cmp-r5-p">3,000 AEQ a month free, plus what you paid in yourself; then 2 %</td><td data-i18n="cmp-r5-b">2 %; what you paid in yourself goes back free</td><td data-i18n="cmp-r5-b">2 %; what you paid in yourself goes back free</td></tr>
        <tr><th scope="row" data-i18n="cmp-r6">Who opens it</th><td data-i18n="cmp-r6-p">every verified person, once</td><td data-i18n="cmp-r6-b">one to ten verified people; at most 3 per person</td><td data-i18n="cmp-r6-f">anyone</td></tr>
        </tbody>
      </table>
    </div>
    <p class="cmp-note" data-i18n="cmp-note">These rules apply from 26 September 2026. Every levy goes 100 % to the basic income.</p>
    <div class="sybil-blurb" data-i18n="fs-note"><strong>Every limit is a multiple of the fair share.</strong> 1,000 AEQ is what the average person holds, because the money supply is always people × 1,000 AEQ. So 2,000 = 2×, 3,000 = 3×, 5,000 = 5× and 25,000 = 25× the fair share. The limits are not tied to the dollar: if AEQ gains or loses value, everyone's fair share changes with it and the limits keep their meaning. While fewer than 25 people are registered, the cap for people is lower: 1,000 AEQ per registered person, at least 5,000 AEQ.</div>
  </div>
</section>

<section id="fairness">
  <div class="section-inner">
    <div class="section-label" data-i18n="why-label">Fairness</div>
    <h2 data-i18n="why-h2">Bitcoin's Gini is ~0.85 — higher than any country</h2>
    <p class="section-sub" data-i18n="why-sub">Supply = verified humans × 1,000 AEQ. Gini from the live node. Go L1 is the ledger source of truth (not the mirror contract alone).</p>
    <div class="gini-compact">
      <div class="gini-row aeq">
        <span class="gini-label">Aequitas</span>
        <div class="gini-bar-wrap"><div class="gini-bar" id="bar-aeq" style="width:9%"></div></div>
        <span class="gini-val" id="val-aeq" style="color:var(--gold)">—</span>
      </div>
      <div class="gini-row">
        <span class="gini-label">Bitcoin</span>
        <div class="gini-bar-wrap"><div class="gini-bar" style="width:85%;background:#FF6B6B"></div></div>
        <span class="gini-val" style="color:#FF6B6B">~0.85</span>
      </div>
    </div>
    <a class="section-link" href="/index/score" data-i18n="why-link">Lorenz curve, history and the country ladder →</a>
  </div>
</section>

<section id="people">
  <div class="section-inner">
    <div class="section-label" data-i18n="ppl-label">For people</div>
    <h2 data-i18n="ppl-h2">Six promises to every person</h2>
    <p class="section-sub" data-i18n="ppl-sub">The fairest money has to feel fair first to the person who has little.</p>
    <ol class="ppl-list">
      <li data-i18n="ppl-1"><strong>Your fair share is untouchable.</strong> The first 1,000 AEQ never pay a levy.</li>
      <li data-i18n="ppl-2"><strong>Everyday life costs nothing.</strong> The first 1,000 AEQ you spend each month are free of fees.</li>
      <li data-i18n="ppl-3"><strong>Wages are wages.</strong> Up to 3,000 AEQ a month can be exchanged into euros or dollars without a levy, whatever the money comes from.</li>
      <li data-i18n="ppl-4"><strong>Saving is allowed.</strong> Up to 5,000 AEQ your savings lose nothing.</li>
      <li data-i18n="ppl-5"><strong>Those who have more contribute more.</strong> Savings above 5,000 AEQ pay 0.5 % a month; the 25,000 AEQ limit stays. From 3 October 2026 a payment that would take someone over the limit is refused instead of taken away.</li>
      <li data-i18n="ppl-6"><strong>People always pay less than businesses</strong> for holding and exiting, and everything anyone pays returns to all people equally.</li>
    </ol>
    <div class="biz-rules-h" data-i18n="fee-h">Transfer fee in detail</div>
    <div class="cmp-wrap fee-wrap"><table class="cmp-table fee-table"><thead><tr><th scope="col" data-i18n="fee-col-bal">Payment</th><th scope="col" data-i18n="fee-col-fee">Fee</th></tr></thead><tbody>
      <tr><th scope="row" data-i18n="fee-r1">People: first 1,000 AEQ a month</th><td data-i18n="fee-r1-v">free</td></tr>
      <tr><th scope="row" data-i18n="fee-r2">People: above that</th><td data-i18n="fee-r2-v">0.1 %</td></tr>
      <tr><th scope="row" data-i18n="fee-r3">Businesses to people (wages)</th><td data-i18n="fee-r3-v">free</td></tr>
      <tr><th scope="row" data-i18n="fee-r4">Between businesses, other addresses</th><td data-i18n="fee-r4-v">0.1 %</td></tr>
    </tbody></table></div>
    <p class="note" data-i18n="fee-note">The fee is added on top: the recipient always gets the full amount, so a price of 10 AEQ brings the shop exactly 10 AEQ. There are no surcharges for large balances: wealth is already limited by the 25,000 AEQ cap and the levy on savings above 5,000 AEQ. These rules apply from 26 September 2026.</p>
  </div>
</section>

<section id="ubi">
  <div class="section-inner">
    <div class="section-label" data-i18n="ubi-label">Basic income</div>
    <h2 data-i18n="ubi-h2">Every day, equal shares for everyone</h2>
    <p class="section-sub" data-i18n="ubi-sub">No money is created for the basic income. It is paid only from what the network collects, and everything collected is paid out.</p>
    <div class="card-grid">
      <div class="biz-card"><span class="card-ico"><svg class="ico" aria-hidden="true"><use href="#i-coin"/></svg></span><h3 data-i18n="ubi-c1-h">Start: 1,000 AEQ</h3><p data-i18n="ubi-c1-p">Every verified person receives 1,000 AEQ once when registering: the fair share. The money supply is always verified people × 1,000 AEQ.</p></div>
      <div class="biz-card"><span class="card-ico"><svg class="ico" aria-hidden="true"><use href="#i-clock"/></svg></span><h3 data-i18n="ubi-c2-h">Daily at 20:00</h3><p data-i18n="ubi-c2-p">Every day at 20:00 (Berlin time) the pool is split into equal shares among all verified people. Afterwards it starts again at zero.</p></div>
      <div class="biz-card"><span class="card-ico"><svg class="ico" aria-hidden="true"><use href="#i-chart"/></svg></span><h3 data-i18n="ubi-c3-h">Where it comes from</h3><p data-i18n="ubi-c3-p">Transfer fees (100 %), 30 % of swap fees, the idle-money levy, the 2 % exit levy and anything above the 25,000 AEQ limit.</p></div>
      <div class="biz-card"><span class="card-ico"><svg class="ico" aria-hidden="true"><use href="#i-user"/></svg></span><h3 data-i18n="ubi-c4-h">Who receives it</h3><p data-i18n="ubi-c4-p">Only verified people. Businesses, validators, founders and other addresses receive nothing from it.</p></div>
    </div>
    <p class="note" data-i18n="ubi-note">How large the daily share is depends on how much money moves: the more AEQ circulates, the more flows back to everyone.</p>
  </div>
</section>

<section id="examples">
  <div class="section-inner">
    <div class="section-label" data-i18n="ex-label">Examples</div>
    <h2 data-i18n="ex-h2">What it means in real numbers</h2>
    <p class="section-sub" data-i18n="ex-sub">Four situations, calculated with the rules that apply from 26 September 2026.</p>
    <div class="card-grid">
      <div class="ex-card"><h3 data-i18n="ex-anna-h">Anna lives on the basic income</h3><p data-i18n="ex-anna-p">She has 1,200 AEQ and spends 800 AEQ a month. No fee (below 1,000 a month), no levy (below 5,000), no exit levy.</p><div class="ex-r" data-i18n="ex-anna-r">pays 0 AEQ a month</div></div>
      <div class="ex-card"><h3 data-i18n="ex-ben-h">Ben works in a café</h3><p data-i18n="ex-ben-p">He earns 2,000 AEQ in wages, spends 1,500 AEQ and exchanges 1,000 AEQ into euros for his rent. Fee on the 500 AEQ above his free amount: 0.5 AEQ. Normal swap fee: 1 AEQ. No exit levy: up to 3,000 AEQ a month are free.</p><div class="ex-r" data-i18n="ex-ben-r">pays 1.5 AEQ a month</div></div>
      <div class="ex-card"><h3 data-i18n="ex-clara-h">Clara has 20,000 AEQ</h3><p data-i18n="ex-clara-p">She spends 3,000 AEQ a month and exchanges 5,000 AEQ. Transfers: 2,000 × 0.1 % = 2 AEQ. Idle money: 15,000 × 0.5 % = 75 AEQ. Exchange: 2,000 × 2 % = 40 AEQ (the first 3,000 are free). All of it goes to the basic income, so also to Anna and Ben.</p><div class="ex-r" data-i18n="ex-clara-r">pays 117 AEQ a month</div></div>
      <div class="ex-card warn"><h3 data-i18n="ex-hoard-h">Someone wants to hoard 100,000 AEQ</h3><p data-i18n="ex-hoard-p">As a person: impossible, the limit is 25,000 AEQ. On 400 other addresses of 250 AEQ: 1 % a month = 1,000 AEQ a month. As a “business” without turnover: 98,000 × 1 % = 980 AEQ a month.</p><div class="ex-r" data-i18n="ex-hoard-r">Hoarding pays off in no form (about 24 % a year)</div></div>
    </div>
  </div>
</section>

<section id="business">
  <div class="section-inner">
    <div class="section-label" data-i18n="biz-label">For businesses</div>
    <h2 data-i18n="biz-h2">Accept AEQ, pass it on, pay nothing</h2>
    <p class="section-sub" data-i18n="biz-sub">Businesses may accept, hold and spend AEQ. The rules make money flow through them and back to people: leaving it idle costs, passing it on is free.</p>
    <div class="biz-grid">
      <div class="biz-card"><span class="card-ico"><svg class="ico" aria-hidden="true"><use href="#i-nocard"/></svg></span><h3 data-i18n="biz-b1-h">No card fees</h3><p data-i18n="biz-b1-p">A payment costs the business nothing. Customers spend their first 1,000 AEQ each month without any fee.</p></div>
      <div class="biz-card"><span class="card-ico"><svg class="ico" aria-hidden="true"><use href="#i-wallet"/></svg></span><h3 data-i18n="biz-b2-h">Fee-free wages</h3><p data-i18n="biz-b2-p">Wages paid in AEQ cost nothing. Everyone can exchange up to 3,000 AEQ a month into euros or dollars without a levy.</p></div>
      <div class="biz-card"><span class="card-ico"><svg class="ico" aria-hidden="true"><use href="#i-trend"/></svg></span><h3 data-i18n="biz-b3-h">No growth cap</h3><p data-i18n="biz-b3-p">People can hold at most 25,000 AEQ; businesses have no fixed limit. Up to one and a half months' turnover never costs anything.</p></div>
      <div class="biz-card"><span class="card-ico"><svg class="ico" aria-hidden="true"><use href="#i-bolt"/></svg></span><h3 data-i18n="biz-b4-h">No chargebacks</h3><p data-i18n="biz-b4-p">Once a payment is final on the chain, nobody can take it back. In the beta, preparing one still takes minutes to hours.</p></div>
    </div>
  </div>
</section>

<section id="join">
  <div class="section-inner">
    <div class="section-label" data-i18n="jn-label">How to take part</div>
    <h2 data-i18n="jn-h2">Taking part in the pilot</h2>
    <p class="section-sub" data-i18n="jn-sub">What a bakery, a café or a workshop can do today, without a business account and without risk.</p>
    <div class="steps steps-4">
      <div class="step"><div class="step-num">1</div><div class="step-ico"><svg class="ico" aria-hidden="true"><use href="#i-store"/></svg></div><h3 data-i18n="jn-1-h">Register as a person</h3><p data-i18n="jn-1-p">The owner registers like everyone else. At first, payments go to their own account. No business account is needed for that.</p></div>
      <div class="step"><div class="step-num">2</div><div class="step-ico"><svg class="ico" aria-hidden="true"><use href="#i-qr"/></svg></div><h3 data-i18n="shop-1-h">Show your QR code</h3><p data-i18n="shop-1-p">In the app, tap Receive. The customer scans the code and enters the amount. Both must be registered. In the beta it takes minutes to hours until the money is there; receiving costs the shop nothing.</p></div>
      <div class="step"><div class="step-num">3</div><div class="step-ico"><svg class="ico" aria-hidden="true"><use href="#i-handshake"/></svg></div><h3 data-i18n="jn-3-h">Set your own limit</h3><p data-i18n="jn-3-p">You decide how much you accept, for example up to 20 % of a purchase or up to 500 AEQ a month, and you set your AEQ prices yourself.</p></div>
      <div class="step"><div class="step-num">4</div><div class="step-ico"><svg class="ico" aria-hidden="true"><use href="#i-file"/></svg></div><h3 data-i18n="shop-2-h">Business account when it pays off</h3><p data-i18n="shop-2-p">If AEQ takes off for you, a business account follows: no fixed limit, wages free of charge, reserves free up to one and a half months' turnover.</p></div>
    </div>
    <div class="sybil-blurb" data-i18n="shop-status"><strong>Honestly:</strong> during the beta there is no exchange into euros, so AEQ has no euro value yet. Checkout mode and accounting export are not built yet. Take part for your customers and for the idea, with a limit you set yourself.</div>
  </div>
</section>

<section id="bexamples">
  <div class="section-inner">
    <div class="section-label" data-i18n="bx-label">Costs</div>
    <h2 data-i18n="bx-h2">What it costs a business</h2>
    <p class="section-sub" data-i18n="bx-sub">Two businesses, calculated with the rules that apply from 26 September 2026.</p>
    <div class="split top">
      <div class="chart-card reveal">
        <div class="chart-h" data-i18n="bc-h">What a payment of €100 costs the shop</div>
        <div class="bar-row"><div class="bar-top"><span data-i18n="bc-card">Card payment (typical)</span><strong data-i18n="bc-card-v">€0.30–1.50</strong></div><div class="bar"><i class="b-red" style="width:10%"></i><i class="b-red rng" style="left:10%;width:40%"></i></div></div>
        <div class="bar-row"><div class="bar-top"><span data-i18n="bc-online">Online payment service (typical)</span><strong data-i18n="bc-online-v">€2.50–3.00</strong></div><div class="bar"><i class="b-orange" style="width:83%"></i><i class="b-orange rng" style="left:83%;width:17%"></i></div></div>
        <div class="bar-row aeq"><div class="bar-top"><span>Aequitas</span><strong data-i18n="bc-aeq-v">€0.00</strong></div><div class="bar"><i class="b-green" style="width:2%"></i></div></div>
        <p class="chart-note" data-i18n="bc-note">Typical merchant fees in Europe. At Aequitas the customer adds the 0.1 % fee on top, so the shop receives the full price. Exchanging AEQ into euros costs businesses 2 %, except for what they paid in themselves.</p>
      </div>
      <div class="chart-card reveal">
        <div class="chart-h" data-i18n="cf-h">Where a café's 3,000 AEQ go each month</div>
        <div class="flow-bar"><i class="fb1" style="width:50%"></i><i class="fb2" style="width:26.7%"></i><i class="fb3" style="width:20%"></i><i class="fb4" style="width:3.3%"></i></div>
        <ul class="flow-leg">
          <li><span class="dot fb1"></span><span data-i18n="cf-l1">Wages 1,500 · free</span></li>
          <li><span class="dot fb2"></span><span data-i18n="cf-l2">Supplier 800 · 0.1 % = 0.8</span></li>
          <li><span class="dot fb3"></span><span data-i18n="cf-l3">Owner 600 · free</span></li>
          <li><span class="dot fb4"></span><span data-i18n="cf-l4">Reserve 100 · no levy</span></li>
        </ul>
        <div class="chart-res" data-i18n="cf-r">Costs per month: 0.8 AEQ</div>
      </div>
    </div>
    <div class="card-grid mt">
      <div class="ex-card warn"><h3 data-i18n="ex-market-h">A supermarket that hoards</h3><p data-i18n="ex-market-p">40,000 AEQ of purchases every month, but 200,000 AEQ stay in the account. Free up to 60,000 (1.5 months' turnover), 0.5 % on the next 60,000 up to 3 months' turnover, 1 % on the 80,000 above. A normal reserve of two months would cost only 100 AEQ a month.</p><div class="ex-r" data-i18n="ex-market-r">pays 1,900 AEQ a month into the basic income</div></div>
    </div>
  </div>
</section>

<section id="rules">
  <div class="section-inner">
    <div class="section-label" data-i18n="ru-label">Rules</div>
    <h2 data-i18n="ru-h2">The rules for business accounts</h2>
    <p class="section-sub" data-i18n="ru-sub">They apply from 26 September 2026. Every levy goes 100 % to the basic income, equally to every person.</p>
    <div class="biz-rules">
      <div class="biz-row"><span class="biz-k" data-i18n="biz-r1-k">Idle money</span><span class="biz-v" data-i18n="biz-r1-v">Up to 1.5 months' turnover (at least 2,000 AEQ): free · up to 3 months' turnover: 0.5 % per month on the part above · beyond that: 1 % per month · a person's first business never pays more than the person would (until 3 Oct 2026 only in its first six months, from then permanently)</span></div>
      <div class="biz-row"><span class="biz-k" data-i18n="biz-r2-k">What counts as turnover</span><span class="biz-v" data-i18n="biz-r2-v">The average of the last 90 days, or of the last 12 months if that is higher (for seasonal businesses). Purchases count up to 9,000 AEQ per person and quarter. Between businesses the surplus counts; from 3 Oct 2026 also each paying business up to 9,000 AEQ per quarter, whichever is higher, so passing AEQ on to suppliers costs nothing. Wages, your own payments and exchanges into AEQ do not count.</span></div>
      <div class="biz-row"><span class="biz-k" data-i18n="biz-r3-k">Exit to euro or dollar</span><span class="biz-v" data-i18n="biz-r3-v">2 % levy. What you exchanged into AEQ yourself goes back free. People: also 3,000 AEQ a month free</span></div>
      <div class="biz-row"><span class="biz-k" data-i18n="biz-r4-k">Business to business</span><span class="biz-v" data-i18n="biz-r4-v">0.1 %</span></div>
      <div class="biz-row"><span class="biz-k" data-i18n="biz-r5-k">Where it goes</span><span class="biz-v" data-i18n="biz-r5-v">Every levy goes 100 % to the basic income, equally to every person</span></div>
      <div class="biz-row"><span class="biz-k" data-i18n="biz-r6-k">Public</span><span class="biz-v" data-i18n="biz-r6-v">Name, category and number of responsible people are visible in the explorer. An account can only be closed when it is empty; the balance is paid out to people beforehand, free of fees.</span></div>
    </div>
    <details class="age-details"><summary class="biz-rules-h" data-i18n="age-h">What counts as turnover?</summary>
    <div class="biz-rules">
      <div class="biz-row"><span class="biz-k" data-i18n="age-r1-k">Purchases by people</span><span class="biz-v" data-i18n="age-r1-v">up to 9,000 AEQ per person and quarter</span></div>
      <div class="biz-row"><span class="biz-k" data-i18n="age-r2-k">Payments from other businesses</span><span class="biz-v" data-i18n="age-r2-v">the surplus: income from businesses minus payments to businesses; from 3 Oct 2026 at least each paying business up to 9,000 AEQ per quarter</span></div>
      <div class="biz-row"><span class="biz-k" data-i18n="age-r3-k">Businesses with shared responsible people</span><span class="biz-v" data-i18n="age-r3-v">do not count for each other</span></div>
      <div class="biz-row"><span class="biz-k" data-i18n="age-r4-k">Wages, withdrawals, your own payments, other addresses, exchange into AEQ</span><span class="biz-v" data-i18n="age-r4-v">do not count</span></div>
    </div>
    <p class="note" data-i18n="age-note">Turnover is the average of the last 90 days, or of the last 12 months if that is higher, so a seasonal business keeps its reserve after the season. A new business is averaged over at least 30 days. Between businesses the surplus counts; from 3 October 2026 each paying business also counts up to 9,000 AEQ per quarter, so passing AEQ on to suppliers no longer lowers the allowance. A circle between friendly firms gains at most that cap per firm, and every firm needs a verified person behind it. A person's first business never pays more than that person would: one shared 5,000 AEQ allowance and one shared 25,000 AEQ limit (until 3 October 2026 only in its first six months, once per person every 12 months).</p>
    </details>
    <div class="biz-live"><span><span data-i18n="biz-live-from">Rules apply from</span> <strong id="biz-from">—</strong></span><span><span data-i18n="biz-live-count">Registered businesses</span>: <strong id="biz-count">—</strong></span></div>
    <a class="section-link" href="https://github.com/hanoi96international-gif/Aequitas/blob/main/docs/UNTERNEHMEN_KONZEPT.md" rel="noopener" data-i18n="biz-link">Read the full concept →</a>
  </div>
</section>

<section id="loopholes">
  <div class="section-inner">
    <div class="section-label" data-i18n="lh-label">Protection against abuse</div>
    <h2 data-i18n="lh-h2">Who is a business? We don't need to know.</h2>
    <p class="section-sub" data-i18n="lh-sub">A decentralised network cannot check whether a real company stands behind an account, and it should not have to: no registry, no authority, no gatekeeper. Instead, hoarding is expensive in every form and passing money on is cheap in every form. Registering as a business only pays off for those whose money really flows.</p>
    <details class="lh-details"><summary class="biz-rules-h" data-i18n="lh-list-h">Every workaround we found, and why it fails</summary>
    <ul class="lh-list">
      <li data-i18n="lh-1"><strong>Registering as a business to get around the 25,000 limit.</strong> Without real turnover a business pays 1 % a month on everything above 2,000 AEQ, twice as much as a person. A person's first business shares one 5,000 AEQ allowance and one 25,000 AEQ limit with that person.</li>
      <li data-i18n="lh-2"><strong>Sending money in circles between your own or friendly firms to inflate turnover.</strong> Your own firms do not count for each other. Between other firms each paying firm counts for at most 9,000 AEQ per quarter, and money sent back cancels what was counted: a circle gains little and needs a real person behind every firm.</li>
      <li data-i18n="lh-3"><strong>Paying money in yourself or through the owner.</strong> Payments from a business's own responsible people do not count as turnover.</li>
      <li data-i18n="lh-4"><strong>Friends who buy and get the money back.</strong> Each person counts at most 9,000 AEQ per quarter per business, and whatever the business pays back to that same person cancels it. The money would have to go back through other people, every quarter, publicly visible.</li>
      <li data-i18n="lh-5"><strong>Founding many firms for many free amounts.</strong> At most 3 business accounts per person, so at most 6,000 AEQ free.</li>
      <li data-i18n="lh-6"><strong>Paying yourself as an “employee”.</strong> Payments to responsible people count as withdrawals, not wages.</li>
      <li data-i18n="lh-7"><strong>Fake wages to friends who exchange and hand back cash.</strong> Exchanges are free of the exit levy only up to 3,000 AEQ per person and month, and wage totals are public.</li>
      <li data-i18n="lh-8"><strong>Parking money in the liquidity pool.</strong> Only people can provide liquidity.</li>
      <li data-i18n="lh-9"><strong>A smart contract as a hiding place.</strong> Contracts are other addresses: at most 250 AEQ, 1 % a month.</li>
    </ul>
    </details>
    <div class="sybil-blurb" data-i18n="lh-honest"><strong>What honestly remains:</strong> no money system in the world can stop many real people from colluding. Here every known collusion costs more than it saves, or is limited to small amounts. Business turnover and wage totals are public, so unusual patterns stand out. Anyone who finds a new gap reports it, and the rules are adjusted.</div>
  </div>
</section>

<section id="roadmap">
  <div class="section-inner">
    <div class="section-label" data-i18n="rm-label">Roadmap</div>
    <h2 data-i18n="rm-h2">What comes next</h2>
    <ol class="rm-list">
      <li class="now"><h3 data-i18n="rm-1-h">Now: Beta</h3><p data-i18n="rm-1-p">Registration with a live face check. During the beta a single matching service run by the operator decides, with at most 25 new registrations a day; independent services are the next step. 1,000 AEQ start, basic income every day.</p></li>
      <li><h3 data-i18n="rm-2-h">26 September 2026</h3><p data-i18n="rm-2-p">The economy rules take effect: three account types, idle-money levy, exit levy, fee-free monthly amounts for people.</p></li>
      <li><h3 data-i18n="rm-3-h">App for shops</h3><p data-i18n="rm-3-p">Checkout mode with QR code and accounting export.</p></li>
      <li><h3 data-i18n="rm-4-h">Pilot town</h3><p data-i18n="rm-4-p">5–10 shops (café, bakery, farm shop, hairdresser, workshop) for three months. Measured: how much stays in circulation, how much leaves, how much reaches the basic income.</p></li>
      <li><h3 data-i18n="rm-5-h">Legal review and real stable coin</h3><p data-i18n="rm-5-p">Before real money: review under the EU crypto regulation (MiCA) and a regulated euro stable coin instead of the test currency tUSD. Only then open more widely.</p></li>
      <li><h3 data-i18n="rm-6-h">Long term: iris scan</h3><p data-i18n="rm-6-p">To truly guarantee 1 person = 1 registration, Aequitas will rely on the iris scan in the long run. How it can be implemented is being worked on now; no date is promised.</p></li>
    </ol>
  </div>
</section>

<section id="open">
  <div class="section-inner">
    <div class="section-label" data-i18n="op-label">Honestly</div>
    <h2 data-i18n="op-h2">What is not finished yet</h2>
    <ul class="op-list">
      <li data-i18n="op-1"><strong>Test currency only.</strong> Today tUSD is the only currency to exchange into; there is no real euro or dollar exit yet.</li>
      <li data-i18n="op-2"><strong>Legal review pending.</strong> Whether AEQ and the built-in exchange fall under the EU crypto regulation MiCA must be checked before real money.</li>
      <li data-i18n="op-3"><strong>Exchange-rate risk.</strong> While AEQ is small, its price fluctuates. For cautious shops, immediate exchange is the answer.</li>
      <li data-i18n="op-4"><strong>Taxes.</strong> For businesses, AEQ income is business income at its euro value on the day of payment.</li>
      <li data-i18n="op-5"><strong>The numbers are starting values.</strong> 2,000 AEQ base amount, 1.5 and 3 months' turnover, 0.5 %/1 %, 2 %, 1,000 and 3,000 a month: measured in the pilot town, then adjusted.</li>
      <li data-i18n="op-6"><strong>The face check is an interim step.</strong> A live face check on the phone makes duplicates much harder, but it cannot yet prove 1 person = 1 registration beyond doubt. That is why we are working on the iris scan; how exactly it will be implemented is still open.</li>
    </ul>
    <div class="sybil-blurb" data-i18n="sybil-blurb"><strong>Sybil / protection:</strong> Beta status: one operator runs the only matching service and the only block producer; other nodes cannot yet verify the face check themselves. live face check by independent matching services whose majority must agree (since 3 Oct 2026 only one is running, with at most 25 new registrations per day) + signed attestations + on-chain nullifier, spent once. Since the restart on 30 Sep 2026 every account has passed this check. Named limits: the matching threshold is not yet calibrated on real captures; only the glance task is binding for liveness, so advanced deepfakes remain a residual risk; each service holds the whole 64-byte sketch, the split mode (<code>MPC</code>) is not yet authoritative. Long term, Aequitas will rely on iris scans to truly guarantee one person, one registration. How that can be implemented reliably and privacy-preserving is being worked on now; hardware and timing are not decided yet.</div>
  </div>
</section>

<section id="faq">
  <div class="section-inner">
    <div class="section-label" data-i18n="faq-label">Questions</div>
    <h2 data-i18n="faq-h2">Frequently asked</h2>
    <div class="faq">
      <details><summary data-i18n="faq-q1">Why don't businesses simply get dollars only?</summary><p data-i18n="faq-a1">Then every purchase would be a sale of AEQ. There would hardly be buyers, and the price, and with it the basic income, would keep falling. Circulation only happens if businesses can pass AEQ on themselves: to staff, suppliers and other businesses.</p></details>
      <details><summary data-i18n="faq-q2">What changes for me as a person on 26 September 2026?</summary><p data-i18n="faq-a2">For most people nothing, or it gets cheaper: the first 1,000 AEQ you spend each month become free of fees, and the levy on idle money applies only above 5,000 AEQ.</p></details>
      <details><summary data-i18n="faq-q3">Is anything burned?</summary><p data-i18n="faq-a3">No. Every fee and every levy goes 100 % to the basic income and returns to all verified people in equal shares.</p></details>
      <details><summary data-i18n="faq-q4">Can a business receive the basic income or vote?</summary><p data-i18n="faq-a4">No. Basic income, vote and the fair share belong only to verified people. Behind every business account stand one to ten verified people who are responsible for it.</p></details>
      <details><summary data-i18n="faq-q5">What is an “other address”?</summary><p data-i18n="faq-a5">Every address that is neither a verified person nor a business: a visitor's wallet, a tip jar, a simple contract. It may hold at most 250 AEQ and pays 1 % a month.</p></details>
      <details><summary data-i18n="faq-q6">Why do rules per person work here?</summary><p data-i18n="faq-a6">Every person exists exactly once at Aequitas. A free amount per person cannot be multiplied with more accounts. No other money can do that.</p></details>
      <details><summary data-i18n="faq-q7">Has money like this ever worked?</summary><p data-i18n="faq-a7">Yes. Wörgl (Austria, 1932) had money that lost 1 % a month; it circulated so fast that the town built roads and bridges with it until the national bank banned it. The Chiemgauer (Bavaria, since 2003) has a circulation levy and hundreds of shops. The WIR Bank (Switzerland, since 1934) runs settlement money between businesses.</p></details>
      <details><summary data-i18n="faq-q8">Why aren't the limits tied to the dollar?</summary><p data-i18n="faq-a8">Because fairness is about each person's share of all the money, not about dollar amounts. The average person always holds exactly one fair share (1,000 AEQ), and every limit is a multiple of it. A dollar link would need a price source that someone could push, and a rising price would quietly tighten the limits. Only the monthly allowances depend on how much of life is paid in AEQ: after the pilot town, the fee-free monthly amount and the exchange allowance are to follow what the median person really spends each month, never less than 1× the fair share.</p></details>
      <details><summary data-i18n="faq-q9">Is my wallet protected against quantum computers?</summary><p data-i18n="faq-a9">Yes, once it is set up. Your wallet records once the fingerprint of a quantum-safe key (ML-DSA, FIPS 204) derived from your seed phrase. Should a quantum computer one day break today's wallet keys, this record proves the wallet is yours. Wallets created or imported with the phrase in the Aequitas app (version 1.23.2 or later) do this automatically. Older wallets, and wallets used through MetaMask or WalletConnect, need the seed phrase once on the “Quantum protection” card in the app: it stays on the phone, is never sent and is not stored. Why not without the phrase? A quantum computer could compute today's wallet key from your address, so the protection has to come from the phrase, which it cannot compute. You do not need to back up anything new.</p></details>
    </div>
  </div>
</section>

<section id="qschutz">
  <div class="section-inner">
    <div class="center-head reveal">
      <div class="section-label" data-i18n="qs-label">Quantum protection</div>
      <h2 data-i18n="qs-h2">Your wallet, safe against quantum computers</h2>
    </div>
    <div class="fn3">
      <div class="fn reveal"><div class="fn-ico"><svg class="ico" aria-hidden="true"><use href="#i-shield"/></svg></div><div class="fn-n">1</div><h3 data-i18n="qs-c1-h">What it does</h3><p data-i18n="qs-c1-p">Your wallet records once the fingerprint of a quantum-safe key (ML-DSA, FIPS 204). Should a quantum computer one day break today's wallet keys, this record proves the wallet is yours.</p></div>
      <div class="fn reveal"><div class="fn-ico"><svg class="ico" aria-hidden="true"><use href="#i-phone"/></svg></div><div class="fn-n">2</div><h3 data-i18n="qs-c2-h">Who is protected automatically</h3><p data-i18n="qs-c2-p">Wallets created or imported with the seed phrase in the Aequitas app (version 1.23.2 or later) are protected without you doing anything. Older wallets and wallets used through MetaMask or WalletConnect need the seed phrase <strong>once</strong> on the “Quantum protection” card.</p></div>
      <div class="fn reveal"><div class="fn-ico"><svg class="ico" aria-hidden="true"><use href="#i-lock"/></svg></div><div class="fn-n">3</div><h3 data-i18n="qs-c3-h">Why the phrase is needed</h3><p data-i18n="qs-c3-p">A quantum computer could compute today's wallet key from your address – but not your seed phrase. So the quantum-safe key comes from the phrase. It stays on your phone, is never sent and is not stored. You do not need to back up anything new.</p></div>
    </div>
  </div>
</section>

<section id="qtresor">
  <div class="section-inner">
    <div class="reveal">
      <div class="section-label" data-i18n="qt-label">Quantum-safe vault</div>
      <h2 data-i18n="qt-h2">The vault: money only a quantum-safe key can move</h2>
      <p class="section-sub" data-i18n="qt-p1">The vault is a second address of your own. Anything in it can only be spent with your quantum-safe key, which the app derives from your seed phrase and keeps on your phone. Even someone who one day cracks today's wallet key cannot touch it. Deposits and transfers work today.</p>
      <p class="section-sub" data-i18n="qt-p2"><strong>Good to know:</strong> as long as your human status stays with your wallet, the vault counts as an ordinary address and can hold at most 250 AEQ. If you want, you can move your human status into the vault later (face check once; with your recovery code immediately, otherwise after 14 days). Then your basic income arrives there and the limit no longer applies. <strong>Today this is not necessary</strong>: no quantum computer can break wallet keys yet.</p>
    </div>
  </div>
</section>

<section id="qgeld">
  <div class="section-inner">
    <div class="center-head reveal">
      <div class="section-label" data-i18n="qg-label">Quantum money</div>
      <h2 data-i18n="qg-h2">Our goal: money that physics makes impossible to copy</h2>
    </div>
    <div class="fn3">
      <div class="fn reveal"><div class="fn-ico"><svg class="ico" aria-hidden="true"><use href="#i-cpu"/></svg></div><div class="fn-n">1</div><h3 data-i18n="qg-c1-h">The idea</h3><p data-i18n="qg-c1-p">A quantum money note is made of qubits in random states. Quantum physics forbids copying an unknown quantum state (no-cloning theorem). Whoever tries to copy a note destroys the information that makes it genuine – the forgery fails the check.</p></div>
      <div class="fn reveal"><div class="fn-ico"><svg class="ico" aria-hidden="true"><use href="#i-users"/></svg></div><div class="fn-n">2</div><h3 data-i18n="qg-c2-h">Checked decentrally</h3><p data-i18n="qg-c2-p">No central bank keeps the secret. The secret of each note is split among the validators of the network, each holding only one share. The chain itself decides whether a note is genuine; each node checks it on its own.</p></div>
      <div class="fn reveal"><div class="fn-ico"><svg class="ico" aria-hidden="true"><use href="#i-layers"/></svg></div><div class="fn-n">3</div><h3 data-i18n="qg-c3-h">Two variants</h3><p data-i18n="qg-c3-p"><strong>Variant W</strong>: a note made of quantum states. Physics forbids copying it, but today's chips hold it only for microseconds, so it remains a laboratory demonstration. <strong>Variant S</strong>: a token measured immediately. Afterwards it is ordinary data, protected by secret bases, a threshold of independent preparers and the chain, which redeems it only once. Variant S is what runs on the main network. Next: <strong>Way C</strong> – the holder measures single photons herself with a receiver. Then physics itself makes the token impossible to copy.</p></div>
    </div>
  </div>
</section>

<section id="qerster">
  <div class="section-inner">
    <div class="reveal">
      <div class="section-label" data-i18n="qe-label">17 November 2026</div>
      <h2 data-i18n="qe-h2">The first real quantum token on the main network</h2>
      <p class="section-sub" data-i18n="qe-p1">On 17 November 2026 an IBM quantum computer (ibm_fez) prepared and measured 1,680 qubits – with 1 error in 794 matching positions. The Aequitas main network issued the token from it, backed by 1 AEQ. Presented a second time at the wrong acceptance point, the chain itself <strong>rejected</strong> it. The honest presentation was <strong>accepted</strong>, and the value went where it belonged.</p>
      <p class="section-sub" data-i18n="qe-p2"><strong>Honestly:</strong> this was a demonstration. Preparation and measurement ran in the same IBM circuit, there was only one validator, and no independent review exists yet. Today's quantum chips hold a note for only microseconds, so money you can carry needs better quantum memories. Next steps: several independent validators, an external review and a pilot with partners.</p>
    </div>
  </div>
</section>

<section id="qnachweis">
  <div class="section-inner">
    <div class="reveal">
      <div class="section-label" data-i18n="qn-label">21 November 2026</div>
      <h2 data-i18n="qn-h2">Separate roles and a public proof</h2>
      <p class="section-sub" data-i18n="qn-p1">Holder, issuer and acceptance point are separate. In the Aequitas app the holder orders her token, collects it directly from the validators and presents it as a QR code; the issuer never sees her key or her measurement results. The app can also act as an acceptance point itself.</p>
      <p class="section-sub" data-i18n="qn-p2">On 21 November 2026 an IBM quantum computer (ibm_kingston) prepared a token on the main network. After it was redeemed, the validator disclosed its preparation: anyone can recompute that it matches the issuance exactly – 0 errors in 540 matching positions. The chain rejected the double presentation.</p>
      <p class="section-sub" data-i18n="qn-p3"><strong>New:</strong> the holder can encrypt her measurement bases to the validators, so not even the issuer knows where she will redeem. This takes effect once every validator measures on its own. <strong>Honestly:</strong> a single validator is still at work, and the proof shows that the preparation was fixed in advance – not that a quantum computer measured. Only several independent validators help against that.</p>
    </div>
  </div>
</section>

<section id="qapp">
  <div class="section-inner">
    <div class="reveal">
      <div class="section-label" data-i18n="qa-label">22 November 2026</div>
      <h2 data-i18n="qa-h2">First quantum money redeemed entirely through the app</h2>
      <p class="section-sub" data-i18n="qa-p1">For the first time the whole path ran through the Aequitas app: the holder ordered her token in the app, an IBM quantum computer (ibm_marrakesh) prepared it – 0 errors in 585 matching positions –, the app collected it from the validator, checked it against the chain itself, bound it to an acceptance point and presented it as a QR code.</p>
      <p class="section-sub" data-i18n="qa-p2">The acceptance point – also the app – scanned the presentation and recomputed 301 positions of the sample: 0 errors. Independently, the chain ruled <strong>redeemed</strong>, and the 1 AEQ backing went to the acceptance point. Presented a second time, the same token was refused. All details are recorded in the <a href="https://github.com/hanoi96international-gif/Aequitas/blob/main/docs/QUANTENGELD_S_2026-11-22.md">public proof</a>.</p>
      <p class="section-sub" data-i18n="qa-p3"><strong>Honestly:</strong> the token consists of stored measurement data, not quantum states in your hand – protection comes from secret bases, the sample and the chain. And a single validator is still at work. The next step is several independent validators that measure on their own.</p>
    </div>
  </div>
</section>
<section id="qwegb">
  <div class="section-inner">
    <div class="center-head reveal">
      <div class="section-label" data-i18n="qb-label">From 27 November 2026</div>
      <h2 data-i18n="qb-h2">Your phone as a quantum preparer</h2>
    </div>
    <div class="fn3">
      <div class="fn reveal"><div class="fn-ico"><svg class="ico" aria-hidden="true"><use href="#i-phone"/></svg></div><div class="fn-n">1</div><h3 data-i18n="qb-c1-h">Anyone can prepare</h3><p data-i18n="qb-c1-p">Every registered person can sign up in the app as a preparer, with a free IBM Quantum account. For each token the chain draws the preparers by public lottery (drand). The issuer chooses no one and is never drawn itself.</p></div>
      <div class="fn reveal"><div class="fn-ico"><svg class="ico" aria-hidden="true"><use href="#i-cpu"/></svg></div><div class="fn-n">2</div><h3 data-i18n="qb-c2-h">Runs by itself</h3><p data-i18n="qb-c2-p">With the next app version, preparers and issuers tap “Continue automatically” once. While the page is open, the app answers, confirms and opens by itself. Only issuing value is confirmed by a person.</p></div>
      <div class="fn reveal"><div class="fn-ico"><svg class="ico" aria-hidden="true"><use href="#i-shield"/></svg></div><div class="fn-n">3</div><h3 data-i18n="qb-c3-h">A deposit against fraud</h3><p data-i18n="qb-c3-p">From 27 Nov 2026, 09:00 UTC, the holder deposits the backing plus 10 % when binding. If the other acceptance point proves a double presentation, the deposit goes to it. Otherwise it returns 7 days after the end.</p></div>
    </div>
    <p class="section-sub reveal" data-i18n="qb-p"><strong>Honestly:</strong> this has not yet run on real phones. The pilot needs at least 21 registered preparers for 4 of 7. Whoever prepares a section – and their quantum provider – knows it. Protection comes from fewer than 4 of the 7 working together. <strong>Join:</strong> app → Quantum money → “Sign up as preparer”.</p>
    <p class="section-sub reveal" id="qb-zaehler" hidden><span data-i18n="qb-z-gemeldet">Signed up as preparers</span>: <strong id="qb-gemeldet">–</strong> · <span data-i18n="qb-z-los">already in the lottery</span>: <strong id="qb-imlos">–</strong> · <span data-i18n="qb-z-ziel">needed for the pilot</span>: <strong>21</strong> · <a href="https://github.com/hanoi96international-gif/Aequitas/blob/main/docs/PILOT_PRAEPARATORINNEN_GESUCHT.md" rel="noopener" data-i18n="qb-z-mitmachen">How to join</a></p>
  </div>
</section>

<section id="disclaimer" style="padding-top:40px;padding-bottom:40px">
  <div class="disclaimer-card">
    <h3 data-i18n="disc-title">Beta notice</h3>
    <p data-i18n="disc-body">Beta: the proof server refuses any registration without the signed attestation of the matching services (currently one) — a second phone no longer gives the same face a second account. Since the restart on 30 Sep 2026 this holds for every account; everyone registered before has to register again. Error rates are not calibrated (that needs ~1,000 impostor pairs). Liveness: only the glance task is binding today; colour flashes, pulse and parallax are measured but do not decide yet. Read “one human, one account” as “checked, with named limits” — not as “impossible to circumvent.” Long term, Aequitas will rely on iris scans to truly guarantee one person, one registration. How that can be implemented reliably and privacy-preserving is being worked on now; hardware and timing are not decided yet.</p>
    <p data-i18n="beta-why"><strong>What the beta is for:</strong> it tests whether a person can be recognised again without anyone keeping their picture or a whole face template. The photo and the full face description are deleted within seconds; each matching service keeps only a 64-byte sketch (512 yes/no values) from which the face cannot be reconstructed, but which still recognises a second registration by the same person. This is the groundwork for the iris scan, which is meant to work on the same principle. <strong>Where it stands today:</strong> each service still holds the whole sketch; splitting it so that no service holds it whole is built and tested but not yet active, and error rates are not yet calibrated.</p>
    <p class="oss-line" data-i18n="oss-line"><strong>Open source:</strong> Core chain public · identity/proof services partly private during the beta.</p>
  </div>
</section>

</main>

<footer>
  <div class="footer-links">
    <a href="/register" data-i18n="nav-register">Register</a>
    <a href="/explorer" data-i18n="tw-ex-h">Block explorer</a>
    <a href="/index/score" data-i18n="tw-eq-h">Equality score</a>
    <a href="/network" data-i18n="nav-network">Network</a>
    <a href="/exchange" data-i18n="nav-exchange">Exchange</a>
    <a href="/network/node" data-i18n="foot-guide">Run a node</a>
    <a href="/network/verifier" data-i18n="foot-verifier">Run a verifier</a>
    <a href="https://github.com/hanoi96international-gif/Aequitas">GitHub</a><!--LEGAL_LINKS-->
    <a href="https://x.com/AequitasMoney" target="_blank" rel="noopener noreferrer" class="social"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M18.244 2.25h3.308l-7.227 8.26 8.502 11.24H16.17l-5.214-6.817L4.99 21.75H1.68l7.73-8.835L1.254 2.25H8.08l4.713 6.231zm-1.161 17.52h1.833L7.084 4.126H5.117z"/></svg>@AequitasMoney</a>
    <a href="https://t.me/aequitasmoney" target="_blank" rel="noopener noreferrer" class="social"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M11.944 0A12 12 0 0 0 0 12a12 12 0 0 0 12 12 12 12 0 0 0 12-12A12 12 0 0 0 12 0a12 12 0 0 0-.056 0zm4.962 7.224c.1-.002.321.023.465.14a.506.506 0 0 1 .171.325c.016.093.036.306.02.472-.18 1.898-.962 6.502-1.36 8.627-.168.9-.499 1.201-.82 1.23-.696.065-1.225-.46-1.9-.902-1.056-.693-1.653-1.124-2.678-1.8-1.185-.78-.417-1.21.258-1.91.177-.184 3.247-2.977 3.307-3.23.007-.032.014-.15-.056-.212s-.174-.041-.249-.024c-.106.024-1.793 1.14-5.061 3.345-.48.33-.913.49-1.302.48-.428-.008-1.252-.241-1.865-.44-.752-.245-1.349-.374-1.297-.789.027-.216.325-.437.893-.663 3.498-1.524 5.83-2.529 6.998-3.014 3.332-1.386 4.025-1.627 4.476-1.635z"/></svg>Telegram</a>
  </div>
  <p>Aequitas Chain · <span>aequitas.digital</span> · <span data-i18n="foot-launched">Restarted at zero on 15 Nov 2026</span> · <span data-i18n="foot-phase">Beta</span></p>
  <p style="margin-top:6px">"<em data-i18n="foot-quote">Money exists because people exist. Nothing more, nothing less.</em>"</p>
</footer>

<script src="/landing.js"></script>
</body>
</html>`

// ecoDiagramm: der Kreislauf als Grafik, auf der Startseite (Abschnitt
// "kreis") und auf der Seite "So funktioniert's" (Abschnitt "economy").
const ecoDiagramm = `    <div class="eco-wrap">
    <svg class="eco-svg eco-svg-h" viewBox="0 0 760 410" role="img" aria-label="One cycle, three roles" xmlns="http://www.w3.org/2000/svg">
      <defs>
        <marker id="eco-a1" markerWidth="10" markerHeight="8" refX="8" refY="4" orient="auto"><polygon points="0 0, 10 4, 0 8" fill="#5B8CFF"/></marker>
        <marker id="eco-a2" markerWidth="10" markerHeight="8" refX="8" refY="4" orient="auto"><polygon points="0 0, 10 4, 0 8" fill="#3DDC97"/></marker>
        <marker id="eco-a3" markerWidth="10" markerHeight="8" refX="8" refY="4" orient="auto"><polygon points="0 0, 10 4, 0 8" fill="#F5A524"/></marker>
        <marker id="eco-a4" markerWidth="10" markerHeight="8" refX="8" refY="4" orient="auto"><polygon points="0 0, 10 4, 0 8" fill="#9AA3B5"/></marker>
      </defs>
      <path class="flow" d="M200 92 Q380 30 560 92" fill="none" stroke="#5B8CFF" stroke-width="2.5" marker-end="url(#eco-a1)"/>
      <text x="380" y="46" text-anchor="middle" font-size="14" font-weight="700" fill="#5B8CFF" data-i18n="eco-svg-buy">purchases</text>
      <path class="flow" d="M560 150 Q380 210 200 150" fill="none" stroke="#F5A524" stroke-width="2.5" marker-end="url(#eco-a3)"/>
      <text x="380" y="206" text-anchor="middle" font-size="14" font-weight="700" fill="#F5A524" data-i18n="eco-svg-wages">wages</text>
      <path class="flow slow" d="M186 166 Q232 282 322 306" fill="none" stroke="#9AA3B5" stroke-width="1.6" stroke-dasharray="5 6" marker-end="url(#eco-a4)"/>
      <path class="flow slow" d="M574 166 Q528 282 438 306" fill="none" stroke="#9AA3B5" stroke-width="1.6" stroke-dasharray="5 6" marker-end="url(#eco-a4)"/>
      <text x="380" y="258" text-anchor="middle" font-size="12" fill="#9AA3B5" data-i18n="eco-svg-levies">idle money · exit · fees</text>
      <path class="flow" d="M328 336 Q60 360 78 152" fill="none" stroke="#3DDC97" stroke-width="3" marker-end="url(#eco-a2)"/>
      <text x="180" y="394" text-anchor="middle" font-size="13" font-weight="800" fill="#3DDC97" data-i18n="eco-svg-daily">daily, equal for all</text>
      <circle cx="140" cy="120" r="62" fill="rgba(91,140,255,0.12)" stroke="#5B8CFF" stroke-width="2"/>
      <use href="#i-users" x="114" y="94" width="52" height="52" color="#5B8CFF"/>
      <text x="140" y="208" text-anchor="middle" font-size="15" font-weight="800" fill="#E8EAF0" data-i18n="eco-svg-people">People</text>
      <circle cx="620" cy="120" r="62" fill="rgba(245,165,36,0.12)" stroke="#F5A524" stroke-width="2"/>
      <use href="#i-store" x="594" y="94" width="52" height="52" color="#F5A524"/>
      <text x="620" y="208" text-anchor="middle" font-size="15" font-weight="800" fill="#E8EAF0" data-i18n="eco-svg-biz">Businesses</text>
      <circle cx="380" cy="318" r="52" fill="rgba(61,220,151,0.14)" stroke="#3DDC97" stroke-width="2"/>
      <use href="#i-coins" x="358" y="296" width="44" height="44" color="#3DDC97"/>
      <text x="380" y="394" text-anchor="middle" font-size="13" font-weight="800" fill="#E8EAF0" data-i18n="eco-svg-ubi">Basic income</text>
    </svg>
    <svg class="eco-svg eco-svg-v" viewBox="0 0 390 540" role="img" aria-label="One cycle, three roles" xmlns="http://www.w3.org/2000/svg">
      <defs>
        <marker id="eco-b1" markerWidth="10" markerHeight="8" refX="8" refY="4" orient="auto"><polygon points="0 0, 10 4, 0 8" fill="#5B8CFF"/></marker>
        <marker id="eco-b2" markerWidth="10" markerHeight="8" refX="8" refY="4" orient="auto"><polygon points="0 0, 10 4, 0 8" fill="#3DDC97"/></marker>
        <marker id="eco-b3" markerWidth="10" markerHeight="8" refX="8" refY="4" orient="auto"><polygon points="0 0, 10 4, 0 8" fill="#F5A524"/></marker>
        <marker id="eco-b4" markerWidth="10" markerHeight="8" refX="8" refY="4" orient="auto"><polygon points="0 0, 10 4, 0 8" fill="#9AA3B5"/></marker>
      </defs>
      <path class="flow" d="M158 128 L158 202" fill="none" stroke="#5B8CFF" stroke-width="2.5" marker-end="url(#eco-b1)"/>
      <text x="148" y="170" text-anchor="end" font-size="13" font-weight="700" fill="#5B8CFF" data-i18n="eco-svg-buy">purchases</text>
      <path class="flow" d="M202 208 L202 134" fill="none" stroke="#F5A524" stroke-width="2.5" marker-end="url(#eco-b3)"/>
      <text x="212" y="170" font-size="13" font-weight="700" fill="#F5A524" data-i18n="eco-svg-wages">wages</text>
      <path class="flow slow" d="M180 322 L180 400" fill="none" stroke="#9AA3B5" stroke-width="1.6" stroke-dasharray="5 6" marker-end="url(#eco-b4)"/>
      <path class="flow" d="M126 460 C 20 460, 20 72, 114 72" fill="none" stroke="#3DDC97" stroke-width="3" marker-end="url(#eco-b2)"/>
      <text x="30" y="270" text-anchor="middle" font-size="12" font-weight="800" fill="#3DDC97" transform="rotate(-90 30 270)" data-i18n="eco-svg-daily">daily, equal for all</text>
      <circle cx="180" cy="72" r="54" fill="rgba(91,140,255,0.12)" stroke="#5B8CFF" stroke-width="2"/>
      <use href="#i-users" x="158" y="50" width="44" height="44" color="#5B8CFF"/>
      <text x="244" y="77" text-anchor="start" font-size="14" font-weight="800" fill="#E8EAF0" data-i18n="eco-svg-people">People</text>
      <circle cx="180" cy="266" r="54" fill="rgba(245,165,36,0.12)" stroke="#F5A524" stroke-width="2"/>
      <use href="#i-store" x="158" y="244" width="44" height="44" color="#F5A524"/>
      <text x="244" y="271" text-anchor="start" font-size="14" font-weight="800" fill="#E8EAF0" data-i18n="eco-svg-biz">Businesses</text>
      <circle cx="180" cy="460" r="54" fill="rgba(61,220,151,0.14)" stroke="#3DDC97" stroke-width="2"/>
      <use href="#i-coins" x="160" y="440" width="40" height="40" color="#3DDC97"/>
      <text x="244" y="465" text-anchor="start" font-size="13" font-weight="800" fill="#E8EAF0" data-i18n="eco-svg-ubi">Basic income</text>
    </svg>
    <p class="eco-cap-v"><svg width="34" height="8" aria-hidden="true"><line x1="0" y1="4" x2="34" y2="4" stroke="#9AA3B5" stroke-width="2" stroke-dasharray="5 5"/></svg><span data-i18n="eco-svg-levies">idle money · exit · fees</span></p>
    </div>
`
