// IRMOQ anonim statistika: qabul qiluvçi va ommaviy statistika sahifasi (docs/TELEMETRY.md).
//   POST /v1/event  - irmoq.exe yuboradigan xabar (204)
//   GET  /v1/stats  - jamlanma (JSON)
//   GET  /          - statistika sahifasi
// IP manzil saqlanmaydi; faqat Cloudflare aniqlagan davlat kodi.

const EVENTS = new Set(["install", "check", "run", "pack"]);
const OBJECT_KEYS = new Set(["catalogs", "documents", "registers", "information_registers", "charts_of_accounts",
  "accounting_registers", "reports", "roles", "processors", "journals", "subsystems", "dashboards"]);
const RE = {
  install: /^[0-9a-f]{32}$/,
  project: /^[0-9a-f]{16}$/,
  ver: /^[0-9][0-9A-Za-z.+-]{0,31}$/,
  os: /^[a-z0-9_]{1,16}$/,
  arch: /^[a-z0-9_]{1,16}$/,
  agent: /^[a-z][a-z0-9_-]{0,31}$/,
  tag: /^[a-z][a-z0-9_-]{0,31}$/,
  category: /^[a-z][a-z0-9_]{1,31}$/,
};
const REPO = "Debetuz/irmoqdev";

export default {
  async fetch(request, env, ctx) {
    const url = new URL(request.url);
    try {
      if (request.method === "POST" && url.pathname === "/v1/event") return await ingest(request, env);
      if (request.method === "GET" && url.pathname === "/v1/stats") {
        return json(await stats(env, ctx), { "Cache-Control": "public, max-age=300", "Access-Control-Allow-Origin": "*" });
      }
      if (request.method === "GET" && url.pathname === "/") {
        return new Response(page(await stats(env, ctx)), {
          headers: { "Content-Type": "text/html; charset=utf-8", "Cache-Control": "public, max-age=300" },
        });
      }
      return new Response("not found", { status: 404 });
    } catch (e) {
      return new Response("error", { status: 500 });
    }
  },
};

function json(data, headers = {}) {
  return new Response(JSON.stringify(data), { headers: { "Content-Type": "application/json; charset=utf-8", ...headers } });
}

function bad(msg) {
  return new Response(msg, { status: 400 });
}

async function ingest(request, env) {
  const text = await request.text();
  if (text.length > 2048) return bad("too large");
  let e;
  try {
    e = JSON.parse(text);
  } catch {
    return bad("json");
  }
  if (!e || typeof e !== "object" || e.v !== 1 || !EVENTS.has(e.event) || !RE.install.test(e.install || "")) return bad("fields");
  const opt = (k) => {
    const v = e[k];
    if (v === undefined || v === null || v === "") return "";
    if (typeof v !== "string" || !RE[k].test(v)) throw new Error(k);
    return v;
  };
  let row;
  try {
    row = { project: opt("project"), ver: opt("ver"), os: opt("os"), arch: opt("arch"), agent: opt("agent"), tag: opt("tag"), category: opt("category") };
  } catch (err) {
    return bad("field " + err.message);
  }
  const objects = {};
  if (e.objects && typeof e.objects === "object") {
    for (const [k, v] of Object.entries(e.objects)) {
      if (OBJECT_KEYS.has(k) && Number.isInteger(v) && v > 0 && v <= 100000) objects[k] = v;
    }
  }
  const country = (request.cf && typeof request.cf.country === "string" && /^[A-Z]{2}$/.test(request.cf.country)) ? request.cf.country : "";
  await env.DB.prepare(
    "INSERT INTO events (ts, event, install, project, ver, os, arch, agent, tag, category, objects, country) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12)"
  ).bind(new Date().toISOString(), e.event, e.install, row.project || null, row.ver, row.os, row.arch, row.agent, row.tag, row.category,
    JSON.stringify(objects), country).run();
  return new Response(null, { status: 204 });
}

// cls: "owner" teg - egasining kompyuterlari, qolgani - "others".
const BASE = "SELECT *, CASE WHEN tag = 'owner' THEN 'owner' ELSE 'others' END AS cls FROM events";

const SUMMARY = `
  COUNT(DISTINCT install) AS installs,
  COUNT(DISTINCT CASE WHEN ts >= datetime('now', '-30 day') THEN install END) AS active30,
  COUNT(DISTINCT CASE WHEN event <> 'install' THEN project END) AS projects,
  COUNT(DISTINCT CASE WHEN event <> 'install' AND agent <> '' THEN project END) AS projects_ai,
  COUNT(DISTINCT CASE WHEN event <> 'install' AND agent = '' THEN project END) AS projects_manual,
  COUNT(DISTINCT CASE WHEN event = 'pack' THEN project END) AS apps,
  COUNT(DISTINCT CASE WHEN event = 'pack' AND agent <> '' THEN project END) AS apps_ai,
  COUNT(DISTINCT CASE WHEN event = 'pack' AND agent = '' THEN project END) AS apps_manual,
  SUM(CASE WHEN event = 'pack' THEN 1 ELSE 0 END) AS builds`;

async function stats(env, ctx) {
  const all = (sql) => env.DB.prepare(sql).all().then((r) => r.results);
  const [byCls, total, cats, agents, vers, oses, countries, weeks, sizes] = await Promise.all([
    all(`SELECT cls, ${SUMMARY} FROM (${BASE}) GROUP BY cls`),
    all(`SELECT 'total' AS cls, ${SUMMARY} FROM events`),
    all(`SELECT cls, COALESCE(NULLIF(category, ''), '-') AS category, COUNT(DISTINCT project) AS projects,
           COUNT(DISTINCT CASE WHEN event = 'pack' THEN project END) AS apps
         FROM (${BASE}) WHERE project IS NOT NULL GROUP BY cls, 2 ORDER BY projects DESC`),
    all(`SELECT cls, COALESCE(NULLIF(agent, ''), 'manual') AS agent, COUNT(DISTINCT project) AS projects,
           COUNT(DISTINCT CASE WHEN event = 'pack' THEN project END) AS apps
         FROM (${BASE}) WHERE project IS NOT NULL GROUP BY cls, 2 ORDER BY projects DESC`),
    all(`SELECT e.ver AS name, COUNT(*) AS n FROM events e JOIN (SELECT install, MAX(id) AS mid FROM events GROUP BY install) l ON e.id = l.mid
         GROUP BY e.ver ORDER BY n DESC LIMIT 12`),
    all(`SELECT e.os || '/' || e.arch AS name, COUNT(*) AS n FROM events e JOIN (SELECT install, MAX(id) AS mid FROM events GROUP BY install) l ON e.id = l.mid
         GROUP BY 1 ORDER BY n DESC`),
    all(`SELECT COALESCE(NULLIF(country, ''), '-') AS name, COUNT(DISTINCT install) AS n FROM events GROUP BY 1 ORDER BY n DESC LIMIT 20`),
    all(`SELECT date(ts, 'weekday 1', '-7 days') AS week, COUNT(DISTINCT install) AS active,
           COUNT(DISTINCT CASE WHEN event = 'install' THEN install END) AS new_installs,
           SUM(CASE WHEN event = 'pack' THEN 1 ELSE 0 END) AS builds
         FROM events WHERE ts >= date('now', '-91 day') GROUP BY 1 ORDER BY 1`),
    all(`SELECT ROUND(AVG(json_extract(objects, '$.catalogs')), 1) AS catalogs, ROUND(AVG(json_extract(objects, '$.documents')), 1) AS documents,
           ROUND(AVG(json_extract(objects, '$.reports')), 1) AS reports, ROUND(AVG(json_extract(objects, '$.registers')), 1) AS registers
         FROM events e JOIN (SELECT project, MAX(id) AS mid FROM events WHERE event = 'pack' GROUP BY project) l ON e.id = l.mid`),
  ]);
  const summary = {};
  for (const r of [...byCls, ...total]) summary[r.cls] = r;
  return {
    generated: new Date().toISOString(),
    summary,
    categories: cats,
    agents,
    versions: vers,
    os: oses,
    countries,
    weeks,
    app_size: sizes[0] || {},
    downloads: await downloads(ctx, env),
  };
}

// GitHub relizlaridan yuklab olişlar soni (1 soat keş). .sha256 va .update.json sanalmaydi.
async function downloads(ctx, env) {
  const key = new Request("https://cache.irmoq/downloads-v2");
  const cache = caches.default;
  const hit = await cache.match(key);
  if (hit) return hit.json();
  let out = { total: 0, releases: [] };
  try {
    const r = await fetch(`https://api.github.com/repos/${REPO}/releases?per_page=100`, {
      headers: { "User-Agent": "irmoq-telemetry", Accept: "application/vnd.github+json",
        ...(env.GITHUB_TOKEN ? { Authorization: `Bearer ${env.GITHUB_TOKEN}` } : {}) },
    });
    if (!r.ok) out.error = `GitHub ${r.status}`;
    if (r.ok) {
      for (const rel of await r.json()) {
        const n = (rel.assets || []).filter((a) => !/\.(sha256|update\.json)$/.test(a.name)).reduce((s, a) => s + a.download_count, 0);
        out.releases.push({ tag: rel.tag_name, downloads: n });
        out.total += n;
      }
    }
  } catch (e) {
    out.error = "GitHub: " + e.message;
  }
  // Xato bo'lsa 10 daqiqa, aks holda 1 soat keşlanadi.
  const resp = new Response(JSON.stringify(out), { headers: { "Content-Type": "application/json", "Cache-Control": out.error ? "max-age=600" : "max-age=3600" } });
  ctx.waitUntil(cache.put(key, resp.clone()));
  return out;
}

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
}

const CAT_NAMES = {
  savdo: "Савдо", boshqaruv: "Корхона бошқаруви", kochmas_mulk: "Кўчмас мулк", buxgalteriya: "Бухгалтерия", ishlab_chiqarish: "Ишлаб чиқариш",
  xizmat: "Хизмат кўрсатиш", ombor: "Омбор", kadrlar: "Кадрлар", moliya: "Молия", talim: "Таълим", tibbiyot: "Тиббиёт",
  qurilish: "Қурилиш", transport: "Транспорт", qishloq_xojaligi: "Қишлоқ хўжалиги", umumiy_ovqatlanish: "Умумий овқатланиш",
  boshqa: "Бошқа", "-": "Белгиланмаган",
};
const CLS = { owner: "Менинг компьютерларим", others: "Бошқа фойдаланувчилар", total: "Жами" };

function page(s) {
  const sum = (c) => s.summary[c] || {};
  const n = (v) => Number(v || 0).toLocaleString("ru-RU");
  const card = (c) => {
    const x = sum(c);
    return `<section class="card ${c}"><h2>${CLS[c]}</h2>
      <div class="big"><div><b>${n(x.installs)}</b><span>ўрнатиш</span></div><div><b>${n(x.projects)}</b><span>лойиҳа</span></div><div><b>${n(x.apps)}</b><span>йиғилган дастур</span></div></div>
      <table><tr><th></th><th>СИ модел орқали</th><th>Қўлда</th></tr>
      <tr><td>Лойиҳалар</td><td>${n(x.projects_ai)}</td><td>${n(x.projects_manual)}</td></tr>
      <tr><td>Йиғилган дастурлар</td><td>${n(x.apps_ai)}</td><td>${n(x.apps_manual)}</td></tr></table>
      <p class="muted">Йиғишлар (pack): ${n(x.builds)} · охирги 30 кунда фаол: ${n(x.active30)}</p></section>`;
  };
  const pivot = (rows, keyName, label) => {
    const keys = [...new Set(rows.map((r) => r[keyName]))];
    const get = (k, c, f) => rows.filter((r) => r[keyName] === k && (c === "total" || r.cls === c)).reduce((a, r) => a + r[f], 0);
    keys.sort((a, b) => get(b, "total", "projects") - get(a, "total", "projects"));
    if (!keys.length) return `<p class="muted">Ҳали маълумот йўқ.</p>`;
    return `<table><tr><th>${label}</th><th>Мен: лойиҳа / дастур</th><th>Бошқалар: лойиҳа / дастур</th><th>Жами: лойиҳа / дастур</th></tr>${keys.map((k) =>
      `<tr><td>${esc(keyName === "category" ? CAT_NAMES[k] || k : k === "manual" ? "Қўлда" : k)}</td>${["owner", "others", "total"].map((c) =>
        `<td>${get(k, c, "projects")} / ${get(k, c, "apps")}</td>`).join("")}</tr>`).join("")}</table>`;
  };
  const list = (rows) => rows.length ? `<table>${rows.map((r) => `<tr><td>${esc(r.name)}</td><td>${n(r.n)}</td></tr>`).join("")}</table>` : `<p class="muted">-</p>`;
  const max = Math.max(1, ...s.weeks.map((w) => w.active));
  const bars = s.weeks.length ? `<div class="bars">${s.weeks.map((w) =>
    `<div class="bar" title="${esc(w.week)}: фаол ${w.active}, янги ${w.new_installs}, йиғиш ${w.builds}"><i style="height:${Math.round((w.active / max) * 100)}%"></i><span>${esc(w.week.slice(5))}</span></div>`).join("")}</div>`
    : `<p class="muted">Ҳали маълумот йўқ.</p>`;
  const sz = s.app_size || {};
  return `<!doctype html><html lang="uz-Cyrl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>IRMOQ статистикаси</title><style>
:root{--bg:#f4f6f9;--card:#fff;--text:#1c2330;--muted:#647083;--line:#dde2ea;--accent:#1d5fb8;--own:#8a4bd1;--oth:#1f9a6b}
@media (prefers-color-scheme:dark){:root{--bg:#12161d;--card:#1b2029;--text:#e4e8ee;--muted:#98a2b3;--line:#2c3340;--accent:#5b9bf0;--own:#b48cf0;--oth:#4fcf9c}}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--text);font:15px/1.5 "Segoe UI",Arial,sans-serif}
.wrap{max-width:1100px;margin:0 auto;padding:20px 16px}h1{margin:0 0 4px;font-size:26px}h2{font-size:18px;margin:0 0 10px}
.muted{color:var(--muted);font-size:13px}.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(300px,1fr));gap:14px;margin:16px 0}
.card{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:16px;border-top:4px solid var(--accent)}
.card.owner{border-top-color:var(--own)}.card.others{border-top-color:var(--oth)}
.big{display:flex;gap:10px;margin-bottom:10px}.big div{flex:1}.big b{display:block;font-size:28px}.big span{color:var(--muted);font-size:12px}
table{border-collapse:collapse;width:100%;font-size:14px}td,th{border-bottom:1px solid var(--line);padding:5px 6px;text-align:left}th{color:var(--muted);font-weight:600}
td:not(:first-child),th:not(:first-child){text-align:right}.tw{overflow-x:auto}
.bars{display:flex;align-items:flex-end;gap:6px;height:150px;padding-top:6px}.bar{flex:1;max-width:70px;display:flex;flex-direction:column;justify-content:flex-end;align-items:center;height:100%}
.bar i{display:block;width:100%;background:var(--accent);border-radius:4px 4px 0 0;min-height:2px}.bar span{font-size:11px;color:var(--muted);margin-top:4px}
a{color:var(--accent)}
</style></head><body><div class="wrap">
<h1>IRMOQ: ким ва нима учун ишлатяпти</h1>
<p class="muted">Аноним статистика: <code>irmoq.exe</code> ўрнатиш, <code>check</code>, <code>run</code> ва <code>pack</code> буйруқларида юборади. Маълумотлар, номлар ва IP сақланмайди.
<a href="https://github.com/${REPO}/blob/main/docs/TELEMETRY.md">Нима юборилади</a> · <a href="/v1/stats">JSON</a> · янгиланди ${esc(s.generated.slice(0, 16).replace("T", " "))} UTC</p>
<div class="grid">${card("total")}${card("others")}${card("owner")}</div>
<div class="grid">
<section class="card"><h2>GitHub'дан юклаб олишлар</h2><div class="big"><div><b id="dl-total">${s.downloads.error ? "…" : n(s.downloads.total)}</b><span>жами (барча релизлар)</span></div></div>
<div class="tw"><table id="dl-list">${s.downloads.releases.slice(0, 8).map((r) => `<tr><td>${esc(r.tag)}</td><td>${n(r.downloads)}</td></tr>`).join("")}</table></div>
<p class="muted">Ичида СИ модел ва скрипт (new-app.cmd) юклаб олганлари ҳам бор.</p></section>
<section class="card"><h2>Ҳафталик фаоллик (12 ҳафта)</h2>${bars}<p class="muted">Устун - ҳафтада фаол ўрнатишлар сони (устига олиб боринг).</p></section>
</div>
<section class="card"><h2>Соҳалар бўйича</h2><div class="tw">${pivot(s.categories, "category", "Соҳа")}</div>
<p class="muted">Соҳа <code>app.yaml</code> даги <code>category:</code> дан олинади.</p></section>
<div class="grid">
<section class="card"><h2>Қандай яратилган</h2><div class="tw">${pivot(s.agents, "agent", "Восита")}</div>
<p class="muted">СИ агент муҳит ўзгарувчиларидан аниқланади (тахминий).</p></section>
<section class="card"><h2>Йиғилган дастурнинг ўртача ҳажми</h2><table>
<tr><td>Маълумотномалар</td><td>${sz.catalogs ?? "-"}</td></tr><tr><td>Ҳужжатлар</td><td>${sz.documents ?? "-"}</td></tr>
<tr><td>Регистрлар</td><td>${sz.registers ?? "-"}</td></tr><tr><td>Ҳисоботлар</td><td>${sz.reports ?? "-"}</td></tr></table></section>
</div>
<div class="grid">
<section class="card"><h2>Платформа версиялари</h2>${list(s.versions)}</section>
<section class="card"><h2>Операцион тизим</h2>${list(s.os)}</section>
<section class="card"><h2>Давлатлар</h2>${list(s.countries)}</section>
</div>
</div>${s.downloads.error ? `<script>
// Server GitHub'dan ololmadi (umumiy IP çeklovi) - brauzer özi oladi.
fetch("https://api.github.com/repos/${REPO}/releases?per_page=100").then(r => r.ok ? r.json() : []).then(list => {
  let total = 0; const tb = document.getElementById("dl-list"); tb.textContent = "";
  list.forEach((rel, i) => {
    const n = (rel.assets || []).filter(a => !/\\.(sha256|update\\.json)$/.test(a.name)).reduce((s, a) => s + a.download_count, 0);
    total += n;
    if (i < 8) { const tr = tb.insertRow(); tr.insertCell().textContent = rel.tag_name; tr.insertCell().textContent = n.toLocaleString("ru-RU"); }
  });
  document.getElementById("dl-total").textContent = total.toLocaleString("ru-RU");
}).catch(() => { document.getElementById("dl-total").textContent = "-"; });
</script>` : ""}</body></html>`;
}
