"use strict";
// IRMOQ Launcher (2026-09-18) — 1C'dagi "Список информационных баз"
// tengdoshi. Vanilla JS, go:embed, boshqa IRMOQ UI'lari bilan bir xil naqsh.

const $main = document.getElementById("main");

// Interfeys tili (2026-09-19, api/ui/app.js bilan bir xil naqsh): kalit->matn
// kataloglari ui/i18n/<til>.json; zanjir til -> en -> kalit. Standart — ruscha.
const LANGS = [["ru", "Русский"], ["uz-Latn", "Özbekça"], ["uz-Cyrl", "Ўзбекча"], ["en", "English"]];
const i18n = { lang: "ru", cat: {}, en: {} };
function t(key, params) {
  let s = i18n.cat[key];
  if (s === undefined) s = i18n.en[key];
  if (s === undefined) s = key;
  if (params) s = s.replace(/\{(\w+)\}/g, (m, k) => (k in params ? String(params[k]) : m));
  return s;
}
async function loadCatalog(tag) {
  const resp = await fetch(`/ui/i18n/${encodeURIComponent(tag)}.json`);
  if (!resp.ok) throw new Error("i18n: " + tag);
  return resp.json();
}
async function initI18n() {
  let lang = "ru";
  try { lang = localStorage.getItem("launcher_lang") || "ru"; } catch { /* saqlanmaydi */ }
  if (!LANGS.some(([tag]) => tag === lang)) lang = "ru";
  try { i18n.en = await loadCatalog("en"); } catch { i18n.en = {}; }
  try { i18n.cat = lang === "en" ? i18n.en : await loadCatalog(lang); } catch { i18n.cat = {}; }
  i18n.lang = lang;
  document.documentElement.lang = lang;
  document.getElementById("kicker").textContent = t("app.subtitle");
  const sel = document.getElementById("lang");
  sel.replaceChildren(...LANGS.map(([tag, name]) => h("option", { value: tag }, name)));
  sel.value = lang;
  sel.title = t("app.language");
  sel.addEventListener("change", () => {
    try { localStorage.setItem("launcher_lang", sel.value); } catch { /* saqlanmaydi */ }
    location.reload();
  });
}

function h(tag, props, ...children) {
  const el = document.createElement(tag);
  if (props) for (const [k, v] of Object.entries(props)) {
    if (v === undefined || v === null || v === false) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className = v;
    else el.setAttribute(k, v === true ? "" : v);
  }
  for (const c of children.flat(Infinity)) {
    if (c == null || c === false) continue;
    el.append(c instanceof Node ? c : String(c));
  }
  return el;
}

// failure - javobdagi xato: belgisi bor bölsa foydalanuvçi tilida, aks holda server matni.
function failure(resp, data) {
  if (data && data.code === "lan_auth_required") return new Error(t("err.lan_auth_required"));
  return new Error((data && data.error) || `HTTP ${resp.status}`);
}

async function api(method, path, body) {
  const opts = { method, headers: {} };
  const token = localStorage.getItem("launcher_token");
  if (token) opts.headers["Authorization"] = "Bearer " + token;
  if (body !== undefined) { opts.headers["Content-Type"] = "application/json"; opts.body = JSON.stringify(body); }
  const resp = await fetch(path, opts);
  const text = await resp.text();
  const data = text ? JSON.parse(text) : null;
  if (resp.status === 401) {
    const pw = prompt(t("auth.prompt"));
    if (pw) {
      const loginResp = await fetch("/api/auth/login", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ password: pw })
      });
      if (loginResp.ok) {
        const loginData = await loginResp.json();
        localStorage.setItem("launcher_token", loginData.token);
        return api(method, path, body); // retry
      } else {
        alert(t("auth.wrong"));
      }
    }
    throw new Error(t("auth.required"));
  }
  if (!resp.ok) throw failure(resp, data);
  return data;
}

let errBox = null;
function showError(err) {
  if (errBox) errBox.remove();
  errBox = h("div", { class: "alert" }, err.message);
  $main.prepend(errBox);
  setTimeout(() => { errBox && errBox.remove(); errBox = null; }, 6000);
}

async function act(btn, fn) {
  btn.disabled = true;
  try { await fn(); await render(); }
  catch (err) { showError(err); }
  finally { btn.disabled = false; }
}

let editingBase = null;

function row(b) {
  const status = h("span", null, h("span", { class: "dot " + (b.running ? "on" : "off") }), b.running ? t("status.running") : t("status.stopped"));
  const actions = h("div", { class: "actions" });
  if (b.running) {
    actions.append(
      h("a", { class: "btn primary", href: `http://${b.addr}/`, target: "_blank" }, t("btn.open")),
      h("a", { class: "btn", href: `http://${b.addr}/configurator`, target: "_blank" }, t("btn.configurator")));
    
    const logBtn = h("button", null, t("btn.logs"));
    logBtn.addEventListener("click", async () => {
      try {
        const res = await api("GET", `/api/bases/${b.id}/logs`);
        const text = res.lines.join("\n");
        alert(t("logs.recent") + "\n\n" + text);
      } catch (err) {
        showError(err);
      }
    });
    
    const stopBtn = h("button", { class: "danger" }, t("btn.stop"));
    stopBtn.disabled = !b.tracked_by_me;
    stopBtn.title = b.tracked_by_me ? "" : t("stop.not_tracked");
    stopBtn.addEventListener("click", () => act(stopBtn, () => api("POST", `/api/bases/${b.id}/stop`)));
    actions.append(logBtn, stopBtn);
  } else {
    const startBtn = h("button", { class: "primary" }, t("btn.start"));
    startBtn.addEventListener("click", () => act(startBtn, () => api("POST", `/api/bases/${b.id}/start`)));

    const editBtn = h("button", null, t("btn.edit"));
    editBtn.addEventListener("click", () => {
      editingBase = b;
      render();
    });

    const delBtn = h("button", null, t("btn.delete"));
    delBtn.addEventListener("click", () => act(delBtn, async () => {
      if (!confirm(t("confirm.delete", { name: b.name }))) return;
      await api("DELETE", `/api/bases/${b.id}`);
      if (editingBase && editingBase.id === b.id) editingBase = null;
    }));
    actions.append(startBtn, editBtn, delBtn);
  }
  return h("tr", null,
    h("td", null, h("b", null, b.name)),
    h("td", null, status),
    h("td", { class: "muted" }, b.schema_dir),
    h("td", null, b.backend),
    h("td", { class: "muted" }, b.addr, ...(b.lan_urls || []).map((u) => h("div", { class: "lan", title: t("lan.title") }, "🖧 " + u))),
    h("td", null, actions));
}

function baseForm() {
  const name = h("input", { type: "text", placeholder: t("form.name_placeholder"), value: editingBase ? editingBase.name : "" });
  const schemaDir = h("input", { type: "text", placeholder: "E:\\...\\schema", value: editingBase ? editingBase.schema_dir : "" });
  const backend = h("select", null, h("option", { value: "sqlite" }, t("form.backend_sqlite")), h("option", { value: "postgres" }, "postgres"));
  if (editingBase) backend.value = editingBase.backend;
  const db = h("input", { type: "text", placeholder: t("form.db_placeholder"), value: editingBase ? editingBase.db : "" });
  const addr = h("input", { type: "text", value: editingBase ? editingBase.addr : "127.0.0.1:8082" });
  // Interfeys tili (irmoqapi -lang): standart — ruscha.
  const lang = h("select", null,
    h("option", { value: "" }, t("form.lang_ru_default")),
    h("option", { value: "uz-Latn" }, "Özbekça"),
    h("option", { value: "uz-Cyrl" }, "Ўзбекча"),
    h("option", { value: "en" }, "English"));
  if (editingBase && editingBase.lang) lang.value = editingBase.lang;
  // B68: lokal tarmoqqa ochish (boshqa kompyuterlar brauzerdan kiradi; foydalanuvchilar majburiy).
  const lan = h("input", { type: "checkbox" });
  lan.checked = !!(editingBase && editingBase.lan);
  const submit = h("button", { class: "primary" }, editingBase ? t("form.save") : t("form.add"));

  let cancelBtn = null;
  if (editingBase) {
    cancelBtn = h("button", { type: "button", class: "btn" }, t("form.cancel"));
    cancelBtn.addEventListener("click", () => { editingBase = null; render(); });
  }

  const form = h("form", { class: "formgrid" },
    h("label", null, t("form.name")), name,
    h("label", null, t("form.schema")), schemaDir,
    h("label", null, t("form.backend")), backend,
    h("label", null, t("form.db")), db,
    h("label", null, t("form.addr")), addr,
    h("label", null, t("form.lang")), lang,
    h("label", null, t("form.lan")), h("label", { class: "check", title: t("form.lan_hint") }, lan, " ", t("form.lan_hint")),
    h("span", null), h("div", { class: "actions" }, submit, cancelBtn));

  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    const data = { name: name.value, schema_dir: schemaDir.value, backend: backend.value, db: db.value, addr: addr.value, lang: lang.value, lan: lan.checked };
    act(submit, async () => {
      if (editingBase) {
        await api("PUT", `/api/bases/${editingBase.id}`, data);
        editingBase = null;
      } else {
        await api("POST", "/api/bases", data);
      }
    });
  });
  return form;
}

// Platformani yangilash (B74): bo'lim bir marta quriladi va har 5 soniyalik yangilanishda saqlanadi
// (tanlangan fayllar yo'qolmasin). Server Host bermasa (masalan sinov rejimi) bo'lim ko'rinmaydi.
let updateSection = null;

function setAuthHeaders(headers) {
  const token = localStorage.getItem("launcher_token");
  if (token) headers["Authorization"] = "Bearer " + token;
  return headers;
}

async function buildUpdateSection() {
  const st = await api("GET", "/api/platform-update");
  if (!st.available) return null;
  const sec = h("section", { class: "card" });
  const msg = h("div");
  const say = (text, cls) => msg.replaceChildren(h("div", { class: "alert" + (cls ? " " + cls : "") }, text));
  const run = async (btn, fn) => {
    btn.disabled = true;
    try { await fn(); } catch (err) { say(err.message); } finally { btn.disabled = false; }
  };
  const restarting = (r) => {
    say(t("upd.restarting", { version: r.installed }), "ok");
    let n = 0;
    const tick = async () => {
      n++;
      try { const resp = await fetch("/ui/app.js", { cache: "no-store" }); if (resp.ok && n > 2) { location.reload(); return; } } catch { /* hali yo'q */ }
      if (n < 120) setTimeout(tick, 1500);
    };
    setTimeout(tick, 2000);
  };
  const info = st.info;
  const url = h("input", { type: "text", placeholder: "https://.../irmoq.update.json", value: info.url || "" });
  const saveUrl = h("button", { type: "button", class: "btn" }, t("upd.save_url"));
  const check = h("button", { type: "button", class: "btn" }, t("upd.check"));
  const install = h("button", { type: "button", class: "btn primary", hidden: true }, t("upd.install"));
  const found = h("span", { class: "muted" });
  saveUrl.addEventListener("click", () => run(saveUrl, async () => {
    await api("PUT", "/api/platform-update/settings", { url: url.value.trim() });
    say(t("upd.saved"), "ok");
  }));
  check.addEventListener("click", () => run(check, async () => {
    const r = await api("POST", "/api/platform-update/check");
    found.textContent = r.newer ? t("upd.newer", { version: r.manifest.version }) : t("upd.latest", { version: r.manifest.version });
    install.hidden = !r.newer;
  }));
  install.addEventListener("click", () => run(install, async () => {
    if (!confirm(t("upd.confirm"))) return;
    restarting(await api("POST", "/api/platform-update/install"));
  }));
  const exeInp = h("input", { type: "file", accept: ".exe" });
  const manInp = h("input", { type: "file", accept: ".json" });
  const up = h("button", { type: "button", class: "btn primary" }, t("upd.upload"));
  up.addEventListener("click", () => run(up, async () => {
    const f = exeInp.files && exeInp.files[0];
    const m = manInp.files && manInp.files[0];
    if (!f || !m) throw new Error(t("upd.need_both"));
    if (!confirm(t("upd.confirm"))) return;
    const fd = new FormData();
    fd.append("manifest", m, m.name);
    fd.append("file", f, f.name);
    const resp = await fetch("/api/platform-update/upload", { method: "POST", body: fd, headers: setAuthHeaders({}) });
    const text = await resp.text();
    let data = null;
    try { data = JSON.parse(text); } catch { data = null; }
    if (!resp.ok) throw failure(resp, data);
    restarting(data);
  }));
  sec.append(
    h("div", { class: "head" }, t("upd.title")),
    h("div", { class: "body" },
      msg,
      h("p", { class: "muted" }, t("upd.current", { version: info.version, file: info.exe }), info.last ? h("br") : null, info.last || null),
      info.disabled ? h("div", { class: "alert" }, info.disabled) : null,
      h("p", { class: "muted" }, t("upd.busy_hint")),
      h("div", { class: "formgrid" },
        h("label", null, t("upd.channel")), h("div", { class: "actions" }, url, saveUrl),
        h("span", null), h("div", { class: "actions" }, check, install, found),
        h("label", null, t("upd.exe_file")), exeInp,
        h("label", null, t("upd.manifest_file")), manInp,
        h("span", null), h("div", { class: "actions" }, up))));
  return sec;
}

async function render() {
  const bases = await api("GET", "/api/bases");
  const table = bases.length
    ? h("table", null,
        h("thead", null, h("tr", null, h("th", null, t("table.name")), h("th", null, t("table.status")), h("th", null, t("table.schema")), h("th", null, t("table.backend")), h("th", null, t("table.addr")), h("th", null, ""))),
        h("tbody", null, bases.map(row)))
    : h("p", { class: "empty" }, t("empty"));
    
  const authBtn = h("button", { class: "btn" }, t("auth.set_password"));
  authBtn.addEventListener("click", async () => {
    const pw = prompt(t("auth.prompt_new"));
    if (pw) {
      try {
        await api("POST", "/api/auth/setup", { password: pw });
        alert(t("auth.set_done"));
      } catch (e) {
        alert(t("auth.error", { message: e.message }));
      }
    }
  });

  const topBar = h("div", { class: "head", style: "display: flex; justify-content: space-between;" }, 
      h("span", null, t("section.bases")), 
      authBtn
  );

  if (updateSection === null) updateSection = await buildUpdateSection().catch(() => false) || false;
  $main.replaceChildren(
    h("section", { class: "card" }, topBar, h("div", { class: "body" }, table)),
    h("section", { class: "card" }, h("div", { class: "head" }, editingBase ? t("section.edit") : t("section.add")), h("div", { class: "body" }, baseForm())),
    updateSection || "");
}

initI18n().then(() => render()).catch(showError);
setInterval(() => render().catch(() => {}), 5000);
