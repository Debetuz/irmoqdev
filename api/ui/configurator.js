"use strict";
// IRMOQ Konfigurator (2026-09-18) — sxema (YAML/Tengo) muharriri.
//
// Vanilla JS, Node/npm/webpack YO'Q — o'rnatilgan asosiy interfeys (app.js)
// bilan bir xil tamoyil. Monaco Editor dastur içida (`/ui/monaco/<versiya>/`,
// AMD `loader.js`) — internet kerak emas (2026-12-26).
//
// Manba — HAMON YAML/Tengo fayllar diskda: bu sahifa ularni o'qiydi/yozadi,
// hech qanday runtime metadata bazaga (Postgres/SQLite) YOZILMAYDI.
// Yozilgan o'zgarish DARHOL kuchga kirmaydi — dastur qayta yig'ilishi/ishga
// tushirilishi kerak (server buni PUT/POST javobidagi "note"da aytadi).

const enc = encodeURIComponent;

// Interfeys tili (2026-09-19): asosiy UI bilan BIR XIL kataloglar
// (/api/v1/i18n) va tanlov (localStorage `irmoq_lang`); Konfigurator matnlari
// `cfg.*` kalitlarida. Server xabarlari (`note`) va daraxt guruh nomlari hali
// serverdan o'zbek lotin/inglizcha keladi.
const i18n = { lang: "ru", cat: {}, en: {}, languages: [] };
function t(key, params) {
  let s = i18n.cat[key];
  if (s === undefined) s = i18n.en[key];
  if (s === undefined) s = key;
  if (params) s = s.replace(/\{(\w+)\}/g, (m, k) => (k in params ? String(params[k]) : m));
  return s;
}
// B64: bazadagi konfiguratsiya qatlami rejimi - o'zgarishlar bazaga (doработка) yoziladi, asos o'zgarmaydi.
function showLayerMode(cl) {
  const b = document.getElementById("layer-badge");
  if (!b || !cl) return;
  b.textContent = t(cl.locked ? "cfg.layer_locked" : "cfg.layer_mode") + (cl.conflicts ? " · " + t("cfg.layer_conflicts", { n: cl.conflicts }) : "");
  b.title = t("cfg.layer_title") + (cl.error ? "\n\n" + t("layer.error") + "\n" + cl.error : "");
  b.classList.toggle("bad", !!cl.error || !!cl.conflicts);
  b.hidden = false;
  if (!b.dataset.wired) {
    b.dataset.wired = "1";
    b.addEventListener("click", showLayerChanges);
  }
}

// B64e: qatlamni zip qilib yuklab olish va zip'dan yuklash (Bearer token bilan, shuning uchun fetch orqali).
async function layerExport() {
  const r = await authFetch("/api/v1/configurator/layer/export");
  if (!r.ok) throw apiError(await r.json().catch(() => null), r.status);
  const cd = r.headers.get("Content-Disposition") || "";
  const m = cd.match(/filename="([^"]+)"/);
  const a = el("a", { href: URL.createObjectURL(await r.blob()), download: m ? m[1] : "layer.zip" });
  document.body.append(a);
  a.click();
  setTimeout(() => { URL.revokeObjectURL(a.href); a.remove(); }, 1000);
}

async function layerImport(file) {
  const r = await authFetch("/api/v1/configurator/layer/import", { method: "POST", headers: { "Content-Type": "application/zip" }, body: file });
  const data = await r.json().catch(() => null);
  if (!r.ok) throw apiError(data, r.status);
  return data;
}

async function initI18n() {
  let idx = { default: "ru", languages: [] };
  try {
    const r = await fetch("/api/v1/i18n");
    if (r.ok) idx = await r.json();
  } catch (err) { /* aloqa yo'q — kalit bilan davom etamiz */ }
  const known = new Set((idx.languages || []).map((l) => l.tag));
  let saved = null;
  try { saved = localStorage.getItem("irmoq_lang"); } catch (err) { /* private rejim */ }
  i18n.lang = saved && known.has(saved) ? saved : (idx.default || "ru");
  i18n.languages = idx.languages || [];
  const load = async (tag) => {
    try {
      const r = await fetch(`/api/v1/i18n/${encodeURIComponent(tag)}.json`);
      return r.ok ? await r.json() : {};
    } catch (err) { return {}; }
  };
  const [en, cat] = await Promise.all([load("en"), i18n.lang === "en" ? Promise.resolve(null) : load(i18n.lang)]);
  i18n.en = en;
  i18n.cat = cat || en;
  document.documentElement.lang = i18n.lang;
}

// noteText - Konfigurator xabari foydalanuvçi tilida: server kod va qiymatlarni beradi (api/cfgnote.go), matn - `cfg.note_<kod>`.
// Kodsiz yoki tarjimasi yöq qator serverning öz matni bilan körsatiladi.
const noteLine = ({ code, args, text }) => {
  const key = "cfg.note_" + code, s = code ? t(key, args) : key;
  return s === key ? text : s + (code.startsWith("se_") && args.file ? ` (${args.file})` : "");
};
const noteText = (res) => (res.notes ? res.notes.map(noteLine).join("\n") : res.note);

// apiError — server xatosini foydalanuvchi tilidagi Error'ga aylantiradi
// (asosiy UI'dagi apiError bilan bir xil qoida; `err.<kod>` sarlavhalari).
const DETAIL_CODES = new Set(["query_error", "config_protected", "has_data", "duplicate", "schema_db_change", "reload_unfinished", "chart_marks", "invalid_request", "later_document", "account_code_exists", "insufficient_stock"]);
const NOTE_HEADS = new Set(["schema_invalid", "schema_db_change"]); // qolganida qator özi töliq gap
function apiError(data, status) {
  const raw = data && data.error ? data.error : `HTTP ${status}`;
  const code = data && data.code;
  let msg = raw;
  if (code && code !== "rejected") {
    const head = t("err." + code);
    if (head !== "err." + code) msg = DETAIL_CODES.has(code) ? `${head}: ${raw}` : head;
    const notes = data.info && data.info.notes;
    if (notes) msg = NOTE_HEADS.has(code) ? `${head}:\n${noteText({ notes })}` : noteText({ notes });
  }
  const err = new Error(msg);
  err.code = code;
  err.status = status;
  err.serverMessage = raw;
  return err;
}

// applyStaticText — HTML'dagi qotirilgan matnlar (sarlavha, kirish maydoni, til tanlagichi).
function applyStaticText() {
  document.title = t("cfg.title");
  const k = document.getElementById("cfg-kicker");
  if (k) k.textContent = t("cfg.subtitle");
  const op = document.getElementById("openpath");
  op.placeholder = t("cfg.open_path_placeholder");
  op.title = t("cfg.open_path_title");
  $tree.replaceChildren(el("p", { class: "muted pad" }, t("cfg.loading")));
  $props.replaceChildren(el("p", { class: "muted pad" }, t("cfg.pick_object")));
  const play = document.getElementById("play");
  if (play && !play.dataset.wired) {
    play.textContent = t("cfg.play");
    play.title = t("cfg.play");
    play.dataset.wired = "1";
    play.addEventListener("click", playSchema);
  }
  wireCodeButtons();
  const tb = document.getElementById("themebtn");
  if (tb && !tb.dataset.wired) {
    tb.dataset.wired = "1";
    tb.addEventListener("click", nextCfgTheme);
    document.getElementById("tree-panel").append(splitter("--w-tree", () => document.getElementById("tree-panel"), 1));
  }
  applyCfgTheme();
  // SI yordamçi (B56).
  const ab = document.getElementById("aibtn");
  if (ab && !ab.dataset.wired) {
    ab.dataset.wired = "1";
    ab.textContent = t("cfg.ai");
    ab.addEventListener("click", showAIAssistant);
  }
  // Versiyalar tarixi (B54).
  const vb = document.getElementById("versionsbtn");
  if (vb && !vb.dataset.wired) {
    vb.dataset.wired = "1";
    vb.textContent = t("cfg.versions");
    vb.addEventListener("click", showVersions);
  }
  // "Dastur yig'ish" (B48d): faqat universal irmoq.exe rejimida (server can_pack beradi).
  const pb = document.getElementById("packbtn");
  if (pb && !pb.dataset.wired) {
    pb.dataset.wired = "1";
    pb.textContent = t("cfg.pack");
    pb.title = t("cfg.pack_title");
    pb.addEventListener("click", packProgram);
    api("GET", "/api/v1/metadata").then((m) => {
      pb.hidden = !m.can_pack;
      document.getElementById("testsbtn").hidden = !m.can_test;
      pb.dataset.app = (m.about && m.about.app && m.about.app.title && (m.about.app.title.en || m.about.app.title.ru)) || "";
      showLayerMode(m.config_layer);
    }).catch(() => {});
  }
  const sel = document.getElementById("lang");
  if (sel) {
    sel.replaceChildren(...i18n.languages.map((l) => el("option", { value: l.tag }, l.name)));
    sel.value = i18n.lang;
    sel.addEventListener("change", () => {
      try { localStorage.setItem("irmoq_lang", sel.value); } catch (err) { /* saqlanmaydi */ }
      location.reload();
    });
  }
}

const state = {
  tree: null,
  activePath: null,
  tabs: new Map(), // path -> {model, viewState, dirty, saveBtn}
};

const $tree = document.getElementById("tree");
const $tabs = document.getElementById("tabs");
const $editorHost = document.getElementById("editor-host");
const $props = document.getElementById("props");
const $status = document.getElementById("status");
const $ctx = document.getElementById("ctxmenu");

// ---------------------------------------------------------------------------
// API
// ---------------------------------------------------------------------------

async function api(method, path, body) {
  const headers = {};
  if (body !== undefined) headers["Content-Type"] = "application/json";
  // Matn bir marta olinadi: kirişdan keyin aynan avval yuborilgani qayta ketadi, oradagi tahrir saqlanmagan bölib qoladi.
  const resp = await authFetch(path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  const text = await resp.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch (err) { if (resp.ok) throw err; } // xato sahifasi (proksi) JSON emas
  if (!resp.ok) throw apiError(data, resp.status);
  return data;
}

// authFetch - token bilan fetch. 401 da kiriş oynasi oçiladi va öşa sörov qayta yuboriladi; bekor qilinsa xato (status 401).
// Brauzerda oddiy foydalanuvçi tokeni turgan bölsa (403) ham administrator kirişi taklif qilinadi. asked - oyna şu sörov uçun
// körsatilgan: kirilgandan keyin ham rad etilsa yana söralmaydi, xato qaytadi.
async function authFetch(path, opts = {}, asked = false) {
  const token = localStorage.getItem("irmoq_token");
  let resp;
  try {
    resp = await fetch(path, { ...opts, headers: { "Accept-Language": i18n.lang, ...opts.headers, ...(token ? { Authorization: "Bearer " + token } : {}) } });
  } catch (err) { throw err instanceof TypeError ? new Error(t("errors.no_connection")) : err; }
  const denied = resp.status === 403 && !asked && await ordinaryUser(token);
  if (resp.status !== 401 && !denied) return resp;
  // Javob kelguniça boşqa sörov kirib bölgan bölsa, oyna qayta oçilmaydi.
  if (localStorage.getItem("irmoq_token") !== token) return authFetch(path, opts, asked);
  if (!asked && await cfgLogin()) return authFetch(path, opts, true);
  if (denied) return resp;
  throw Object.assign(new Error(t("errors.auth_required")), { status: 401 });
}

// ordinaryUser - token administrator bölmagan hisobniki. Bekor qilingandan keyin şu token uçun oyna qayta çiqavermaydi.
let declinedToken = null;
async function ordinaryUser(token) {
  if (!token || token === declinedToken) return false;
  const me = await fetch("/api/v1/auth/me", { headers: { Authorization: "Bearer " + token } }).then((r) => (r.ok ? r.json() : null)).catch(() => null);
  return !!me && !me.admin;
}

// cfgLogin - kiriş oynasi (app.js loginDialog kabi): parol töğri bölib, server kod sörasa (totp_required), kod maydoni oçiladi.
// Bir vaqtda bitta oyna; true - kirildi, false - bekor qilindi. Bekor qilingan urinişning keçikkan javobi hisobga olinmaydi.
const LOGIN_TIMEOUT = 20000;
let cfgLoginWait = null;
function cfgLogin() {
  if (!cfgLoginWait) cfgLoginWait = new Promise((resolve) => {
    const err = el("p", { class: "err", role: "alert", hidden: true });
    const user = el("input", { type: "text", id: "login-user", name: "username", autocomplete: "username", value: "admin", required: true });
    const pass = el("input", { type: "password", id: "login-pass", name: "password", autocomplete: "current-password", required: true });
    const code = el("input", { type: "text", id: "login-code", name: "code", inputmode: "numeric", autocomplete: "one-time-code", maxlength: "6", pattern: "[0-9]{6}" });
    const codeRow = el("div", { class: "cfg-login-row", hidden: true }, el("label", { for: "login-code" }, t("auth.totp_code")), code);
    const submit = el("button", { type: "submit", class: "primary" }, t("auth.submit"));
    const before = document.activeElement;
    let attempt = null; // ketayotgan uriniş (AbortController)
    const done = (ok) => {
      if (attempt) attempt.abort();
      attempt = null;
      document.removeEventListener("keydown", onKey, true);
      overlay.remove();
      for (const n of behind) n.inert = false;
      if (before && before.isConnected) before.focus();
      cfgLoginWait = null;
      if (!ok) declinedToken = localStorage.getItem("irmoq_token");
      resolve(ok);
    };
    // Sahifada uşlanadi: öçirilgan tugmada fokus yöqoladi. Oyna orqasidagi klaviş buyruqlariga (Ctrl+S) ham hodisa yetmaydi.
    const onKey = (e) => {
      e.stopPropagation();
      if (e.key === "Escape") done(false);
      if ((e.ctrlKey || e.metaKey) && e.code === "KeyS") e.preventDefault();
    };
    const lock = (on) => { submit.disabled = on; for (const i of [user, pass, code]) i.readOnly = on; }; // yuborilgani ekrandagisi bölib qoladi
    const logout = (token) => { fetch("/api/v1/auth/logout", { method: "POST", headers: { Authorization: "Bearer " + token } }).catch(() => {}); };
    const askCode = (on) => { codeRow.hidden = !on; code.required = on; code.value = ""; if (on) code.focus(); };
    for (const i of [user, pass]) i.addEventListener("input", () => { if (!codeRow.hidden) askCode(false); }); // boşqa hisob: avval parol
    // send - sörov; uriniş töxtatilsa kutilmaydi, lekin uzilmaydi: keçikib kelgan javobni late oladi.
    const send = async (my, path, opts, late) => {
      const req = fetch(path, opts).then(async (r) => ({ r, data: await r.json().catch(() => null) }));
      const stop = new Promise((_, no) => my.signal.addEventListener("abort", no, { once: true }));
      try { return await Promise.race([req, stop]); } catch (e) {
        if (late) req.then(late, () => {});
        throw new Error(t("errors.no_connection"));
      }
    };
    const form = el("form", { class: "cfg-modal cfg-login", role: "dialog", "aria-modal": "true", "aria-label": t("auth.title"), onsubmit: async (e) => {
      e.preventDefault();
      if (attempt) return;
      const my = attempt = new AbortController(), timer = setTimeout(() => my.abort(), LOGIN_TIMEOUT);
      let issued = null; // server bergan, lekin hali qabul qilinmagan token: uriniş yarim yölda tugasa sessiya yopiladi
      lock(true);
      err.hidden = true;
      try {
        const { r, data } = await send(my, "/api/v1/auth/login", { method: "POST", headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ username: user.value.trim(), password: pass.value, code: code.value.trim() }) }, (x) => { if (x.r.ok && x.data && x.data.token) logout(x.data.token); });
        if (r.ok && data) issued = data.token;
        if (attempt !== my) return;
        if (!r.ok || !data) {
          if (data && data.code === "totp_required") askCode(true); else code.value = "";
          throw apiError(data, r.status);
        }
        // Konfigurator faqat administratorniki: boşqa hisobning tokeni saqlanmaydi, oyna boşqa hisob uçun oçiq qoladi.
        const me = await send(my, "/api/v1/auth/me", { headers: { Authorization: "Bearer " + data.token } });
        if (attempt !== my) return;
        if (!me.r.ok || !me.data) throw apiError(me.data, me.r.status);
        if (!me.data.admin) {
          askCode(false);
          throw new Error(t("cfg.auth_not_admin", { name: user.value.trim() }));
        }
        localStorage.setItem("irmoq_token", data.token);
        issued = attempt = null;
        done(true);
      } catch (x) {
        if (attempt !== my) return;
        err.textContent = x.message;
        err.hidden = false;
      } finally {
        clearTimeout(timer);
        if (issued) logout(issued);
        if (attempt === my) attempt = null;
        if (!attempt) lock(false);
      }
    } }, el("div", { class: "cfg-modal-head" }, el("b", null, t("auth.title")), el("button", { type: "button", "aria-label": t("common.cancel"), onclick: () => done(false) }, "✕")),
      el("div", { class: "cfg-login-body" }, el("p", { class: "muted small" }, t("cfg.auth_prompt")), err,
        el("div", { class: "cfg-login-row" }, el("label", { for: "login-user" }, t("auth.username")), user),
        el("div", { class: "cfg-login-row" }, el("label", { for: "login-pass" }, t("auth.password")), pass), codeRow,
        el("div", { class: "ow-actions" }, submit)));
    const overlay = el("div", { class: "cfg-overlay cfg-login-overlay" }, form);
    const behind = [...document.body.children].filter((n) => !n.inert); // fokus oynadan orqadagi sahifaga çiqmaydi
    for (const n of behind) n.inert = true;
    document.body.append(overlay);
    document.addEventListener("keydown", onKey, true);
    user.focus();
    user.select();
  });
  return cfgLoginWait;
}

// designerSend - dizayner saqlaşi. me - dizayner modeli (me.rev - tahrir boşlangan holat belgisi: boşqa joyda özgargan qism
// ustidan yozilmaydi, 409), live() - u hali oçiqmi, make() - yuboriladigan qiymat, pack - uni sörov tanasiga aylantiradi
// (null - yuboradigan narsa yöq). Oldingisi tugamaguniça ikkinçisi ketmaydi; javob kutilayotganda qilingan özgariş saqlanmagan
// bölib qoladi. Xatoda va dizayner yopilgan bölsa null qaytadi.
async function designerSend(me, live, method, url, make, pack) {
  if (me.busy) return null;
  const value = make(), sent = JSON.stringify(value);
  const body = pack ? pack(value) : { ...value, rev: me.rev };
  let res = null;
  if (body) {
    me.busy = true;
    try { res = await api(method, url, body); } catch (err) { designerFailed(err, me.name); return null; } finally { me.busy = false; }
  }
  res = res || {};
  if (res.rev) me.rev = { ...me.rev, ...res.rev }; // faqat yozilgan qismlar: qolgani ekranda eski, belgisi ham eski qolişi şart
  if (res.props && body.set) for (const k of Object.keys(body.set)) { me.was = { ...me.was, [k]: res.props[k] }; if (me.base) me.base[k] = JSON.parse(sent)[k]; }
  if (res.note) setStatus(noteText(res), "ok");
  if (!live()) return null;
  me.dirty = JSON.stringify(make()) !== sent;
  return res;
}

// dzGet - dizayner oçiş uçun öqiş. Javob kelguniça boşqa dizayner yoki oyna oçilgan bölsa null: keçikkan javob yangisini
// (va undagi saqlanmagan özgarişni) almaştirib qöymaydi.
let dzSeq = 0;
async function dzGet(url) {
  const my = ++dzSeq;
  try {
    const res = await api("GET", url);
    return my === dzSeq ? res : null;
  } catch (err) {
    if (my === dzSeq) alert(err.message);
    return null;
  }
}

function designerFailed(err, name) {
  const msg = err.code === "stale_state" ? t("cfg.dz_conflict", { name }) : err.message;
  setStatus(msg, "err");
  alert(msg);
}

// partsSend - bir neça qismli dizayner (rol, maydonlar): make() {qism: qiymat} beradi, faqat oçilgandan beri özgargan qismlar
// yuboriladi (teginilmagani boşqa oynada özgargan bölişi mumkin). me.base - qismlarning oxirgi saqlangan holati, body() - sörov tanasi.
const partsBase = (v) => Object.fromEntries(Object.entries(v).map(([k, x]) => [k, canon(x)]));
async function partsSend(me, live, url, make, body) {
  let sent = {};
  const res = await designerSend(me, live, "PUT", url, make, (v) => {
    sent = Object.fromEntries(Object.entries(partsBase(v)).filter(([k, x]) => x !== me.base[k]));
    const parts = Object.fromEntries(Object.keys(sent).map((k) => [k, v[k]]));
    return Object.keys(sent).length ? { ...(body ? body(parts) : parts), rev: me.rev } : null;
  });
  if (res) Object.assign(me.base, sent);
  return res;
}

// canon - solişturiş uçun JSON: kalitlar tartibi ahamiyatsiz.
const canon = (v) => JSON.stringify(v, (k, x) => (x && typeof x === "object" && !Array.isArray(x) ? Object.fromEntries(Object.entries(x).sort(([a], [b]) => (a < b ? -1 : 1))) : x));

// designerWipe - tozalaş va öçiriş: javob kelguniça dizayner qulflanadi, aks holda orada kiritilgan tahrir jimgina yöqolardi.
async function designerWipe(send) {
  $formDesigner.inert = true;
  try { return await send(); } finally { $formDesigner.inert = false; }
}

// propDiff - obyekt xossalaridan faqat özgarganlari: {set, old}, özgariş yöq bölsa null. Teginilmagan kalit yuborilmaydi: u boşqa
// oynada özgargan bölişi mumkin. base - muharrirning oçilgandagi qiymatlari (fayldagidan faqat yozilişi farq qilsa özgariş emas).
function propDiff(was, all, base) {
  const set = {}, old = {};
  for (const k of Object.keys(all)) {
    const v = (was || {})[k];
    if (canon(propNorm(all[k], k)) !== canon(propNorm(base ? base[k] : v, k))) { set[k] = all[k]; old[k] = v === undefined ? null : v; }
  }
  return Object.keys(set).length ? { set, old } : null;
}
const objectSend = (me, live, kind, make) => designerSend(me, live, "PUT", `/api/v1/configurator/object/${enc(kind)}/${enc(me.name)}`, make, (v) => propDiff(me.was, v, me.base));

// "Play" (2026-09-24) — Konfigurator ichidan ishga tushirish: server sxemani
// diskdan QAYTA YUKLAYDI (jarayon qayta ishga tushmaydi) va foydalanuvchi rejimi
// yangi oynada ochiladi. Sxema o'zgarishi bazani ham o'zgartirsa — server 409
// qaytaradi (migratsiya yo'q, yangi baza kerak), bu xabar status satrida chiqadi.
async function playSchema() {
  const btn = document.getElementById("play");
  btn.disabled = true;
  try {
    if (await applySchema()) window.open("/", "_blank");
  } finally {
    btn.disabled = false;
  }
}

// applySchema - sxemani qayta yuklaş ("▶" va forma dizaynerining "Сохранить и применить"i). Muvaffaqiyatda true.
// okText berilsa, server izohi örniga şu matn körsatiladi.
async function applySchema(okText) {
  setStatus(t("cfg.saving"));
  langRefPromise = null; querySchema = null; // yangi obyektlar takliflarda ham çiqsin
  try {
    const res = await api("POST", "/api/v1/configurator/reload");
    await loadTree();
    setStatus(okText || noteText(res), "ok");
    return true;
  } catch (err) {
    // Baza tuzilishi o'zgargan (ustun olib tashlangan va h.k.): foydalanuvchi tasdiqlasa — buzuvchi migratsiya.
    if (err.code === "schema_db_change" && confirm(t("cfg.destructive_confirm", { detail: err.message }))) {
      try {
        const res = await api("POST", "/api/v1/configurator/reload", { allow_destructive: true });
        await loadTree();
        setStatus(okText || noteText(res), "ok");
        return true;
      } catch (err2) {
        setStatus(err2.message, "err");
      }
    } else {
      setStatus(err.message, "err");
    }
    return false;
  }
}

// showVersions - konfiguratsiya versiyalari oynasi (B54): ro'yxat, joriy holat bilan solishtirish, qaytarish,
// qo'lda saqlash. Qaytarishdan keyin "▶" bosiladi (server avval joriy holat suratini oladi).
// B64d: bazadagi qatlam - o'zgartirilgan va yangi fayllar, yetkazuvchi yangilanishidagi ziddiyatlar.
async function showLayerChanges() {
  const overlay = el("div", { class: "cfg-overlay" });
  const box = el("div", { class: "cfg-modal" });
  overlay.append(box);
  const close = () => overlay.remove();
  overlay.addEventListener("click", (e) => { if (e.target === overlay) close(); });
  document.body.append(overlay);
  const diffBox = el("pre", { class: "cfg-diff" });
  const resolve = async (path, keep) => {
    if (keep === "vendor" && !confirm(t("cfg.layer_vendor_confirm", { path }))) return;
    try {
      const r = await api("POST", "/api/v1/configurator/layer/resolve", { path, keep });
      setStatus(noteText(r), "ok");
      await render();
      refreshLayerBadge();
    } catch (err) { setStatus(err.message, "err"); }
  };
  const render = async () => {
    let data;
    try { data = await api("GET", "/api/v1/configurator/layer"); } catch (err) { box.replaceChildren(el("p", { class: "err pad" }, err.message)); return; }
    const files = data.files || [];
    const rows = files.map((f) => {
      const acts = [];
      const open = el("a", { href: "#" }, f.path);
      open.addEventListener("click", (e) => { e.preventDefault(); close(); openFile(f.path); });
      if (f.status !== "new" && !data.locked) {
        const cmp = el("button", { type: "button" }, t("cfg.versions_diff"));
        cmp.addEventListener("click", async () => {
          try { diffBox.textContent = (await api("GET", "/api/v1/configurator/layer/diff?path=" + encodeURIComponent(f.path))).diff || ""; }
          catch (err) { diffBox.textContent = err.message; }
        });
        acts.push(cmp);
      }
      if (f.status === "conflict") {
        const mine = el("button", { type: "button" }, t("cfg.layer_keep_mine"));
        mine.addEventListener("click", () => resolve(f.path, "mine"));
        acts.push(" ", mine);
      }
      if (f.status !== "new") {
        const vendor = el("button", { type: "button" }, t("cfg.layer_take_vendor"));
        vendor.addEventListener("click", () => resolve(f.path, "vendor"));
        acts.push(" ", vendor);
      }
      const st = el("span", { class: "layer-st " + f.status }, t("cfg.layer_st_" + f.status) + (f.reason ? " (" + t("cfg.layer_why_" + f.reason) + ")" : ""));
      return el("tr", null, el("td", null, open), el("td", null, st), el("td", null, ...acts));
    });
    const exp = el("button", { type: "button", title: t("cfg.layer_export_title") }, t("cfg.layer_export"));
    exp.addEventListener("click", async () => { try { await layerExport(); } catch (err) { setStatus(err.message, "err"); } });
    const picker = el("input", { type: "file", accept: ".zip,application/zip", hidden: true });
    picker.addEventListener("change", async () => {
      const f = picker.files && picker.files[0];
      picker.value = "";
      if (!f || !confirm(t("cfg.layer_import_confirm", { name: f.name }))) return;
      try { const res = await layerImport(f); setStatus(noteText(res), "ok"); await render(); refreshLayerBadge(); }
      catch (err) { setStatus(err.message, "err"); diffBox.textContent = err.message; }
    });
    const imp = el("button", { type: "button", title: t("cfg.layer_import_title") }, t("cfg.layer_import"));
    imp.addEventListener("click", () => picker.click());
    box.replaceChildren(
      el("div", { class: "cfg-modal-head" }, el("b", null, t("cfg.layer_changes")), el("button", { type: "button", onclick: close }, "✕")),
      el("p", { class: "muted pad" }, t("cfg.layer_title")),
      el("div", { class: "pad" }, exp, " ", imp, picker),
      files.length ? el("table", { class: "cfg-table" }, el("tbody", null, rows)) : el("p", { class: "muted pad" }, t("cfg.layer_none")),
      diffBox);
  };
  await render();
}

// refreshLayerBadge — belgidagi ziddiyatlar soni (o'zgarishdan keyin).
function refreshLayerBadge() {
  api("GET", "/api/v1/metadata").then((m) => showLayerMode(m.config_layer)).catch(() => {});
}

// lineDiff - ikki matnning qatorma-qator farqi (LCS; katta faylda oddiy "hammasi özgardi"). [{op: " "|"-"|"+", text}]
function lineDiff(a, b) {
  const A = a ? a.split("\n") : [], B = b ? b.split("\n") : [];
  if (A.length * B.length > 4e6) return [...A.map((x) => ({ op: "-", text: x })), ...B.map((x) => ({ op: "+", text: x }))];
  const n = A.length, m = B.length, L = Array.from({ length: n + 1 }, () => new Int32Array(m + 1));
  for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--) L[i][j] = A[i] === B[j] ? L[i + 1][j + 1] + 1 : Math.max(L[i + 1][j], L[i][j + 1]);
  const out = [];
  let i = 0, j = 0;
  while (i < n && j < m) {
    if (A[i] === B[j]) { out.push({ op: " ", text: A[i] }); i++; j++; } else if (L[i + 1][j] >= L[i][j + 1]) out.push({ op: "-", text: A[i++] }); else out.push({ op: "+", text: B[j++] });
  }
  while (i < n) out.push({ op: "-", text: A[i++] });
  while (j < m) out.push({ op: "+", text: B[j++] });
  return out;
}

// diffView - özgarmagan qatorlar 3 tadan ortiq bo'lsa yig'iladi.
function diffView(a, b) {
  const d = lineDiff(a, b);
  const pre = el("pre", { class: "cfg-diff ai-diff" });
  for (let k = 0; k < d.length; k++) {
    const x = d[k];
    if (x.op === " ") {
      const near = d.slice(Math.max(0, k - 3), k + 4).some((y) => y.op !== " ");
      if (!near) { if (pre.lastChild && pre.lastChild.className === "dl-skip") continue; pre.append(el("div", { class: "dl-skip" }, "...")); continue; }
    }
    pre.append(el("div", { class: x.op === "+" ? "dl-add" : x.op === "-" ? "dl-del" : "dl-ctx" }, x.op + " " + x.text));
  }
  return pre;
}

// escClose - oynani Escape bilan ham yopadi; qaytgani - yopiş funksiyasi.
function escClose(overlay) {
  const close = () => { document.removeEventListener("keydown", onKey); overlay.remove(); };
  const onKey = (e) => { if (e.key === "Escape") close(); };
  document.addEventListener("keydown", onKey);
  return close;
}

// showAIAssistant (B56) - so'z bilan tavsif -> takliflar -> farqni ko'riş -> tanlab qabul qiliş. Suhbat oyna yopilguncha saqlanadi.
const aiHistory = [];
async function showAIAssistant() {
  const overlay = el("div", { class: "cfg-overlay" });
  const box = el("div", { class: "cfg-modal ai-modal" });
  overlay.append(box);
  const close = escClose(overlay);
  overlay.addEventListener("click", (e) => { if (e.target === overlay) close(); });
  document.body.append(overlay);
  const log = el("div", { class: "ai-log" });
  const result = el("div", { class: "ai-result" });
  const input = el("textarea", { rows: 4, placeholder: t("cfg.ai_placeholder") });
  const send = el("button", { type: "button", class: "primary" }, t("cfg.ai_send"));
  const closeBtn = el("button", { type: "button" }, t("cfg.close"));
  closeBtn.addEventListener("click", close);
  const drawLog = () => log.replaceChildren(...aiHistory.map((m) => el("div", { class: "ai-msg ai-" + m.role }, m.text)));
  const drawProposals = (res) => {
    const props = res.proposals || [];
    if (!props.length) { result.replaceChildren(); return; }
    const checks = props.map(() => el("input", { type: "checkbox", checked: true }));
    const items = props.map((p, i) => {
      const det = el("details", { open: props.length <= 3 },
        el("summary", null, checks[i], " ", el("b", null, p.path), " ", el("span", { class: "muted" }, p.created ? t("cfg.ai_new") : t("cfg.ai_changed"))),
        diffView(p.old, p.new));
      checks[i].addEventListener("click", (e) => e.stopPropagation());
      return det;
    });
    const apply = el("button", { type: "button", class: "primary" }, t("cfg.ai_apply"));
    const msg = el("p", { class: res.check ? "err" : "muted" }, res.check ? t("cfg.ai_check_failed", { err: res.check }) : t("cfg.ai_check_ok"));
    apply.addEventListener("click", async () => {
      const files = props.filter((_, i) => checks[i].checked).map((p) => ({ path: p.path, content: p.new }));
      if (!files.length) return;
      apply.disabled = true;
      try {
        const r = await api("POST", "/api/v1/configurator/ai/apply", { files });
        setStatus(t("cfg.ai_applied", { n: r.written.length }), "ok");
        await loadTree();
        result.replaceChildren(el("p", { class: "ok" }, t("cfg.ai_applied", { n: r.written.length }) + " " + t("cfg.ai_press_play")));
      } catch (err) { msg.className = "err"; msg.textContent = err.message; apply.disabled = false; }
    });
    result.replaceChildren(el("h3", null, t("cfg.ai_proposals")), ...items, msg, el("div", { class: "ai-actions" }, apply));
  };
  send.addEventListener("click", async () => {
    const prompt = input.value.trim();
    if (!prompt) return;
    send.disabled = true;
    const prev = aiHistory.slice();
    aiHistory.push({ role: "user", text: prompt });
    drawLog();
    result.replaceChildren(el("p", { class: "muted" }, t("cfg.ai_thinking")));
    try {
      const res = await api("POST", "/api/v1/configurator/ai", { prompt, messages: prev });
      aiHistory.push({ role: "assistant", text: res.text || "" });
      input.value = "";
      drawLog();
      drawProposals(res);
    } catch (err) {
      aiHistory.pop(); drawLog();
      result.replaceChildren(el("p", { class: "err" }, err.message));
    } finally { send.disabled = false; }
  });
  input.addEventListener("keydown", (e) => { if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) send.click(); });
  drawLog();
  box.replaceChildren(el("h2", null, t("cfg.ai")), el("p", { class: "muted" }, t("cfg.ai_hint")), log, input,
    el("div", { class: "ai-actions" }, send, closeBtn), result);
  input.focus();
}

async function showVersions() {
  const overlay = el("div", { class: "cfg-overlay" });
  const box = el("div", { class: "cfg-modal" });
  overlay.append(box);
  const close = escClose(overlay);
  overlay.addEventListener("click", (e) => { if (e.target === overlay) close(); });
  document.body.append(overlay);
  const diffBox = el("pre", { class: "cfg-diff" });
  const render = async () => {
    let list = [];
    try { list = await api("GET", "/api/v1/configurator/versions"); } catch (err) { box.replaceChildren(el("p", { class: "err" }, err.message)); return; }
    const save = el("button", { type: "button" }, t("cfg.versions_save"));
    save.addEventListener("click", async () => {
      const note = prompt(t("cfg.versions_note"), "") ;
      if (note === null) return;
      try { await api("POST", "/api/v1/configurator/versions", { note }); await render(); } catch (err) { setStatus(err.message, "err"); }
    });
    const rows = list.map((v) => {
      const cmp = el("button", { type: "button" }, t("cfg.versions_diff"));
      cmp.addEventListener("click", async () => {
        try {
          const d = await api("GET", "/api/v1/configurator/versions/" + encodeURIComponent(v.id) + "/diff");
          diffBox.textContent = d.length ? d.map((f) => "=== " + f.path + " (" + f.status + ")\n" + (f.diff || "")).join("\n") : t("cfg.versions_same");
        } catch (err) { diffBox.textContent = err.message; }
      });
      const rb = el("button", { type: "button" }, t("cfg.versions_rollback"));
      rb.addEventListener("click", async () => {
        if (!confirm(t("cfg.versions_rollback_confirm", { id: v.id }))) return;
        try { const r = await api("POST", "/api/v1/configurator/versions/" + encodeURIComponent(v.id) + "/rollback"); setStatus(noteText(r), "ok"); close(); } catch (err) { setStatus(err.message, "err"); }
      });
      return el("tr", null, el("td", null, new Date(v.created_at).toLocaleString(i18n.lang === "en" ? "en-GB" : "ru-RU")), el("td", null, v.user || ""), el("td", null, v.note || ""), el("td", null, String(v.files)), el("td", null, cmp, " ", rb));
    });
    box.replaceChildren(
      el("div", { class: "cfg-modal-head" }, el("b", null, t("cfg.versions")), el("button", { type: "button", onclick: close }, "✕")),
      el("div", { class: "pad" }, save),
      list.length ? el("table", { class: "cfg-table" }, el("tbody", null, rows)) : el("p", { class: "muted pad" }, t("cfg.versions_none")),
      diffBox);
  };
  await render();
}

// ---------------------------------------------------------------------------
// Veb-otladchik (B53, O67): obyekt skriptini - ötkaziş, yozişdan oldingi, forma skripti, işlov - ulagan modullari va
// kengaytmalari bilan qadamlab bajariş. Bajarish "quruq" - bazaga hech narsa yozilmaydi. Qator raqamiga bosish -
// to'xtash nuqtasi, o'ng tugma - shart. Fayllar: "" - tanlangan skript, "module:<nom>", "extension:<nom>".
const DEBUG_KINDS = ["document", "catalog", "processor"];
async function openDebugger(kind, name, obj) {
  const base = "/api/v1/configurator/debug";
  const overlay = el("div", { class: "cfg-overlay" });
  const box = el("div", { class: "cfg-modal dbg-modal" });
  overlay.append(box);
  // now - sessiyaning oxirgi maʼlum holati ("" - yöq). Aloqa uzilsa ham özgarmaydi: skript serverda yuraveradi.
  let alive = true, sid = null, now = "", live = false, starting = false, hotkeys = null, measuring = false;
  const stop = (id) => api("POST", `${base}/${id}/command`, { op: "stop" }).catch(() => {});
  const close = () => {
    alive = false;
    document.removeEventListener("keydown", hotkeys);
    overlay.remove();
    if (live) stop(sid);
  };
  document.body.append(overlay);
  const status = el("div", { class: "dbg-status muted" });
  const fail = (err) => { status.textContent = err.message; status.className = "dbg-status err"; };

  // --- Matn va töxtaş nuqtalari
  let files = [], shown = "", scripts = [], script = "", rowsOf = [];
  const bps = new Map(); // "fayl\nqator" -> shart
  const key = (file, line) => file + "\n" + line;
  const bpList = () => [...bps].map(([k, condition]) => { const [file, line] = k.split("\n"); return { file, line: +line, condition }; });
  let bpSent = Promise.resolve(); // birin-ketin: keçikkan eski röyxat yangisini bosmasin
  const sendBps = () => { if (live) bpSent = bpSent.then(() => api("POST", `${base}/${sid}/command`, { op: "breakpoints", breakpoints: bpList() })).catch(fail); };
  const fileName = (f) => f.startsWith("module:") ? t("cfg.debug_module", { n: f.slice(7) }) : f.startsWith("extension:") ? t("cfg.debug_ext", { n: f.slice(10) }) : t("cfg.debug_script");
  const tabs = el("div", { class: "dbg-files" });
  const srcTable = el("table", { class: "dbg-src" });
  const paintBp = (line) => {
    const td = rowsOf[line - 1].firstChild, cond = bps.get(key(shown, line));
    td.classList.toggle("dbg-bp", cond !== undefined);
    td.classList.toggle("dbg-cond", !!cond);
    td.title = cond || "";
  };
  // stopLine - töxtaş mumkin bölgan qator: şu yoki keyingisi (izoh, bösh qator va ifodaning davomida skript töxtamaydi).
  const stopLine = (line) => (files.find((f) => f.name === shown).lines || []).find((n) => n >= line);
  const showFile = (file) => {
    const f = files.find((x) => x.name === file);
    if (!f) return;
    shown = file;
    for (const b of tabs.children) b.classList.toggle("on", b.dataset.file === file);
    tabs.hidden = files.length < 2;
    rowsOf = f.source.replace(/\r?\n$/, "").split(/\r?\n/).map((text, i) => {
      const ln = el("td", { class: "dbg-ln" + (f.lines.includes(i + 1) ? "" : " dbg-off") }, String(i + 1));
      ln.addEventListener("click", () => {
        const at = stopLine(i + 1);
        if (!at) return;
        if (!bps.delete(key(shown, at))) bps.set(key(shown, at), "");
        paintBp(at); sendBps();
      });
      ln.addEventListener("contextmenu", (e) => {
        e.preventDefault();
        const at = stopLine(i + 1);
        const c = at && prompt(t("cfg.debug_cond"), bps.get(key(shown, at)) || "");
        if (typeof c !== "string") return;
        bps.set(key(shown, at), c.trim()); paintBp(at); sendBps();
      });
      return el("tr", null, ln, el("td", { class: "dbg-code" }, text || " "));
    });
    srcTable.replaceChildren(...rowsOf);
    for (const b of bpList()) if (b.file === file && rowsOf[b.line - 1]) paintBp(b.line);
  };
  const mark = (file, line, cls) => {
    if (line && file !== shown) showFile(file);
    for (const tr of rowsOf) tr.classList.remove("dbg-cur", "dbg-caller", "dbg-bad");
    const tr = line && file === shown && rowsOf[line - 1];
    if (tr) { tr.classList.add(cls); tr.scrollIntoView({ block: "nearest" }); }
  };

  // --- Skript, yozuv va kiritiladigan maʼlumot
  const scriptSel = el("select", { class: "dbg-input" });
  const recSel = el("select", { class: "dbg-input", "data-dbg": "record" });
  const find = el("input", { type: "search", class: "dbg-input", placeholder: t("cfg.debug_find") });
  const input = el("textarea", { class: "dbg-input", rows: kind === "processor" ? "4" : "8", spellcheck: "false" });
  const inputLabel = el("label", null, t(kind === "processor" ? "cfg.debug_params" : "cfg.debug_input"));
  const scriptTitle = (n) => {
    if (n === "posting") return t("cfg.debug_posting");
    if (n.startsWith("on_change:")) return t("cfg.ot_on_change") + ": " + n.slice(10);
    if (n.startsWith("command:")) return t("cfg.debug_command") + ": " + n.slice(8);
    return t("cfg.ot_" + n);
  };
  const needsInput = () => (scripts.find((x) => x.name === script) || {}).input;
  const query = (s) => `kind=${kind}&name=${enc(name)}&script=${enc(s)}`;
  // Skript, qidiruv yoki yozuv almaşsa oldingi sörov javobi eskiradi. Oxirgisi yuklanmaguniça boşlab bölmaydi: ekrandagi
  // maʼlumot hali avvalgi yozuv yoki skriptniki. fn(fresh): fresh() yolğon bölsa natija qöyilmaydi.
  let asked = 0, loaded = 0;
  const load = async (fn) => {
    const my = ++asked, fresh = () => alive && my === asked;
    setButtons(now);
    try {
      await fn(fresh);
      if (fresh()) loaded = my;
    } catch (err) { if (fresh()) fail(err); }
    setButtons(now);
  };
  const loadInput = async (fresh) => {
    const on = needsInput();
    input.hidden = inputLabel.hidden = !on;
    if (!on) return;
    const data = await api("GET", `${base}/input?${query(script)}&id=${enc(recSel.value)}`);
    if (fresh()) input.value = JSON.stringify(data, null, 2);
  };
  const loadRecords = async (q, fresh) => {
    const path = `/api/v1/${kind}s/${enc(name)}`, want = recSel.value;
    let list;
    if (/^[0-9a-f-]{36}$/i.test(q)) {
      const one = await api("GET", `${path}/${enc(q)}`);
      list = [kind === "document" ? one.header : one];
    } else {
      list = await api("GET", `${path}?limit=100${kind === "document" ? "&order=desc" : ""}${q ? "&q=" + enc(q) : ""}`);
    }
    if (!fresh()) return;
    recSel.replaceChildren(...list.map((d) => el("option", { value: d.id }, (d.number || d.title || d.name || d.code || d.id) + (d.date ? " · " + String(d.date).slice(0, 10) : "") + (d.posted ? " ✓" : ""))));
    if (needsInput()) recSel.prepend(el("option", { value: "" }, t("cfg.debug_new")));
    else if (!list.length) recSel.append(el("option", { value: "" }, t("cfg.debug_no_docs")));
    if (list.some((d) => d.id === want)) recSel.value = want;
    else if (list.length) recSel.value = list[0].id;
  };
  const loadScript = async (next, fresh = () => true) => {
    const src = await api("GET", `${base}/source?${query(next)}`);
    if (!fresh()) return;
    files = src.files; scripts = src.scripts; script = src.script;
    for (const b of bpList()) if (!b.file || !files.some((f) => f.name === b.file)) bps.delete(key(b.file, b.line));
    scriptSel.replaceChildren(...scripts.map((x) => el("option", { value: x.name }, scriptTitle(x.name))));
    scriptSel.value = script;
    tabs.replaceChildren(...files.map((f) => el("button", { type: "button", "data-file": f.name, onclick: () => showFile(f.name) }, fileName(f.name))));
    if (files.length) showFile(files[0].name); // ötkaziş kodi faqat kengaytmada bölsa asosiy matn yöq
  };

  // --- Bajariş
  const onEntry = el("input", { type: "checkbox" });
  const stack = el("div", { class: "dbg-stack" });
  const vars = el("div", { class: "dbg-vars" });
  const evalIn = el("input", { type: "text", class: "dbg-eval", placeholder: "qty * decimal(row.price)" });
  const evalOut = el("pre", { class: "dbg-evalout" });
  const result = el("pre", { class: "dbg-result" });
  const command = async (op) => {
    if (!live) return;
    if (op !== "pause" && op !== "stop") {
      if (now !== "paused") return;
      setButtons("running"); // ikkinçi bosiş şu qadamning javobini kutadi
    }
    const id = sid;
    try { await api("POST", `${base}/${id}/command`, { op }); } catch (err) { // yetib borgani nomaʼlum: haqiqiy holat söraladi
      const st = await api("GET", `${base}/${id}?since=-1`).catch(() => null);
      if (st && alive && sid === id) render(st);
      status.textContent = err.message;
    }
  };
  const btn = (label, op) => el("button", { type: "button", "data-op": op, onclick: () => command(op) }, t(label));
  const startBtn = el("button", { type: "button", class: "play" }, t("cfg.debug_start"));
  const measureBtn = el("button", { type: "button", "data-dbg": "measure", title: t("cfg.debug_measure_hint") }, t("cfg.debug_measure"));
  const pausedBtns = [btn("cfg.debug_continue", "continue"), btn("cfg.debug_over", "step_over"), btn("cfg.debug_step", "step"), btn("cfg.debug_out", "step_out")];
  const pauseBtn = btn("cfg.debug_pause", "pause"), stopBtn = btn("cfg.debug_stop", "stop");
  let level = 0;
  const setButtons = (st) => {
    now = st;
    live = st === "paused" || st === "running";
    scriptSel.disabled = live || starting;
    startBtn.disabled = measureBtn.disabled = live || starting || asked !== loaded || !files.length;
    for (const b of pausedBtns) b.disabled = st !== "paused";
    pauseBtn.disabled = st !== "running" || measuring;
    stopBtn.disabled = !live;
    evalIn.disabled = st !== "paused" && st !== "error";
  };
  const showVars = (list) => vars.replaceChildren(list && list.length
    ? el("table", { class: "cfg-table" }, el("tbody", null, list.map((v) => el("tr", null, el("td", { class: "k" }, v.name), el("td", { class: "muted" }, v.type), el("td", { class: "dbg-val" }, v.value)))))
    : "");
  let turn = 0; // yangi holat yoki stekdagi tanlov: undan oldingi sörov javobi körsatilmaydi
  const showStack = (st) => {
    const calls = st.stack || [];
    stack.replaceChildren(...calls.map((c, i) => el("button", {
      type: "button", class: i === level ? "on" : "", onclick: async () => {
        const my = ++turn;
        level = i;
        showStack(st);
        mark(c.file, c.line, i ? "dbg-caller" : st.status === "error" ? "dbg-bad" : "dbg-cur");
        if (!i) return showVars(st.vars);
        try {
          const list = (await api("GET", `${base}/${sid}/vars?level=${i}`)).vars;
          if (my === turn) showVars(list);
        } catch (err) { if (my === turn) fail(err); }
      },
    }, (c.func ? c.func + "() · " : "") + fileName(c.file) + ":" + c.line)));
    if (st.depth > calls.length) stack.append(el("span", { class: "muted" }, "… " + st.depth));
  };
  // Tezlik ölçovi: qatorlar vaqt böyiça, qatorga bosilsa manbada körsatiladi.
  const prof = el("div", { class: "dbg-prof", hidden: true });
  const millis = (us) => (us / 1000).toFixed(us < 100000 ? 2 : 0);
  const showProfile = (p) => {
    prof.hidden = !p;
    prof.replaceChildren(...(p ? [
      el("div", { class: "muted" }, t("cfg.debug_prof_total", { ms: millis(p.us) })),
      el("table", { class: "cfg-table" },
        el("thead", null, el("tr", null, ["line", "count", "ms", "share", "code"].map((c) => el("th", null, t("cfg.debug_prof_" + c))))),
        el("tbody", null, p.lines.map((r) => el("tr", { onclick: () => mark(r.file, r.line, "dbg-caller") },
          el("td", { class: "k" }, (r.file ? fileName(r.file) + " : " : "") + r.line), el("td", { class: "num" }, String(r.count)),
          el("td", { class: "num" }, millis(r.us)), el("td", { class: "num" }, p.us ? Math.round((100 * r.us) / p.us) + "%" : ""),
          el("td", { class: "dbg-val" }, r.text))))),
    ] : []));
  };
  let seen = 0; // körsatilgan holat versiyasi
  const render = (st) => {
    if (st.version < seen) return;
    const same = st.version === seen;
    seen = st.version;
    setButtons(st.status);
    status.textContent = t("cfg.debug_st_" + st.status) + (st.line ? " - " + (st.file ? fileName(st.file) + ", " : "") + t("cfg.debug_line", { n: st.line }) : "") + (st.note ? " (" + st.note + ")" : "");
    status.className = "dbg-status " + (st.status === "error" ? "err" : st.status === "done" ? "ok" : "muted");
    if (same) return; // tanlangan stek qatori va fayl joyida qoladi
    level = 0; turn++;
    mark(st.file, st.line, st.status === "error" ? "dbg-bad" : "dbg-cur");
    showStack(st);
    showVars(st.vars);
    showProfile(st.profile);
    if (st.status === "error") result.textContent = st.error || "";
    else if (st.status === "done") result.textContent = t("cfg.debug_result") + "\n" + JSON.stringify(st.result, null, 2);
    else if (st.status === "stopped") result.textContent = "";
  };
  // Aloqa uzilsa qayta sörayveradi: skript serverda töxtab turibdi, uni davom ettiriş yoki töxtatiş mumkin bölib qoladi.
  // Server javob berib rad etsa (sessiya muddati ötgan, huquq yöq) - tugadi.
  const poll = async (id) => {
    let wait = 0;
    while (alive && live && sid === id) {
      let st;
      try { st = await api("GET", `${base}/${id}?since=${wait ? -1 : seen}`); }
      catch (err) {
        if (!alive) return;
        fail(err);
        if (err.status && err.status < 500) { setButtons(""); return; }
        wait = Math.min(wait * 2 || 500, 5000);
        await new Promise((done) => setTimeout(done, wait));
        continue;
      }
      wait = 0;
      if (alive && sid === id) render(st);
    }
  };
  const start = async (measure) => {
    if (startBtn.disabled) return;
    const body = { kind, name, script, breakpoints: bpList(), stop_on_entry: onEntry.checked, measure };
    let id;
    try {
      if (kind === "processor") body.params = JSON.parse(input.value || "{}");
      else {
        body.id = recSel.value;
        if (needsInput()) body.input = JSON.parse(input.value || "{}");
        else if (!body.id) return;
      }
      result.textContent = ""; evalOut.textContent = ""; showProfile(null); measuring = measure;
      starting = true; setButtons("");
      id = (await api("POST", base, body)).id;
    } catch (err) { starting = false; setButtons(""); fail(err); return; }
    if (!alive) { stop(id); return; } // javobgaça oyna yopildi: sessiya egasiz qolmasin
    sid = id; starting = false; seen = 0;
    setButtons("running");
    if (JSON.stringify(bpList()) !== JSON.stringify(body.breakpoints)) sendBps(); // javobgaça nuqta özgardi
    poll(id);
  };
  startBtn.addEventListener("click", () => start(false));
  measureBtn.addEventListener("click", () => start(true));
  let evals = 0;
  evalIn.addEventListener("keydown", async (e) => {
    if (e.key !== "Enter" || !sid) return;
    const my = ++evals, at = turn;
    let text;
    try { const v = await api("POST", `${base}/${sid}/eval`, { expr: evalIn.value, level }); text = v.value + "  (" + v.type + ")"; }
    catch (err) { text = err.message; }
    if (my === evals && at === turn) evalOut.textContent = text;
  });
  // Tugmalar 1C'dagidek va butun sahifada (maydon o'chirilganda fokus body'ga o'tadi), oyna yopilganda olib tashlanadi.
  hotkeys = (e) => {
    const op = { F5: "continue", F10: "step_over", F11: e.shiftKey ? "step_out" : "step" }[e.key];
    if (op) { e.preventDefault(); if (!e.repeat) command(op); } // bosib turilsa skript nazoratsiz yugurib ketardi
  };
  document.addEventListener("keydown", hotkeys);

  try { await loadScript(""); } catch (err) { box.replaceChildren(el("div", { class: "cfg-modal-head" }, el("b", null, name), el("button", { type: "button", onclick: close }, "✕")), el("p", { class: "err pad" }, err.message)); return; }
  let entry;
  if (kind === "processor") {
    const tmpl = {};
    for (const f of (obj && obj.fields) || []) tmpl[f.name] = f.type === "int" ? 0 : f.type === "bool" ? false : "";
    input.value = JSON.stringify(tmpl, null, 2);
    entry = [inputLabel, input];
  } else {
    const records = async (fresh) => {
      await loadRecords(find.value.trim(), fresh);
      if (fresh()) await loadInput(fresh);
    };
    scriptSel.addEventListener("change", () => load(async (fresh) => {
      try { await loadScript(scriptSel.value, fresh); } catch (err) { if (fresh()) scriptSel.value = script; throw err; }
      if (fresh()) await records(fresh);
    }));
    recSel.addEventListener("change", () => load(loadInput));
    find.addEventListener("change", () => load(records));
    entry = [el("label", null, t("cfg.debug_script")), scriptSel, el("label", null, t("cfg.debug_doc")), find, recSel, inputLabel, input];
    if (files.length) await load(records);
  }
  setButtons("");
  if (!files.length) status.textContent = t("cfg.debug_no_script");
  overlay.tabIndex = -1;
  box.replaceChildren(
    el("div", { class: "cfg-modal-head" }, el("b", null, t("cfg.debug") + ": " + name), el("button", { type: "button", onclick: close }, "✕")),
    el("p", { class: "muted pad" }, t("cfg.debug_hint") + (kind === "processor" ? " " + t("cfg.debug_hint_proc") : "")),
    el("div", { class: "dbg-body" },
      el("div", { class: "dbg-left" }, tabs, el("div", { class: "dbg-text" }, srcTable), prof),
      el("div", { class: "dbg-right" }, entry,
        el("label", { class: "dbg-check" }, onEntry, " ", t("cfg.debug_on_entry")),
        el("div", { class: "dbg-btns" }, startBtn, measureBtn, pausedBtns, pauseBtn, stopBtn),
        status, result,
        el("h4", null, t("cfg.debug_stack")), stack,
        el("h4", null, t("cfg.debug_vars")), vars,
        el("h4", null, t("cfg.debug_eval")), evalIn, evalOut)));
  overlay.focus();
}

// packProgram - joriy sxemani tayyor dasturga qadoqlaydi (POST /api/v1/configurator/pack). Avval
// saqlanmagan o'zgarishlar bo'lsa ogohlantiriladi: qadoq diskdagi fayllardan tuziladi.
async function packProgram() {
  const btn = document.getElementById("packbtn");
  const guess = (btn.dataset.app || "Dastur").split(/\s+[-\u2013\u2014]\s+/)[0].replace(/[^\p{L}\p{N} ._-]/gu, "").trim() || "Dastur";
  const name = prompt(t("cfg.pack_prompt"), guess + ".exe");
  if (!name) return;
  const lock = confirm(t("cfg.pack_lock"));
  btn.disabled = true;
  setStatus(t("cfg.pack_running"));
  try {
    const res = await api("POST", "/api/v1/configurator/pack", { out: name, lock });
    setStatus(t("cfg.pack_done", { path: res.path }), "ok");
  } catch (err) {
    setStatus(err.message, "err");
  } finally {
    btn.disabled = false;
  }
}

function setStatus(msg, kind) {
  $status.textContent = msg;
  $status.title = msg || "";
  $status.className = "status " + (kind || "");
}

// ---------------------------------------------------------------------------
// Metadata daraxti (chap panel)
// ---------------------------------------------------------------------------

async function loadTree() {
  try {
    const [tree, meta, files] = await Promise.all([api("GET", "/api/v1/configurator/tree"), api("GET", "/api/v1/metadata?all=1").catch(() => null),
      api("GET", "/api/v1/configurator/files").catch(() => ({ files: [] }))]);
    state.tree = tree;
    state.meta = meta;
    state.files = files.files;
    if (rd) rdApplied(); // ▶ dan keyin: köriş yangi sxemada
    renderTree();
    document.getElementById("play").classList.toggle("pending", !!tree.pending);
    setStatus(tree.pending ? t("cfg.schema_pending") : t("cfg.schema_version", { version: state.tree.version.slice(0, 12) }), "ok");
  } catch (err) {
    $tree.innerHTML = "";
    $tree.append(el("p", { class: "muted pad" }, err.message));
    setStatus(err.message, "err");
  }
}

function el(tag, props, ...children) {
  const n = document.createElement(tag);
  if (props) for (const [k, v] of Object.entries(props)) {
    if (k.startsWith("on")) n.addEventListener(k.slice(2), v);
    else if (k === "class") n.className = v;
    else if (v === false || v == null) continue; // mantiqiy atribut (selected, disabled, checked): false - qo'yilmaydi
    else if (v === true) n.setAttribute(k, "");
    else n.setAttribute(k, v);
  }
  for (const c of children.flat(Infinity)) {
    if (c == null || c === false) continue;
    n.append(c instanceof Node ? c : String(c));
  }
  return n;
}

// NAV_KEYS — daraxt guruhi turi -> asosiy interfeys menyusidagi katalog kaliti
// (yo'q turlar — subconto_type — serverdan kelgan inglizcha nom bilan qoladi).
const NAV_KEYS = {
  catalog: "nav.catalogs", document: "nav.documents", register: "nav.registers",
  information_register: "nav.info_registers", chart_of_accounts: "nav.charts",
  accounting_register: "nav.ledgers", report: "nav.reports", dashboard: "nav.dashboards",
  task: "nav.tasks", processor: "nav.processors", calculation_register: "nav.calc_registers", chart_of_accounts_mapping: "nav.mappings",
  journal: "nav.journals", http_service: "nav.http_services",
};
// Yangi obyekt shabloni bor turlar (POST /configurator/objects; register - showTreeMenu'da, öz matni bilan): task, processor, chart_of_characteristics, role.
const GENERIC_NEW = ["task", "processor", "chart_of_characteristics", "role", "http_service"];

// Faqat guruh sarlavhasida o'ng tugma bilan: "+ Yangi Catalog/Document"
// (hozircha — boshqa kind'lar uchun qo'shish hali qurilmagan, faylni
// muharrirda qo'lda yaratish mumkin).
function showTreeMenu(ev, kind) {
  ev.preventDefault();
  const actions = [];
  if (kind === "catalog") actions.push([t("cfg.new_catalog"), () => createObject("catalog")]);
  if (kind === "document") actions.push([t("cfg.new_document"), () => createObject("document")]);
  if (kind === "register") actions.push([t("cfg.new_register"), () => createGeneric("register", t("cfg.prompt_register_name"))]);
  if (kind === "report") actions.push([t("cfg.new_report"), () => {
    const name = prompt(t("cfg.prompt_report_name"));
    if (name) openReportDesigner(name.trim());
  }]);
  if (GENERIC_NEW.includes(kind)) actions.push([t("cfg.new_object", { kind }), () => createGeneric(kind)]);
  if (actions.length) showMenu(ev, actions);
}
function hideCtx() { $ctx.hidden = true; }
document.addEventListener("click", hideCtx);

async function createGeneric(kind, ask) {
  const name = prompt(ask || t("cfg.prompt_object_name", { kind }));
  if (!name) return;
  try {
    const res = await api("POST", "/api/v1/configurator/objects", { kind, name: name.trim() });
    setStatus(noteText(res), "ok");
    await loadTree();
    openText(res.path);
  } catch (err) {
    alert(err.message);
  }
}

async function createObject(kind) {
  const name = prompt(kind === "catalog" ? t("cfg.prompt_catalog_name") : t("cfg.prompt_document_name"));
  if (!name) return;
  try {
    const res = await api("POST", `/api/v1/configurator/${kind === "catalog" ? "catalogs" : "documents"}`, { name });
    setStatus(noteText(res), "ok");
    await loadTree();
    openText(res.path);
  } catch (err) {
    alert(err.message);
  }
}

// ---------------------------------------------------------------------------
// Xossalar (o'ng panel) — GET /api/v1/metadata'dan, faqat o'qish
// ---------------------------------------------------------------------------

async function showProps(kind, name) {
  $props.replaceChildren(el("p", { class: "muted pad" }, t("cfg.loading")));
  try {
    if (kind === "role") {
      $props.replaceChildren(el("h3", null, name), el("div", { class: "pad" },
        el("button", { type: "button", class: "fd-open-btn", onclick: () => openRoleDesigner(name) }, t("cfg.open_role_designer"))));
      return;
    }
    const meta = await api("GET", "/api/v1/metadata?all=1");
    const groupKey = { catalog: "catalogs", document: "documents", register: "registers", chart_of_accounts: "charts", accounting_register: "ledgers", information_register: "info_registers", subconto_type: "subconto_types", report: "reports", dashboard: "dashboards", task: "tasks", processor: "processors", calculation_register: "calc_registers", chart_of_accounts_mapping: "chart_mappings" }[kind];
    const obj = (meta[groupKey] || []).find((x) => x.name === name);
    if (!obj) { $props.replaceChildren(el("p", { class: "muted pad" }, t("cfg.not_in_runtime"))); return; }
    const rows = [[t("cfg.prop_name"), obj.name], [t("cfg.prop_kind"), kind]];
    const fields = obj.fields || obj.header || obj.attributes || obj.dimensions || obj.accounts;
    const table = el("table", null, rows.map(([k, v]) => el("tr", null, el("td", { class: "k" }, k), el("td", null, String(v)))));
    $props.replaceChildren(el("h3", null, name), table);
    if (Array.isArray(fields) && fields.length) {
      const fRows = fields.map((f) => el("tr", null,
        el("td", { class: "k" }, f.name || f.code), el("td", null, (f.type || f.title || "") + (f.ref_name ? " → " + f.ref_name : ""))));
      $props.append(el("h3", null, t("cfg.fields")), el("table", null, fRows));
    }
    // Forma dizayneri (2026-09-18) — faqat Catalog/Document (form: bo'limi
    // shu ikki kind uchun bor, qarang metadata/form.go).
    if (kind === "catalog" || kind === "document") {
      $props.append(el("div", { class: "pad" },
        el("button", { type: "button", class: "fd-open-btn", onclick: () => openFormDesigner(kind, name) }, t("cfg.open_form_designer"))));
    }
    if (["task", "processor", "chart_of_characteristics", "catalog"].includes(kind)) {
      $props.append(el("div", { class: "pad" },
        el("button", { type: "button", class: "fd-open-btn", onclick: () => openFieldsEditor(kind, name) }, t("cfg.open_fields_editor"))));
    }
    if (kind === "report") {
      $props.append(el("div", { class: "pad" },
        el("button", { type: "button", class: "fd-open-btn", onclick: () => openReportDesigner(name) }, t("cfg.open_report_designer"))));
    }
    if (DEBUG_KINDS.includes(kind)) {
      $props.append(el("div", { class: "pad" },
        el("button", { type: "button", class: "fd-open-btn", onclick: () => openDebugger(kind, name, obj) }, t("cfg.debug"))));
    }
  } catch (err) {
    $props.replaceChildren(el("p", { class: "muted pad err" }, err.message));
  }
}

// ---------------------------------------------------------------------------
// Forma dizayneri (2026-09-18, "Форма дизайнери" — AskUserQuestion orqali
// tanlangan skop: sarlavha maydonlarini guruhlarga joylashtirish + N ustunli
// grid, tabel qismi ustunlarining TARTIBI (hech qachon yashirmaydi — qarang
// PUT /configurator/{catalogs|documents}/{name}/form, configurator_form.go).
// Drag-and-drop — pool<->guruh/guruhlar orasida ko'chirish uchun; ↑/↓
// tugmalari — guruh/maydon ICHIDAGI tartib uchun (aniq, sinash oson,
// pointer-drag'ning nozik pozitsiya hisoblashisiz).
// ---------------------------------------------------------------------------

const $formDesigner = document.getElementById("form-designer");
let fd = null; // {kind, name, headerFields, sections, groups, sectionOrder, dirty, hadForm}
let fdDrag = null; // {field, origin} — joriy drag qilinayotgan chip

// restoreFormOpenButtons — "🎨 Forma dizayneri" tugmasini (openFormDesigner
// bosilganda disable qilingan) asl holatiga qaytaradi. openFormDesigner'ning
// HAR bir chiqish yo'lida (xato, topilmadi, muvaffaqiyat) va closeFormDesigner'da
// chaqiriladi — aks holda tugma "Yuklanmoqda…" holatida abadiy qolib
// qolardi (2026-09-18, brauzerda topilgan haqiqiy bug: "Yopish" bosilgach
// SHU tugma orqali qayta ochib bo'lmasdi).
function restoreFormOpenButtons() {
  $props.querySelectorAll(".fd-open-btn").forEach((b) => { b.disabled = false; b.textContent = t("cfg.open_form_designer"); });
}

async function openFormDesignerOld(kind, name) { // eski (0.31 gacha) dizayner, işlatilmaydi
  $props.querySelectorAll(".fd-open-btn").forEach((b) => { b.disabled = true; b.textContent = t("cfg.loading"); });
  // Diskdagi JORIY holat (ishlayotgan serverning xotiradagi reyestri emas —
  // saqlangan formani qayta ochganda eski holat chiqmasligi uchun).
  let obj;
  try {
    obj = await api("GET", `/api/v1/configurator/${kind === "catalog" ? "catalogs" : "documents"}/${enc(name)}/form`);
  } catch (err) {
    alert(err.message);
    restoreFormOpenButtons();
    return;
  }

  const headerFields = obj.fields || [];
  const sections = obj.sections || [];

  const groups = ((obj.form && obj.form.groups) || []).map((g) => ({
    title: g.title || "", columns: g.columns || 1, fields: g.fields.slice(), page: g.page || "",
  }));
  const sectionOrder = {};
  for (const sec of sections) {
    const cfg = obj.form && obj.form.sections && obj.form.sections[sec.name];
    const given = cfg && cfg.columns && cfg.columns.length ? cfg.columns : [];
    const known = new Set(given);
    sectionOrder[sec.name] = [...given, ...sec.fields.filter((f) => !known.has(f.name)).map((f) => f.name)];
  }

  fd = { kind, name, headerFields, sections, groups, sectionOrder, dirty: false, hadForm: !!obj.form };
  $editorHost.hidden = true;
  document.querySelectorAll("#workspace > .toolbar").forEach((n) => n.remove());
  $formDesigner.hidden = false;
  renderFormDesigner();
}

function closeFormDesignerOld() {
  fd = null;
  $formDesigner.hidden = true;
  $formDesigner.replaceChildren();
  designerClosed(); // xossalar oynasi ochiq bo'lsa - unga, aks holda Monaco (matn) rejimiga
  restoreFormOpenButtons();
}

function fdMarkDirty() { fd.dirty = true; renderFormDesigner(); }

// fieldChip — bitta maydon "chip"i. opts: {origin, onUp, onDown, onRemove}.
// `origin` — qayerdan kelgani ("pool" | guruh indeksi matni | "sec:<nom>"),
// drag boshlanganda saqlanadi va tushirilganda qayerdan olib tashlash
// kerakligini bildiradi.
function fieldChip(name, opts) {
  opts = opts || {};
  const chip = el("span", { class: "fd-chip", draggable: "true" },
    opts.onUp ? el("button", { type: "button", class: "fd-mini", title: t("cfg.up"), onclick: (ev) => { ev.stopPropagation(); opts.onUp(); } }, "↑") : null,
    opts.onDown ? el("button", { type: "button", class: "fd-mini", title: t("cfg.down"), onclick: (ev) => { ev.stopPropagation(); opts.onDown(); } }, "↓") : null,
    el("span", null, name),
    opts.onRemove ? el("button", { type: "button", class: "fd-x", title: t("cfg.remove"), onclick: (ev) => { ev.stopPropagation(); opts.onRemove(); } }, "×") : null);
  chip.dataset.field = name;
  chip.dataset.origin = opts.origin || "pool";
  return chip;
}

function renderFormDesigner() {
  const placed = new Set(fd.groups.flatMap((g) => g.fields));
  const pool = fd.headerFields.filter((f) => !placed.has(f.name));
  const poolEl = el("div", { class: "fd-pool", "data-drop": "pool" },
    pool.length ? pool.map((f) => fieldChip(f.name, { origin: "pool" })) : el("span", { class: "muted" }, t("cfg.fd.all_placed")));

  const groupsEl = fd.groups.map((g, gi) => el("div", { class: "fd-group card" },
    el("div", { class: "fd-group-head" },
      el("input", {
        type: "text", placeholder: t("cfg.fd.group_title_placeholder"), value: g.title,
        oninput: (ev) => { g.title = ev.target.value; fd.dirty = true; },
      }),
      el("input", {
        type: "text", class: "fd-page", placeholder: t("cfg.fd.page_placeholder"), value: g.page || "", title: t("cfg.fd.page_placeholder"),
        oninput: (ev) => { g.page = ev.target.value; fd.dirty = true; },
      }),
      el("label", { class: "fd-cols" }, t("cfg.fd.columns"),
        el("select", { onchange: (ev) => { g.columns = Number(ev.target.value); fdMarkDirty(); } },
          [1, 2, 3, 4].map((n) => el("option", { value: String(n), ...(n === g.columns ? { selected: "" } : {}) }, String(n))))),
      el("button", {
        type: "button", class: "fd-icon", title: t("cfg.fd.group_up"),
        onclick: () => { if (gi > 0) { [fd.groups[gi - 1], fd.groups[gi]] = [fd.groups[gi], fd.groups[gi - 1]]; fdMarkDirty(); } },
      }, "↑"),
      el("button", {
        type: "button", class: "fd-icon", title: t("cfg.fd.group_down"),
        onclick: () => { if (gi < fd.groups.length - 1) { [fd.groups[gi + 1], fd.groups[gi]] = [fd.groups[gi], fd.groups[gi + 1]]; fdMarkDirty(); } },
      }, "↓"),
      el("button", {
        type: "button", class: "fd-icon danger", title: t("cfg.fd.group_delete"),
        onclick: () => { fd.groups.splice(gi, 1); fdMarkDirty(); },
      }, "🗑")),
    el("div", { class: "fd-drop", "data-drop": "group", "data-gi": String(gi) },
      g.fields.length
        ? g.fields.map((n, i) => fieldChip(n, {
          origin: String(gi),
          onUp: i > 0 ? () => { [g.fields[i - 1], g.fields[i]] = [g.fields[i], g.fields[i - 1]]; fdMarkDirty(); } : null,
          onDown: i < g.fields.length - 1 ? () => { [g.fields[i + 1], g.fields[i]] = [g.fields[i], g.fields[i + 1]]; fdMarkDirty(); } : null,
          onRemove: () => { g.fields.splice(i, 1); fdMarkDirty(); },
        }))
        : el("span", { class: "muted" }, t("cfg.fd.drop_here")))));

  const sectionsEl = fd.sections.map((sec) => {
    const arr = fd.sectionOrder[sec.name];
    return el("div", { class: "fd-group card" },
      el("div", { class: "fd-group-head" }, el("b", null, t("cfg.fd.section", { name: sec.name })), el("span", { class: "muted" }, t("cfg.fd.section_hint"))),
      el("div", { class: "fd-drop", "data-drop": "section", "data-sec": sec.name },
        arr.map((n, i) => fieldChip(n, {
          origin: "sec:" + sec.name,
          onUp: i > 0 ? () => { [arr[i - 1], arr[i]] = [arr[i], arr[i - 1]]; fdMarkDirty(); } : null,
          onDown: i < arr.length - 1 ? () => { [arr[i + 1], arr[i]] = [arr[i], arr[i + 1]]; fdMarkDirty(); } : null,
        }))));
  });

  const addGroupBtn = el("button", { type: "button", class: "btn", onclick: () => { fd.groups.push({ title: "", columns: 1, fields: [] }); fdMarkDirty(); } }, t("cfg.fd.add_group"));

  const saveBtn = el("button", { onclick: saveFormDesigner }, t("cfg.save"));
  const clearBtn = fd.hadForm ? el("button", { onclick: clearFormDesigner }, t("cfg.fd.clear")) : null;
  const closeBtn = el("button", {
    onclick: () => { if (!fd.dirty || confirm(t("cfg.confirm_unsaved"))) closeFormDesigner(); },
  }, t("cfg.close"));

  $formDesigner.replaceChildren(
    el("div", { class: "toolbar" }, saveBtn, clearBtn, closeBtn,
      el("span", { class: "note" }, fd.kind + ": " + fd.name + (fd.dirty ? " " + t("cfg.unsaved_mark") : ""))),
    el("div", { class: "fd-body" },
      el("h3", null, t("cfg.fd.pool_title")), poolEl,
      el("h3", null, t("cfg.fd.groups_title")), groupsEl, addGroupBtn,
      fd.sections.length ? [el("h3", null, t("cfg.fd.sections_title")), sectionsEl] : null));

  wireFormDnD();
}

function wireFormDnD() {
  $formDesigner.querySelectorAll(".fd-chip").forEach((chip) => {
    chip.addEventListener("dragstart", (ev) => {
      fdDrag = { field: chip.dataset.field, origin: chip.dataset.origin };
      ev.dataTransfer.effectAllowed = "move";
      ev.dataTransfer.setData("text/plain", chip.dataset.field); // Firefox — dataTransfer bo'sh bo'lsa drag boshlanmaydi
      chip.classList.add("dragging");
    });
    chip.addEventListener("dragend", () => chip.classList.remove("dragging"));
  });
  $formDesigner.querySelectorAll("[data-drop]").forEach((zone) => {
    zone.addEventListener("dragover", (ev) => ev.preventDefault());
    zone.addEventListener("drop", (ev) => {
      ev.preventDefault();
      if (fdDrag) handleFieldDrop(zone, fdDrag);
      fdDrag = null;
    });
  });
}

function removeFieldFromOrigin(origin, field) {
  if (!origin || origin === "pool") return;
  if (origin.startsWith("sec:")) {
    const arr = fd.sectionOrder[origin.slice(4)];
    arr.splice(arr.indexOf(field), 1);
    return;
  }
  const arr = fd.groups[Number(origin)].fields;
  arr.splice(arr.indexOf(field), 1);
}

function handleFieldDrop(zone, info) {
  const kindZone = zone.dataset.drop;
  if (kindZone === "pool") {
    if (info.origin === "pool") return;
    removeFieldFromOrigin(info.origin, info.field);
  } else if (kindZone === "group") {
    const gi = Number(zone.dataset.gi);
    if (info.origin === String(gi) || info.origin.startsWith("sec:")) return; // o'zida yoki tabel maydoni — guruhga tushmaydi
    removeFieldFromOrigin(info.origin, info.field);
    if (!fd.groups[gi].fields.includes(info.field)) fd.groups[gi].fields.push(info.field);
  } else if (kindZone === "section") {
    // Tabel qismi ustunlari FAQAT o'z bo'limi ichida qayta tartiblanadi
    // (boshqa maydonlar tushirilmaydi — sxemada mavjud emas).
    const secName = zone.dataset.sec;
    if (info.origin !== "sec:" + secName) return;
    const arr = fd.sectionOrder[secName];
    arr.splice(arr.indexOf(info.field), 1);
    arr.push(info.field);
  }
  fdMarkDirty();
}

async function saveFormDesigner() {
  const groups = fd.groups.filter((g) => g.fields.length > 0).map((g) => ({ title: g.title || "", fields: g.fields, columns: g.columns, ...(g.page ? { page: g.page } : {}) }));
  const sections = {};
  for (const sec of fd.sections) {
    const natural = sec.fields.map((f) => f.name).join("");
    const current = fd.sectionOrder[sec.name].join("");
    if (current !== natural) sections[sec.name] = { columns: fd.sectionOrder[sec.name] };
  }
  const hasSections = Object.keys(sections).length > 0;
  const endpoint = `/api/v1/configurator/${fd.kind === "catalog" ? "catalogs" : "documents"}/${enc(fd.name)}/form`;
  try {
    if (!groups.length && !hasSections) {
      await api("DELETE", endpoint);
    } else {
      const payload = { groups };
      if (hasSections) payload.sections = sections;
      await api("PUT", endpoint, payload);
    }
    fd.dirty = false;
    fd.hadForm = groups.length > 0 || hasSections;
    setStatus(t("cfg.fd.saved"), "ok");
    renderFormDesigner();
  } catch (err) {
    alert(err.message);
  }
}

async function clearFormDesigner() {
  if (!confirm(t("cfg.fd.confirm_clear"))) return;
  try {
    await api("DELETE", `/api/v1/configurator/${fd.kind === "catalog" ? "catalogs" : "documents"}/${enc(fd.name)}/form`);
    fd.groups = [];
    for (const sec of fd.sections) fd.sectionOrder[sec.name] = sec.fields.map((f) => f.name);
    fd.hadForm = false;
    fd.dirty = false;
    setStatus(t("cfg.fd.cleared"), "ok");
    renderFormDesigner();
  } catch (err) {
    alert(err.message);
  }
}

// ---------------------------------------------------------------------------
// Monaco Editor — dastur içidagi tarqatma, AMD loader
// ---------------------------------------------------------------------------

let monacoReady = null;
function loadMonaco() {
  if (monacoReady) return monacoReady;
  monacoReady = new Promise((resolve, reject) => {
    if (typeof require === "undefined" || !require.config) {
      reject(new Error(t("cfg.monaco_failed")));
      return;
    }
    // Manzil configurator.html dagi loader.js dan (versiya bitta joyda). Muharrir menyusi: rus yoki ingliz.
    const base = document.getElementById("monaco-loader").getAttribute("src").replace(/\/loader\.js$/, "");
    require.config({ paths: { vs: base }, "vs/nls": { availableLanguages: { "*": i18n.lang === "en" ? "" : "ru" } } });
    require(["vs/editor/editor.main", "vs/basic-languages/markdown/markdown"], (_main, md) => {
      limitMarkdownEmbeds(md.language.tokenizer);
      registerTengoLanguage();
      registerYamlLanguage();
      registerQueryLanguage();
      registerQueryCompletion();
      registerTengoCompletion();
      registerCodeNavigation();
      resolve(window.monaco);
    }, reject);
  });
  return monacoReady;
}

// Tengo — 2026-09-05'da MUZLATILGAN skript tili (o'zi CLAUDE.md'da: "O'z
// DSL UMUMAN qurilmaydi"). Bu — YANGI til EMAS, faqat Go'ga o'xshash mavjud
// Tengo sintaksisi uchun Monaco'ning Monarch tokenizeri (asosiy kalit
// so'zlar + businesslogic'ning `movements`/`entries`/`records`/`balances`/
// `reject`/`decimal` global'lari — highlight uchun, validatsiya EMAS).
function registerTengoLanguage() {
  monaco.languages.register({ id: "tengo" });
  monaco.languages.setMonarchTokensProvider("tengo", {
    keywords: [
      "func", "if", "else", "for", "in", "return", "break", "continue",
      "import", "export", "true", "false", "undefined", "error",
      "var", "const",
    ],
    builtins: [
      "movements", "entries", "records", "balances", "prefetch", "header",
      "operative", "decimal", "reject", "len", "append", "string", "int",
      "float", "bool", "is_undefined", "type_name",
    ],
    tokenizer: {
      root: [
        [/\/\/.*$/, "comment"],
        [/\/\*/, "comment", "@comment"],
        [/"([^"\\]|\\.)*"/, "string"],
        [/\d+\.\d+|\d+/, "number"],
        [/[a-zA-Z_]\w*/, {
          cases: { "@keywords": "keyword", "@builtins": "type.identifier", "@default": "identifier" },
        }],
        [/[{}()\[\]]/, "@brackets"],
        [/[<>=!+\-*/%]+/, "operator"],
      ],
      comment: [
        [/[^/*]+/, "comment"],
        [/\*\//, "comment", "@pop"],
        [/[/*]/, "comment"],
      ],
    },
  });
}

// IRMOQ so'rov tili (2026-09-24, docs/query_language.md) — Monaco uchun Monarch
// tokenizeri: kalit so'zlar, virtual jadval metodlari va `&Parametr`. Bu — faqat
// bo'yash; haqiqiy tekshiruvni server qiladi (saqlashda butun sxema yuklanadi).
function registerQueryLanguage() {
  monaco.languages.register({ id: "irmoq-query" });
  monaco.languages.setMonarchTokensProvider("irmoq-query", {
    ignoreCase: true,
    keywords: [
      "select", "distinct", "as", "from", "join", "left", "right", "full", "inner", "outer", "on",
      "where", "group", "by", "having", "order", "asc", "desc", "limit", "offset",
      "union", "all", "totals", "overall", "insert", "into", "values", "update", "set", "delete", "case", "when", "then", "else", "end",
      "and", "or", "not", "in", "is", "null", "between", "like", "exists", "true", "false", "cast",
    ],
    builtins: [
      "sum", "count", "min", "max", "avg", "coalesce", "round", "abs", "lower", "upper",
      "trim", "length", "substring", "year", "month", "day",
      "beginofperiod", "endofperiod", "dateadd", "datediff", "replace", "strpos",
      "row_number", "rank", "dense_rank", "lag", "lead", "over", "partition",
      "balance", "turnover", "balanceandturnover", "slicelast", "turnoverdrcr",
    ],
    tokenizer: {
      root: [
        [/--.*$/, "comment"],
        [/\/\*/, "comment", "@comment"],
        [/'([^'\\]|\\.)*'/, "string"],
        [/&[a-zA-Z_]\w*/, "type.identifier"],
        [/\d+\.\d+|\d+/, "number"],
        [/[a-zA-Z_]\w*/, {
          cases: { "@keywords": "keyword", "@builtins": "type.identifier", "@default": "identifier" },
        }],
        [/[{}()\[\]]/, "@brackets"],
        [/[<>=!+\-*/%|]+/, "operator"],
      ],
      comment: [
        [/[^/*]+/, "comment"],
        [/\*\//, "comment", "@pop"],
        [/[/*]/, "comment"],
      ],
    },
  });
}


// ---------------------------------------------------------------------------
// So'rov tili avtoto'ldirishi (2026-09-24): takliflar SERVERDAN keladi
// (GET /api/v1/query/schema — query paketining haqiqiy jadval tavsiflari),
// shuning uchun til o'zgarsa ro'yxat ham o'zgaradi.
//
//   FROM / JOIN dan keyin — manbalar (Catalog.Items, Document.Sale.rows,
//   Register.Stock.Balance(&AsOf) …); `taxallus.` dan keyin — o'sha manbaning
//   ustunlari (havola ustunidan keyin yana bir pog'ona: e.supplier.title);
//   qolgan joyda — kalit so'zlar va funksiyalar.
// ---------------------------------------------------------------------------

let querySchema = null;
async function loadQuerySchema() {
  if (!querySchema) {
    try {
      querySchema = await api("GET", "/api/v1/query/schema");
    } catch (err) {
      querySchema = { relations: [], functions: [], keywords: [] };
    }
  }
  return querySchema;
}

// qlAliases — matndan `FROM <manba> AS <taxallus>` / `JOIN …` juftliklarini yig'adi
// (oddiy regexp — parser emas: taklif uchun yetarli, xato bo'lsa faqat taklif kamayadi).
function qlAliases(text) {
  const out = new Map();
  const re = /\b(?:FROM|JOIN)\s+([A-Za-z_][\w.]*)\s*(?:\([^)]*\))?\s*(?:AS\s+)?([A-Za-z_]\w*)?/gi;
  let m;
  while ((m = re.exec(text))) {
    const path = m[1];
    const alias = m[2] && !/^(AS|ON|WHERE|GROUP|ORDER|LEFT|RIGHT|FULL|INNER|JOIN|UNION|LIMIT|TOTALS|HAVING)$/i.test(m[2]) ? m[2] : path.split(".").pop();
    out.set(alias.toLowerCase(), path);
  }
  return out;
}

// qlRelation — yo'l bo'yicha manbani topadi; virtual jadval bo'lsa (…​.Balance)
// asosiy manbaga tushadi (virtual ustunlar alohida — pastda qo'shiladi).
function qlRelation(path) {
  const rels = (querySchema && querySchema.relations) || [];
  const low = path.toLowerCase();
  let r = rels.find((x) => x.name.toLowerCase() === low);
  if (r) return { rel: r, virtual: null };
  const parts = path.split(".");
  const last = parts.pop();
  r = rels.find((x) => x.name.toLowerCase() === parts.join(".").toLowerCase());
  if (r && (r.virtual || []).some((v) => v.toLowerCase() === last.toLowerCase())) return { rel: r, virtual: last };
  return { rel: null, virtual: null };
}

// qlVirtualColumns — virtual jadval natija ustunlari (resolver bilan bir xil qoida).
function qlVirtualColumns(rel, virtual) {
  const v0 = virtual.toLowerCase();
  if (rel.kind === "ledger") {
    // Buxgalteriya: Balance/Turnover — account + <res>_debit/_credit/_balance|_turnover;
    // TurnoverDrCr — debit_account, credit_account + <res>_turnover (subconto ustunlari argumentga qarab).
    const acc = rel.columns.find((c) => c.name === "debit_account");
    const res = rel.columns.filter((c) => c.name !== "line_no" && c.name !== "version" && (c.type.startsWith("decimal") || c.type === "int")); // line_no - xizmat ustuni, resurs emas
    if (v0 === "turnoverdrcr") {
      return rel.columns.filter((c) => c.name === "debit_account" || c.name === "credit_account")
        .concat(res.map((c) => ({ name: c.name + "_turnover", type: c.type })));
    }
    const out = acc ? [{ ...acc, name: "account" }] : [];
    if (v0 === "balanceandturnover") {
      // BalanceAndTurnover (2026-12-15): qoldiq sof va Dt/Kt yoyilgan, davr aylanmasi.
      const sfx = ["_opening", "_opening_dt", "_opening_ct", "_debit", "_credit", "_closing", "_closing_dt", "_closing_ct"];
      for (const c of res) sfx.forEach((s) => out.push({ name: c.name + s, type: c.type }));
      return out;
    }
    const last = v0 === "balance" ? "_balance" : "_turnover";
    for (const c of res) ["_debit", "_credit", last].forEach((s) => out.push({ name: c.name + s, type: c.type }));
    return out;
  }
  const dims = rel.columns.filter((c) => !/^(id|recorder_id|recorder_type|line_no|period|movement_kind|created_at|updated_at|version|deleted)$/.test(c.name));
  const res = [];
  const v = virtual.toLowerCase();
  for (const c of dims) {
    if (!c.type.startsWith("decimal") && !(c.type === "int")) continue;
    const add = (suffix) => res.push({ name: c.name + suffix, type: c.type });
    if (v === "balance") add("_balance");
    else if (v === "turnover") ["_receipt", "_expense", "_turnover"].forEach(add);
    else if (v === "balanceandturnover") ["_opening", "_receipt", "_expense", "_closing"].forEach(add);
  }
  const keys = dims.filter((c) => !c.type.startsWith("decimal") && c.type !== "int");
  if (v === "slicelast") return rel.columns;
  return keys.concat(res);
}

function registerQueryCompletion() {
  monaco.languages.registerCompletionItemProvider("irmoq-query", {
    triggerCharacters: [".", " ", "&"],
    provideCompletionItems: async (model, position) => {
      const schema = await loadQuerySchema();
      const line = model.getValueInRange({ startLineNumber: position.lineNumber, startColumn: 1, endLineNumber: position.lineNumber, endColumn: position.column });
      const all = model.getValue();
      const K = monaco.languages.CompletionItemKind;
      const word = model.getWordUntilPosition(position);
      const range = { startLineNumber: position.lineNumber, endLineNumber: position.lineNumber, startColumn: word.startColumn, endColumn: word.endColumn };
      const items = [];

      // 1) `taxallus.` yoki `taxallus.havola.` — ustunlar.
      const dot = /([A-Za-z_]\w*(?:\.\w+)*)\.\s*$/.exec(line);
      if (dot) {
        const parts = dot[1].split(".");
        const aliases = qlAliases(all);
        const path = aliases.get(parts[0].toLowerCase());
        if (path) {
          let { rel, virtual } = qlRelation(path);
          let cols = rel ? (virtual ? qlVirtualColumns(rel, virtual) : rel.columns) : [];
          for (let i = 1; i < parts.length && rel; i++) {
            const c = cols.find((x) => x.name.toLowerCase() === parts[i].toLowerCase());
            if (!c || !c.ref_kind) { cols = []; break; }
            const kindPrefix = { catalog: "Catalog.", document: "Document.", chart: "Chart." }[c.ref_kind];
            const target = qlRelation(kindPrefix + c.ref_name);
            rel = target.rel;
            cols = rel ? rel.columns : [];
          }
          for (const c of cols) {
            items.push({ label: c.name, kind: c.ref_kind ? K.Reference : K.Field, detail: c.type + (c.ref_name ? " -> " + c.ref_name : ""), insertText: c.name, range });
          }
          return { suggestions: items };
        }
      }

      // 2) FROM / JOIN dan keyin — manbalar (virtual jadvallar bilan).
      if (/\b(FROM|JOIN)\s+[\w.]*$/i.test(line)) {
        for (const r of schema.relations) {
          items.push({ label: r.name, kind: K.Struct, detail: r.kind, insertText: r.name, range });
          for (const v of r.virtual || []) {
            const args = v === "SliceLast" || v === "Balance" ? "(&AsOf)" : "(&From, &To)";
            items.push({ label: r.name + "." + v + args, kind: K.Function, detail: "virtual", insertText: r.name + "." + v + args, range });
          }
        }
        return { suggestions: items };
      }

      // 3) Qolgan joyda — kalit so'zlar va funksiyalar.
      for (const k of schema.keywords) items.push({ label: k, kind: K.Keyword, insertText: k, range });
      for (const f of schema.functions) items.push({ label: f, kind: K.Function, insertText: f + "(", detail: "funksiya", range });
      return { suggestions: items };
    },
  });
}

// Tengo avtoto'ldirish va hover (B52, OneBase "Синтакс-помощник DSL"): ma'lumotnoma serverdan
// (GET /api/v1/configurator/langref - businesslogic.LangRef va sxema nomlari). .tengo fayllarda va YAML ichidagi
// `script_inline: |` / `*script: |` bloklarida ishlaydi. Kontekst fayldagi `kind:` dan aniqlanadi.
let langRefPromise = null;
function loadLangRef() {
  if (!langRefPromise) langRefPromise = api("GET", "/api/v1/configurator/langref").catch(() => ({ items: [], keywords: [], schema: {} }));
  return langRefPromise;
}

function tengoContexts(text) {
  const m = /^kind:\s*(\w+)/m.exec(text);
  switch (m && m[1]) {
    case "document": return ["posting", "fill", "on_change", "on_open", "before_write", "post_question", "before_delete", "before_unpost"];
    case "catalog": return ["before_write", "before_delete"];
    case "document_extension": return ["posting"];
    case "processor": case "scheduled_job": case "update_handler": return ["processor"];
    case "http_service": return ["http"];
    case "chart_of_accounts_mapping": return ["mapping"];
    case "chart_of_calculations": return ["formula"];
  }
  return null; // .tengo modul yoki noma'lum - hammasi
}

// inScriptBlock - YAML'da kursor skript blokining içidami (configurator_code.js, scriptBlock).
function inScriptBlock(model, lineNo) { return !!scriptBlock(model, lineNo); }

function langDoc(it) {
  const d = it.doc || {};
  return d[i18n.lang] || d["uz-Cyrl"] && i18n.lang.startsWith("uz") && d["uz-Cyrl"] || d.ru || "";
}

function registerTengoCompletion() {
  const K = monaco.languages.CompletionItemKind;
  const provider = {
    triggerCharacters: ["."],
    provideCompletionItems: async (model, position) => {
      const lang = model.getLanguageId();
      const line = model.getValueInRange({ startLineNumber: position.lineNumber, startColumn: 1, endLineNumber: position.lineNumber, endColumn: position.column });
      const word = model.getWordUntilPosition(position);
      const range = { startLineNumber: position.lineNumber, endLineNumber: position.lineNumber, startColumn: word.startColumn, endColumn: word.endColumn };
      if (lang === YAML_LANG && !inScriptBlock(model, position.lineNumber)) return { suggestions: yamlSuggestions(line, range) };
      const ref = await loadLangRef();
      const own = codeSuggestions(model, position, line, range, ref); // sxema maydonlari va modul funksiyalari
      if (own) return { suggestions: own };
      const items = [];
      const item = (it, label, insert) => ({ label, kind: it.kind === "method" ? K.Method : it.kind === "builtin" ? K.Function : K.Variable,
        detail: it.signature, documentation: { value: langDoc(it) }, insertText: insert, range });
      // `ns.Obyekt.` yoki `query.privileged.` - shu global metodlari.
      let m = /\b(\w+)\.(\w+)\.\w*$/.exec(line);
      if (m && ((ref.schema[m[1]] || []).includes(m[2]) || isNamespace(ref, m[1], m[2]))) {
        for (const it of ref.items) if (it.kind === "method" && it.owner === m[1]) items.push(item(it, it.name, it.name + "("));
        return { suggestions: items };
      }
      // `ns.` - sxema obyektlari yoki metodlar (decimal, query).
      m = /\b(\w+)\.\w*$/.exec(line);
      if (m) {
        const objs = ref.schema[m[1]] || [];
        for (const n of objs) items.push({ label: n, kind: K.Struct, detail: m[1] + "." + n, insertText: n, range });
        // Sxema obyektli global'da (movements.<Registr>) metod obyekt nomidan keyin keladi.
        if (!objs.length) for (const it of ref.items) if (it.kind === "method" && it.owner === m[1]) items.push(item(it, it.name, it.name + "("));
        for (const it of ref.items) if (it.kind === "namespace" && it.owner === m[1]) items.push({ ...item(it, it.name, it.name), kind: K.Module });
        if (!items.length) for (const it of ref.items) if (it.kind === "method" && it.owner === "decimal") items.push(item(it, it.name, it.name + "("));
        return { suggestions: items };
      }
      const ctx = scriptContexts(model, position.lineNumber);
      for (const it of ref.items) {
        if (it.kind === "global" && (!ctx || !it.contexts || it.contexts.some((c) => ctx.includes(c)))) items.push(item(it, it.name, it.name));
        if (it.kind === "builtin") items.push(item(it, it.name, it.name + "("));
      }
      for (const k of ref.keywords) items.push({ label: k, kind: K.Keyword, insertText: k, range });
      if (/^\s*\w*$/.test(line)) items.push(...snippetItems(ref, ctx, range));
      return { suggestions: items };
    },
  };
  const hover = {
    provideHover: async (model, position) => {
      const w = model.getWordAtPosition(position);
      if (!w) return null;
      if (model.getLanguageId() === YAML_LANG && !inScriptBlock(model, position.lineNumber)) return null;
      const ref = await loadLangRef();
      const before = model.getLineContent(position.lineNumber).slice(0, w.startColumn - 1);
      const owner = (/(\w+)\.(?:\w+\.)?$/.exec(before) || [])[1];
      const mod = owner && (ref.modules || {})[moduleOf(model, owner)];
      const fn = mod && mod.exports.find((x) => x.name === w.word);
      if (fn) return { contents: [{ value: "**" + fn.name + (fn.func ? "(" + fn.params.join(", ") + ")" : "") + "**" }, { value: fn.doc || mod.path }] };
      const it = ref.items.find((x) => x.name === w.word && (x.kind !== "method" || x.owner === owner)) || ref.items.find((x) => x.name === w.word);
      if (!it) return null;
      return { contents: [{ value: "**" + it.signature + "**" }, { value: langDoc(it) }] };
    },
  };
  for (const id of ["tengo", YAML_LANG]) {
    monaco.languages.registerCompletionItemProvider(id, provider);
    monaco.languages.registerHoverProvider(id, hover);
  }
}

function languageFor(path) {
  if (path.endsWith(".tengo")) return "tengo";
  if (path.endsWith(".yaml") || path.endsWith(".yml")) return YAML_LANG;
  if (path.endsWith(".md")) return "markdown";
  return "plaintext";
}

let editor = null;
async function ensureEditor() {
  if (editor) return editor;
  const monaco = await loadMonaco();
  if (editor) return editor; // kutiş paytida boşqa çaqiruv yaratgan
  $editorHost.replaceChildren();
  editor = monaco.editor.create($editorHost, {
    theme: monacoTheme(), automaticLayout: true, minimap: { enabled: false },
    fontSize: 13,
  });
  editor.onDidChangeModelContent(() => {
    const tab = state.tabs.get(state.activePath);
    if (tab && !tab.dirty && tab.model.getAlternativeVersionId() !== tab.savedId) { tab.dirty = true; renderTabs(); }
    else if (tab && tab.dirty && tab.model.getAlternativeVersionId() === tab.savedId) { tab.dirty = false; renderTabs(); } // hammasi bekor qilindi
    scheduleCheck();
  });
  editor.addAction({ id: "irmoq.query", label: t("cfg.qc_title"), contextMenuGroupId: "1_modification", run: openCodeQuery });
  addScriptActions(editor);
  window.addEventListener("keydown", (ev) => {
    if ((ev.ctrlKey || ev.metaKey) && ev.key === "s") { ev.preventDefault(); saveActive(); }
  });
  return editor;
}

// ---------------------------------------------------------------------------
// Tab'lar
// ---------------------------------------------------------------------------

async function openFile(path) {
  try {
    await loadMonaco();
    await ensureEditor();
    if (!state.tabs.has(path)) {
      const model = await modelFor(path);
      if (!state.tabs.has(path)) state.tabs.set(path, { model, viewState: null, dirty: false, savedId: model.getAlternativeVersionId(), base: model.getValue() });
    }
    activateTab(path);
  } catch (err) {
    setStatus(err.message, "err");
    alert(err.message);
  }
}

function activateTab(path) {
  if (state.activePath && state.tabs.has(state.activePath)) {
    state.tabs.get(state.activePath).viewState = editor.saveViewState();
  }
  state.activePath = path;
  const tab = state.tabs.get(path);
  editor.setModel(tab.model);
  if (tab.viewState) editor.restoreViewState(tab.viewState);
  editor.focus();
  renderTabs();
  runCheck(false);
}

function closeTab(path, ev) {
  if (ev) ev.stopPropagation();
  const tab = state.tabs.get(path);
  if (tab && tab.dirty && !confirm(t("cfg.confirm_unsaved"))) return;
  if (tab) tab.model.dispose();
  state.tabs.delete(path);
  if (state.activePath === path) {
    state.activePath = null;
    const next = [...state.tabs.keys()].pop();
    if (next) activateTab(next);
    else if (editor) editor.setModel(null);
  }
  renderTabs();
}

function renderTabs() {
  $tabs.replaceChildren();
  for (const [path, tab] of state.tabs) {
    const short = path.split("/").pop();
    const tabEl = el("div", { class: "tab" + (path === state.activePath ? " active" : "") },
      tab.dirty ? el("span", { class: "dirty" }) : null,
      short,
      el("span", { class: "close", onclick: (ev) => closeTab(path, ev) }, "×"));
    tabEl.addEventListener("click", () => activateTab(path));
    $tabs.append(tabEl);
  }
  // Eski toolbar (bo'lsa) avval o'chiriladi, keyin yangisi qo'yiladi — aks
  // holda har chizishda yana bitta "Saqlash" tugmasi qo'shilib qolardi.
  document.querySelectorAll("#workspace > .toolbar").forEach((n) => n.remove());
  // Forma dizayneri ochiq bo'lsa — Monaco asboblar panelini QO'YMAYMIZ (2026-09-18,
  // brauzerda topilgan poyga holati: daraxtda bosilganda openFile()/showProps()
  // BIR VAQTDA ishga tushadi — agar foydalanuvchi shu orada dizaynerni ochsa,
  // openFile()ning keyinroq tugagan renderTabs() chaqiruvi eski Monaco panelini
  // dizayner ustiga qayta chiqarib qo'yardi).
  if (state.activePath && $formDesigner.hidden && !ow.open) {
    const bar = el("div", { class: "toolbar" },
      el("button", { onclick: saveActive }, t("cfg.save_ctrl_s")),
      el("span", { class: "note" }, state.activePath));
    $editorHost.before(bar);
  }
}

async function saveActive() {
  const path = state.activePath;
  if (!path) return;
  const tab = state.tabs.get(path);
  if (tab.saving) return; // javobgaça yozilgani saqlanmagan bölib qoladi
  tab.saving = true;
  try {
    setStatus(t("cfg.saving"));
    // old - tahrir boşlangan matn: fayl boşqa joyda (oyna, skriptlar vkladkasi) özgargan bölsa ustidan yozilmaydi.
    const content = tab.model.getValue(), version = tab.model.getAlternativeVersionId();
    const res = await api("PUT", `/api/v1/configurator/file?path=${enc(path)}`, { content, old: tab.base });
    tab.base = content;
    tab.savedId = version;
    tab.dirty = !tab.model.isDisposed() && tab.model.getAlternativeVersionId() !== version;
    langRefPromise = null; // modul funksiyalari özgargan bölişi mumkin
    renderTabs();
    code.seq++;
    setProblems(res.problems || []);
    setStatus(noteText(res), "ok");
  } catch (err) {
    const msg = err.code === "stale_state" ? t("cfg.file_conflict", { path }) : err.message;
    setStatus(msg, "err");
    if (err.code === "stale_state") { alert(msg); return; }
    // Xato qatori topilsa panel yetarli; aks holda avvalgidek oyna.
    const list = await runCheck(false);
    if (!list || !list.some((p) => p.line)) alert(err.message);
  } finally {
    tab.saving = false;
  }
}

// ---------------------------------------------------------------------------

// "Fayl yo'li…" maydoni — daraxtda ko'rinmaydigan fayllarni (masalan
// script_inline'siz, alohida .tengo fayl) qo'lda ochish uchun. Metadata
// faqat .yaml/.yml o'qiydi (2026-09-06 konvensiyasi), shuning uchun daraxt
// .tengo fayllarni bilmaydi — bu yerdan ular ham ochiladi.
const $openPath = document.getElementById("openpath");
$openPath.addEventListener("keydown", (ev) => {
  if (ev.key !== "Enter") return;
  const path = $openPath.value.trim();
  if (path) openText(path);
});

initI18n().then(() => {
  applyStaticText();
  setupTreeToolbar();
  wireToolKeys();
  $editorHost.append(el("div", { class: "placeholder" }, t("cfg.placeholder_open")));
  loadTree();
});

// window.openFile — konsoldan/tashqi skriptdan ham chaqirish uchun.
window.openFile = openFile;
window.openReportDesigner = openReportDesigner;
window.openRoleDesigner = openRoleDesigner;

// ---------------------------------------------------------------------------
// Hisobot konstruktori (2026-09-18, "so'rov konstruktori" tengdoshi): manba,
// ustunlar, guruhlash, jami, tartib, shartli formatlash, diagramma — vizual
// tanlash. Front STRUKTURALANGAN JSON yuboradi (PUT /configurator/reports/{nom},
// configurator_report.go); YAML'ni server tuzadi va sxemani tekshiradi.
// ---------------------------------------------------------------------------

// def, columns - saqlanmagan hisobotning taʼrifi va ustunlari, err - u nega saqlanmaydi, notApplied - ▶ kerak (rdDefine).
let rd = null; // {name, isNew, sources, p, dirty, def, columns, colOrder, err, notApplied, body, note, pv}

async function openReportDesigner(name) {
  const res = await dzGet(`/api/v1/configurator/reports/${enc(name)}`);
  if (!res) return;
  const cur = res.report;
  const p = cur
    ? { title: cur.title || "", synonyms: cur.synonyms || null, column_synonyms: cur.column_synonyms || null, param_synonyms: cur.param_synonyms || null, calculated: cur.calculated || [], pivot: cur.pivot || null, filter_form: cur.filter_form || null, query: cur.query || "", source: cur.source || "", period: cur.period || "", balances: !!cur.balances, fill_gaps: !!cur.fill_gaps, columns: cur.columns || [], group_by: cur.group_by || [], totals: cur.totals || [], sort: cur.sort || [], format: cur.format || [], chart: cur.chart || null, drill: (cur.drill || []).map((d) => ({ column: d.column, open: d.open, pairs: Object.entries(d.filter || {}) })) }
    : { title: "", synonyms: null, column_synonyms: null, param_synonyms: null, query: "", source: res.sources.length ? res.sources[0].ref : "", period: "", balances: false, fill_gaps: false, columns: [], group_by: [], totals: [], sort: [], format: [], chart: null, drill: [] };
  if (p.query) p.source = RD_QUERY;
  rd = { name, rev: res.rev, isNew: !cur, sources: res.sources, targets: res.targets || [], p, dirty: false, note: el("p", { class: "err rd-note", hidden: true }) };
  $editorHost.hidden = true;
  document.querySelectorAll("#workspace > .toolbar").forEach((n) => n.remove());
  $formDesigner.hidden = false;
  renderReportDesigner();
  rdSoon(0);
}

// rdQueryEditor — hisobot konstruktoridagi so'rov matni uchun Monaco muharriri
// (2026-09-24). Host элемент BIR MARTA yaratiladi va har renderда qayta
// biriktiriladi — aks holda muharrir har chizishda yo'q qilinib, kursor/fokus
// yo'qolardi. Monaco yuklanmasa (internet yo'q) — oddiy matn maydoni qoladi.
let rdQueryEditor = null;
let rdQueryHost = null;

function rdQueryBlockBody() {
  if (!rdQueryHost) {
    rdQueryHost = el("div", { class: "rd-query-host" });
    loadMonaco().then((monaco) => {
      rdQueryEditor = monaco.editor.create(rdQueryHost, {
        value: rd ? rd.p.query : "", language: "irmoq-query", theme: monacoTheme(),
        automaticLayout: true, minimap: { enabled: false }, fontSize: 13, scrollBeyondLastLine: false,
      });
      rdQueryEditor.onDidChangeModelContent(() => {
        if (rd) { rd.p.query = rdQueryEditor.getValue(); rdTouch(); }
      });
    }).catch(() => {
      const ta = el("textarea", { class: "rd-query", rows: "12", spellcheck: "false",
        oninput: (ev) => { if (rd) { rd.p.query = ev.target.value; rdTouch(); } } }, rd ? rd.p.query : "");
      rdQueryHost.replaceChildren(ta);
    });
  } else if (rdQueryEditor && rd && rdQueryEditor.getValue() !== rd.p.query) {
    rdQueryEditor.setValue(rd.p.query);
  }
  if (rdQueryEditor) setTimeout(() => rdQueryEditor.layout(), 0);
  return rdQueryHost;
}

function disposeRdQuery() {
  if (rdQueryEditor) { rdQueryEditor.dispose(); rdQueryEditor = null; }
  rdQueryHost = null;
}

function closeReportDesigner() {
  disposeRdQuery();
  rd = null;
  $formDesigner.hidden = true;
  $formDesigner.replaceChildren();
  designerClosed();
}

function rdTouch() { rd.dirty = true; rdSoon(); }

function rdDirty() { rdTouch(); renderReportDesigner(); }

// rdPicked - ustun tanlandi. Sörov ustunlari hali nomaʼlum bölsa nom qölda yozilyapti: qayta çizilsa fokus yöqoladi.
function rdPicked() { if (rdIsQuery() && !rd.columns) rdTouch(); else rdDirty(); }

// rdIsQuery — `query:` manbali hisobot (2026-09-23): ustunlar, guruhlash, jami va
// tartib so'rov matnining O'ZIDA yoziladi, shuning uchun konstruktorda faqat matn +
// taqdimot (format/chart) ko'rsatiladi; ustunlar röyxati saqlanmagan matndan olinadi (rdDefine).
const RD_QUERY = "(query)";

function rdIsQuery() { return rd.p.source === RD_QUERY; }

function rdIsTurnover() {
  const s = rd.sources.find((x) => x.ref === rd.p.source);
  return !!s && s.kind === "register_turnover";
}

function rdFieldList() {
  const s = rd.sources.find((x) => x.ref === rd.p.source);
  if (!s) return [];
  // RegisterTurnover: opening/closing maydonlari faqat balances yoqilgan bo'lsa mavjud.
  if (s.kind === "register_turnover" && !rd.p.balances) return s.fields.filter((f) => !/_(opening|closing)$/.test(f.name));
  return s.fields;
}

// rdCandidates - ustun bölişi mumkin bölgan nomlar, tanlanmagandagi tartibida (ReportDef.EffectiveColumns).
function rdCandidates() {
  const p = rd.p;
  const base = p.group_by.length ? [...p.group_by.map((g) => g.split(":")[0]), ...p.totals] : rdFieldList().map((f) => f.name);
  return [...new Set([...base, ...(p.calculated || []).map((c) => c.name).filter(Boolean)])];
}

function rdEffectiveColumns() { return rd.p.columns.length ? rd.p.columns : rdCandidates(); }

// Nomlar (O121). rdOwn - ustun yoki parametrning öz nomi, rdLabel - röyxatlardagi «Nomi (nom)».
function rdOwn(name) {
  const calc = (rd.p.calculated || []).find((c) => c.name === name);
  if (calc) return calc.synonyms || {};
  const named = (list) => (list || []).find((f) => f.name === name);
  const f = named(rdIsQuery() ? rd.columns : rdFieldList()) || named(rd.def && rd.def.filters);
  return (f && f.synonyms) || {};
}

function rdLabel(name) {
  const bare = name.split(":")[0];
  const syn = { ...rdOwn(bare), ...rdOf(rd.p.column_synonyms, bare) };
  const s = syn[i18n.lang] || syn.en;
  return s && s !== bare ? `${s} (${name})` : name;
}

const rdLangs = () => i18n.languages.map((l) => l.tag);

// rdNameInput - bitta tildagi nom. id - nomning manzili: ikkala jadvaldagi bir nom birga özgaradi; ph - böş bölsa körinadigani.
function rdNameInput(id, lang, map, set, ph) {
  const key = id + ":" + lang;
  const input = el("input", { type: "text", "data-syn": key, lang, maxlength: 200, title: lang, value: (map && map[lang]) || "", placeholder: ph(),
    oninput: () => {
      set(lang, input.value);
      for (const x of $formDesigner.querySelectorAll("input[data-syn]")) if (x !== input && x.dataset.syn === key) x.value = input.value;
      rdPlaceholders(); // böş til «en» dagini ham körsatadi
      rdTouch();
    } });
  input.rdPh = ph;
  return input;
}

function rdPlaceholders() {
  for (const x of $formDesigner.querySelectorAll("input[data-syn]")) x.placeholder = x.rdPh();
}

// rdShows - lang tili böş qolganda programmada körinadigani (lbl zanjiri: til -> en -> nom). own - öz nomlari, typed - şu
// yerda yozilayotgani.
function rdShows(lang, own, typed, name) {
  return (own || {})[lang] || (lang !== "en" && (typed || {}).en) || (own || {}).en || name;
}

// rdOf - nomlar xaritasidagi öz kaliti: `constructor` degan ustun JavaScript'ning meros xossasini olmasin.
const rdOf = (map, key) => (map && Object.hasOwn(map, key) ? map[key] : undefined);

// rdSetName - p[kind][key][lang]; böş nom va böş xarita olib taşlanadi.
function rdSetName(kind, key, lang, value) {
  const all = rd.p[kind] || (rd.p[kind] = {}), m = Object.hasOwn(all, key) ? all[key] : (all[key] = {});
  if (value) m[lang] = value; else delete m[lang];
  if (!Object.keys(m).length) delete all[key];
}

// rdNameCells - ustun (kind "column_synonyms") yoki sörov parametri ("param_synonyms") nomining hamma tildagi katagi. Ifodaning
// nomi özida turadi (calculated[i].synonyms).
function rdNameCells(kind, name) {
  const calc = kind === "column_synonyms" && !rdOf(rd.p.column_synonyms, name) && (rd.p.calculated || []).find((c) => c.name === name);
  const ph = (lang) => () => {
    const param = () => (((rd.def && rd.def.filters) || []).find((f) => f.name === name) || {}).synonyms || {};
    const own = calc ? {} : kind === "param_synonyms" ? param() : rdOwn(name);
    return rdShows(lang, own, calc ? calc.synonyms : rdOf(rd.p[kind], name), name);
  };
  return rdLangs().map((lang) => el("td", null, calc
    ? rdNameInput("calculated:" + name, lang, calc.synonyms, (l, v) => {
      const m = calc.synonyms || (calc.synonyms = {});
      if (v) m[l] = v; else delete m[l];
      if (!Object.keys(m).length) delete calc.synonyms;
    }, ph(lang))
    : rdNameInput(kind + ":" + name, lang, rdOf(rd.p[kind], name), (l, v) => rdSetName(kind, name, l, v), ph(lang))));
}

function rdNameTable(first, last, rows) {
  return el("div", { class: "rd-names-wrap" }, el("table", { class: "rd-names" },
    el("tr", null, first ? el("th", null, "") : null, el("th", null, t("cfg.rd.col_name")),
      i18n.languages.map((l) => el("th", { title: l.name }, l.tag)), last ? el("th", null, "") : null),
    rows));
}

function rdMoves(i, count, move) {
  return el("td", { class: "rd-moves" },
    el("button", { type: "button", class: "fd-mini", "data-move": "-1", title: t("cfg.up"), disabled: i === 0, onclick: () => move(-1) }, "↑"),
    el("button", { type: "button", class: "fd-mini", "data-move": "1", title: t("cfg.down"), disabled: i === count - 1, onclick: () => move(1) }, "↓"));
}

// rdColumnsBlock - «Ustunlar»: körinişi, nomlari va tartibi. Sörov hisobotida ustunlar va tartib sörovning özida, bu yerda faqat
// nomlar. Tartib tanlanmagandagidek bölsa columns yozilmaydi.
function rdColumnsBlock() {
  const p = rd.p, query = rdIsQuery();
  const cands = query ? (rd.columns || []).map((f) => f.name) : rdCandidates();
  const order = query ? cands : [...new Set([...(rd.colOrder || p.columns).filter((n) => cands.includes(n)), ...cands])];
  const shown = new Set(p.columns.length ? p.columns.filter((n) => cands.includes(n)) : cands);
  const set = (next, visible) => {
    const columns = next.filter((n) => visible.has(n));
    p.columns = columns.length === cands.length && columns.every((n, i) => n === cands[i]) ? [] : columns;
    rd.colOrder = next;
    rdDirty();
  };
  const rows = order.map((n, i) => el("tr", { "data-col": n },
    query ? null : el("td", null, el("input", { type: "checkbox", checked: shown.has(n), disabled: shown.size === 1 && shown.has(n), title: t("cfg.rd.col_shown"),
      onchange: (ev) => { const v = new Set(shown); if (ev.target.checked) v.add(n); else v.delete(n); set(order, v); } })),
    el("td", null, el("code", null, n)),
    rdNameCells("column_synonyms", n),
    query ? null : rdMoves(i, order.length, (d) => { const next = order.slice(); [next[i], next[i + d]] = [next[i + d], next[i]]; set(next, shown); })));
  // Yöqolgan ustun (yoki uning nomi) qizil bölib qoladi: özi öçib ketmaydi.
  const known = new Set([...cands, ...(query ? [] : rdFieldList().map((f) => f.name))]);
  const gone = query && !rd.columns ? [] : [...new Set([...(query ? [] : p.columns.filter((n) => !cands.includes(n))), ...Object.keys(p.column_synonyms || {}).filter((n) => !known.has(n))])];
  for (const n of gone) {
    rows.push(el("tr", { "data-col": n, class: "rd-stale" }, query ? null : el("td", null),
      el("td", null, el("code", null, n)),
      el("td", { colspan: rdLangs().length }, t("cfg.rd.col_gone")),
      el("td", { class: "rd-moves" }, el("button", { type: "button", class: "fd-icon danger", onclick: () => {
        p.columns = p.columns.filter((x) => x !== n);
        if (p.column_synonyms) delete p.column_synonyms[n];
        rdDirty();
      } }, "×"))));
  }
  return el("div", { class: "rd-block", "data-rd": "columns" },
    el("h3", null, t("cfg.rd.columns"), el("span", { class: "muted" }, " - " + t(query ? "cfg.rd.columns_query_hint" : "cfg.rd.columns_hint"))),
    rows.length ? rdNameTable(!query, !query || gone.length > 0, rows) : el("span", { class: "muted" }, t("cfg.rd.no_fields")));
}

// rdKeepColumns - guruhlaş yoki jami özgardi: tanlangan ustunlar saqlanadi, yangisi oxiriga qöşiladi.
function rdKeepColumns(before, grouped) {
  const p = rd.p, after = rdCandidates();
  if (!p.columns.length) return;
  p.columns = grouped !== p.group_by.length > 0 ? [] : [...p.columns.filter((n) => after.includes(n)), ...after.filter((n) => !before.includes(n))];
}

// rdRenameCalc - ifoda nomi özgardi (name "" - öçirildi): tanlangan ustunlarda ham. Manba maydoni bilan bir xil nomga tegilmaydi.
function rdRenameCalc(old, name) {
  const p = rd.p, fields = rdFieldList().map((f) => f.name);
  const mine = (n) => !!n && !fields.includes(n);
  const rename = (list) => {
    const out = list.map((n) => (n === old && mine(old) ? (mine(name) ? name : "") : n));
    if (mine(name) && !out.includes(name)) out.push(name);
    return out.filter(Boolean);
  };
  if (p.columns.length && (!mine(old) || p.columns.includes(old))) p.columns = rename(p.columns);
  if (rd.colOrder) rd.colOrder = rename(rd.colOrder);
  if (!name || !mine(old) || !mine(name)) return; // öçirilgan ustun havolasi qizil bölib qoladi
  const to = (n) => (n === old ? name : n);
  if (p.chart) {
    if (p.chart.label) p.chart.label = to(p.chart.label);
    if (p.chart.value) p.chart.value = to(p.chart.value);
    for (const x of p.chart.series || []) x.value = to(x.value);
  }
  for (const d of p.drill) { d.column = to(d.column); d.pairs = d.pairs.map(([k, v]) => [k, to(v)]); }
}

function rdToggle(key, n) {
  const p = rd.p, before = rdCandidates(), grouped = p.group_by.length > 0;
  const i = p[key].indexOf(n);
  if (i >= 0) p[key].splice(i, 1); else p[key].push(n);
  rdKeepColumns(before, grouped);
  rdDirty();
}

function rdChecks(kind, title, hint, names, selected) {
  return el("div", { class: "rd-block", "data-rd": kind },
    el("h3", null, title, hint ? el("span", { class: "muted" }, " — " + hint) : null),
    el("div", { class: "rd-checks" }, names.length
      ? names.map((n) => el("label", { class: "rd-check" },
        el("input", { type: "checkbox", value: n, ...(selected.includes(n) ? { checked: "" } : {}), onchange: () => rdToggle(kind === "group" ? "group_by" : kind, n) }),
        kind === "group" && selected.length > 1 && selected.includes(n) ? `${selected.indexOf(n) + 1}. ${rdLabel(n)}` : rdLabel(n)))
      : el("span", { class: "muted" }, t("cfg.rd.no_fields"))));
}

// Guruhlaş: decimal'dan taşqari; timestamp uçun davr variantlari (kun/oy/yil).
function rdGroupBlock() {
  const names = rdFieldList().filter((f) => f.type !== "decimal").flatMap((f) =>
    f.type === "timestamp" ? [f.name, `${f.name}:day`, `${f.name}:month`, `${f.name}:year`] : [f.name]);
  return rdChecks("group", t("cfg.rd.group"), t("cfg.rd.group_hint"), names, rd.p.group_by);
}

function rdTotalsBlock() {
  return rdChecks("totals", t("cfg.rd.totals"), t("cfg.rd.totals_hint"), rdFieldList().filter(rdNumeric).map((f) => f.name), rd.p.totals);
}

function rdSortBlock() {
  const p = rd.p;
  return el("div", { class: "rd-block", "data-rd": "sort" }, el("h3", null, t("cfg.rd.sort")),
    p.sort.map((s, i) => el("div", { class: "rd-row" },
      rdPick(rdShown(false).all, s.field, (v) => { s.field = v; rdTouch(); }),
      el("label", { class: "rd-check" }, el("input", { type: "checkbox", ...(s.desc ? { checked: "" } : {}), onchange: (ev) => { s.desc = ev.target.checked; rdTouch(); } }), t("cfg.rd.desc")),
      el("button", { type: "button", class: "fd-icon danger", onclick: () => { p.sort.splice(i, 1); rdDirty(); } }, "×"))),
    el("button", { type: "button", class: "btn", onclick: () => { p.sort.push({ field: (rdFieldList()[0] || {}).name || "", desc: false }); rdDirty(); } }, t("cfg.rd.add_sort")));
}

function rdPivotBlock() {
  const p = rd.p, groupBare = p.group_by.map((g) => g.split(":")[0]);
  if (rdIsQuery() || !groupBare.length) return null;
  return el("div", { class: "rd-block", "data-rd": "pivot" },
    el("h3", null, t("cfg.rd.pivot")),
    el("div", { class: "rd-row" },
      el("span", { class: "muted" }, t("cfg.rd.pivot_field")),
      rdSelect(["", ...groupBare], (p.pivot && p.pivot.field) || "", (v) => { p.pivot = v ? { field: v, value: (p.pivot && p.pivot.value) || p.totals[0] || "" } : null; rdDirty(); }, rdLabel),
      p.pivot ? el("span", { class: "muted" }, t("cfg.rd.pivot_value")) : null,
      p.pivot ? rdSelect(p.totals.length ? p.totals : [""], p.pivot.value, (v) => { p.pivot.value = v; rdTouch(); }, rdLabel) : null));
}

function rdSelect(options, value, onchange, label = (o) => o) {
  return el("select", { onchange: (ev) => onchange(ev.target.value) },
    options.map((o) => el("option", { value: o, ...(o === value ? { selected: "" } : {}) }, o && label(o))));
}

// rdPick - ustun tanlaş. Tanlangani röyxatda yöq bölsa (sörovdan olib taşlangan) u qizil bölib qoladi: özi öçib ketmaydi ham,
// boşqasiga jimgina almaşmaydi ham.
function rdPick(names, value, onchange) {
  const gone = (v) => !!v && !names.includes(v);
  const list = gone(value) || !value ? [value || "", ...names] : names;
  const sel = el("select", { onchange: (ev) => { mark(); onchange(ev.target.value); } },
    list.map((n) => el("option", { value: n, selected: n === (value || "") }, gone(n) ? n + " - " + t("cfg.rd.col_gone") : n && rdLabel(n))));
  const mark = () => { const bad = gone(sel.value); sel.classList.toggle("rd-gone", bad); sel.title = bad ? t("cfg.rd.col_gone") : ""; };
  mark();
  return sel;
}

// rdColumnPick - sörov hisobotida ustunlar hali aniqlanmagan bölsa (sörov xato) nomi qölda yoziladi.
function rdColumnPick(names, value, onchange) {
  if (!rdIsQuery() || rd.columns) return rdPick(names, value, onchange);
  return el("input", { type: "text", value: value || "", placeholder: t("cfg.rd.field_placeholder"), oninput: (ev) => onchange(ev.target.value) });
}

const rdNumeric = (f) => f.type === "int" || f.type === "decimal";

// rdShown - diagramma va qoidalar uçun ustunlar: {all, numeric}. Manbali hisobotda qoida hisobotda körinmaydigan maydonga ham qöyiladi.
function rdShown(chart) {
  if (rdIsQuery()) { const c = rd.columns || []; return { all: c.map((f) => f.name), numeric: c.filter(rdNumeric).map((f) => f.name) }; }
  const calcs = (rd.p.calculated || []).map((c) => c.name).filter(Boolean);
  const fields = rdFieldList().concat(((rd.def && rd.def.filters) || []).filter((f) => f.name === "movement_kind"));
  const eff = rdEffectiveColumns();
  const uniq = (list) => [...new Set([...list.map((f) => f.name).filter((n) => !chart || eff.includes(n)), ...calcs])];
  return { all: uniq(fields), numeric: uniq(fields.filter(rdNumeric)) };
}

function rdFormatBlock() {
  const p = rd.p, { all, numeric } = rdShown(false);
  const rows = p.format.map((f, i) => el("div", { class: "rd-row" },
    rdColumnPick(all, f.field, (v) => { f.field = v; rdTouch(); }),
    rdSelect(["eq", "ne", "lt", "le", "gt", "ge"], f.op, (v) => { f.op = v; rdTouch(); }),
    el("input", { type: "text", value: f.value, placeholder: t("cfg.rd.value_placeholder"), oninput: (ev) => { f.value = ev.target.value; rdTouch(); } }),
    rdSelect(["ok", "warn", "danger", "muted"], f.style, (v) => { f.style = v; rdTouch(); }),
    el("button", { type: "button", class: "fd-icon danger", onclick: () => { p.format.splice(i, 1); rdDirty(); } }, "×")));
  return el("div", { class: "rd-block", "data-rd": "format" }, el("h3", null, t("cfg.rd.format")), rows,
    el("button", { type: "button", class: "btn", onclick: () => { p.format.push({ field: numeric[0] || all[0] || "", op: "lt", value: "0", style: "danger" }); rdDirty(); } }, t("cfg.rd.add_rule")));
}

function rdChartBlock() {
  const p = rd.p, { all, numeric } = rdShown(true), ch = p.chart, series = (ch && ch.series) || null;
  const unused = () => numeric.filter((n) => !(series || [{ value: ch.value }]).some((x) => x.value === n));
  const field = (key, ...control) => [el("span", { class: "muted" }, t(key)), ...control];
  const label = () => field("cfg.rd.chart_label", rdColumnPick(all, ch.label, (v) => { ch.label = v; rdTouch(); }));
  const addSeries = () => {
    const first = series ? null : { value: ch.value, type: ch.type === "line" || ch.type === "area" ? ch.type : "bar", axis: "left" };
    const value = unused()[0] || "";
    if (first) { p.chart = { ...ch, type: first.type, series: [first] }; delete p.chart.value; }
    p.chart.series.push({ value, type: "line", axis: "right" });
    rdDirty();
  };
  const dropSeries = (i) => {
    const [gone] = series.splice(i, 1);
    if (!series.length) { p.chart = { ...ch, type: gone.type || ch.type || "bar", value: gone.value }; delete p.chart.series; delete p.chart.stacked; }
    rdDirty();
  };
  const add = () => el("button", { type: "button", class: "btn", "data-series-add": "1",
    disabled: (series || []).length >= RD_MAX_SERIES || (!unused().length && !(rdIsQuery() && !rd.columns)), onclick: addSeries }, t("cfg.rd.series_add"));
  const yLabel = () => el("div", { class: "rd-row" }, field("cfg.rd.y_label",
    el("input", { type: "text", "data-y-label": "1", value: ch.y_label || "", oninput: (ev) => { if (ev.target.value) ch.y_label = ev.target.value; else delete ch.y_label; rdTouch(); } })));
  let body = null;
  if (ch && !series) {
    body = [el("div", { class: "rd-row" },
      field("cfg.rd.chart_type", rdSelect(["bar", "line", "area", "pie"], ch.type || "bar", (v) => { ch.type = v; rdDirty(); }, rdChartType)),
      label(),
      field("cfg.rd.chart_value", rdColumnPick(numeric, ch.value, (v) => { ch.value = v; rdPicked(); })), add()),
    ch.type === "area" || ch.y_label ? yLabel() : null];
  } else if (ch) {
    body = [el("div", { class: "rd-row" }, label()),
      series.map((x, i) => el("div", { class: "rd-row", "data-series": String(i) },
        field("cfg.rd.chart_value", rdColumnPick(numeric.filter((n) => n === x.value || !series.some((y) => y.value === n)), x.value, (v) => { x.value = v; rdPicked(); })),
        field("cfg.rd.chart_type", rdSelect(["bar", "line", "area"], x.type || ch.type || "bar", (v) => { x.type = v; rdTouch(); }, rdChartType)),
        field("cfg.rd.series_axis", rdSelect(["left", "right"], x.axis || "left", (v) => { x.axis = v; rdTouch(); }, (v) => t("cfg.rd.axis_" + v))),
        el("button", { type: "button", class: "fd-icon danger", title: t("cfg.rd.remove"), onclick: () => dropSeries(i) }, "×"))),
      el("div", { class: "rd-row" }, add(),
        el("label", { class: "rd-check" }, el("input", { type: "checkbox", "data-stacked": "1", checked: !!ch.stacked, onchange: (ev) => { if (ev.target.checked) ch.stacked = true; else delete ch.stacked; rdTouch(); } }), t("cfg.rd.stacked"))),
      yLabel()];
  }
  return el("div", { class: "rd-block", "data-rd": "chart" },
    el("h3", null, t("cfg.rd.chart")),
    el("label", { class: "rd-check" },
      el("input", { type: "checkbox", ...(ch ? { checked: "" } : {}), onchange: (ev) => {
        p.chart = ev.target.checked ? { type: "bar", label: all[0] || "", value: numeric[0] || "" } : null;
        rdDirty();
      } }), t("cfg.rd.chart_show")),
    body);
}

const RD_MAX_SERIES = 6; // metadata: chartMaxSeries
const rdChartType = (v) => t("cfg.rd.type_" + v);

// Bosganda oçiliş (drill, O123): ustun -> jurnal yoki hisobot, nişon maydoni <- şu qatorning ustuni. Tanlanganda nomi bir xil
// bölganlari özi boğlanadi. Ustuni yoki nişoni tanlanmagan qoida, böş juftlik yozilmaydi.
// Svod jadvalda faqat guruhlaş maydonlari qoladi (ustunlarga yoyilgani va körsatkiçlarning özi natijada yöq).
function rdDrillColumns() {
  if (rdIsQuery()) return (rd.columns || []).map((f) => f.name);
  const pivot = rd.p.pivot && rd.p.pivot.field;
  return pivot ? rd.p.group_by.map((g) => g.split(":")[0]).filter((n) => n !== pivot) : rdEffectiveColumns();
}

const rdTarget = (open) => rd.targets.find((x) => x.open === open);

function rdTargetLabel(open) {
  const x = rdTarget(open), s = x && ((x.synonyms || {})[i18n.lang] || (x.synonyms || {}).en || x.title);
  return s ? `${s} (${open})` : open;
}

function rdTargetFieldLabel(target, name) {
  const f = target && target.fields.find((x) => x.name === name), syn = (f && f.synonyms) || {};
  const s = syn[i18n.lang] || syn.en;
  return s && s !== name ? `${s} (${name})` : name;
}

// rdFixedPick - röyxatdan tanlaş; röyxatda yöq qiymat qizil bölib qoladi (rdPick kabi).
function rdFixedPick(names, value, onchange, label) {
  const gone = !!value && !names.includes(value);
  const sel = rdSelect(gone || !value ? [value || "", ...names] : names, value || "", onchange, (v) => (gone && v === value ? v + " - " + t("cfg.rd.target_gone") : label(v)));
  sel.classList.toggle("rd-gone", gone);
  return sel;
}

function rdDrillBlock() {
  const p = rd.p, cols = rdDrillColumns(), manual = rdIsQuery() && !rd.columns;
  const used = (d) => new Set(p.drill.filter((x) => x !== d).map((x) => x.column));
  const propose = (d) => {
    const target = rdTarget(d.open);
    d.pairs = target ? target.fields.filter((f) => cols.includes(f.name)).map((f) => [f.name, f.name]) : [];
  };
  const rules = p.drill.map((d, i) => {
    const target = rdTarget(d.open), fields = target ? target.fields.map((f) => f.name) : [];
    const taken = new Set(d.pairs.map((x) => x[0]));
    return el("div", { class: "rd-drill", "data-drill": String(i) },
      el("div", { class: "rd-row" },
        el("span", { class: "muted" }, t("cfg.rd.drill_column")),
        rdColumnPick(cols.filter((n) => n === d.column || !used(d).has(n)), d.column, (v) => { d.column = v; rdPicked(); }),
        el("span", { class: "muted" }, t("cfg.rd.drill_open")),
        rdFixedPick(rd.targets.map((x) => x.open), d.open, (v) => { d.open = v; propose(d); rdDirty(); }, rdTargetLabel),
        el("button", { type: "button", class: "fd-icon danger", title: t("cfg.rd.remove"), onclick: () => { p.drill.splice(i, 1); rdDirty(); } }, "×")),
      d.pairs.map((pair, j) => el("div", { class: "rd-row rd-pair", "data-pair": String(j) },
        rdFixedPick(fields.filter((n) => n === pair[0] || !taken.has(n)), pair[0], (v) => { pair[0] = v; rdDirty(); }, (v) => rdTargetFieldLabel(target, v)),
        el("span", { class: "muted" }, "←"),
        rdColumnPick(cols, pair[1], (v) => { pair[1] = v; rdTouch(); }),
        el("button", { type: "button", class: "fd-icon danger", title: t("cfg.rd.remove"), onclick: () => { d.pairs.splice(j, 1); rdDirty(); } }, "×"))),
      d.open ? el("div", { class: "rd-row rd-pair" }, el("button", { type: "button", class: "btn", "data-pair-add": "1", disabled: !fields.some((n) => !taken.has(n)), onclick: () => {
        const name = fields.find((n) => !taken.has(n));
        d.pairs.push([name, cols.includes(name) ? name : cols[0] || ""]);
        rdDirty();
      } }, t("cfg.rd.pair_add"))) : null);
  });
  const free = cols.find((n) => !used(null).has(n));
  return el("div", { class: "rd-block", "data-rd": "drill" },
    el("h3", null, t("cfg.rd.drill"), el("span", { class: "muted" }, " - " + t("cfg.rd.drill_hint"))),
    rules,
    el("button", { type: "button", class: "btn", "data-drill-add": "1", disabled: !rd.targets.length || (!free && !manual),
      onclick: () => { p.drill.push({ column: free || "", open: "", pairs: [] }); rdDirty(); } }, t("cfg.rd.drill_add")));
}

// rdDrillBody - YAML körinişi: filter {nişon maydoni: ustun}.
function rdDrillBody() {
  return rd.p.drill.filter((d) => d.column && d.open).map((d) => {
    const pairs = d.pairs.filter(([k, v]) => k && v);
    return { column: d.column, open: d.open, ...(pairs.length ? { filter: Object.fromEntries(pairs) } : {}) };
  });
}

// rdSoon - hisobot özgardi: birozdan keyin taʼrifi qayta olinadi.
let rdTimer = 0;
function rdSoon(wait = 500) { clearTimeout(rdTimer); rdTimer = setTimeout(rdDefine, wait); }

// rdLabels - tanlaş röyxatlaridagi yozuvlar: özgarsa ular qayta çiziladi.
function rdLabels() {
  const columns = rdIsQuery() ? (rd.columns || []).map((f) => f.name) : [];
  return JSON.stringify(rdCandidates().concat(columns).sort().map(rdLabel));
}

// rdDefine - saqlanmagan hisobotni server tekşiradi (api/configurator_report_preview.go): ustunlar, parametrlar va xato. Fokus
// yöqolmasin: faqat ustunlarga bog'liq bölaklar, ular ham röyxat özgarsagina qayta çiziladi.
async function rdDefine() {
  const me = rd;
  if (!me) return;
  const body = JSON.parse(JSON.stringify(rdBody())), my = me.seq = (me.seq || 0) + 1; // nusxa: kutayotganda forma özgaradi
  let d = { error: "" };
  if (!rdIsQuery() || body.query.trim()) {
    try { d = await api("POST", `/api/v1/configurator/reports/${enc(me.name)}/preview`, { report: body }); } catch (err) { d = { error: err.message }; }
  }
  if (rd !== me || my !== me.seq) return; // yozib turganda eski javob yangisini bosmasin
  // Nom yoziladigan jadvallar faqat nomlar röyxati özgarsa qayta çiziladi (fokus), tanlaş röyxatlari - yozuvi özgarsa ham.
  // Manbali hisobotda ustunlar jadvali formaning özidan çiziladi: javobdagi ustunlar unga taʼsir qilmaydi.
  const names = () => JSON.stringify([rdIsQuery() && !!me.columns, rdIsQuery() && (me.columns || []).map((f) => [f.name, f.type]), ((me.def && me.def.filters) || []).map((f) => f.name)]);
  const was = names(), wasLabels = me.labels;
  if (d.report) { me.def = d.report; me.columns = d.columns; } // xato sörovda oxirgi röyxat qoladi: hamma qoida birdan qizarmasin
  me.err = d.error || "";
  me.notApplied = !!d.not_applied;
  me.body = d.report && !d.error ? body : null;
  me.note.textContent = me.notApplied ? t("err.schema_not_applied") : me.err;
  me.note.hidden = !me.note.textContent;
  rdMarkQuery(me.err);
  const redraw = (key, make) => {
    const old = $formDesigner.querySelector(`[data-rd="${key}"]`), next = old && make();
    if (next) old.replaceWith(next);
  };
  const changed = was !== names();
  if (changed) { redraw("columns", rdColumnsBlock); redraw("filters", rdFilterFormBlock); }
  me.labels = rdLabels();
  if (changed || wasLabels !== me.labels) {
    for (const [key, make] of [["group", rdGroupBlock], ["totals", rdTotalsBlock], ["sort", rdSortBlock], ["pivot", rdPivotBlock], ["format", rdFormatBlock], ["chart", rdChartBlock], ["drill", rdDrillBlock]]) redraw(key, make);
  }
  rdPlaceholders();
  me.pv.changed();
}

// rdMarkQuery - sörov xatosining joyi ("so'rov 3:7: ...") muharrirda.
function rdMarkQuery(err) {
  if (!rdQueryEditor) return;
  const m = /so'rov (\d+):(\d+): ([\s\S]*)/.exec(err), model = rdQueryEditor.getModel();
  const line = m ? Math.min(Number(m[1]), model.getLineCount()) : 0;
  monaco.editor.setModelMarkers(model, "irmoq", m ? [{ severity: monaco.MarkerSeverity.Error, message: m[3], startLineNumber: line, startColumn: Number(m[2]), endLineNumber: line, endColumn: Math.max(model.getLineMaxColumn(line), Number(m[2]) + 1) }] : []);
}

// rdApplied - dasturga yangi sxema qöllandi.
function rdApplied() { rd.pv.reload(); rdSoon(0); }

// rdPreview - «Köriş» (O120): saqlanmagan hisobotni dasturning özi (iframe #/formpreview/report/...) parametrlari bilan çizadi va
// işga tuşiradi. Şakl özgarsa natija darrov yangilanadi; sörov matni özgarsa - foydalanuvçi «Körsatiş» ni bosganda: har harfda
// og'ir sörov ketmasin.
function rdPreview(me) {
  const root = el("div", { class: "rd-pv", hidden: true });
  let frame = null, ready = false, sent = null;
  const changed = () => {
    if (!frame || !ready || !frame.contentWindow || me.seq === undefined) return;
    const ok = me.body && !me.notApplied, query = ok ? me.body.query || "" : sent;
    frame.contentWindow.postMessage({ type: "irmoq-report", name: me.name, def: ok ? me.def : null, report: ok ? me.body : null, auto: sent === null || sent === query,
      note: me.notApplied ? t("err.schema_not_applied") : "" }, location.origin);
    if (ok) sent = query;
  };
  const onMsg = (e) => {
    if (!root.isConnected) { window.removeEventListener("message", onMsg); return; }
    if (e.origin === location.origin && frame && e.source === frame.contentWindow && e.data && e.data.type === "irmoq-form-ready") { ready = true; changed(); }
  };
  const load = () => {
    ready = false; sent = null;
    frame = root.hidden ? null : el("iframe", { class: "pf-frame", src: `/#/formpreview/report/${enc(me.name)}`, title: t("cfg.pv_title") });
    root.replaceChildren(...(frame ? [frame] : []));
  };
  return { root, changed, reload: () => { if (frame) load(); },
    toggle: () => { root.hidden = !root.hidden; window.removeEventListener("message", onMsg); if (!root.hidden) window.addEventListener("message", onMsg); load(); root.scrollIntoView({ block: "nearest" }); } };
}

function renderReportDesigner() {
  const p = rd.p;

  // Hisoblanadigan ko'rsatkichlar va pivot (2026-12-01): faqat manbali hisobotda.
  if (!p.calculated) p.calculated = [];
  const calcRows = p.calculated.map((c, i) => el("div", { class: "rd-row" },
    el("input", { type: "text", value: c.name || "", placeholder: t("cfg.rd.calc_name"), oninput: (ev) => {
      const name = ev.target.value.trim();
      rdRenameCalc(c.name, name);
      c.name = name;
      rdTouch();
      $formDesigner.querySelector('[data-rd="columns"]').replaceWith(rdColumnsBlock());
    } }),
    el("input", { type: "text", value: c.expr || "", placeholder: t("cfg.rd.calc_expr"), oninput: (ev) => { c.expr = ev.target.value; rdTouch(); } }),
    el("input", { type: "number", min: "0", max: "10", value: c.scale ?? 2, title: t("cfg.rd.calc_scale"), style: "width: 64px",
      oninput: (ev) => { c.scale = Number(ev.target.value); rdTouch(); } }),
    el("button", { type: "button", class: "fd-icon danger", onclick: () => { rdRenameCalc(c.name, ""); p.calculated.splice(i, 1); rdDirty(); } }, "×")));
  const calcBlock = rdIsQuery() ? null : el("div", { class: "rd-block" },
    el("h3", null, t("cfg.rd.calc"), el("span", { class: "muted" }, " — " + t("cfg.rd.calc_hint"))), ...calcRows,
    el("button", { type: "button", class: "btn", onclick: () => { p.calculated.push({ name: "", expr: "", scale: 2 }); rdDirty(); } }, t("cfg.rd.calc_add")));
  const saveBtn = el("button", { onclick: saveReportDesigner }, t("cfg.save"));
  const delBtn = rd.isNew ? null : el("button", { onclick: deleteReportDesigner }, t("cfg.rd.delete"));
  const closeBtn = el("button", { onclick: () => { if (!rd.dirty || confirm(t("cfg.confirm_unsaved"))) closeReportDesigner(); } }, t("cfg.close"));

  if (!rd.pv) rd.pv = rdPreview(rd);
  const pvBtn = el("button", { type: "button", "data-rd-pv": "1", "aria-pressed": String(!rd.pv.root.hidden), onclick: () => { rd.pv.toggle(); pvBtn.setAttribute("aria-pressed", String(!rd.pv.root.hidden)); } }, t("cfg.pv_title"));
  const bar = el("div", { class: "toolbar" }, saveBtn, pvBtn, delBtn, closeBtn,
      el("span", { class: "note" }, "report: " + rd.name + (rd.isNew ? " " + t("cfg.new_mark") : "") + (rd.dirty ? " " + t("cfg.unsaved_mark") : "")));
  const body = el("div", { class: "fd-body" },
      el("div", { class: "rd-row" },
        el("span", { class: "muted" }, t("cfg.rd.title_label")),
        el("input", { type: "text", value: p.title, placeholder: t("cfg.rd.title_placeholder"), oninput: (ev) => { p.title = ev.target.value; rdTouch(); } }),
        el("span", { class: "muted" }, t("cfg.rd.source")),
        rdSelect([...rd.sources.map((s) => s.ref), RD_QUERY], p.source, (v) => {
          if (v !== RD_QUERY) disposeRdQuery();
          rd.def = rd.columns = rd.colOrder = null;
          p.source = v; p.columns = []; p.group_by = []; p.totals = []; p.sort = []; p.format = []; p.chart = null;
          // Bosganda oçiliş qoidalari qoladi: yangi manbada ham bor ustunlar işlayveradi, yöğini röyxat qizil qilib körsatadi.
          if (v !== RD_QUERY && p.column_synonyms) { // yangi manbada yöq ustunning nomi saqlaşga töʼsqinlik qilardi
            const have = new Set(rdFieldList().map((f) => f.name).concat((p.calculated || []).map((c) => c.name)));
            p.column_synonyms = Object.fromEntries(Object.entries(p.column_synonyms).filter(([n]) => have.has(n)));
          }
          p.period = rdIsTurnover() ? "month" : "";
          p.balances = false; p.fill_gaps = false;
          rdDirty();
        }),
        rdIsTurnover() ? el("span", { class: "muted" }, t("cfg.rd.period")) : null,
        rdIsTurnover() ? rdSelect(["day", "week", "month", "quarter", "year"], p.period || "month", (v) => { p.period = v; rdTouch(); }) : null,
        rdIsTurnover() ? el("label", { class: "rd-check" }, el("input", { type: "checkbox", ...(p.balances ? { checked: "" } : {}), onchange: (ev) => { p.balances = ev.target.checked; if (!p.balances) { const drop = (n) => !/_(opening|closing)$/.test(n); p.columns = p.columns.filter(drop); p.totals = p.totals.filter(drop); p.sort = p.sort.filter((x) => drop(x.field)); p.format = p.format.filter((x) => drop(x.field)); if (p.chart && p.chart.series) { p.chart.series = p.chart.series.filter((x) => drop(x.value)); if (!p.chart.series.length) p.chart = null; } else if (p.chart && !drop(p.chart.value)) p.chart = null; p.drill = p.drill.filter((x) => drop(x.column)); for (const d of p.drill) d.pairs = d.pairs.filter((x) => drop(x[1])); } rdDirty(); } }), t("cfg.rd.balances")) : null,
        rdIsTurnover() ? el("label", { class: "rd-check" }, el("input", { type: "checkbox", ...(p.fill_gaps ? { checked: "" } : {}), onchange: (ev) => { p.fill_gaps = ev.target.checked; rdDirty(); } }), t("cfg.rd.fill_gaps")) : null),
      el("div", { class: "rd-block", "data-rd": "title" }, el("h3", null, t("cfg.rd.title_names")),
        el("div", { class: "rd-names-wrap" }, el("table", { class: "rd-names" },
          el("tr", null, i18n.languages.map((l) => el("th", { title: l.name }, l.tag))),
          el("tr", null, rdLangs().map((lang) => el("td", null, rdNameInput("title", lang, p.synonyms, (l, v) => {
            const m = p.synonyms || (p.synonyms = {});
            if (v) m[l] = v; else delete m[l];
          }, () => rdShows(lang, {}, p.synonyms, p.title || rd.name)))))))),
      rdIsQuery() ? el("div", { class: "rd-block" },
        el("h3", null, t("cfg.rd.query"), el("span", { class: "muted" }, " — " + t("cfg.rd.query_hint"))),
        el("div", { class: "rd-row" }, el("button", { type: "button", "data-qc-open": "1", onclick: openReportQuery }, t("cfg.qc_title"))),
        rdQueryBlockBody()) : null,
      rd.note,
      rdColumnsBlock(),
      rdIsQuery() ? null : rdGroupBlock(),
      rdIsQuery() ? null : rdTotalsBlock(),
      rdIsQuery() ? null : rdSortBlock(),
      rdFormatBlock(), calcBlock, rdPivotBlock(), rdChartBlock(), rdDrillBlock(), rdFilterFormBlock());
  rd.labels = rdLabels();
  // «Köriş» oynasi joyidan qözg'almaydi: DOM'dan olinsa iframe qaytadan yuklanib, yozilgan parametrlar yöqolardi.
  const split = rd.pv.root.parentNode;
  if (split && split.parentNode === $formDesigner) { split.previousSibling.replaceWith(bar); split.firstChild.replaceWith(body); } else $formDesigner.replaceChildren(bar, el("div", { class: "rd-split" }, body, rd.pv.root));
}

// rdFilterFormBlock — "Форма отбора" (0.35, filter_form): ustunlar soni, filtrlar tartibi (↑↓) va körinişi.
// Filtrlar röyxati saqlanmagan hisobotniki (rdDefine), u aniqlanmagan bölsa - işlayotgan dasturdagi.
function rdFilterFormBlock() {
  const p = rd.p;
  const meta = rd.def || ((state.meta && state.meta.reports) || []).find((r) => r.name === rd.name);
  const all = [...((meta && meta.filters) || []), ...((meta && meta.numbers) || [])].filter((f) => meta.query || (f.type !== "bool" && !f.computed));
  const ff = p.filter_form || { columns: 0, order: [], hidden: [] };
  ff.order ||= []; ff.hidden ||= [];
  const set = () => { p.filter_form = ff.columns || ff.order.length || ff.hidden.length ? ff : null; rdDirty(); };
  const names = all.map((f) => f.name);
  const order = [...ff.order.filter((n) => names.includes(n)), ...names.filter((n) => !ff.order.includes(n))];
  const cols = el("select", null, ...[0, 1, 2, 3, 4].map((v) => el("option", { value: String(v), selected: (ff.columns || 0) === v }, v ? String(v) : t("cfg.rd.ff_auto"))));
  cols.addEventListener("change", () => { ff.columns = Number(cols.value); set(); });
  const rows = order.map((n, i) => {
    const vis = el("input", { type: "checkbox", checked: !ff.hidden.includes(n), title: t("cfg.rd.col_shown") });
    vis.addEventListener("change", () => { ff.hidden = vis.checked ? ff.hidden.filter((x) => x !== n) : [...ff.hidden, n]; set(); });
    const move = (d) => { const o = order.slice(); [o[i], o[i + d]] = [o[i + d], o[i]]; ff.order = o; set(); };
    // Manbali hisobotda nom ustunniki bilan bir (column_synonyms); davr oralig'i (moment) platformaniki.
    const platform = !rdIsQuery() && n === "moment";
    return el("tr", { "data-param": n }, el("td", null, vis), el("td", null, el("code", null, n)),
      platform ? el("td", { colspan: rdLangs().length, class: "muted" }, ((all[names.indexOf(n)].synonyms || {})[i18n.lang]) || n) : rdNameCells(rdIsQuery() ? "param_synonyms" : "column_synonyms", n),
      rdMoves(i, order.length, move));
  });
  return el("div", { class: "rd-block", "data-rd": "filters" }, el("h3", null, t("cfg.rd.ff_title")),
    el("div", { class: "rd-row" }, el("span", { class: "muted" }, t("cfg.rd.ff_columns")), cols),
    rows.length ? rdNameTable(true, true, rows) : el("div", { class: "muted small" }, t("cfg.rd.ff_none")),
    el("div", { class: "muted small" }, t("cfg.rd.ff_hint")));
}

// rdBody - saqlanadigan hisobot.
function rdBody() {
  const p = rd.p;
  if (rdIsQuery() && rdQueryEditor) p.query = rdQueryEditor.getValue();
  const body = rdIsQuery() ? { title: p.title, query: p.query } : { title: p.title, source: p.source };
  const filled = (m) => m && Object.keys(m).length;
  if (filled(p.synonyms)) body.synonyms = p.synonyms;
  if (filled(p.column_synonyms)) body.column_synonyms = p.column_synonyms;
  if (rdIsQuery()) body.param_synonyms = p.param_synonyms || {}; // böş - fayldagisi ham olib taşlanadi
  const calcs = (p.calculated || []).filter((c) => c.name && c.expr);
  if (calcs.length && !rdIsQuery()) body.calculated = calcs;
  if (p.pivot && p.pivot.field && !rdIsQuery()) body.pivot = p.pivot;
  if (rdIsTurnover()) {
    body.period = p.period || "month";
    if (p.balances) body.balances = true;
    if (p.fill_gaps) body.fill_gaps = true;
  }
  if (!rdIsQuery()) {
    const half = new Set((p.calculated || []).filter((c) => c.name && !c.expr).map((c) => c.name)); // ifodasi hali yözilmagan
    const columns = p.columns.filter((n) => !half.has(n));
    if (columns.length) body.columns = columns;
    if (p.group_by.length) body.group_by = p.group_by;
    if (p.totals.length) body.totals = p.totals;
    const sort = p.sort.filter((s) => s.field);
    if (sort.length) body.sort = sort;
  }
  const fmtRules = p.format.filter((f) => f.field);
  if (fmtRules.length) body.format = fmtRules;
  if (p.chart) body.chart = p.chart;
  const drill = rdDrillBody();
  if (drill.length) body.drill = drill;
  if (p.filter_form) body.filter_form = p.filter_form;
  return body;
}

async function saveReportDesigner() {
  const me = rd;
  if (!me.dirty && !me.isNew) return;
  if (!(await designerSend(me, () => rd === me, "PUT", `/api/v1/configurator/reports/${enc(me.name)}`, rdBody))) return;
  me.isNew = false;
  renderReportDesigner();
}

async function deleteReportDesigner() {
  if (!confirm(t("cfg.rd.confirm_delete", { name: rd.name }))) return;
  const me = rd;
  if (!(await designerWipe(() => designerSend(me, () => rd === me, "DELETE", `/api/v1/configurator/reports/${enc(me.name)}`, () => ({}))))) return;
  setStatus(t("cfg.rd.deleted"), "ok");
  closeReportDesigner();
}

// ---------------------------------------------------------------------------
// Rol dizayneri (2026-10-08): ruxsatlar matritsasi (obyekt x amal). Front STRUKTURALANGAN JSON
// yuboradi (PUT /configurator/roles/{nom}, configurator_role.go); server faqat `permissions:`
// kalitini almashtiradi (row_access/hidden_fields saqlanadi) va sxemani tekshiradi.
// ---------------------------------------------------------------------------

let roled = null; // {name, groups:[{group, actions, objects, grants}], system, dirty}

async function openRoleDesigner(name) {
  const res = await dzGet(`/api/v1/configurator/roles/${enc(name)}`);
  if (!res) return;
  roled = { name, rev: res.rev, groups: res.groups, system: res.system || [], dirty: false, rows: res.row_access || {}, hidden: res.hidden_fields || {}, fields: res.fields || {}, ledgers: res.ledgers || {} };
  roled.base = partsBase(roleParts(roled));
  $editorHost.hidden = true;
  document.querySelectorAll("#workspace > .toolbar").forEach((n) => n.remove());
  $formDesigner.hidden = false;
  renderRoleDesigner();
}

function closeRoleDesigner() {
  roled = null;
  $formDesigner.hidden = true;
  $formDesigner.replaceChildren();
  designerClosed();
}

// roleImpliedBy - action'ni özida saqlaydigan va berilgan amal nomi (documents: `post` -> `post_only`, `unpost`, ...).
function roleImpliedBy(g, acts, action) {
  return Object.keys(g.implied || {}).find((a) => acts.includes(a) && g.implied[a].includes(action));
}

// roleSet - amalni yoqadi/öçiradi; umumiy amal yoqilsa uning bölaklari yozuvdan olinadi (birga yozilsa sxema xatosi).
function roleSet(g, acts, action, on) {
  const cur = new Set(acts);
  if (on) { cur.add(action); for (const a of (g.implied || {})[action] || []) cur.delete(a); } else cur.delete(action);
  return cur;
}

// roleActionHead - amal ustuni; hujjat amallarining maʼnosi sarlavha ustida tuşuntiriladi.
function roleActionHead(a) {
  const key = "cfg.act_" + a, hint = t(key, { write: "write" });
  return el("th", { title: hint === key ? "" : hint }, a);
}

function roleToggle(g, obj, action, on) {
  const cur = roleSet(g, g.grants[obj] || [], action, on);
  const ordered = g.actions.filter((a) => cur.has(a));
  if (ordered.length) g.grants[obj] = ordered; else delete g.grants[obj];
  roled.dirty = true;
  renderRoleDesigner();
}

function renderRoleDesigner() {
  const bar = el("div", { class: "toolbar" },
    el("strong", null, t("cfg.role_title", { name: roled.name }) + (roled.dirty ? " •" : "")),
    el("button", { type: "button", onclick: saveRoleDesigner }, t("cfg.save")),
    el("button", { type: "button", onclick: closeRoleDesigner }, t("cfg.close")));
  const blocks = roled.groups.map((g) => {
    const rows = ["*"].concat(g.objects);
    // Sxemada yo'q, lekin rolda qolgan obyektlar ham ko'rinadi (yo'qolib qolmasligi uchun).
    for (const o of Object.keys(g.grants)) if (!rows.includes(o)) rows.push(o);
    const head = el("tr", null, el("th", null, ""), g.actions.map(roleActionHead));
    const body = rows.map((obj) => el("tr", null,
      el("td", { class: "k" }, obj === "*" ? t("cfg.role_all") : obj),
      g.actions.map((a) => {
        const by = roleImpliedBy(g, (g.grants[obj] || []).concat(g.grants["*"] || []), a);
        const cb = el("input", { type: "checkbox", title: by ? t("cfg.role_implied", { action: by, only: "post_only" }) : "", onchange: (ev) => roleToggle(g, obj, a, ev.target.checked) });
        cb.checked = !!by || (g.grants[obj] || []).includes(a);
        cb.disabled = !!by;
        return el("td", null, cb);
      })));
    return el("div", { class: "rd-block" }, el("h3", null, t("nav." + g.group) || g.group), el("table", null, head, body));
  });
  // Tizim ruxsatlari: so'rov konsoli (query) va SI yordamchi chati (ai, B33).
  const sysBox = (perm, key) => el("label", { class: "rd-check" }, el("input", {
    type: "checkbox", checked: roled.system.includes(perm),
    onchange: (ev) => {
      roled.system = roled.system.filter((x) => x !== perm).concat(ev.target.checked ? [perm] : []);
      roled.dirty = true; renderRoleDesigner();
    },
  }), t(key));
  const sys = el("div", { class: "rd-block" }, el("h3", null, t("cfg.role_system")), sysBox("query", "cfg.role_query"), sysBox("ai", "cfg.role_ai"));
  $formDesigner.replaceChildren(bar, ...blocks, sys, roleRowAccessBlock(), roleHiddenBlock());
}

const ROLE_RLS_GROUPS = ["catalogs", "documents", "registers", "info_registers", "accounting_registers"];
const ROLE_HIDE_GROUPS = ["catalogs", "documents", "info_registers"];

// roleCleanup — bo'sh ro'yxat/obyektlarni olib tashlaydi (server bo'sh kalitni YAML'dan o'chiradi).
function roleCleanup(map) {
  for (const g of Object.keys(map)) {
    for (const o of Object.keys(map[g])) if (!map[g][o] || !map[g][o].length) delete map[g][o];
    if (!Object.keys(map[g]).length) delete map[g];
  }
}

function roleRowAccessBlock() {
  const rows = roled.rows;
  const blocks = [];
  const groupNames = ROLE_RLS_GROUPS.concat(Object.keys(rows).filter((g) => !ROLE_RLS_GROUPS.includes(g)));
  for (const g of groupNames) {
    const objs = rows[g] || {};
    const isLedger = g === "accounting_registers";
    const fieldMap = isLedger ? Object.fromEntries(Object.keys(roled.ledgers).map((k) => [k, []])) : (roled.fields[g] || {});
    const editable = ROLE_RLS_GROUPS.includes(g);
    const parts = Object.keys(objs).map((obj) => el("div", { class: "rd-block" }, el("strong", null, `${t("nav." + g)} · ${obj}`),
      ...objs[obj].map((rule, i) => {
        const simple = editable && (rule.field !== undefined || Object.keys(rule).length === 0);
        const del = el("button", { type: "button", onclick: () => { objs[obj].splice(i, 1); roled.dirty = true; roleCleanup(rows); renderRoleDesigner(); } }, "✕");
        if (isLedger) return ledgerRuleRow(rule, roled.ledgers[obj] || { accounts: [], subconto_types: [] }, del);
        if (!simple) return el("div", { class: "rd-row" }, el("code", null, JSON.stringify(rule)), del);
        const mode = rule.user_attr !== undefined ? "user_attr" : "value";
        return el("div", { class: "rd-row" },
          el("select", { onchange: (ev) => { rule.field = ev.target.value; roled.dirty = true; } },
            [el("option", { value: "" }, "—")].concat((fieldMap[obj] || []).map((n) => el("option", { value: n, selected: n === rule.field }, n)))),
          el("select", { onchange: (ev) => { const v = rule.user_attr !== undefined ? rule.user_attr : rule.value; delete rule.value; delete rule.user_attr; rule[ev.target.value] = v || ""; roled.dirty = true; renderRoleDesigner(); } },
            ["value", "user_attr"].map((m) => el("option", { value: m, selected: m === mode }, m === "value" ? t("cfg.role_rule_value") : t("cfg.role_rule_attr")))),
          el("input", { type: "text", value: rule[mode] || "", oninput: (ev) => { rule[mode] = ev.target.value; roled.dirty = true; } }), del);
      })));
    blocks.push(...parts);
    if (editable) {
      const names = Object.keys(fieldMap).sort();
      const sel = el("select", null, names.map((n) => el("option", { value: n }, n)));
      blocks.push(el("div", { class: "rd-row" }, el("span", null, t("nav." + g)), sel,
        el("button", { type: "button", onclick: () => { if (!sel.value) return; (rows[g] = rows[g] || {})[sel.value] = (rows[g][sel.value] || []).concat([isLedger ? { accounts: [] } : { field: "", value: "" }]); roled.dirty = true; renderRoleDesigner(); } }, "+ " + t("cfg.role_rule_add"))));
    }
  }
  return el("div", { class: "rd-block" }, el("h3", null, t("cfg.role_rls")), el("p", { class: "muted" }, t("cfg.role_rls_hint")), ...blocks);
}

// ledgerRuleRow — buxgalteriya registri qoidasi: accounts | accounts_attr | subconto | subconto_attr (aynan bittasi).
function ledgerRuleRow(rule, info, del) {
  const kind = rule.accounts !== undefined ? "accounts" : rule.accounts_attr !== undefined ? "accounts_attr" : rule.subconto !== undefined ? "subconto" : "subconto_attr";
  const dirty = () => { roled.dirty = true; };
  const switchTo = (k) => {
    for (const x of ["accounts", "accounts_attr", "subconto", "subconto_attr"]) delete rule[x];
    rule[k] = k === "accounts" ? [] : k.startsWith("subconto") ? {} : "";
    dirty(); renderRoleDesigner();
  };
  const kindSel = el("select", { onchange: (ev) => switchTo(ev.target.value) },
    ["accounts", "accounts_attr", "subconto", "subconto_attr"].map((k) => el("option", { value: k, selected: k === kind }, t("cfg.role_lk_" + k))));
  let body;
  if (kind === "accounts") {
    const dl = "dl-acc-" + Math.random().toString(36).slice(2);
    body = [el("input", { type: "text", list: dl, size: 40, placeholder: "9410, 9420", value: (rule.accounts || []).join(", "),
      oninput: (ev) => { rule.accounts = ev.target.value.split(",").map((v) => v.trim()).filter(Boolean); dirty(); } }),
      el("datalist", { id: dl }, info.accounts.map((a) => el("option", { value: a })))];
  } else if (kind === "accounts_attr") {
    body = [el("input", { type: "text", value: rule.accounts_attr || "", oninput: (ev) => { rule.accounts_attr = ev.target.value; dirty(); } })];
  } else {
    const key = kind;
    const cur = Object.entries(rule[key] || {})[0] || [info.subconto_types[0] || "", ""];
    const set = (typ, val) => { rule[key] = typ ? { [typ]: val } : {}; dirty(); };
    body = [el("select", { onchange: (ev) => { set(ev.target.value, cur[1]); renderRoleDesigner(); } },
      info.subconto_types.map((n) => el("option", { value: n, selected: n === cur[0] }, n))),
      el("input", { type: "text", value: cur[1], oninput: (ev) => set(cur[0], ev.target.value) })];
    if (!Object.keys(rule[key] || {}).length && cur[0]) rule[key] = { [cur[0]]: "" };
  }
  return el("div", { class: "rd-row" }, kindSel, ...body, del);
}

function roleHiddenBlock() {
  const hidden = roled.hidden;
  const blocks = [];
  for (const g of ROLE_HIDE_GROUPS) {
    const fieldMap = roled.fields[g] || {};
    const objs = Object.keys(fieldMap).sort();
    const sel = el("select", null, objs.map((n) => el("option", { value: n }, n)));
    for (const obj of Object.keys(hidden[g] || {})) {
      const set = new Set(hidden[g][obj]);
      blocks.push(el("div", { class: "rd-block" }, el("strong", null, `${t("nav." + g)} · ${obj}`),
        el("div", { class: "rd-checks" }, (fieldMap[obj] || []).concat([...set].filter((n) => !(fieldMap[obj] || []).includes(n))).map((n) =>
          el("label", { class: "rd-check" }, el("input", { type: "checkbox", checked: set.has(n), onchange: (ev) => {
            if (ev.target.checked) set.add(n); else set.delete(n);
            hidden[g][obj] = [...set]; roled.dirty = true; roleCleanup(hidden); renderRoleDesigner();
          } }), n)))));
    }
    blocks.push(el("div", { class: "rd-row" }, el("span", null, t("nav." + g)), sel,
      el("button", { type: "button", onclick: () => { if (!sel.value) return; (hidden[g] = hidden[g] || {})[sel.value] = hidden[g][sel.value] || []; const first = (fieldMap[sel.value] || [])[0]; if (first && !hidden[g][sel.value].length) hidden[g][sel.value] = [first]; roled.dirty = true; renderRoleDesigner(); } }, "+ " + t("cfg.role_hidden_add"))));
  }
  return el("div", { class: "rd-block" }, el("h3", null, t("cfg.role_hidden")), ...blocks);
}

async function saveRoleDesigner() {
  roleCleanup(roled.rows);
  roleCleanup(roled.hidden);
  const me = roled;
  if (await partsSend(me, () => roled === me, `/api/v1/configurator/roles/${enc(me.name)}`, () => roleParts(me), roleBody)) renderRoleDesigner();
}

const roleParts = (r) => ({ perms: rolePerms(r), row_access: r.rows, hidden_fields: r.hidden });
const roleBody = ({ perms, ...rest }) => ({ ...perms, ...rest });

// rolePerms - rolning saqlanadigan ruxsatlari ("Права" vkladkasi bilan umumiy).
function rolePerms(r) {
  const permissions = {};
  for (const g of r.groups) if (Object.keys(g.grants).length) permissions[g.group] = g.grants;
  return { permissions, system: r.system };
}

// ---------------------------------------------------------------------------
// Maydonlar muharriri (2026-10-08): topshiriq/ishlov/ПВХ/ma'lumotnoma maydon ro'yxati (nom, tur, uzunlik,
// aniqlik, havola, enum qiymatlari). Server nom bo'yicha mavjud tugunni yangilaydi — id/synonyms saqlanadi.
// ---------------------------------------------------------------------------

let fe = null; // {kind, name, key, fields, refs, types, dirty}

// section - hujjat tabel qismi nomi (yoki {name, isNew} - hali yo'q qism); inWin - xossalar oynasi ichida (sinonimlar
// "Основные" vkladkasida tahrirlanadi, bu yerda ko'rsatilmaydi va yuborilmaydi).
async function openFieldsEditor(kind, name, section, inWin) {
  const sec = section && typeof section === "object" ? section.name : section || null;
  const isNew = !!(section && typeof section === "object" && section.isNew);
  let res = await dzGet(`/api/v1/configurator/fields/${enc(kind)}/${enc(name)}` + (sec && !isNew ? `?section=${enc(sec)}` : ""));
  if (!res) return;
  if (isNew) res = Object.assign({}, res, { key: sec, fields: [] });
  fe = { kind, name, rev: isNew ? { ...res.rev, fields: "" } : res.rev, section: sec, inWin: !!inWin, key: res.key, fields: res.fields, refs: res.refs, types: res.types, dirty: isNew, synonyms: res.synonyms || {}, script: res.script_inline == null ? null : res.script_inline, scriptFile: res.script || "" };
  fe.was = new Map(fe.fields.map((f) => [f, f.name]));
  fe.auto = new Set(); // yangi maydonlar: identifikatori nomidan tuziladi, qölda yozilgunça
  fe.base = partsBase(feParts(fe));
  if (isNew) delete fe.base.fields; // yangi qism böş bölsa ham yoziladi
  $editorHost.hidden = true;
  document.querySelectorAll("#workspace > .toolbar").forEach((n) => n.remove());
  $formDesigner.hidden = false;
  renderFieldsEditor();
}

function closeFieldsEditor() {
  fe = null;
  $formDesigner.hidden = true;
  $formDesigner.replaceChildren();
  designerClosed();
}

function feChange(fn) { fn(); fe.dirty = true; renderFieldsEditor(); }

function renderFieldsEditor() {
  const bar = el("div", { class: "toolbar" },
    el("strong", null, `${fe.name} · ${fe.key}` + (fe.dirty ? " •" : "")),
    el("button", { type: "button", onclick: saveFieldsEditor }, t("cfg.save")),
    el("button", { type: "button", onclick: closeFieldsEditor }, t("cfg.close")));
  const num = (f, k, w) => el("input", { type: "number", min: "0", value: f[k] || "", style: `width:${w}px`, "data-k": k, placeholder: t("cfg.fe_" + k), title: t("cfg.fe_" + k),
    oninput: (ev) => { f[k] = parseInt(ev.target.value || "0", 10); fe.dirty = true; } });
  const last = fe.fields.length - 1;
  const swap = (i, j) => feChange(() => { [fe.fields[i], fe.fields[j]] = [fe.fields[j], fe.fields[i]]; });
  const rows = fe.fields.map((f, i) => {
    const ident = el("input", { type: "text", "data-k": "name", value: f.name, placeholder: "name", title: t("cfg.fe_ident_hint"),
      oninput: (ev) => { f.name = ev.target.value; fe.auto.delete(f); fe.dirty = true; } });
    const title = el("input", { type: "text", "data-k": "title", value: (f.synonyms || {})[i18n.lang] || "", placeholder: synText(f), "aria-label": t("cfg.fe_title"), oninput: (ev) => {
      f.synonyms = { ...f.synonyms, [i18n.lang]: ev.target.value };
      if (fe.auto.has(f)) ident.value = f.name = feIdent(ev.target.value, fe.fields.filter((x) => x !== f).map((x) => x.name));
      fe.dirty = true;
    } });
    const typ = el("select", { "data-k": "type", onchange: (ev) => feChange(() => { f.type = ev.target.value; }) },
      fe.types.map((x) => el("option", { value: x, selected: x === f.type, title: x }, t("cfg.ft_" + x))));
    const extra = [];
    if (f.type === "string") extra.push(num(f, "length", 90));
    if (f.type === "decimal") extra.push(num(f, "precision", 90), num(f, "scale", 90));
    if (f.type === "ref") extra.push(el("select", { "data-k": "ref", onchange: (ev) => feChange(() => { f.ref = ev.target.value; }) },
      [el("option", { value: "" }, "—")].concat(fe.refs.map((r) => el("option", { value: r, selected: r === f.ref }, feRefLabel(r))))));
    if (f.type === "enum") extra.push(el("input", { type: "text", "data-k": "values", placeholder: "a, b, c", title: t("cfg.fe_values"), value: (f.values || []).join(", "),
      oninput: (ev) => { f.values = ev.target.value.split(",").map((v) => v.trim()).filter(Boolean); fe.dirty = true; } }));
    const btn = (k, sign, off, run) => el("button", { type: "button", title: t(k), "aria-label": t(k), disabled: off, onclick: run }, sign);
    return el("tr", { class: "fe-row" }, el("td", null, title), el("td", null, ident), el("td", null, typ), el("td", null, el("div", { class: "fe-extra" }, ...extra)),
      el("td", { class: "fe-req" }, feHasOptional(fe, f) ? el("input", { type: "checkbox", checked: !f.optional, "aria-label": t("cfg.fe_required"),
        onchange: (ev) => { f.optional = !ev.target.checked; fe.dirty = true; } }) : null),
      el("td", { class: "fe-act" }, btn("cfg.up", "↑", i === 0, () => swap(i, i - 1)), btn("cfg.down", "↓", i === last, () => swap(i, i + 1)),
        btn("cfg.remove", "✕", false, () => feChange(() => { fe.fields.splice(i, 1); }))));
  });
  const head = el("tr", null, el("th", null, t("cfg.fe_title")), el("th", { title: t("cfg.fe_ident_hint") }, t("cfg.fe_ident")), el("th", null, t("cfg.fe_type")),
    el("th", null, t("cfg.fe_params")), fe.fields.some((f) => feHasOptional(fe, f)) ? el("th", null, t("cfg.fe_required")) : el("th", null), el("th", null));
  const table = el("div", { class: "fe-wrap" }, el("table", { class: "fe-table" }, el("thead", null, head), el("tbody", null, ...rows)));
  const add = el("button", { type: "button", class: "fe-add", onclick: () => {
    const f = { name: "", type: "string", length: 100, optional: true };
    fe.auto.add(f);
    feChange(() => { fe.fields.push(f); });
    [...$formDesigner.querySelectorAll('[data-k="title"]')].at(-1).focus();
  } }, "+ " + t("cfg.fe_add"));
  const syn = el("div", { class: "rd-block" }, el("h3", null, t("cfg.fe_synonyms")),
    ["ru", "uz-Cyrl", "uz-Latn", "en"].map((lang) => el("div", { class: "rd-row" }, el("span", null, lang),
      el("input", { type: "text", value: fe.synonyms[lang] || "", oninput: (ev) => { fe.synonyms[lang] = ev.target.value; fe.dirty = true; } }))));
  const parts = [bar, el("div", { class: "rd-block" }, rows.length ? table : null, add)];
  if (!fe.inWin && !fe.section) parts.push(syn);
  if (fe.kind === "processor") {
    parts.push(el("div", { class: "rd-block" }, el("h3", null, t("cfg.fe_script")),
      fe.scriptFile ? el("p", { class: "muted" }, t("cfg.fe_script_file", { path: fe.scriptFile }))
        : el("textarea", { class: "rd-query", rows: "14", spellcheck: "false", oninput: (ev) => { fe.script = ev.target.value; fe.dirty = true; } }, fe.script || "")));
  }
  $formDesigner.replaceChildren(...parts);
}

// Faqat bitta turga tegişli xossalar. Tur almaşganda qiymat muharrirda qoladi (qaytarilsa yöqolmaydi), saqlaşga yuborilmaydi.
const FE_TYPE_KEYS = { length: "string", precision: "decimal", scale: "decimal", ref: "ref", values: "enum" };
const feSaved = (m, f) => Object.fromEntries(Object.entries(f.synonyms ? { ...f, synonyms: feSynonyms(f) } : f).filter(([k]) => k === "optional" ? feHasOptional(m, f) : !FE_TYPE_KEYS[k] || FE_TYPE_KEYS[k] === f.type));

// feIdent - nomdan identifikator: "Цвет товара" -> "tsvet_tovara". taken - band nomlar.
const FE_LATIN = Object.fromEntries("а a б b в v г g д d е e ё yo ж j з z и i й y к k л l м m н n о o п p р r с s т t у u ф f х x ц ts ч ch ш sh щ sch ъ - ы y ь - э e ю yu я ya ў o қ q ғ g ҳ h ş sh ç ch ö o ğ g ʼ - ' -"
  .split(" ").reduce((a, x, i, all) => (i % 2 ? a : a.concat([[x, all[i + 1].replace("-", "")]])), []));
function feIdent(text, taken) {
  let s = [...text.toLowerCase()].map((c) => (c in FE_LATIN ? FE_LATIN[c] : c)).join("").normalize("NFD").replace(/[\u0300-\u036f]/g, "")
    .replace(/[^a-z0-9]+/g, "_").replace(/^_+/, "").slice(0, 40).replace(/_+$/, "");
  if (/^[0-9]/.test(s)) s = "f_" + s;
  const free = (x) => !taken.some((n) => n.toLowerCase() === x);
  for (let base = s, i = 2; s && !free(s); i++) s = `${base}_${i}`;
  return s;
}

const FE_REF_KINDS = { Catalog: "catalog", Document: "document", ChartOfCharacteristics: "chart_of_characteristics", ChartOfAccounts: "chart_of_accounts" };
function feRefLabel(ref) {
  const [k, name] = ref.split("."), syn = synText(metaObj(FE_REF_KINDS[k], name));
  return syn ? `${syn} (${ref})` : ref;
}

// feHasOptional - "Majburiy" belgisi maʼnoli maydon: bool doim ha/yöq, ПВХ havolasi va xarakteristikaning özi doim ixtiyoriy.
const feHasOptional = (m, f) => m.kind !== "chart_of_characteristics" && f.type !== "bool" && !(f.type === "ref" && (f.ref || "").startsWith("ChartOfCharacteristics."));

const feSynonyms = (m) => Object.fromEntries(Object.entries(m.synonyms).filter(([, v]) => v));

// feParts - alohida saqlanadigan qismlar: fields, synonyms, script_inline (şu muharrirda tahrirlanadiganlari).
// was - maydonning fayldagi nomi: nomi almaşgan maydon id va boşqa sozlamalarini yöqotmaydi.
const feParts = (m) => ({ fields: m.fields.map((f) => ({ ...feSaved(m, f), was: m.was.get(f) || "" })), ...(m.inWin || m.section ? {} : { synonyms: feSynonyms(m) }),
  ...(m.kind === "processor" && !m.scriptFile && m.script != null ? { script_inline: m.script } : {}) });

async function saveFieldsEditor() {
  const me = fe, was = new Map(me.fields.map((f) => [f, f.name]));
  const saved = partsBase(feParts({ ...me, was })).fields;
  const url = `/api/v1/configurator/fields/${enc(me.kind)}/${enc(me.name)}` + (me.section ? `?section=${enc(me.section)}` : "");
  if (!(await partsSend(me, () => fe === me, url, () => feParts(me)))) return;
  me.was = was;
  me.base.fields = saved;
  renderFieldsEditor();
}

// ---------------------------------------------------------------------------
// 1C Konfigurator ko'rinishi (2026-12-03, 1-bosqich): chapda yig'iladigan metadata daraxti (1C tartibida, belgilar
// bilan, obyekt ichida rekvizitlar / tabel qismlari / formalar / maketlar), ustida asboblar paneli va qidiruv;
// obyekt tanlanganda ish maydonida xossalar oynasi - chapda vkladkalar: Основные, Данные, Формы, Права, Текст.
// Dizaynerlar ($formDesigner) vkladka ichiga ko'chiriladi; YAML matni (Monaco) - alohida "Текст" rejimi.
// ---------------------------------------------------------------------------

const $objwin = document.getElementById("objwin");
const $workspace = document.getElementById("workspace");

// TREE_LAYOUT - daraxt tartibi (1C Konfiguratori kabi). label - i18n kaliti.
const TREE_LAYOUT = [
  { folder: "common", label: "cfg.g_common", kinds: ["subsystem", "role", "http_service", "subconto_type", "chart_of_accounts_mapping",
    "exchange_plan", "scheduled_job", "update_handler", "document_extension"] },
  { kind: "catalog" }, { kind: "document" }, { kind: "journal" }, { prints: true }, { kind: "report" }, { kind: "dashboard" }, { kind: "chart" }, { kind: "dataset" },
  { kind: "processor" }, { kind: "chart_of_characteristics" }, { kind: "chart_of_accounts" }, { kind: "chart_of_calculations" },
  { kind: "information_register" }, { kind: "register" }, { kind: "accounting_register" }, { kind: "calculation_register" },
  { kind: "task" },
];
const GROUP_LABEL = {
  catalog: "nav.catalogs", document: "nav.documents", journal: "nav.journals", report: "nav.reports", dashboard: "nav.dashboards",
  processor: "nav.processors", chart_of_characteristics: "cfg.g_characteristics", chart_of_accounts: "nav.charts",
  chart_of_calculations: "cfg.g_calc_charts", information_register: "nav.info_registers", register: "nav.registers",
  accounting_register: "nav.ledgers", calculation_register: "nav.calc_registers", task: "nav.tasks",
  subsystem: "cfg.g_subsystems", role: "cfg.g_roles", http_service: "nav.http_services", subconto_type: "cfg.g_subconto",
  chart_of_accounts_mapping: "nav.mappings", chart: "bi.charts", dataset: "cfg.g_datasets", exchange_plan: "cfg.g_exchange_plans",
  scheduled_job: "nav.jobs", update_handler: "cfg.g_update_handlers", document_extension: "cfg.g_document_extensions",
};
// META_GROUP - /api/v1/metadata dagi ro'yxat nomi.
const META_GROUP = {
  catalog: "catalogs", document: "documents", register: "registers", chart_of_accounts: "charts", accounting_register: "ledgers",
  information_register: "info_registers", subconto_type: "subconto_types", report: "reports", dashboard: "dashboards", task: "tasks",
  processor: "processors", calculation_register: "calc_registers", chart_of_accounts_mapping: "chart_mappings", journal: "journals",
  http_service: "http_services",
};
// RIGHTS_GROUP - rol ruxsatlari guruhi (role.permissions kaliti).
const RIGHTS_GROUP = {
  catalog: "catalogs", document: "documents", register: "registers", information_register: "info_registers",
  accounting_register: "accounting_registers", report: "reports", dashboard: "dashboards", task: "tasks", processor: "processors",
  calculation_register: "calc_registers", chart_of_accounts: "charts", chart_of_accounts_mapping: "mappings", http_service: "http_services",
};
const FIELDS_EDITABLE = ["catalog", "document", "task", "processor", "chart_of_characteristics"];
const FORMS_KINDS = ["catalog", "document"];
const PRINT_KINDS = ["document", "catalog"]; // print_forms bölimi bor turlar
const PF_NEW = "+"; // "Bosma şakllar" vkladkasi yangi şakl söragan holda oçiladi
// DATA_KINDS - "Данные" vkladkasi bor turlar (tahrirlanadigan yoki faqat ko'riladigan tuzilma).
const DATA_KINDS = FIELDS_EDITABLE.concat(["register", "information_register", "accounting_register"]);

// Belgilar - 16x16 SVG (stroke = currentColor; rang CSS'dagi .ic-<tur> dan).
const ICONS = {
  root: '<circle cx="8" cy="8" r="5.5" fill="currentColor" stroke="none"/>',
  folder: '<path d="M1.5 4h5l1.5 1.5h6.5v7.5h-13z"/>',
  subsystem: '<rect x="2" y="2" width="5" height="5"/><rect x="9" y="2" width="5" height="5"/><rect x="2" y="9" width="5" height="5"/><rect x="9" y="9" width="5" height="5"/>',
  role: '<circle cx="8" cy="5" r="2.6"/><path d="M3 14c0-3 2.2-4.6 5-4.6s5 1.6 5 4.6"/>',
  http_service: '<circle cx="8" cy="8" r="6"/><path d="M2 8h12M8 2c2 2 2 10 0 12M8 2c-2 2-2 10 0 12"/>',
  subconto_type: '<path d="M2 2h6l6 6-6 6-6-6z"/><circle cx="5" cy="5" r="1"/>',
  chart_of_accounts_mapping: '<path d="M2 5h10l-2-2M14 11H4l2 2"/>',
  catalog: '<rect x="1.5" y="2.5" width="13" height="11"/><path d="M1.5 6h13M6 6v7.5M10 6v7.5"/>',
  document: '<path d="M3 1.5h7l3 3v10H3z"/><path d="M5.5 7h5M5.5 9.5h5M5.5 12h3"/>',
  journal: '<path d="M4 3.5h9v10H4z"/><path d="M2 1.5h9M2 1.5v10"/><path d="M6 7h5M6 10h5"/>',
  report: '<path d="M2 14h12"/><path d="M4 12V8M8 12V4M12 12V6" stroke-width="2.2"/>',
  dashboard: '<path d="M2 12a6 6 0 0 1 12 0"/><path d="M8 12l3-4"/>',
  processor: '<circle cx="8" cy="8" r="2.4"/><path d="M8 1.5v2.5M8 12v2.5M1.5 8H4M12 8h2.5M3.4 3.4l1.8 1.8M10.8 10.8l1.8 1.8M3.4 12.6l1.8-1.8M10.8 5.2l1.8-1.8"/>',
  chart_of_characteristics: '<path d="M5 3.5h9M5 8h9M5 12.5h9"/><circle cx="2.5" cy="3.5" r=".8"/><circle cx="2.5" cy="8" r=".8"/><circle cx="2.5" cy="12.5" r=".8"/>',
  chart_of_accounts: '<path d="M2.5 3h11M8 3v11"/><path d="M4 7h2M10 7h2"/>',
  chart_of_calculations: '<path d="M8 2l6 3.5-6 3.5-6-3.5z"/><path d="M2 9l6 3.5 6-3.5"/>',
  information_register: '<rect x="1.5" y="2" width="13" height="12"/><path d="M1.5 6h13M1.5 10h13M6 2v12"/>',
  register: '<ellipse cx="8" cy="4" rx="5.5" ry="2"/><path d="M2.5 4v4c0 1.1 2.5 2 5.5 2s5.5-.9 5.5-2V4M2.5 8v4c0 1.1 2.5 2 5.5 2s5.5-.9 5.5-2V8"/>',
  accounting_register: '<rect x="1.5" y="2" width="13" height="12"/><path d="M4 5h8M8 5v7"/>',
  calculation_register: '<path d="M8 2l6 6-6 6-6-6z"/><path d="M5 8h6"/>',
  task: '<rect x="2" y="2" width="12" height="12"/><path d="M5 8l2 2 4-4"/>',
  chart: '<path d="M2 2v12h12"/><path d="M4 11l3-4 3 2 4-5"/>',
  dataset: '<ellipse cx="8" cy="3.5" rx="5" ry="1.8"/><path d="M3 3.5v9c0 1 2.2 1.8 5 1.8s5-.8 5-1.8v-9"/>',
  exchange_plan: '<path d="M2 5.5h11l-3-3M14 10.5H3l3 3"/>',
  scheduled_job: '<circle cx="8" cy="8" r="6"/><path d="M8 4.5V8l2.5 2"/>',
  update_handler: '<path d="M8 13V4M4.5 7.5L8 4l3.5 3.5M3 2h10"/>',
  document_extension: '<path d="M3 1.5h6l3 3v3M3 1.5v13h5"/><path d="M11.5 9.5v5M9 12h5"/>',
  attr: '<path d="M4 8h8"/>',
  tabular: '<rect x="2" y="3" width="12" height="10"/><path d="M2 6.5h12M6 3v10"/>',
  module: '<path d="M6 2c-2 0-2 1-2 3s0 2.5-2 3c2 .5 2 1 2 3s0 3 2 3M10 2c2 0 2 1 2 3s0 2.5 2 3c-2 .5-2 1-2 3s0 3-2 3"/>',
  form: '<rect x="1.5" y="2.5" width="13" height="11"/><path d="M1.5 5.5h13"/>',
  template: '<path d="M3 1.5h7l3 3v10H3z"/><path d="M5 9h6"/>',
};
function icon(kind) {
  const span = el("span", { class: "ic ic-" + kind });
  span.innerHTML = '<svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round" stroke-linecap="round">' + (ICONS[kind] || ICONS.folder) + "</svg>";
  return span;
}

const ow = { open: false, kind: null, name: null, tab: "main", section: null, rights: null, scripts: null };
const treeUI = { expanded: new Set(JSON.parse(localStorage.getItem("irmoq_cfg_tree") || '["root"]')), filter: "", sel: null };
function saveExpanded() { try { localStorage.setItem("irmoq_cfg_tree", JSON.stringify([...treeUI.expanded])); } catch (_) { /* saqlanmaydi */ } }

function kindLabel(kind) { return t("cfg.k_" + kind); }
function metaObj(kind, name) {
  const g = META_GROUP[kind];
  return g && state.meta ? (state.meta[g] || []).find((x) => x.name === name) : null;
}
function synText(o) {
  if (!o || !o.synonyms) return "";
  return o.synonyms[i18n.lang] || o.synonyms.en || o.synonyms.ru || "";
}

// objChildren - obyekt ichidagi tugunlar (1C: Реквизиты, Табличные части, Формы, Макеты).
function objChildren(kind, name) {
  const o = metaObj(kind, name);
  if (!o) return [];
  const out = [];
  const fieldsNode = (key, list, tab, section) => (list && list.length ? [{ key, label: t(key), ic: "attr", tab, section, items: list.map((f) => ({ label: f.name, ic: "attr", tab, section })) }] : []);
  if (kind === "document") {
    out.push(...fieldsNode("cfg.n_attributes", o.header, "data", null));
    if ((o.sections || []).length) out.push({ key: "cfg.n_tabular", label: t("cfg.n_tabular"), ic: "tabular", tab: "data",
      items: o.sections.map((s) => ({ label: s.name, ic: "tabular", tab: "data", section: s.name, items: (s.fields || []).map((f) => ({ label: f.name, ic: "attr", tab: "data", section: s.name })) })) });
  } else if (kind === "register") {
    out.push(...fieldsNode("cfg.n_dimensions", o.dimensions, "data"), ...fieldsNode("cfg.n_resources", o.resources, "data"), ...fieldsNode("cfg.n_attributes", o.attributes, "data"));
  } else if (kind === "information_register") {
    out.push(...fieldsNode("cfg.n_dimensions", o.dimensions, "data"), ...fieldsNode("cfg.n_resources", o.fields, "data"));
  } else if (kind === "accounting_register") {
    out.push(...fieldsNode("cfg.n_resources", o.resources, "data"), ...fieldsNode("cfg.n_attributes", o.attributes, "data"));
  } else if (o.fields) {
    out.push(...fieldsNode("cfg.n_attributes", o.fields, "data"));
  }
  if (FORMS_KINDS.includes(kind)) out.push({ key: "cfg.n_forms", label: t("cfg.n_forms"), ic: "form", tab: "forms", items: [{ label: t("cfg.n_form_main"), ic: "form", tab: "forms" }] });
  if (PRINT_KINDS.includes(kind)) out.push({ key: "cfg.n_templates", label: t("cfg.n_templates"), ic: "template", tab: "templates", items: printNodes(o) });
  return out;
}

// printNodes - obyektning bosma şakllari va oxirida "+": bosilganda muharrir öşa şakl bilan oçiladi.
function printNodes(o) {
  return (o.print_forms || []).map((p) => ({ label: p.name, ic: "template", tab: "templates", section: p.name }))
    .concat({ key: "+", label: "+ " + t("cfg.tpl_add"), ic: "template", tab: "templates", section: PF_NEW });
}

function groupsByKind() {
  const m = {};
  for (const g of (state.tree && state.tree.groups) || []) m[g.kind] = g;
  return m;
}

function treeRow(depth, opts) {
  const key = opts.key;
  // Qidiruvda guruhlar ochiladi, obyekt ichidagi tugunlar esa yopiq qoladi (natija ixcham bo'lsin).
  const open = treeUI.filter ? !key.startsWith("o:") : treeUI.expanded.has(key);
  const row = el("div", { class: "tn" + (opts.active ? " active" : "") + (opts.strong ? " strong" : ""), style: `padding-left:${4 + depth * 16}px`, title: opts.title || "" });
  const tw = el("span", { class: "tw" }, opts.hasKids ? (open ? "−" : "+") : "");
  if (opts.hasKids) tw.addEventListener("click", (ev) => { ev.stopPropagation(); toggleNode(key); });
  row.append(tw, icon(opts.ic), el("span", { class: "tl" }, opts.label));
  if (opts.count != null) row.append(el("span", { class: "tc" }, " " + opts.count));
  if (opts.onclick) row.addEventListener("click", opts.onclick);
  if (opts.ondbl) row.addEventListener("dblclick", opts.ondbl);
  else if (opts.hasKids) row.addEventListener("dblclick", () => toggleNode(key));
  if (opts.oncontext) row.addEventListener("contextmenu", opts.oncontext);
  return { row, open };
}

function toggleNode(key) {
  if (treeUI.expanded.has(key)) treeUI.expanded.delete(key); else treeUI.expanded.add(key);
  saveExpanded();
  renderTree();
}

function renderTree() {
  const frag = [];
  const q = treeUI.filter.trim().toLowerCase();
  const byKind = groupsByKind();
  const matches = (kind, item) => !q || item.name.toLowerCase().includes(q) || synText(metaObj(kind, item.name)).toLowerCase().includes(q);
  const rootTitle = (state.meta && state.meta.about && state.meta.about.app && state.meta.about.app.title && (state.meta.about.app.title[i18n.lang] || state.meta.about.app.title.en)) || t("cfg.root");
  const root = treeRow(0, { key: "root", label: rootTitle, ic: "root", hasKids: true, strong: true });
  frag.push(root.row);
  if (root.open) {
    const addKind = (kind, depth) => {
      const g = byKind[kind];
      if (!g) return;
      const items = g.items.filter((it) => matches(kind, it));
      if (q && !items.length) return;
      const gk = "g:" + kind;
      const head = treeRow(depth, { key: gk, label: t(GROUP_LABEL[kind] || g.label), ic: kind, hasKids: items.length > 0, count: g.items.length ? `(${g.items.length})` : null,
        active: treeUI.sel === gk, onclick: () => { treeUI.sel = gk; renderTree(); }, oncontext: (ev) => { treeUI.sel = gk; showTreeMenu(ev, kind); } });
      frag.push(head.row);
      if (!head.open) return;
      for (const it of items) {
        const ok = "o:" + kind + ":" + it.name;
        const kids = objChildren(kind, it.name);
        const syn = synText(metaObj(kind, it.name));
        const node = treeRow(depth + 1, { key: ok, label: it.name, ic: kind, hasKids: kids.length > 0, title: syn,
          active: ow.open && ow.kind === kind && ow.name === it.name && treeUI.sel === ok,
          onclick: () => { treeUI.sel = ok; openObject(kind, it.name, "main"); },
          ondbl: () => toggleNode(ok),
          oncontext: (ev) => { treeUI.sel = ok; showObjectMenu(ev, kind, it); } });
        frag.push(node.row);
        if (node.open) addChildren(kids, depth + 2, ok, kind, it.name);
      }
    };
    const addChildren = (kids, depth, parentKey, kind, name) => {
      for (const c of kids) {
        const ck = parentKey + "/" + (c.key || c.label);
        const n = treeRow(depth, { key: ck, label: c.label, ic: c.ic, hasKids: !!(c.items && c.items.length), active: treeUI.sel === ck,
          onclick: () => { treeUI.sel = ck; openObject(kind, name, c.tab, c.section); } });
        frag.push(n.row);
        if (n.open && c.items) addChildren(c.items, depth + 1, ck, kind, name);
      }
    };
    // "Bosma şakllar" guruhi: hamma obyektlarning şakllari bir joyda (faqat şakli borlari), oxirida obyekt tanlab qöşiş.
    const addPrints = () => {
      const hit = (s) => String(s || "").toLowerCase().includes(q);
      const owners = PRINT_KINDS.flatMap((k) => ((byKind[k] || {}).items || []).map((it) => ({ kind: k, name: it.name, o: metaObj(k, it.name) }))).filter((x) => x.o);
      if (!owners.length) return;
      const shown = owners.filter((x) => (x.o.print_forms || []).length && (!q || matches(x.kind, x) || x.o.print_forms.some((p) => hit(p.name) || hit(p.title))));
      if (q && !shown.length) return;
      const total = owners.reduce((n, x) => n + (x.o.print_forms || []).length, 0);
      const head = treeRow(1, { key: "prints", label: t("cfg.n_templates"), ic: "template", hasKids: true, count: total ? `(${total})` : null,
        active: treeUI.sel === "prints", onclick: () => { treeUI.sel = "prints"; renderTree(); } });
      frag.push(head.row);
      if (!head.open) return;
      for (const x of shown) {
        const pk = "p:" + x.kind + ":" + x.name;
        const node = treeRow(2, { key: pk, label: x.name, ic: x.kind, hasKids: true, title: synText(x.o), active: treeUI.sel === pk,
          onclick: () => { treeUI.sel = pk; openObject(x.kind, x.name, "templates"); }, ondbl: () => toggleNode(pk) });
        frag.push(node.row);
        if (node.open) addChildren(printNodes(x.o), 3, pk, x.kind, x.name);
      }
      if (q) return;
      frag.push(treeRow(2, { key: "prints/+", label: "+ " + t("cfg.tpl_add"), ic: "template", title: t("cfg.tpl_pick_object"),
        onclick: (ev) => { ev.stopPropagation(); showMenu(ev, owners.map((x) => [x.name + (synText(x.o) ? " · " + synText(x.o) : ""), () => { treeUI.sel = "p:" + x.kind + ":" + x.name; openObject(x.kind, x.name, "templates", PF_NEW); }])); } }).row);
    };
    for (const entry of TREE_LAYOUT) {
      if (entry.prints) {
        addPrints();
      } else if (entry.folder) {
        const fk = "f:" + entry.folder;
        const any = entry.kinds.some((k) => byKind[k] && (!q || byKind[k].items.some((it) => matches(k, it))));
        if (q && !any) continue;
        const f = treeRow(1, { key: fk, label: t(entry.label), ic: "folder", hasKids: true,
          active: treeUI.sel === fk, onclick: entry.folder === "common" ? () => { treeUI.sel = fk; openCommonSettings(); renderTree(); } : undefined });
        frag.push(f.row);
        if (f.open) for (const k of entry.kinds) addKind(k, 2);
      } else {
        addKind(entry.kind, 1);
      }
    }
    frag.push(...fileNodes(q));
  }
  $tree.replaceChildren(...frag);
}

// Obyekt ustida o'ng tugma: ochish, matn, qayerda işlatilgan, nusxa, nom, öçiriş (configurator_tools.js).
function showObjectMenu(ev, kind, item) {
  showMenu(ev, [[t("cfg.tb_edit"), () => openObject(kind, item.name, "main")], [t("cfg.tb_text"), () => openText(item.path)], ...objectActions(kind, item.name)]);
}

function treeItem(kind, name) {
  const g = groupsByKind()[kind];
  return g ? g.items.find((x) => x.name === name) : null;
}

// Asboblar paneli va qidiruv.
function setupTreeToolbar() {
  const tb = document.getElementById("tree-toolbar");
  const btn = (txt, title, fn) => el("button", { type: "button", class: "tbb", title, onclick: fn }, txt);
  const selKind = () => {
    const s = treeUI.sel || "";
    if (s.startsWith("g:")) return s.slice(2);
    if (/^[op]:/.test(s)) return s.split(":")[1];
    return null;
  };
  const selObj = () => {
    const s = treeUI.sel || "";
    if (!/^[op]:/.test(s)) return null;
    const [, kind, rest] = s.split(":");
    return { kind, name: rest.split("/")[0] };
  };
  tb.replaceChildren(
    btn("+", t("cfg.tb_add"), (ev) => { ev.stopPropagation(); const k = selKind(); if (k) showTreeMenu(ev, k); else setStatus(t("cfg.tb_pick_group"), "err"); }),
    btn("✎", t("cfg.tb_edit"), () => { const o = selObj(); if (o) openObject(o.kind, o.name, "main"); }),
    btn("{ }", t("cfg.tb_text"), () => { const o = selObj(); const it = o && treeItem(o.kind, o.name); if (it) openText(it.path); }),
    btn("⌕", t("cfg.quick_title") + " (Ctrl+P)", () => quickOpen()),
    btn("≡", t("cfg.find") + " (Ctrl+Shift+F)", () => showSearch()),
    btn("⇄", t("cfg.rel_title"), () => { const o = selObj(); showRelations(o && o.kind, o && o.name); }),
    btn("⟳", t("cfg.tb_refresh"), () => loadTree()),
    btn("Aa", t("cfg.tb_names"), () => showMissingNames()),
    btn("⊟", t("cfg.tb_collapse"), () => { treeUI.expanded = new Set(["root"]); saveExpanded(); renderTree(); }));
  const search = document.getElementById("tree-search");
  search.placeholder = t("cfg.search_placeholder");
  search.addEventListener("input", () => { treeUI.filter = search.value; renderTree(); });
  treeUI.filter = search.value; // sahifa yuklanguniça yozilgan qidiruv ham işlasin
}

// --- Rejimlar ---------------------------------------------------------------

// anyDesignerDirty - saqlanmagan narsa bormi. Obyekt oynasi içida vkladka almaşişi "Skriptlar" matnini yöqotmaydi (ow.scripts),
// şuning uçun u yerda designerDirty söraladi.
function anyDesignerDirty() { return designerDirty() || scriptsDirty(); }

function designerDirty() {
  return (fd && fd.dirty) || (ft && ft.dirty) || (lf && lf.dirty) || (jd && jd.dirty) || (cp && cp.dirty) || (fe && fe.dirty) || (roled && roled.dirty) || (rd && rd.dirty) || (ow.rights && ow.rights.dirty) || ow.mainDirty;
}

// resetDesigners - dizayner holatini tozalab, $formDesigner'ni ish maydoniga qaytaradi.
function resetDesigners() {
  dzSeq++;
  if (typeof disposeRdQuery === "function" && rd) disposeRdQuery();
  if (ow.editors) disposeOwEditors();
  fd = null; fe = null; roled = null; rd = null; ft = null; lf = null; jd = null; cp = null;
  $formDesigner.hidden = true;
  $formDesigner.replaceChildren();
  if ($formDesigner.parentNode !== $workspace) $workspace.append($formDesigner);
}

// designerClosed - dizayner "Yopish" bosilganda: xossalar oynasi ochiq bo'lsa unga, aks holda matn rejimiga.
function designerClosed() {
  if (ow.open) {
    resetDesigners();
    owShowTab("main");
    return;
  }
  $editorHost.hidden = false;
  renderTabs();
}

function openText(path) {
  if (anyDesignerDirty() && !confirm(t("cfg.confirm_unsaved"))) return Promise.resolve(false);
  resetDesigners();
  dropScripts();
  ow.open = false;
  ow.mainDirty = false;
  $objwin.hidden = true;
  $tabs.hidden = false;
  $editorHost.hidden = false;
  renderTree();
  return openFile(path);
}

function openObject(kind, name, tab, section) {
  const same = ow.open && ow.kind === kind && ow.name === name;
  if (!same && anyDesignerDirty() && !confirm(t("cfg.confirm_unsaved"))) return;
  if (!same) { ow.rights = null; ow.mainDirty = false; ow.formSel = null; ow.pickForm = null; resetDesigners(); dropScripts(); }
  ow.open = true; ow.kind = kind; ow.name = name;
  $tabs.hidden = true;
  $editorHost.hidden = true;
  document.querySelectorAll("#workspace > .toolbar").forEach((n) => n.remove());
  $objwin.hidden = false;
  renderTree();
  if (tab === "text") { const it = treeItem(kind, name); if (it) openText(it.path); return; }
  owShowTab(tab || "main", section);
}

// showMissingNames (2026-12-06) - "Nomlar tekshiruvi": joriy tilda sinonimi yo'q obyekt, maydon va tabel
// qismlari (ishlab turgan sxema bo'yicha - "▶" dan keyin yangilanadi). Band bosilsa obyekt kerakli vkladkada ochiladi.
const MISSING_KIND = { Catalog: "catalog", Document: "document", Register: "register", InformationRegister: "information_register",
  Report: "report", Journal: "journal", Task: "task", Processor: "processor" };
async function showMissingNames() {
  let res;
  try { res = await api("GET", `/api/v1/missing-names?lang=${encodeURIComponent(i18n.lang)}`); } catch (err) { setStatus(err.message, "err"); return; }
  const items = res.items || [];
  const rows = items.map((m) => {
    const [kindName, objName, section] = m.object.split(".");
    const kind = MISSING_KIND[kindName];
    const label = m.what === "object" ? m.object : m.what === "section" ? `${m.object}: ${t("cfg.names_section")} ${m.name}` : `${m.object}.${m.name}`;
    const tab = m.what === "object" || !kind ? "main" : "data";
    return el("li", null, kind ? el("a", { href: "#", onclick: (e) => { e.preventDefault(); openObject(kind, objName, tab, m.what === "section" ? m.name : section); } }, label) : label);
  });
  if (anyDesignerDirty() && !confirm(t("cfg.confirm_unsaved"))) return;
  resetDesigners();
  dropScripts();
  ow.open = false;
  ow.mainDirty = false;
  $objwin.hidden = true;
  $tabs.hidden = true;
  $editorHost.hidden = true;
  document.querySelectorAll("#workspace > .toolbar").forEach((n) => n.remove());
  $formDesigner.hidden = false;
  $formDesigner.replaceChildren(el("div", { class: "pad" },
    el("div", { class: "fd-head" }, el("h3", null, t("cfg.tb_names")),
      el("button", { type: "button", class: "btn", onclick: () => { resetDesigners(); designerClosed(); } }, t("common.close"))),
    el("p", { class: "muted" }, items.length ? t("cfg.names_found", { n: items.length }) : t("cfg.names_ok")),
    items.length ? el("ul", { class: "names-list" }, rows) : null));
  renderTree();
}

// owTabs - 1C "Свойства объекта" vkladkalari tartibi (faqat IRMOQ'da bor xossalar).
function owTabs(kind) {
  const doc = kind === "document";
  const tabs = [["main", "cfg.ow_main"]];
  if (DATA_KINDS.includes(kind)) tabs.push(["data", "cfg.ow_data"]);
  if (doc) tabs.push(["numbering", "cfg.ow_numbering"], ["movements", "cfg.ow_movements"]);
  if (FORMS_KINDS.includes(kind) || kind === "journal") tabs.push(["forms", "cfg.ow_forms"]); // 0.31: jurnal formasi
  if (PRINT_KINDS.includes(kind)) tabs.push(["templates", "cfg.ow_templates"]);
  if (doc) tabs.push(["based_on", "cfg.ow_based_on"]);
  if (SCRIPT_KINDS.includes(kind)) tabs.push(["scripts", "cfg.ow_scripts"]);
  if (RIGHTS_GROUP[kind]) tabs.push(["rights", "cfg.ow_rights"]);
  if (doc || kind === "catalog" || kind === "processor") tabs.push(["other", "cfg.ow_other"]);
  if (kind === "subsystem") tabs.push(["cmdui", "cfg.ow_cmdui"]);
  if (HELP_GROUP[kind]) tabs.push(["help", "cfg.ow_help"]);
  tabs.push(["text", "cfg.ow_text"]);
  return tabs;
}

function owShowTab(tab, section) {
  // Oçiq "Bosma şakllar" vkladkasida boşqa şakl tanlandi: muharrir qayta yuklanmaydi, saqlanmagan özgariş joyida qoladi.
  if (tab === "templates" && ow.tab === tab && section && ow.pickForm) { ow.pickForm(section); return; }
  // Şu vkladkaning özi qayta oçildi (daraxtdagi obyekt tuguni): qayta yuklansa saqlanmagan özgariş yöqolardi.
  if (ow.tab === tab && section === undefined && designerDirty()) return;
  if (ow.tab !== tab || (tab === "data" && section !== undefined && section !== ow.section)) {
    if (designerDirty() && !confirm(t("cfg.confirm_unsaved"))) return;
    ow.mainDirty = false;
    ow.rights = null; // taşlab ketilgan özgariş va eskirgan belgi bilan qaytib kelmaydi: vkladka fayldan öqiladi
  }
  resetDesigners();
  ow.pickForm = null;
  ow.tab = tab;
  if (tab === "templates" && section) ow.formSel = section;
  if (tab === "data") ow.section = section || null;
  if (tab === "scripts") ow.scriptSel = section || null;
  const o = metaObj(ow.kind, ow.name);
  const head = el("div", { class: "ow-head" }, icon(ow.kind), el("b", null, kindLabel(ow.kind) + " " + ow.name), synText(o) ? el("span", { class: "muted" }, " · " + synText(o)) : null);
  const list = el("div", { class: "ow-tabs" }, owTabs(ow.kind).map(([k, label]) => el("div", { class: "ow-tab" + (k === tab ? " active" : ""), onclick: () => {
    if (k === "text") { const it = treeItem(ow.kind, ow.name); if (it) openText(it.path); return; }
    if (k === ow.tab && designerDirty()) return; // vkladka qayta yuklansa saqlanmagan özgariş yöqolardi
    owShowTab(k);
  } }, t(label))));
  const pane = el("div", { class: "ow-pane" + (tab === "scripts" ? " ow-scripts" : "") });
  $objwin.replaceChildren(head, el("div", { class: "ow-body" }, list, pane));
  ({ main: owMain, data: owData, forms: owForms, rights: owRights, numbering: owNumbering, movements: owMovements,
    templates: owTemplates, based_on: owBasedOn, scripts: owScripts, other: owOther, cmdui: owCmdUI, help: owHelp })[tab](pane);
}

// --- Справка (B80, 2026-12-07) ----------------------------------------------
// Foydalanuvchi qo'llanmasi: obyekt uchun `help/<guruh>/<Obyekt>.<til>.md`, umumiy - `help/index.<til>.md`.
// Har til - alohida Markdown matn; bo'sh matn shu til faylini o'chiradi. Kuchga kirishi - "▶" bilan.
const HELP_GROUP = { catalog: "catalogs", document: "documents", register: "registers", information_register: "info_registers",
  accounting_register: "accounting_registers", report: "reports", dashboard: "dashboards", processor: "processors", task: "tasks",
  journal: "journals" };
const HELP_LANG_NAMES = { ru: "Русский", "uz-Cyrl": "Ўзбекча", "uz-Latn": "Özbekça", en: "English" };

// helpEditor - kalit bo'yicha 4 tildagi matnlar muharriri (til yorliqlari + textarea + "Сохранить").
function helpEditor(key) {
  const box = el("div", { class: "help-edit" }, el("p", { class: "muted" }, t("cfg.loading")));
  (async () => {
    let res;
    try { res = await api("GET", `/api/v1/configurator/help?key=${encodeURIComponent(key)}`); } catch (err) { box.replaceChildren(el("p", { class: "err" }, err.message)); return; }
    const texts = Object.assign({}, res.texts || {}), base = Object.assign({}, texts), me = { name: "help/" + key };
    const langs = res.langs || Object.keys(HELP_LANG_NAMES);
    let cur = langs.includes(i18n.lang) ? i18n.lang : langs[0];
    const save = el("button", { type: "button", class: "ow-save", disabled: "disabled" }, t("cfg.save"));
    const area = el("textarea", { class: "help-text", rows: "18", spellcheck: "false", placeholder: t("cfg.help_placeholder") });
    const tabs = el("div", { class: "help-langs" });
    const drawTabs = () => tabs.replaceChildren(...langs.map((l) => el("button", { type: "button",
      class: "help-lang" + (l === cur ? " active" : "") + ((texts[l] || "").trim() ? "" : " empty"),
      onclick: () => { cur = l; area.value = texts[l] || ""; drawTabs(); } }, HELP_LANG_NAMES[l] || l)));
    area.value = texts[cur] || "";
    area.addEventListener("input", () => { texts[cur] = area.value; ow.mainDirty = true; save.disabled = false; drawTabs(); });
    const text = (from, l) => ((from[l] || "").trim() ? from[l] : ""); // faqat böşliqdan iborat matn - yöq matn (server ham uni öçiradi)
    save.addEventListener("click", async () => {
      const make = () => Object.fromEntries(langs.filter((l) => text(texts, l) !== text(base, l)).map((l) => [l, text(texts, l)]));
      const sent = make(), old = Object.fromEntries(Object.keys(sent).map((l) => [l, base[l] || ""]));
      if (!(await designerSend(me, () => save.isConnected, "PUT", `/api/v1/configurator/help?key=${encodeURIComponent(key)}`, make, (v) => (Object.keys(v).length ? { texts: v, old } : null)))) return;
      Object.assign(base, sent);
      ow.mainDirty = Object.keys(make()).length > 0; save.disabled = !ow.mainDirty;
    });
    drawTabs();
    box.replaceChildren(el("p", { class: "muted small" }, t("cfg.help_hint")), tabs, area,
      el("p", { class: "muted small" }, t("cfg.file") + ": help/" + (key === "index" ? "index" : key) + ".<lang>.md"),
      el("div", { class: "ow-actions" }, save));
  })();
  return box;
}

function owHelp(pane) {
  pane.replaceChildren(helpEditor(HELP_GROUP[ow.kind] + "/" + ow.name));
}

// --- Командный интерфейс (podsistema, 2026-12-07) --------------------------
// Bo'lim tarkibi jadvali: obyekt, guruhi, "Создать" (faqat hujjat; hide_create), "Важное" (important), tartib.
// Saqlash - PUT /configurator/object/subsystem/{nom} {set: {groups, important, hide_create}}.

// CMD_KINDS - podsistema elementi turi (YAML) <-> Konfigurator turi.
const CMD_KINDS = { Catalog: "catalog", Document: "document", Journal: "journal", Register: "register", InformationRegister: "information_register",
  Report: "report", Dashboard: "dashboard", Processor: "processor", Task: "task", ChartOfAccounts: "chart_of_accounts",
  AccountingRegister: "accounting_register", CalculationRegister: "calculation_register", ChartOfAccountsMapping: "chart_of_accounts_mapping" };

async function owCmdUI(pane) {
  pane.replaceChildren(el("p", { class: "muted" }, t("cfg.loading")));
  const name = ow.name;
  try { if (!await owLoadProps(pane)) return; } catch (err) { pane.replaceChildren(el("p", { class: "err" }, err.message)); return; }
  const groups = JSON.parse(JSON.stringify(ow.edit.groups || [])).map((g) => ({ name: g.name, synonyms: g.synonyms || undefined, items: [...(g.items || [])] }));
  const important = new Set(ow.edit.important || []);
  const hideCreate = new Set(ow.edit.hide_create || []);
  const save = el("button", { type: "button", class: "ow-save", disabled: "disabled" }, t("cfg.save"));
  const dirty = () => owDirty(save);
  const groupLabel = (g) => (g.synonyms && (g.synonyms[i18n.lang] || g.synonyms.en || g.synonyms.ru)) || g.name;
  const itemLabel = (it) => {
    const [yk, n] = it.split(".");
    const ck = CMD_KINDS[yk];
    const syn = ck ? synText(metaObj(ck, n)) : "";
    return el("span", { class: "cmd-obj" }, ck ? icon(ck) : null, el("span", null, n), syn ? el("span", { class: "muted" }, " · " + syn) : null);
  };
  const table = el("div");
  const draw = () => {
    const rows = [];
    groups.forEach((g, gi) => {
      g.items.forEach((it, ii) => {
        const isDoc = it.startsWith("Document.");
        const docName = it.slice("Document.".length);
        const sel = el("select", { onchange: (ev) => {
          const to = groups[Number(ev.target.value)];
          g.items.splice(ii, 1);
          to.items.push(it);
          dirty(); draw();
        } }, groups.map((x, xi) => el("option", { value: String(xi), selected: xi === gi }, groupLabel(x))));
        const cr = isDoc ? el("input", { type: "checkbox", checked: !hideCreate.has(docName), onchange: (ev) => {
          if (ev.target.checked) hideCreate.delete(docName); else hideCreate.add(docName);
          dirty();
        } }) : el("span", { class: "muted" }, "-");
        const im = el("input", { type: "checkbox", checked: important.has(it), onchange: (ev) => {
          if (ev.target.checked) important.add(it); else important.delete(it);
          dirty();
        } });
        const mv = (d) => el("button", { type: "button", class: "ow-del", disabled: (d < 0 ? ii === 0 : ii === g.items.length - 1) || undefined, onclick: () => {
          const j = ii + d;
          [g.items[ii], g.items[j]] = [g.items[j], g.items[ii]];
          dirty(); draw();
        } }, d < 0 ? "↑" : "↓");
        const rm = el("button", { type: "button", class: "ow-del", title: t("cfg.cmd_remove"), onclick: () => {
          g.items.splice(ii, 1);
          important.delete(it);
          if (isDoc && !groups.some((x) => x.items.includes(it))) hideCreate.delete(docName);
          dirty(); draw();
        } }, "✕");
        rows.push(el("tr", null, el("td", null, itemLabel(it)), el("td", null, sel), el("td", { class: "c" }, cr), el("td", { class: "c" }, im),
          el("td", { class: "c" }, mv(-1), mv(1)), el("td", { class: "c" }, rm)));
      });
    });
    table.replaceChildren(rows.length ? el("table", { class: "ow-grid cmd-table" },
      el("thead", null, el("tr", null, [t("cfg.cmd_object"), t("cfg.cmd_group"), t("cfg.cmd_create"), t("cfg.cmd_important"), t("cfg.cmd_order"), ""].map((c) => el("th", null, c)))),
      el("tbody", null, rows)) : el("p", { class: "muted" }, t("cfg.cmd_empty")));
  };
  // Qo'shish: sxemadagi, bo'limda hali yo'q obyektlar.
  const used = () => new Set(groups.flatMap((g) => g.items));
  const addSel = el("select");
  const fillAdd = () => {
    const u = used();
    const byKind = groupsByKind();
    addSel.replaceChildren(el("option", { value: "" }, t("cfg.cmd_add")), ...Object.entries(CMD_KINDS).flatMap(([yk, ck]) => {
      const items = ((byKind[ck] || {}).items || []).filter((x) => !u.has(yk + "." + x.name));
      return items.length ? [el("optgroup", { label: kindLabel(ck) }, items.map((x) => el("option", { value: yk + "." + x.name }, x.name + (synText(metaObj(ck, x.name)) ? " · " + synText(metaObj(ck, x.name)) : ""))))] : [];
    }));
  };
  addSel.addEventListener("change", () => {
    if (!addSel.value) return;
    if (!groups.length) groups.push({ name: "main", items: [] });
    groups[0].items.push(addSel.value);
    dirty(); draw(); fillAdd();
  });
  const addGroup = el("button", { type: "button", onclick: () => {
    const n = (prompt(t("cfg.cmd_group_name")) || "").trim();
    if (!n) return;
    if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(n) || groups.some((g) => g.name === n)) { alert(t("cfg.cmd_group_bad")); return; }
    groups.push({ name: n, items: [] });
    dirty(); draw();
  } }, t("cfg.cmd_add_group"));
  owSaveClick(save, () => {
    return {
      groups: groups.map((g) => (g.synonyms ? { name: g.name, synonyms: g.synonyms, items: g.items } : { name: g.name, items: g.items })),
      important: [...important].filter((it) => groups.some((g) => g.items.includes(it))),
      hide_create: [...hideCreate].filter((n) => groups.some((g) => g.items.includes("Document." + n))).map((n) => "Document." + n),
    };
  });
  draw(); fillAdd();
  pane.replaceChildren(el("p", { class: "muted small" }, t("cfg.cmd_hint")), table,
    el("div", { class: "ow-actions cmd-add" }, addSel, addGroup), el("div", { class: "ow-actions" }, save));
}

// --- Общие: menyu uslubi va interfeys standartlari (2026-12-07) -------------
const APP_UI_LABELS = {
  nav_style: ["cfg.nav_style", (v) => t("cfg.nav_" + v)],
  theme: ["appearance.scheme", (v) => t("appearance.scheme_" + v)],
  form_actions: ["appearance.form_actions", (v) => t("appearance.fa_" + v)],
  density: ["appearance.density", (v) => t("appearance.density_" + v)],
  form_gap: ["cfg.form_gap", (v) => v + " px"],
};

async function openCommonSettings() {
  if (anyDesignerDirty() && !confirm(t("cfg.confirm_unsaved"))) return;
  resetDesigners();
  dropScripts();
  ow.open = false;
  ow.mainDirty = false;
  $objwin.hidden = true;
  $tabs.hidden = true;
  $editorHost.hidden = true;
  document.querySelectorAll("#workspace > .toolbar").forEach((n) => n.remove());
  $formDesigner.hidden = false;
  $formDesigner.replaceChildren(el("p", { class: "muted pad" }, t("cfg.loading")));
  let res;
  try { res = await api("GET", "/api/v1/configurator/app-ui"); } catch (err) { $formDesigner.replaceChildren(el("p", { class: "err pad" }, err.message)); return; }
  const vals = Object.assign({}, res.values || {}), base = Object.assign({}, vals), me = { name: res.path || "app.yaml" };
  const save = el("button", { type: "button", class: "ow-save", disabled: "disabled" }, t("cfg.save"));
  const rows = Object.entries(APP_UI_LABELS).map(([k, [lk, valLbl]]) => el("div", { class: "ow-row" }, el("label", null, t(lk)),
    el("select", { onchange: (ev) => { vals[k] = ev.target.value; ow.mainDirty = true; save.disabled = false; } },
      el("option", { value: "", selected: !vals[k] }, t("cfg.default_value")),
      ((res.options || {})[k] || []).map((v) => el("option", { value: v, selected: vals[k] === v }, valLbl(v))))));
  save.addEventListener("click", async () => {
    // Faqat özgartirilganlari: qolgani boşqa oynada özgargan bölişi mumkin.
    const make = () => Object.fromEntries(Object.keys(APP_UI_LABELS).filter((k) => (vals[k] || "") !== (base[k] || "")).map((k) => [k, vals[k] || ""]));
    const sent = make(), old = Object.fromEntries(Object.keys(sent).map((k) => [k, base[k] || ""]));
    if (!(await designerSend(me, () => save.isConnected, "PUT", "/api/v1/configurator/app-ui", make, (v) => (Object.keys(v).length ? { ...v, old } : null)))) return;
    Object.assign(base, sent);
    ow.mainDirty = Object.keys(make()).length > 0; save.disabled = !ow.mainDirty;
  });
  $formDesigner.replaceChildren(el("div", { class: "pad" },
    el("div", { class: "fd-head" }, el("h3", null, t("cfg.common_title")),
      el("button", { type: "button", class: "btn", onclick: () => { resetDesigners(); designerClosed(); } }, t("common.close"))),
    el("p", { class: "muted small" }, t("cfg.common_hint")),
    ...rows,
    el("p", { class: "muted small" }, t("cfg.file") + ": " + (res.path || "app.yaml")),
    el("div", { class: "ow-actions" }, save),
    el("h3", null, t("cfg.help_index_title")),
    helpEditor("index")));
}

// --- Основные ---------------------------------------------------------------

async function owMain(pane) {
  const kind = ow.kind, name = ow.name;
  pane.append(el("p", { class: "muted" }, t("cfg.loading")));
  let res;
  try { res = await api("GET", `/api/v1/configurator/object/${enc(kind)}/${enc(name)}`); } catch (err) { pane.replaceChildren(el("p", { class: "err" }, err.message)); return; }
  if (ow.kind !== kind || ow.name !== name || ow.tab !== "main") return;
  const syn = Object.assign({}, res.synonyms || {}), me = { name, syn: res.synonyms || {} };
  const row = (label, ctl) => el("div", { class: "ow-row" }, el("label", null, label), ctl);
  const ro = (v) => el("input", { type: "text", value: v, readonly: "readonly" });
  const parts = [row(t("cfg.ow_name"), ro(name)), row(t("cfg.ow_kind"), ro(kindLabel(kind)))];
  const saveBtn = el("button", { type: "button", class: "ow-save", disabled: "disabled" }, t("cfg.save"));
  if (res.synonyms_supported) {
    parts.push(el("div", { class: "ow-sub" }, t("cfg.ow_synonyms")));
    for (const lang of ["ru", "uz-Cyrl", "uz-Latn", "en"]) {
      parts.push(row(lang, el("input", { type: "text", value: syn[lang] || "", oninput: (ev) => { syn[lang] = ev.target.value; ow.mainDirty = true; saveBtn.disabled = false; } })));
    }
    saveBtn.addEventListener("click", async () => {
      const make = () => Object.fromEntries(Object.entries(syn).filter(([, v]) => v));
      const sent = make();
      if (!(await designerSend(me, () => saveBtn.isConnected, "PUT", `/api/v1/configurator/object/${enc(kind)}/${enc(name)}`, make,
        (v) => ({ synonyms: v, old: { synonyms: me.syn } })))) return;
      me.syn = sent;
      ow.mainDirty = me.dirty; saveBtn.disabled = !me.dirty;
    });
    parts.push(el("div", { class: "ow-actions" }, saveBtn));
  } else {
    parts.push(el("p", { class: "muted" }, t("cfg.ow_no_synonyms")));
  }
  parts.push(row(t("cfg.ow_file"), ro(res.path)));
  const extra = [];
  if (kind === "report") extra.push(el("button", { type: "button", onclick: () => { pane.replaceChildren($formDesigner); openReportDesigner(name); } }, t("cfg.open_report_designer")));
  if (kind === "role") extra.push(el("button", { type: "button", onclick: () => { pane.replaceChildren($formDesigner); openRoleDesigner(name); } }, t("cfg.open_role_designer")));
  if (DEBUG_KINDS.includes(kind)) extra.push(el("button", { type: "button", onclick: () => openDebugger(kind, name, metaObj(kind, name)) }, t("cfg.debug")));
  if (extra.length) parts.push(el("div", { class: "ow-actions" }, extra));
  pane.replaceChildren(...parts);
}

// --- Данные -----------------------------------------------------------------

async function owData(pane) {
  const kind = ow.kind, name = ow.name;
  if (!FIELDS_EDITABLE.includes(kind)) {
    const o = metaObj(kind, name);
    const block = (title, list) => (list && list.length ? el("div", { class: "rd-block" }, el("h3", null, title),
      el("table", { class: "ow-grid" }, list.map((f) => el("tr", null, el("td", { class: "k" }, f.name || f.code), el("td", null, (f.type || f.title || "") + (f.ref_name ? " → " + f.ref_name : "")))))) : null);
    const parts = [];
    if (o) {
      if (kind === "information_register") parts.push(block(t("cfg.n_dimensions"), o.dimensions), block(t("cfg.n_resources"), o.fields));
      else if (kind === "register") parts.push(block(t("cfg.n_dimensions"), o.dimensions), block(t("cfg.n_resources"), o.resources), block(t("cfg.n_attributes"), o.attributes));
      else if (kind === "accounting_register") parts.push(block(t("cfg.n_resources"), o.resources), block(t("cfg.n_attributes"), o.attributes));
      else if (kind === "chart_of_accounts") parts.push(block(t("cfg.n_accounts"), o.accounts));
      else parts.push(block(t("cfg.fields"), o.fields || o.header || o.attributes));
    }
    parts.push(el("p", { class: "muted" }, t("cfg.ow_readonly_data")));
    pane.replaceChildren(...parts.filter(Boolean));
    return;
  }
  if (kind !== "document") {
    pane.replaceChildren($formDesigner);
    openFieldsEditor(kind, name, null, true);
    return;
  }
  // Hujjat: sarlavha rekvizitlari va har bir tabel qismi alohida (1C: Реквизиты / Табличные части).
  let sections = [];
  try { sections = (await api("GET", `/api/v1/configurator/fields/document/${enc(name)}`)).sections || []; } catch (err) { pane.replaceChildren(el("p", { class: "err" }, err.message)); return; }
  if (ow.kind !== kind || ow.name !== name || ow.tab !== "data") return;
  const cur = ow.section;
  const chip = (label, sec) => el("button", { type: "button", class: "ow-chip" + (cur === sec ? " active" : ""), onclick: () => owShowTab("data", sec) }, label);
  const strip = el("div", { class: "ow-strip" }, chip(t("cfg.n_attributes"), null), sections.map((s) => chip(t("cfg.n_tabular_one") + ": " + s, s)),
    el("button", { type: "button", class: "ow-chip", onclick: () => {
      const n = (prompt(t("cfg.ow_prompt_section")) || "").trim();
      if (n) owShowTab("data", n);
    } }, "+ " + t("cfg.ow_new_section")));
  pane.replaceChildren(strip, $formDesigner);
  openFieldsEditor("document", name, cur && !sections.includes(cur) ? { name: cur, isNew: true } : cur, true);
}

// --- Формы ------------------------------------------------------------------

function owForms(pane) {
  if (ow.kind === "journal") { // 0.31: jurnal formasi
    pane.replaceChildren($formDesigner);
    openJournalDesigner(ow.name);
    return;
  }
  owFormsSwitch(pane, "item"); // 0.31: element/hujjat formasi yoki röyxat formasi
}

// --- Права ------------------------------------------------------------------

async function owRights(pane) {
  const kind = ow.kind, name = ow.name, group = RIGHTS_GROUP[kind];
  if (!ow.rights) {
    pane.replaceChildren(el("p", { class: "muted" }, t("cfg.loading")));
    const roleNames = ((groupsByKind().role || {}).items || []).map((x) => x.name);
    const roles = [];
    try {
      for (const rn of roleNames) {
        const res = await api("GET", `/api/v1/configurator/roles/${enc(rn)}`);
        const r = { name: rn, rev: res.rev, groups: res.groups, system: res.system || [], dirty: false };
        r.base = partsBase({ perms: rolePerms(r) });
        roles.push(r);
      }
    } catch (err) { pane.replaceChildren(el("p", { class: "err" }, err.message)); return; }
    if (!pane.isConnected) return;
    ow.rights = { roles, dirty: false };
  }
  renderRights(pane, group, name);
}

function renderRights(pane, group, name) {
  const R = ow.rights;
  if (!R.roles.length) { pane.replaceChildren(el("p", { class: "muted" }, t("cfg.ow_no_roles"))); return; }
  const g0 = R.roles.map((r) => r.groups.find((g) => g.group === group)).find(Boolean);
  if (!g0) { pane.replaceChildren(el("p", { class: "muted" }, t("cfg.ow_no_rights"))); return; }
  const actions = g0.actions;
  const saveBtn = el("button", { type: "button", class: "ow-save", onclick: saveRights }, t("cfg.save"));
  saveBtn.disabled = !R.dirty;
  const head = el("tr", null, el("th", null, t("cfg.ow_rights_role")), actions.map(roleActionHead));
  const body = R.roles.map((r) => {
    const g = r.groups.find((x) => x.group === group);
    return el("tr", null, el("td", { class: "k" }, r.name), actions.map((a) => {
      if (!g) return el("td", null, "");
      const wild = (g.grants["*"] || []).includes(a);
      const by = roleImpliedBy(g, (g.grants[name] || []).concat(g.grants["*"] || []), a);
      const on = wild || !!by || (g.grants[name] || []).includes(a);
      const cb = el("input", { type: "checkbox", title: wild ? t("cfg.ow_rights_wildcard") : by ? t("cfg.role_implied", { action: by, only: "post_only" }) : "" });
      cb.checked = on;
      if (wild || by) cb.disabled = true;
      cb.addEventListener("change", () => {
        const cur = roleSet(g, g.grants[name] || [], a, cb.checked);
        const ordered = g.actions.filter((x) => cur.has(x));
        if (ordered.length) g.grants[name] = ordered; else delete g.grants[name];
        r.dirty = true; R.dirty = true;
        renderRights(pane, group, name);
      });
      return el("td", { class: "c" }, cb);
    }));
  });
  pane.replaceChildren(el("table", { class: "ow-grid rights" }, head, body),
    el("p", { class: "muted" }, t("cfg.ow_rights_hint")), el("div", { class: "ow-actions" }, saveBtn));
}

async function saveRights() {
  const R = ow.rights;
  for (const r of R.roles.filter((x) => x.dirty)) {
    if (!(await partsSend(r, () => ow.rights === R, `/api/v1/configurator/roles/${enc(r.name)}`, () => ({ perms: rolePerms(r) }), roleBody))) return;
  }
  R.dirty = R.roles.some((r) => r.dirty);
  if (ow.tab === "rights") owShowTab("rights");
}

// ---------------------------------------------------------------------------
// Xossalar oynasi, 2-bosqich (2026-12-03): Нумерация, Движения, Макеты, Ввод на основании, Прочее.
// Hammasi bitta endpoint: GET /configurator/object -> props; PUT {set: {kalit: qiymat}} - faqat shu vkladka kalitlari.
// Skriptlar (o'tkazish moduli, to'ldirish, before_write ...) - "Skriptlar" vkladkasida (configurator_scripts.js).
// ---------------------------------------------------------------------------

const PROP_TABS = {
  numbering: ["numbering"],
  movements: ["post_registers", "post_ledgers", "post_info_registers", "post_calc_registers"],
  templates: ["print_forms"],
  based_on: ["based_on"],
  other: ["order_by", "indexes", "closes_period", "incomplete_drafts", "interactive_create", "hierarchical", "background", "timeout"],
};
ow.editors = [];

function disposeOwEditors() {
  for (const e of ow.editors) { try { e.dispose(); } catch (_) { /* yopilgan */ } }
  ow.editors = [];
}

// scriptBox - Tengo matni uchun muharrir (Monaco; yuklanmasa textarea). where() - skriptning sxemadagi joyi: {key, parent, source}
// (kind va name oçiq oynadan) - tekşiruv şu joyda bor nomlar böyiça ötadi.
function scriptBox(value, onChange, height, lang, where) {
  const host = el("div", { class: "ow-script", style: `height:${height || 220}px` });
  loadMonaco().then((monaco) => {
    if (!host.isConnected && !document.body.contains(host)) { /* hali DOM'da emas - baribir yaratamiz */ }
    const ed = monaco.editor.create(host, { value: value || "", language: lang || "tengo", theme: monacoTheme(), automaticLayout: true,
      minimap: { enabled: false }, fontSize: 13, scrollBeyondLastLine: false });
    ed.onDidChangeModelContent(() => onChange(ed.getValue()));
    if (!lang || lang === "tengo") {
      attachScriptCheck(ed, where && (() => ({ kind: ow.kind, name: ow.name, ...where() })));
      const at = where && where();
      if (at) ed.getModel().irmoqContexts = hookContexts(at.key, [at.parent]);
      addScriptActions(ed);
    }
    ow.editors.push(ed);
  }).catch(() => {
    host.replaceChildren(el("textarea", { class: "rd-query", spellcheck: "false", style: "width:100%;height:100%",
      oninput: (ev) => onChange(ev.target.value) }, value || ""));
  });
  return host;
}

// owLoadProps - obyekt xossalarini öqib, tahrir modelini (ow.obj, ow.edit) almaştiradi. Javob kelguniça boşqa obyekt yoki
// vkladka oçilgan bölsa model özgarmaydi va false qaytadi: aks holda boşqa obyektga şu obyektning xossalari yozilardi.
async function owLoadProps(pane) {
  const obj = await api("GET", `/api/v1/configurator/object/${enc(ow.kind)}/${enc(ow.name)}`);
  if (!ow.open || !pane.isConnected) return false;
  ow.obj = obj;
  ow.edit = JSON.parse(JSON.stringify(obj.props || {}));
  return true;
}

function owDirty(btn) { ow.mainDirty = true; if (btn && !btn.dataset.busy) btn.disabled = false; }

// propNorm - böş qiymat va yöq kalit bir xil (server ham şunday qaraydi, propEmpty); interactive_create da esa faqat false maʼnoli (true - standart).
function propNorm(v, key) {
  if (key === "interactive_create") return v === false ? false : null;
  const empty = v === undefined || v === "" || v === false || (v && typeof v === "object" && !Object.keys(v).length);
  return empty ? null : v;
}

// owSaveClick - "Saqlaş": collect() yuboriladigan kalitlarni yiğadi. old - tahrir boşlangan qiymatlar: boşqa joyda özgargan
// kalit ustidan yozilmaydi (409). Javob kutilayotganda qilingan özgariş saqlanmagan bölib qoladi.
function owSaveClick(btn, collect, done) {
  btn.addEventListener("click", async () => {
    if (btn.dataset.busy) return;
    const obj = ow.obj, all = collect(), sent = JSON.stringify(all), diff = propDiff(obj.props, all);
    if (!diff) { btn.disabled = true; ow.mainDirty = false; if (done) done(); return; }
    btn.dataset.busy = "1";
    btn.disabled = true;
    let r = null;
    try { r = await api("PUT", `/api/v1/configurator/object/${enc(obj.kind)}/${enc(obj.name)}`, diff); } catch (err) {
      const msg = err.code === "stale_state" ? t("cfg.obj_conflict", { path: obj.path }) : err.message;
      setStatus(msg, "err"); alert(msg);
    }
    delete btn.dataset.busy;
    if (r) setStatus(noteText(r), "ok");
    if (ow.obj !== obj || !btn.isConnected) return; // boşqa obyekt yoki vkladka oçilgan
    if (r) for (const k of Object.keys(diff.set)) obj.props = { ...obj.props, [k]: (r.props || {})[k] }; // qolgani ekranda eski: keyingi saqlaşda ham eski bilan solişturiladi
    if (!r || JSON.stringify(collect()) !== sent) { btn.disabled = false; return; }
    ow.mainDirty = false;
    if (done) done();
  });
}

function owSaveBar(tab) {
  const btn = el("button", { type: "button", class: "ow-save" }, t("cfg.save"));
  btn.disabled = true;
  owSaveClick(btn, () => {
    const set = {};
    for (const k of PROP_TABS[tab]) if ((ow.obj.prop_keys || []).includes(k)) set[k] = ow.edit[k] === undefined ? null : ow.edit[k];
    return set;
  }, () => owShowTab(tab));
  return btn;
}

// Hujjat/ma'lumotnoma sarlavha maydonlari (runtime metadata).
function owHeaderFields() {
  const o = metaObj(ow.kind, ow.name) || {};
  return (ow.kind === "document" ? o.header : o.fields) || [];
}
function owSections() {
  const o = metaObj(ow.kind, ow.name) || {};
  return o.sections || [];
}

async function owPropTab(pane, tab, render) {
  pane.replaceChildren(el("p", { class: "muted" }, t("cfg.loading")));
  try { if (!await owLoadProps(pane)) return; } catch (err) { pane.replaceChildren(el("p", { class: "err" }, err.message)); return; }
  const save = owSaveBar(tab);
  const body = render(() => owDirty(save));
  pane.replaceChildren(...[].concat(body).filter(Boolean), el("div", { class: "ow-actions" }, save));
}

const owSub = (key) => el("div", { class: "ow-sub" }, t(key));
const owRowEl = (label, ctl) => el("div", { class: "ow-row" }, el("label", null, label), ctl);

// --- Нумерация --------------------------------------------------------------

function owNumbering(pane) {
  owPropTab(pane, "numbering", (dirty) => {
    const n = ow.edit.numbering;
    const on = el("input", { type: "checkbox", checked: !!n });
    on.addEventListener("change", () => { ow.edit.numbering = on.checked ? { prefix: "", length: 6, period: "year", assign: "create" } : null; dirty(); owRefill(); });
    const box = el("div");
    const owRefill = () => {
      const v = ow.edit.numbering;
      if (!v) { box.replaceChildren(el("p", { class: "muted" }, t("cfg.num_off"))); return; }
      const inp = (k, type) => el("input", { type, value: v[k] == null ? "" : String(v[k]), oninput: (ev) => { v[k] = type === "number" ? parseInt(ev.target.value || "0", 10) : ev.target.value; dirty(); } });
      const sel = (k, opts) => {
        const s = el("select", { onchange: (ev) => { v[k] = ev.target.value; dirty(); } }, opts.map(([val, lab]) => el("option", { value: val, selected: (v[k] || opts[0][0]) === val }, t(lab))));
        return s;
      };
      box.replaceChildren(
        owRowEl(t("cfg.num_prefix"), inp("prefix", "text")),
        owRowEl(t("cfg.num_length"), inp("length", "number")),
        owRowEl(t("cfg.num_period"), sel("period", [["year", "cfg.num_p_year"], ["month", "cfg.num_p_month"], ["none", "cfg.num_p_none"]])),
        owRowEl(t("cfg.num_assign"), sel("assign", [["create", "cfg.num_a_create"], ["post", "cfg.num_a_post"]])),
        el("p", { class: "muted" }, t("cfg.num_hint")));
    };
    owRefill();
    return [el("label", { class: "rd-check" }, on, " " + t("cfg.num_on")), box];
  });
}

// owScriptLink - skriptni "Skriptlar" vkladkasida oçadigan tugma.
function owScriptLink(slot) {
  return el("div", { class: "ow-actions" }, el("button", { type: "button", "data-script-link": slot, onclick: () => owShowTab("scripts", slot) }, t("cfg.sc_open")));
}

// --- Движения ---------------------------------------------------------------

function owMovements(pane) {
  owPropTab(pane, "movements", (dirty) => {
    const m = state.meta || {};
    const group = (key, title, list) => {
      const cur = new Set(ow.edit[key] || []);
      if (!list.length && !cur.size) return null;
      const names = [...new Set(list.concat([...cur]))];
      return el("div", { class: "rd-block" }, el("h3", null, t(title)), names.map((n) => {
        const cb = el("input", { type: "checkbox", checked: cur.has(n) });
        cb.addEventListener("change", () => {
          if (cb.checked) cur.add(n); else cur.delete(n);
          ow.edit[key] = names.filter((x) => cur.has(x));
          dirty();
        });
        return el("label", { class: "rd-check" }, cb, " " + n);
      }));
    };
    const parts = [
      group("post_registers", "nav.registers", (m.registers || []).map((x) => x.name)),
      group("post_ledgers", "nav.ledgers", (m.ledgers || []).map((x) => x.name)),
      group("post_info_registers", "cfg.mv_info_recorder", (m.info_registers || []).filter((x) => x.recorder).map((x) => x.name)),
      group("post_calc_registers", "nav.calc_registers", (m.calc_registers || []).map((x) => x.name)),
      owSub("cfg.mv_module"),
      el("p", { class: "muted" }, t("cfg.mv_hint")), owScriptLink(ow.obj.script_file ? "script" : "script_inline"),
    ].filter(Boolean);
    return parts;
  });
}

// --- Bosma şakllar ----------------------------------------------------------
// Yuqorida şakllar qatori, pastda faqat tanlangani (ow.formSel - nomi). Hammasi ow.edit.print_forms da: şakl almaşganda
// saqlanmagan özgariş yöqolmaydi, saqlaş hammasini birga yozadi.

function owTemplates(pane) {
  owPropTab(pane, "templates", (dirty) => {
    const list = ow.edit.print_forms = ow.edit.print_forms || [];
    const box = el("div");
    const fields = owHeaderFields().map((f) => f.name);
    const sections = owSections().map((s) => s.name);
    const strip = el("div", { class: "ow-strip" });
    let sel = Math.max(0, list.findIndex((p) => p.name === ow.formSel));
    const touch = () => { dirty(); preview.changed(); };
    // Keç kelgan javob: boşqa obyekt yoki vkladka oçilgan bölsa u yerdagi tahrirga tegilmaydi.
    const here = (pf) => strip.isConnected && ow.edit.print_forms === list && list.includes(pf);
    const picks = new WeakMap(); // şakl -> oxirgi tanlov (fayl yoki tur) raqami: oldingi faylning keçikkan javobi uni almaştirmaydi
    // Amallar boşlangan tartibda raqamlanadi: blank maket yasaşdan KEYIN almaştirilgan bölsagina maket javobi taşlanadi.
    let step = 0;
    const made = new WeakMap(), swapped = new WeakMap(); // şakl -> oxirgi maket yasaş, blank yoki tur almaşişi raqami
    const pickNow = (pf) => { const n = (picks.get(pf) || 0) + 1; picks.set(pf, n); return () => here(pf) && picks.get(pf) === n; };
    const preview = printPreview(() => list[sel]);
    const drawStrip = () => {
      ow.formSel = list[sel] ? list[sel].name : null;
      strip.replaceChildren(...list.map((p, i) => el("button", { type: "button", class: "ow-chip" + (i === sel ? " active" : ""), "data-pf": p.name, onclick: () => { sel = i; redraw(); } }, p.name || "?")),
        el("button", { type: "button", class: "ow-chip", "data-pf-add": "1", onclick: addForm }, "+ " + t("cfg.tpl_add")));
      preview.changed();
    };
    const addForm = () => {
      const n = (prompt(t("cfg.tpl_prompt")) || "").trim();
      if (!n) return;
      const at = list.findIndex((p) => p.name === n);
      if (at >= 0) { sel = at; redraw(); setStatus(t("cfg.tpl_exists", { name: n }), "err"); return; }
      list.push({ name: n, title: n, fields: fields.slice(0, 3) });
      sel = list.length - 1;
      touch(); redraw();
    };
    // Excel blank (O109): fayl templates/ ga yuklanadi, şakl unga ulanadi; blankdan yangi maketli şakl yasaş mumkin - blank özi qoladi.
    const pickXlsx = (pf) => {
      const input = el("input", { type: "file", accept: ".xlsx", onchange: () => { if (input.files[0]) loadXlsx(pf, input.files[0]); } });
      input.click();
    };
    const loadXlsx = async (pf, file) => {
      const last = pickNow(pf), at = ++step;
      try {
        const path = await uploadAsset(file);
        if (!last()) return;
        swapped.set(pf, at);
        setPfKind(pf, "excel", fields);
        pf.template = path;
        touch(); redraw();
      } catch (e) { setStatus(e.message, "err"); }
    };
    ow.loadXlsx = (file) => loadXlsx(list[sel], file);
    const saveXlsx = async (path) => {
      try {
        const r = await authFetch("/api/v1/configurator/assets?path=" + enc(path));
        if (!r.ok) throw apiError(await r.json().catch(() => null), r.status);
        const url = URL.createObjectURL(await r.blob());
        el("a", { href: url, download: path.split("/").pop() }).click();
        setTimeout(() => URL.revokeObjectURL(url), 10000);
      } catch (e) { setStatus(e.message, "err"); }
    };
    const xlsxToLayout = async (pf) => {
      const at = ++step; // rad etilgan yuklaş blankni almaştirmaydi
      made.set(pf, at);
      const last = () => here(pf) && made.get(pf) === at && !(swapped.get(pf) > at);
      try {
        const d = await api("POST", `/api/v1/configurator/print-layout/${enc(ow.kind)}/${enc(ow.name)}`, { template: pf.template });
        if (!last()) return;
        const base = pf.name.slice(0, 36) + "Layout"; // nom köpi bilan 48 belgi
        let name = base;
        for (let n = 2; list.some((p) => p.name === name); n++) name = base + n;
        const form = { name, title: pf.title || pf.name, layout: d.layout };
        const tr = Object.entries(pf.translations || {}).filter(([, v]) => v && v.title).map(([k, v]) => [k, { title: v.title }]);
        if (tr.length) form.translations = Object.fromEntries(tr);
        list.splice(list.indexOf(pf) + 1, 0, form);
        lostNotes.set(lostKey(form), d.notes || []);
        sel = list.indexOf(form);
        touch(); redraw();
      } catch (e) { setStatus(e.message, "err"); }
    };
    const lostBox = (pf) => {
      const notes = lostNotes.get(lostKey(pf));
      if (!notes) return null;
      const cells = (c) => (c.length > 12 ? c.slice(0, 12).concat("+" + (c.length - 12)) : c).join(", ");
      return el("div", { class: "pf-lost", "data-pf-xlsx": "notes" },
        el("b", null, t(notes.length ? "cfg.lx_title" : "cfg.lx_all")),
        notes.length ? el("ul", null, notes.map((n) => el("li", null, t("cfg.lx_" + n.code) + (n.cells && n.cells.length ? ": " + cells(n.cells) : "")))) : null,
        el("button", { type: "button", class: "ow-del", title: t("cfg.lx_close"), onclick: () => { lostNotes.delete(lostKey(pf)); redraw(); } }, "✕"));
    };
    const pick = (name) => {
      if (name === PF_NEW) { addForm(); return; }
      const at = list.findIndex((p) => p.name === name);
      if (at < 0) { setStatus(t("cfg.tpl_elsewhere", { name }), "err"); return; } // hujjat kengaytmasida eʼlon qilingan yoki öçirilgan
      sel = at; redraw();
    };
    const redraw = () => {
      disposeOwEditors(); // oldingi şaklning Monaco muharrirlari
      drawStrip();
      box.replaceChildren(...list.slice(sel, sel + 1).map((pf) => {
        const txt = (k, ph) => el("input", { type: "text", value: pf[k] || "", placeholder: ph || "", oninput: (ev) => {
          const notes = k === "name" && lostNotes.get(lostKey(pf));
          if (notes) lostNotes.delete(lostKey(pf));
          pf[k] = ev.target.value; if (!pf[k]) delete pf[k];
          if (notes) lostNotes.set(lostKey(pf), notes);
          touch(); if (k === "name") drawStrip();
        } });
        const checks = (key, all) => el("div", { class: "ow-checks" }, all.map((n) => {
          const cb = el("input", { type: "checkbox", checked: (pf[key] || []).includes(n) });
          cb.addEventListener("change", () => {
            const cur = new Set(pf[key] || []);
            if (cb.checked) cur.add(n); else cur.delete(n);
            pf[key] = all.filter((x) => cur.has(x));
            if (!pf[key].length) delete pf[key];
            touch();
          });
          return el("label", { class: "rd-check" }, cb, " " + n);
        }));
        const kind = pfKindOf(pf);
        const kindSel = el("select", { "data-pf-kind": "1", onchange: (ev) => {
          if (ev.target.value === "excel") { ev.target.value = kind; pickXlsx(pf); return; } // fayl tanlangaç almaşadi
          pickNow(pf); swapped.set(pf, ++step); setPfKind(pf, ev.target.value, fields); touch(); redraw();
        } }, ["simple", "layout", "html", "excel"].map((k) => el("option", { value: k, selected: k === kind }, t("cfg.pf_kind_" + k))));
        const head = [
          el("h3", null, (pf.name || "?") + (pf.template ? " · Excel" : ""),
            el("button", { type: "button", class: "ow-del", title: t("cfg.tpl_delete"), onclick: () => { if (confirm(t("cfg.tpl_delete") + ": " + (pf.name || "?") + "?")) { list.splice(sel, 1); sel = Math.max(0, sel - 1); touch(); redraw(); } } }, "✕")),
          owRowEl(t("cfg.ow_name"), txt("name")),
          owRowEl(t("cfg.tpl_title"), txt("title")),
          owRowEl(t("cfg.pf_kind"), kindSel)];
        if (kind === "layout") {
          return el("div", { class: "rd-block" }, head, lostBox(pf), layoutEditor(pf.layout, touch, layoutCtx()));
        }
        if (kind === "html") {
          return el("div", { class: "rd-block" }, head, el("p", { class: "muted" }, t("cfg.pf_html_hint")),
            scriptBox(pf.html, (v) => { pf.html = v; touch(); }, 320, "plaintext")); // HTML tili tarqatmada yöq (monaco/README.md)
        }
        if (kind === "excel") {
          return el("div", { class: "rd-block" }, head,
            owRowEl(t("cfg.pf_kind_excel"), el("code", null, pf.template)),
            el("div", { class: "lay-bar" },
              el("button", { type: "button", "data-pf-xlsx": "layout", title: t("cfg.lx_make_hint"), onclick: () => xlsxToLayout(pf) }, t("cfg.lx_make")),
              el("button", { type: "button", onclick: () => saveXlsx(pf.template) }, t("cfg.lx_download")),
              el("button", { type: "button", onclick: () => pickXlsx(pf) }, t("cfg.lx_replace"))),
            el("p", { class: "muted" }, t(ow.kind === "catalog" ? "cfg.lx_hint_catalog" : "cfg.lx_hint")),
            pf.translations ? el("p", { class: "muted" }, t("cfg.tpl_kept")) : null);
        }
        return el("div", { class: "rd-block" }, ...head,
          owRowEl(t("cfg.tpl_heading"), txt("heading", pfSample().map((n) => `{${n}}`).join(" "))),
          owRowEl(t("cfg.tpl_fields"), checks("fields", fields)),
          sections.length ? owRowEl(t("cfg.n_tabular"), checks("sections", sections)) : null,
          owRowEl(t("cfg.tpl_footer"), el("textarea", { rows: "2", oninput: (ev) => { pf.footer = ev.target.value; if (!pf.footer) delete pf.footer; touch(); } }, pf.footer || "")),
          pf.translations ? el("p", { class: "muted" }, t("cfg.tpl_kept")) : null);
      }));
    };
    const want = ow.formSel;
    redraw();
    ow.pickForm = pick;
    if (want === PF_NEW || (want && !list.some((p) => p.name === want))) setTimeout(() => pick(want)); // oyna çizilgandan keyin
    return [el("p", { class: "muted" }, t("cfg.tpl_hint")), strip, box, preview.root];
  });
}

// printPreview - «Köriş» (O107): tanlangan yozuv bilan, saqlamasdan. Server saqlanmagan şaklni haqiqiy çop etiş kodi bilan
// hisoblaydi, dasturning özi (iframe #/formpreview/print-...) çizadi. "Kim nomidan" - öşa foydalanuvçining huquqlari bilan.
function printPreview(current) {
  const kind = ow.kind, name = ow.name, group = META_GROUP[kind];
  const key = kind + "/" + name;
  const st = ow.preview && ow.preview.key === key ? ow.preview : (ow.preview = { key, open: false, id: "", user: "" });
  const root = el("div", { class: "pf-preview" });
  let frame = null, ready = false, last = null, timer = 0, seq = 0, opened = 0, shown = null;
  const err = el("p", { class: "err" }), body = el("div");
  const url = (format) => `/api/v1/configurator/print-preview/${enc(kind)}/${enc(name)}/${enc(st.id)}?lang=${enc(i18n.lang)}&format=${format}`;
  const payload = () => ({ form: current(), user: st.user });
  const send = () => { if (ready && last && frame && frame.contentWindow) frame.contentWindow.postMessage(Object.assign({ type: "irmoq-print" }, last), location.origin); };
  const onMsg = (e) => {
    if (!root.isConnected) { window.removeEventListener("message", onMsg); return; }
    if (e.origin === location.origin && frame && e.source === frame.contentWindow && e.data && e.data.type === "irmoq-form-ready") { ready = true; send(); }
  };
  // Boşqa şakl, yozuv yoki foydalanuvçi tanlandi: eski natija ekranda qolmaydi (keç kelgan javobi ham taşlanadi).
  const clear = () => { seq++; shown = current(); last = {}; err.textContent = ""; send(); };
  const run = async () => {
    const my = ++seq;
    if (!st.open || !st.id || !current()) return;
    let d;
    try { d = await api("POST", url("view"), payload()); } catch (e) { if (my === seq) { clear(); err.textContent = e.message; } return; } // eski tasvir yangi şaklniki bölib körinmasin
    if (my !== seq) return; // yozib turganda eski javob yangisini bosmasin
    err.textContent = "";
    last = d;
    note.hidden = !d.form.excel;
    frame.hidden = d.form.excel;
    send();
  };
  const file = async (format) => {
    try {
      const r = await authFetch(url(format), { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload()) });
      if (!r.ok) throw apiError(await r.json().catch(() => null), r.status);
      const m = (r.headers.get("Content-Disposition") || "").match(/filename\*=UTF-8''([^;]+)/);
      const a = el("a", { href: URL.createObjectURL(await r.blob()), download: m ? decodeURIComponent(m[1]) : name + "." + format });
      document.body.append(a);
      a.click();
      setTimeout(() => { URL.revokeObjectURL(a.href); a.remove(); }, 1000);
      err.textContent = "";
    } catch (e) { err.textContent = e.message; }
  };
  const note = el("p", { class: "muted", hidden: true }, t("cfg.pv_excel"));
  const pdf = el("button", { type: "button", "data-pv": "pdf", onclick: () => file("pdf") }, t("print.pdf"));
  const xlsx = el("button", { type: "button", "data-pv": "xlsx", onclick: () => file("xlsx") }, t("cfg.pv_xlsx"));
  const buttons = () => { const k = current() ? pfKindOf(current()) : ""; pdf.hidden = k !== "layout"; xlsx.hidden = k !== "excel"; };
  const open = async () => {
    const my = ++opened;
    body.replaceChildren(el("p", { class: "muted" }, t("cfg.loading")));
    let rows = [], users = [];
    try { rows = await api("GET", `/api/v1/${group}/${enc(name)}?limit=50&order=desc${(metaObj(kind, name) || {}).hierarchical ? "&is_group=false" : ""}`) || []; } catch (e) { if (my === opened) body.replaceChildren(el("p", { class: "err" }, e.message)); return; }
    try { users = (await api("GET", "/api/v1/users") || []).filter((u) => !u.disabled); } catch (_) { /* huquqlar yoqilmagan */ }
    if (my !== opened) return; // panel yopilgan
    if (!rows.length) { body.replaceChildren(el("p", { class: "muted" }, t("cfg.pv_empty"))); return; }
    if (!rows.some((r) => r.id === st.id)) st.id = rows[0].id;
    if (!users.some((u) => u.name === st.user)) st.user = "";
    const label = (r) => [r.number, r.date ? String(r.date).slice(0, 10) : "", r.title || r.name || r.description].filter(Boolean).join(" · ") || r.id;
    const rec = el("select", { "data-pv": "id", onchange: (ev) => { st.id = ev.target.value; clear(); run(); } }, rows.map((r) => el("option", { value: r.id, selected: r.id === st.id }, label(r))));
    const who = users.length ? el("label", { title: t("cfg.pv_user_hint") }, t("cfg.pv_user") + " ", el("select", { "data-pv": "user", onchange: (ev) => { st.user = ev.target.value; clear(); run(); } },
      el("option", { value: "" }, ""), users.map((u) => el("option", { value: u.name, selected: u.name === st.user }, u.name)))) : null;
    ready = false;
    last = null;
    shown = current();
    frame = el("iframe", { class: "pf-frame", src: `/#/formpreview/print-${enc(kind)}/${enc(name)}`, title: t("cfg.pv_title") });
    window.addEventListener("message", onMsg);
    body.replaceChildren(...[el("div", { class: "lay-bar" }, el("label", null, t("cfg.pv_record") + " ", rec), who, pdf, xlsx), err, note, frame].filter(Boolean));
    buttons();
    run();
  };
  const toggle = el("button", { type: "button", "data-pv": "toggle", onclick: () => { st.open = !st.open; draw(); } });
  const draw = () => {
    toggle.textContent = (st.open ? "▾ " : "▸ ") + t("cfg.pv_title");
    if (st.open) open(); else { seq++; opened++; frame = null; body.replaceChildren(); }
  };
  root.append(el("div", { class: "ow-actions" }, toggle), body);
  draw();
  return { root, changed: () => { buttons(); root.hidden = !current(); clearTimeout(timer); if (frame && shown !== current()) clear(); else seq++; if (st.open) timer = setTimeout(run, 400); } };
}

// uploadAsset - bosma şakl fayli (rasm, Excel blank) sxema papkasiga; javob - yozilgan yöl.
async function uploadAsset(file) {
  const r = await authFetch("/api/v1/configurator/assets?path=" + enc("templates/" + file.name), { method: "POST", headers: { "Content-Type": "application/octet-stream" }, body: file });
  const d = await r.json().catch(() => null);
  if (!r.ok) throw apiError(d, r.status);
  return d.path;
}

// --- Maket muharriri (2026-12-07, B76) --------------------------------------
// print_forms[].layout - sahifa, ustunlar (mm), nomli sohalar (qatorlar, kataklar). Model - YAML'dagi shakl
// (props JSON); bo'sh/standart qiymatlar olib tashlanadi. To'r - ko'rinish ham (qalin, tekislash, chegara, fon).

const LAYOUT_SIZES = { A3: [297, 420], A4: [210, 297], A5: [148, 210], A6: [105, 148], LETTER: [216, 279] };

function pfKindOf(pf) {
  if (pf.template) return "excel";
  if (pf.layout) return "layout";
  if (typeof pf.html === "string") return "html";
  return "simple";
}

// lostNotes - blankdan yasalgan maketga köçmagan narsalar röyxati (şakl -> notes), foydalanuvçi yopgunça turadi.
// Kaliti - nomi: saqlangandan keyin ow.edit qaytadan öqiladi, şakl obyekti almaşadi.
const lostNotes = new Map();
const lostKey = (pf) => [ow.kind, ow.name, pf.name].join("/");

// pfSample - yangi maket va HTML uçun namuna maydonlar: hujjatda raqam va sana, boşqasida nomi yoki birinçi maydon.
function pfSample() {
  const all = layoutCtx().header, main = ["number", "date"].filter((n) => all.includes(n));
  return main.length ? main : [all.includes("title") ? "title" : all[0]].filter(Boolean);
}

function setPfKind(pf, kind, fields) {
  delete pf.layout; delete pf.html; delete pf.template;
  if (kind === "layout") {
    for (const k of ["heading", "fields", "sections", "footer"]) delete pf[k];
    pf.layout = { page: { size: "A4" }, columns: [100, 45, 45], areas: [
      { name: "header", rows: [{ cells: [{ text: pfSample().map((n) => `{${n}}`).join(" ") || "...", span: 3, bold: true, size: 12 }] }] }] };
  } else if (kind === "html") {
    for (const k of ["heading", "fields", "sections", "footer"]) delete pf[k];
    pf.html = "<h1>{{.Title}}</h1>\n" + pfSample().map((n) => `<p>{{.Header.${n}}}</p>\n`).join("");
  } else if (kind === "excel") {
    for (const k of ["heading", "fields", "sections", "footer", "totals"]) delete pf[k];
  } else if (!pf.fields) {
    pf.fields = fields.slice(0, 3);
  }
}

function layoutCtx() {
  const o = metaObj(ow.kind, ow.name) || {};
  return {
    header: (ow.kind === "document" ? ["date"] : []).concat(o.numbered ? ["number"] : [], owHeaderFields().map((f) => f.name)),
    sections: Object.fromEntries(owSections().map((s) => [s.name, ["n"].concat((s.fields || []).map((f) => f.name))])),
    sums: owSections().flatMap((s) => (s.fields || []).filter((f) => f.type === "decimal" || f.type === "int64").map((f) => `sum:${s.name}.${f.name}`)),
    images: owHeaderFields().filter((f) => f.format === "image").map((f) => f.name)
      .concat(((state.meta && state.meta.constants) || []).filter((f) => f.format === "image").map((f) => "const." + f.name)).map((n) => `{${n}}`),
  };
}

function layoutPage(l) {
  const p = l.page || {};
  let [w, hgt] = p.width && p.height ? [p.width, p.height] : (LAYOUT_SIZES[String(p.size || "A4").toUpperCase()] || LAYOUT_SIZES.A4);
  if (p.landscape) [w, hgt] = [hgt, w];
  const m = p.margins || [];
  const margins = m.length === 0 ? [10, 10, 10, 10] : m.length === 1 ? [m[0], m[0], m[0], m[0]] : [0, 1, 2, 3].map((i) => +m[i] || 0);
  return { w, h: hgt, margins };
}

// opt - qiymat bo'sh/standart bo'lsa kalitni olib tashlaydi.
function opt(obj, k, v, def) {
  if (v === undefined || v === null || v === "" || v === false || v === def || (typeof v === "number" && isNaN(v))) delete obj[k];
  else obj[k] = v;
}

// layPlace - soha qatorlaridagi kataklarning birinçi ustuni va qator oxiridagi böş ustunlar: HTML jadvaldagi rowspan qoidasi
// (serverda metadata.PlaceCells).
function layPlace(rows, n) {
  const busy = new Array(n).fill(0); // manfiy - şu qatorda, musbat - yuqoridagi rowspan
  const next = () => { let i = 0; busy.forEach((b, k) => { if (b < 0) i = k + 1; }); while (i < n && busy[i]) i++; return i; };
  return rows.map((r) => {
    const at = (r.cells || []).map((c) => {
      const i = next();
      for (let k = i; k < Math.min(i + (c.span || 1), n); k++) busy[k] = -(c.rowspan || 1);
      return i;
    });
    const from = next();
    let free = 0;
    while (from + free < n && !busy[from + free]) free++;
    busy.forEach((b, k) => { busy[k] = b < 0 ? -b - 1 : Math.max(b - 1, 0); });
    return { at, free };
  });
}

// layTrim - ustunlar kamayganda sohani moslaydi: çegaradan taşqaridagi kataklar olinadi, kesilgani qisqaradi.
function layTrim(a, was, n) {
  const place = layPlace(a.rows || [], was);
  (a.rows || []).forEach((r, j) => {
    r.cells = (r.cells || []).filter((c, k) => place[j].at[k] < n);
    r.cells.forEach((c, k) => opt(c, "span", Math.min(c.span || 1, n - place[j].at[k]), 1));
  });
}

// layCross - ri qatoridan oldin boşlanib uni ham egallagan kataklar.
function layCross(a, ri) {
  return a.rows.slice(0, ri).flatMap((r, j) => (r.cells || []).filter((c) => j + (c.rowspan || 1) > ri));
}

function layInsertRow(a, ri, n) {
  for (const c of layCross(a, ri)) c.rowspan = (c.rowspan || 1) + 1;
  a.rows.splice(ri, 0, { cells: [] });
  if (layPlace(a.rows, n)[ri].free) a.rows[ri].cells.push({ text: "" });
}

function layDeleteRow(a, ri, n) {
  const place = layPlace(a.rows, n);
  for (const c of layCross(a, ri)) opt(c, "rowspan", c.rowspan - 1, 1);
  // Şu qatorda boşlanib pastga davom etgan katak keyingi qatorga ötadi.
  const down = (a.rows[ri].cells || []).map((c, k) => [place[ri].at[k], c]).filter(([, c]) => (c.rowspan || 1) > 1);
  if (down.length) {
    down.forEach(([, c]) => opt(c, "rowspan", c.rowspan - 1, 1));
    const next = a.rows[ri + 1];
    next.cells = (next.cells || []).map((c, k) => [place[ri + 1].at[k], c]).concat(down).sort((x, y) => x[0] - y[0]).map(([, c]) => c);
  }
  a.rows.splice(ri, 1);
}

function layoutEditor(l, dirty, ctx) {
  const root = el("div", { class: "lay-ed" });
  let sel = null; // {a, r, c}
  l.areas = l.areas || [];
  l.columns = l.columns || [100];
  const num = (v, ph, oninput, attrs) => el("input", Object.assign({ type: "number", step: "any", value: v === undefined ? "" : v, placeholder: ph || "", class: "lay-num", oninput }, attrs || {}));

  function pageBar() {
    const p = l.page = l.page || {};
    const custom = !!(p.width || p.height);
    const sizeSel = el("select", { onchange: (ev) => {
      const v = ev.target.value;
      if (v === "custom") { const pg = layoutPage(l); delete p.size; p.width = pg.w; p.height = pg.h; delete p.landscape; }
      else { delete p.width; delete p.height; opt(p, "size", v, "A4"); }
      dirty(); redraw();
    } }, Object.keys(LAYOUT_SIZES).concat(["custom"]).map((s) => el("option", { value: s, selected: custom ? s === "custom" : s === String(p.size || "A4").toUpperCase() }, s === "custom" ? t("cfg.lay_custom") : s)));
    const pg = layoutPage(l);
    const marg = pg.margins.map((m, i) => num(m, "", (ev) => {
      const ms = layoutPage(l).margins; ms[i] = +ev.target.value || 0;
      if (ms.every((x) => x === 10)) delete p.margins; else p.margins = ms;
      dirty(); info.replaceChildren(widthInfo());
    }, { title: t("cfg.lay_margins_order").split(",")[i] || "" }));
    const info = el("span", { class: "lay-info" }, widthInfo());
    return el("div", { class: "lay-bar" },
      el("label", null, t("cfg.lay_page") + " ", sizeSel),
      custom ? el("label", null, "W ", num(p.width, "mm", (ev) => { p.width = +ev.target.value || 0; dirty(); info.replaceChildren(widthInfo()); }),
        " H ", num(p.height, "mm", (ev) => { p.height = +ev.target.value || 0; dirty(); })) :
        el("label", null, el("input", { type: "checkbox", checked: !!p.landscape, onchange: (ev) => { opt(p, "landscape", ev.target.checked); dirty(); redraw(); } }), " " + t("cfg.lay_landscape")),
      el("label", { title: t("cfg.lay_margins_order") }, t("cfg.lay_margins") + " ", ...marg),
      el("label", null, t("cfg.lay_font") + " ", num(l.font_size, "9", (ev) => { opt(l, "font_size", +ev.target.value, 9); dirty(); })),
      info);
  }

  function widthInfo() {
    const pg = layoutPage(l);
    const avail = pg.w - pg.margins[1] - pg.margins[3];
    const used = l.columns.reduce((s, x) => s + (+x || 0), 0);
    return el("span", { class: used > avail + 0.01 ? "err" : "muted" }, t("cfg.lay_width", { used: +used.toFixed(1), avail: +avail.toFixed(1) }));
  }

  function colsBar() {
    return el("div", { class: "lay-bar" }, el("span", null, t("cfg.lay_columns") + ":"),
      l.columns.map((w, i) => num(w, "mm", (ev) => { l.columns[i] = +ev.target.value || 0; dirty(); redrawGrid(); }, { title: "#" + (i + 1) })),
      el("button", { type: "button", onclick: () => { l.columns.push(20); dirty(); redraw(); } }, "+"),
      el("button", { type: "button", disabled: l.columns.length <= 1, onclick: () => {
        l.columns.pop();
        for (const a of l.areas) layTrim(a, l.columns.length + 1, l.columns.length);
        sel = null; dirty(); redraw();
      } }, "−"));
  }

  const grids = el("div");
  function cellStyle(td, c) {
    td.textContent = c.image ? "🖼 " + c.image : c.text || "";
    td.style.fontWeight = c.bold ? "bold" : "";
    td.style.fontStyle = c.italic ? "italic" : "";
    td.style.fontSize = c.size ? c.size + "pt" : "";
    td.style.textAlign = c.align || "";
    td.style.background = c.fill || "";
    const b = c.border === "all" ? "TRBL" : String(c.border || "").toUpperCase();
    for (const [k, side] of [["T", "Top"], ["R", "Right"], ["B", "Bottom"], ["L", "Left"]]) td.style["border" + side] = b.includes(k) ? "1px solid #000" : "";
  }

  function redrawGrid() {
    const total = l.columns.reduce((s, x) => s + (+x || 0), 0) || 1;
    grids.replaceChildren(...l.areas.map((a, ai) => {
      a.rows = a.rows || [];
      const eachSel = el("select", { onchange: (ev) => { opt(a, "each", ev.target.value); if (a.each) delete a.repeat; repeat.checked = !!a.repeat; repeat.disabled = !!a.each; dirty(); if (sel && sel.a === ai) redrawPanel(); } },
        el("option", { value: "" }, "—"), Object.keys(ctx.sections).map((s) => el("option", { value: s, selected: a.each === s }, s)));
      const place = layPlace(a.rows, l.columns.length);
      const repeat = el("input", { type: "checkbox", "data-lay": "repeat", checked: !!a.repeat, disabled: !!a.each, onchange: (ev) => { opt(a, "repeat", ev.target.checked); dirty(); } });
      const tbl = el("table", { class: "lay-grid" },
        el("colgroup", null, l.columns.map((w) => el("col", { style: `width:${(100 * (+w || 0) / total).toFixed(2)}%` }))),
        a.rows.map((r, ri) => {
          const tr = el("tr", r.height ? { style: `height:${r.height * 3.78}px` } : null);
          (r.cells || []).forEach((c, ci) => {
            const td = el("td", { colspan: c.span || 1, rowspan: c.rowspan || 1, class: sel && sel.a === ai && sel.r === ri && sel.c === ci ? "sel" : "" });
            cellStyle(td, c);
            if (!c.text && !c.image) td.classList.add("empty");
            td.addEventListener("click", () => { sel = { a: ai, r: ri, c: ci }; redrawGrid(); redrawPanel(); });
            tr.append(td);
          });
          const free = place[ri].free;
          if (free > 0) {
            const td = el("td", { colspan: free, class: "free", title: t("cfg.lay_add_cell") }, "+");
            td.addEventListener("click", () => { r.cells = r.cells || []; r.cells.push({ text: "" }); sel = { a: ai, r: ri, c: r.cells.length - 1 }; dirty(); redrawGrid(); redrawPanel(); });
            tr.append(td);
          }
          return tr;
        }));
      return el("div", { class: "lay-area" },
        el("div", { class: "lay-bar" },
          el("b", null, t("cfg.lay_area") + " "),
          el("input", { type: "text", value: a.name || "", class: "lay-name", oninput: (ev) => { a.name = ev.target.value; dirty(); } }),
          el("label", { title: t("cfg.lay_each_hint") }, t("cfg.lay_each") + " ", eachSel),
          el("label", { title: t("cfg.lay_repeat_hint") }, repeat, " " + t("cfg.lay_repeat")),
          el("button", { type: "button", onclick: () => { const c = { text: "" }; opt(c, "span", l.columns.length, 1); a.rows.push({ cells: [c] }); dirty(); redrawGrid(); } }, "+ " + t("cfg.lay_row")),
          el("button", { type: "button", disabled: ai === 0, onclick: () => { l.areas.splice(ai - 1, 0, l.areas.splice(ai, 1)[0]); sel = null; dirty(); redraw(); } }, "↑"),
          el("button", { type: "button", class: "ow-del", title: t("cfg.lay_del_area"), onclick: () => { if (confirm(t("cfg.lay_del_area") + "?")) { l.areas.splice(ai, 1); sel = null; dirty(); redraw(); } } }, "✕")),
        tbl);
    }), el("div", { class: "ow-actions" }, el("button", { type: "button", onclick: () => {
      const n = (prompt(t("cfg.lay_area_prompt")) || "").trim();
      if (!n) return;
      l.areas.push({ name: n, rows: [{ cells: [{ text: "" }] }] });
      dirty(); redraw();
    } }, "+ " + t("cfg.lay_area"))));
  }

  const panel = el("div", { class: "lay-panel" });
  function redrawPanel() {
    const a = sel && l.areas[sel.a];
    const r = a && a.rows[sel.r];
    const c = r && r.cells[sel.c];
    if (!c) { panel.replaceChildren(el("p", { class: "muted" }, t("cfg.lay_select"))); return; }
    const repaint = () => { dirty(); redrawGrid(); };
    const n = l.columns.length, place = layPlace(a.rows, n), col = place[sel.r].at[sel.c], rs = c.rowspan || 1;
    const text = el("textarea", { rows: "2", disabled: !!c.image, oninput: (ev) => { opt(c, "text", ev.target.value); dirty(); redrawGrid(); } }, c.text || "");
    const names = a.each ? (ctx.sections[a.each] || []).concat(ctx.header) : ctx.header.concat(ctx.sums);
    const chips = el("div", { class: "lay-chips", hidden: !!c.image }, names.map((n) => el("button", { type: "button", class: "chip", onclick: () => {
      c.text = (c.text || "") + "{" + n + "}"; text.value = c.text; dirty(); redrawGrid();
    } }, "{" + n + "}")));
    // Kengaytiriş: oxirgi katak böş ustunlarga; soha içida rowspan bölmasa örtadagisi ham (keyingilari surilib).
    const flat = !a.rows.some((x) => (x.cells || []).some((y) => (y.rowspan || 1) > 1));
    const maxSpan = (c.span || 1) + (flat || (rs === 1 && sel.c === r.cells.length - 1) ? place[sel.r].free : 0);
    // Pastga birlaştiriş: tagidagi katak xuddi şu ustunlarda bölsa (yoki u yer böş bölsa) matni qöşilib olinadi.
    const below = a.rows[sel.r + rs];
    // Raqami har safar qayta hisoblanadi (span şu paneldan özgaradi). Rasm jim yöqolmasin: tagidagi rasm faqat böş katakka ötadi.
    const under = () => {
      if (!below) return -1;
      const at = layPlace(a.rows, n);
      const i = at[sel.r + rs].at.findIndex((x, k) => x === at[sel.r].at[sel.c] && (below.cells[k].span || 1) === (c.span || 1));
      const x = below.cells[i];
      return x && (x.rowspan || 1) === 1 && !(x.image && (c.image || c.text)) ? i : -1;
    };
    const mergeDown = () => {
      const i = under();
      if (i < 0) { redrawPanel(); return; }
      const [x] = below.cells.splice(i, 1);
      if (x.image) c.image = x.image;
      if (x.text && !c.image) c.text = [c.text, x.text].filter(Boolean).join("\n");
      c.rowspan = rs + 1;
      repaint(); redrawPanel();
    };
    const down = el("button", { type: "button", "data-lay": "down", disabled: under() < 0, onclick: mergeDown }, t("cfg.lay_merge_down"));
    const splitDown = () => {
      const row = a.rows[sel.r + rs - 1], at = place[sel.r + rs - 1].at;
      const x = { text: "" };
      opt(x, "span", c.span, 1);
      const k = at.findIndex((v) => v > col);
      row.cells = row.cells || [];
      row.cells.splice(k < 0 ? row.cells.length : k, 0, x);
      opt(c, "rowspan", rs - 1, 1);
      repaint(); redrawPanel();
    };
    // Rasm: örinbosar yoki sxema papkasidagi fayl; yuklangan fayl templates/ ga yoziladi.
    const setImage = (v) => { opt(c, "image", v.trim()); if (c.image) delete c.text; dirty(); redrawGrid(); redrawPanel(); };
    const picker = el("input", { type: "file", accept: ".png,.jpg,.jpeg", hidden: true, onchange: async (ev) => {
      const f = ev.target.files[0];
      if (!f) return;
      try { const path = await uploadAsset(f); if (a.rows[sel.r] === r && r.cells.includes(c)) setImage(path); } catch (e) { imgErr.textContent = e.message; }
    } });
    const imgErr = el("span", { class: "err" });
    const list = el("datalist", { id: "lay-images" }, ctx.images.map((v) => el("option", { value: v })));
    const imageBar = el("div", { class: "lay-bar" }, el("label", { title: t("cfg.lay_image_hint") }, t("cfg.lay_image") + " ",
      el("input", { type: "text", "data-lay": "image", list: "lay-images", value: c.image || "", placeholder: ctx.images[0] || "templates/logo.png", onchange: (ev) => setImage(ev.target.value) })), list, picker,
      el("button", { type: "button", onclick: () => picker.click() }, t("cfg.lay_upload")), imgErr);
    const border = String(c.border === "all" ? "TRBL" : (c.border || "")).toUpperCase();
    const bChecks = ["T", "R", "B", "L"].map((k) => el("label", null, el("input", { type: "checkbox", checked: border.includes(k), onchange: (ev) => {
      let b = String(c.border === "all" ? "TRBL" : (c.border || "")).toUpperCase().replace(k, "");
      if (ev.target.checked) b += k;
      b = ["T", "R", "B", "L"].filter((x) => b.includes(x)).join("");
      opt(c, "border", b === "TRBL" ? "all" : b);
      repaint();
    } }), k));
    const fillOn = el("input", { type: "checkbox", checked: !!c.fill, onchange: (ev) => { opt(c, "fill", ev.target.checked ? (fill.value || "#eeeeee") : ""); repaint(); } });
    const fill = el("input", { type: "color", value: c.fill || "#eeeeee", oninput: (ev) => { c.fill = ev.target.value; fillOn.checked = true; repaint(); } });
    panel.replaceChildren(
      el("div", { class: "ow-sub" }, t("cfg.lay_cell") + (a.each ? " · " + t("cfg.lay_each") + " " + a.each : "")),
      text, chips, imageBar,
      el("div", { class: "lay-bar" },
        el("label", null, t("cfg.lay_span") + " ", num(c.span || 1, "", (ev) => { const v = Math.max(1, Math.min(maxSpan, Math.round(+ev.target.value || 1))); opt(c, "span", v, 1); down.disabled = under() < 0; repaint(); }, { min: 1, max: maxSpan })),
        el("label", null, el("input", { type: "checkbox", checked: !!c.bold, onchange: (ev) => { opt(c, "bold", ev.target.checked); repaint(); } }), " B"),
        el("label", null, el("input", { type: "checkbox", checked: !!c.italic, onchange: (ev) => { opt(c, "italic", ev.target.checked); repaint(); } }), " I"),
        el("label", null, t("cfg.lay_size") + " ", num(c.size, "", (ev) => { opt(c, "size", +ev.target.value); repaint(); })),
        el("select", { onchange: (ev) => { opt(c, "align", ev.target.value); repaint(); } },
          ["", "left", "center", "right"].map((v) => el("option", { value: v, selected: (c.align || "") === v }, v ? t("cfg.lay_align_" + v) : "—")))),
      el("div", { class: "lay-bar" }, el("span", null, t("cfg.lay_border") + ":"), bChecks,
        el("label", null, fillOn, " " + t("cfg.lay_fill") + " "), fill),
      el("div", { class: "lay-bar" },
        el("button", { type: "button", disabled: sel.c >= r.cells.length - 1 || place[sel.r].at[sel.c + 1] !== col + (c.span || 1) || (r.cells[sel.c + 1].rowspan || 1) !== rs, onclick: () => {
          const next = r.cells[sel.c + 1];
          opt(c, "span", (c.span || 1) + (next.span || 1), 1);
          if (next.text && !c.image) c.text = ((c.text || "") + " " + next.text).trim();
          r.cells.splice(sel.c + 1, 1); dirty(); redrawGrid(); redrawPanel();
        } }, t("cfg.lay_merge")),
        el("button", { type: "button", disabled: (c.span || 1) < 2, onclick: () => {
          const x = { text: "" };
          opt(x, "rowspan", c.rowspan, 1);
          opt(c, "span", (c.span || 1) - 1, 1); r.cells.splice(sel.c + 1, 0, x); dirty(); redrawGrid(); redrawPanel();
        } }, t("cfg.lay_split")),
        down,
        el("button", { type: "button", "data-lay": "up", disabled: rs < 2, onclick: splitDown }, t("cfg.lay_split_down")),
        el("button", { type: "button", onclick: () => { r.cells.splice(sel.c, 1); sel = null; dirty(); redrawGrid(); redrawPanel(); } }, t("cfg.lay_del_cell"))),
      el("div", { class: "lay-bar" },
        el("span", null, t("cfg.lay_row") + ":"),
        el("label", null, t("cfg.lay_height") + " ", num(r.height, "auto", (ev) => { opt(r, "height", +ev.target.value); repaint(); })),
        el("button", { type: "button", onclick: () => { layInsertRow(a, sel.r, n); sel = { a: sel.a, r: sel.r, c: 0 }; dirty(); redrawGrid(); redrawPanel(); } }, t("cfg.lay_row_above")),
        el("button", { type: "button", onclick: () => { layInsertRow(a, sel.r + 1, n); sel = { a: sel.a, r: sel.r + 1, c: 0 }; dirty(); redrawGrid(); redrawPanel(); } }, t("cfg.lay_row_below")),
        el("button", { type: "button", onclick: () => { layDeleteRow(a, sel.r, n); sel = null; dirty(); redrawGrid(); redrawPanel(); } }, t("cfg.lay_del_row"))));
  }

  let scriptHost = null; // Monaco bir marta yaratiladi (qayta chizishda kursor yo'qolmasin)
  function scriptPart() {
    const on = typeof l.script === "string";
    if (on && !scriptHost) scriptHost = scriptBox(l.script, (v) => { l.script = v; dirty(); }, 220, null, () => ({ parent: "layout", key: "script" }));
    if (!on) scriptHost = null;
    const cb = el("input", { type: "checkbox", checked: on, onchange: (ev) => {
      if (ev.target.checked) l.script = "// sheet.put(layout.area(\"header\", {}))\nfor a in [\"header\"] {\n  sheet.put(layout.area(a))\n}\n";
      else delete l.script;
      dirty(); redraw();
    } });
    return el("div", { class: "lay-script" }, el("label", null, cb, " " + t("cfg.lay_script")),
      el("p", { class: "muted" }, t(on ? "cfg.lay_script_hint" : "cfg.lay_decl_hint")),
      scriptHost);
  }

  function redraw() {
    redrawGrid(); redrawPanel();
    root.replaceChildren(pageBar(), colsBar(), el("div", { class: "lay-main" }, grids, panel), scriptPart());
  }
  redraw();
  return root;
}

// --- Ввод на основании ------------------------------------------------------

function owBasedOn(pane) {
  owPropTab(pane, "based_on", (dirty) => {
    const list = ow.edit.based_on = ow.edit.based_on || [];
    const docs = ((state.meta && state.meta.documents) || []).map((d) => d.name);
    const box = el("div");
    const saved = new Map(list.map((b, i) => [b, i])); // yangi asos avval saqlanadi, keyin skripti oçiladi
    const redraw = () => {
      box.replaceChildren(...list.map((b, i) => el("div", { class: "rd-block" },
        el("h3", null, t("cfg.bo_from") + ": ",
          el("select", { onchange: (ev) => { b.source = ev.target.value; dirty(); } }, [...new Set(docs.concat(b.source ? [b.source] : []))].map((d) => el("option", { value: d, selected: d === b.source }, d))),
          el("button", { type: "button", class: "ow-del", title: t("cfg.bo_delete"), onclick: () => { list.splice(i, 1); dirty(); redraw(); } }, "✕")),
        saved.has(b) ? owScriptLink(`based_on/${saved.get(b)}/${b.script ? "script" : "script_inline"}`) : null)),
      el("div", { class: "ow-actions" }, el("button", { type: "button", onclick: () => {
        list.push({ source: docs.find((d) => d !== ow.name) || docs[0] || "", script_inline: "// fill.header.set({...})\n" });
        dirty(); redraw();
      } }, "+ " + t("cfg.bo_add"))));
    };
    redraw();
    return [el("p", { class: "muted" }, t("cfg.bo_hint")), box];
  });
}

// --- Прочее -----------------------------------------------------------------

function owOther(pane) {
  owPropTab(pane, "other", (dirty) => {
    if (ow.kind === "processor") {
      // Fon ishlovi (2026-12-07): uzoq hisoblash HTTP so'rovini kutmaydi, progress va bekor qilish bilan.
      const bg = el("input", { type: "checkbox", checked: !!ow.edit.background });
      const to = el("input", { type: "text", placeholder: "1h", value: ow.edit.timeout || "", disabled: !ow.edit.background, style: "width:8em" });
      bg.addEventListener("change", () => { ow.edit.background = bg.checked; to.disabled = !bg.checked; if (!bg.checked) { ow.edit.timeout = ""; to.value = ""; } dirty(); });
      to.addEventListener("input", () => { ow.edit.timeout = to.value.trim(); dirty(); });
      return [el("label", { class: "rd-check" }, bg, " " + t("cfg.ot_background")),
        el("div", { class: "rd-row" }, el("span", null, t("cfg.ot_timeout")), to),
        el("p", { class: "muted" }, t("cfg.ot_background_hint"))];
    }
    const isDoc = ow.kind === "document";
    // Saralash mumkin bo'lgan turlar (havola va ПВХ - yo'q; qarang metadata/listorder.go orderableType).
    const ORDERABLE = ["string", "int", "decimal", "bool", "timestamp", "enum"];
    const fieldNames = owHeaderFields().filter((f) => ORDERABLE.includes(f.type)).map((f) => f.name).concat(isDoc ? ["created_at", "number", "posted"] : ["created_at"]);
    const parts = [];
    if (ow.kind === "catalog") {
      const h = el("input", { type: "checkbox", checked: !!ow.edit.hierarchical });
      h.addEventListener("change", () => { ow.edit.hierarchical = h.checked; dirty(); });
      parts.push(el("label", { class: "rd-check" }, h, " " + t("cfg.ot_hierarchical")));
    }
    if (isDoc) {
      const c = el("input", { type: "checkbox", checked: !!ow.edit.closes_period });
      c.addEventListener("change", () => { ow.edit.closes_period = c.checked; dirty(); });
      parts.push(el("label", { class: "rd-check" }, c, " " + t("cfg.ot_closes_period")));
      const dr = el("input", { type: "checkbox", checked: !!ow.edit.incomplete_drafts });
      dr.addEventListener("change", () => { ow.edit.incomplete_drafts = dr.checked; dirty(); });
      parts.push(el("label", { class: "rd-check" }, dr, " " + t("cfg.ot_incomplete_drafts")));
      // interactive_create: false (2026-12-17) - qölda yaratiş faqat `create` huquqi bilan.
      const ic = el("input", { type: "checkbox", checked: ow.edit.interactive_create === false });
      ic.addEventListener("change", () => { ow.edit.interactive_create = !ic.checked; dirty(); });
      parts.push(el("label", { class: "rd-check" }, ic, " " + t("cfg.ot_create_from_base")));
    }
    // order_by: ["maydon", "maydon desc"]
    const orderBox = el("div");
    const orderList = (Array.isArray(ow.edit.order_by) ? ow.edit.order_by : ow.edit.order_by ? [ow.edit.order_by] : []).map((s) => {
      const [f, d] = String(s).trim().split(/\s+/);
      return { f, desc: (d || "").toLowerCase() === "desc" };
    });
    const syncOrder = () => { ow.edit.order_by = orderList.filter((x) => x.f).map((x) => x.f + (x.desc ? " desc" : "")); dirty(); };
    const drawOrder = () => orderBox.replaceChildren(...orderList.map((o, i) => el("div", { class: "rd-row" },
      el("select", { onchange: (ev) => { o.f = ev.target.value; syncOrder(); } }, [...new Set(fieldNames.concat(o.f ? [o.f] : []))].map((n) => el("option", { value: n, selected: n === o.f }, n))),
      el("label", { class: "rd-check" }, (() => { const cb = el("input", { type: "checkbox", checked: o.desc }); cb.addEventListener("change", () => { o.desc = cb.checked; syncOrder(); }); return cb; })(), " " + t("cfg.ot_desc")),
      el("button", { type: "button", onclick: () => { orderList.splice(i, 1); syncOrder(); drawOrder(); } }, "✕"))),
    el("button", { type: "button", onclick: () => { orderList.push({ f: fieldNames[0], desc: false }); syncOrder(); drawOrder(); } }, "+ " + t("cfg.ot_add")));
    drawOrder();
    parts.push(el("div", { class: "rd-block" }, el("h3", null, t("cfg.ot_order")), orderBox));
    // indexes: [{fields: [...], unique}]
    const idx = ow.edit.indexes = Array.isArray(ow.edit.indexes) ? ow.edit.indexes : [];
    const idxBox = el("div");
    const drawIdx = () => idxBox.replaceChildren(...idx.map((ix, i) => el("div", { class: "rd-row" },
      el("input", { type: "text", value: (ix.fields || []).join(", "), placeholder: "sku, title", oninput: (ev) => { ix.fields = ev.target.value.split(",").map((x) => x.trim()).filter(Boolean); dirty(); } }),
      el("label", { class: "rd-check" }, (() => { const cb = el("input", { type: "checkbox", checked: !!ix.unique }); cb.addEventListener("change", () => { if (cb.checked) ix.unique = true; else delete ix.unique; dirty(); }); return cb; })(), " " + t("cfg.ot_unique")),
      el("button", { type: "button", onclick: () => { idx.splice(i, 1); dirty(); drawIdx(); } }, "✕"))),
    el("button", { type: "button", onclick: () => { idx.push({ fields: [] }); dirty(); drawIdx(); } }, "+ " + t("cfg.ot_add")));
    drawIdx();
    parts.push(el("div", { class: "rd-block" }, el("h3", null, t("cfg.ot_indexes")), idxBox));
    return parts;
  });
}

// ---------------------------------------------------------------------------
// Forma muharriri 2 (0.31, metadata/formlayout.go): 1C Konfiguratoridagi kabi - çapda elementlar daraxti, ortada jonli
// forma (dasturning öz çizuvçisi, iframe #/formpreview), öngda tanlangan element xossalari. Saqlaş - form.layout
// (PUT .../form {layout}); eski groups/sections daraxtga aylantirib oçiladi.
// ---------------------------------------------------------------------------

let ft = null; // {kind, name, fields, sections, layout, html, sel (path), dirty, frame}
let ftDrag = null; // {path} yoki {add: {kind, name}}

const FT_CONTAINERS = new Set(["group", "pages", "page"]);

function ftGet(path, items = ft.layout) {
  const idx = path.split("/").map(Number);
  let arr = items, node = null;
  for (const i of idx) {
    node = arr[i];
    if (!node) return null;
    arr = node.items || [];
  }
  return node;
}

function ftParent(path) {
  const idx = path.split("/").map(Number);
  const last = idx.pop();
  const arr = idx.length ? (ftGet(idx.join("/")).items ||= []) : ft.layout;
  return { arr, index: last, parentPath: idx.join("/") };
}

function ftUsed() {
  const f = new Set(), s = new Set(), names = new Set();
  const walk = (items) => items.forEach((it) => {
    if (it.kind === "field") f.add(it.name);
    if (it.kind === "section") s.add(it.name);
    if (FT_CONTAINERS.has(it.kind)) names.add(it.name.toLowerCase());
    walk(it.items || []);
  });
  walk(ft.layout);
  return { f, s, names };
}

function ftNewName(prefix) {
  const { names } = ftUsed();
  let i = 1;
  while (names.has((prefix + i).toLowerCase())) i++;
  return prefix + i;
}

// ftFromOld — eski form.groups/sections (yoki forma yo'q) -> daraxt.
function ftFromOld(obj) {
  const form = obj.form || {};
  if ((form.layout || []).length) return JSON.parse(JSON.stringify(form.layout));
  const out = [];
  const groups = form.groups || [];
  const gItem = (g, i) => ({ kind: "group", name: "group" + (i + 1), title: g.title || "", cols: g.columns || 1, hide_title: !g.title,
    items: g.fields.map((n) => ({ kind: "field", name: n })) });
  if (!groups.length) {
    out.push({ kind: "group", name: "main", hide_title: true, items: (obj.fields || []).map((f) => ({ kind: "field", name: f.name })) });
  } else if (groups.some((g) => g.page)) {
    // Vkladkalar soni va tartibi eski formadagidek (app.js, formPages): sahifasiz guruhlar - bitta birinçi vkladka.
    const names = [...new Set(groups.map((g) => g.page || ""))].sort((a, b) => (a !== "") - (b !== ""));
    out.push({ kind: "pages", name: "pages", items: names.map((pn, k) => ({ kind: "page", name: "page" + (k + 1), title: pn || t("cfg.ft.main_page"),
      items: groups.map(gItem).filter((_, i) => (groups[i].page || "") === pn) })) });
  } else {
    groups.forEach((g, i) => out.push(gItem(g, i)));
  }
  for (const sec of obj.sections || []) {
    const cols = form.sections && form.sections[sec.name] && form.sections[sec.name].columns;
    out.push({ kind: "section", name: sec.name, ...(cols && cols.length ? { columns: cols.slice() } : {}) });
  }
  return out;
}

async function openFormDesigner(kind, name) {
  const obj = await dzGet(`/api/v1/configurator/${kind === "catalog" ? "catalogs" : "documents"}/${enc(name)}/form`);
  if (!obj) return;
  // Tizim maydonlari (2026-12-20): Дата va Номер - "Не размещены"da, oddiy maydon kabi joylanadi.
  const sysFields = (obj.system_fields || []).map((f) => ({ ...f, system: true, title: t("doc.col_" + f.name) }));
  ft = { kind, name, rev: obj.rev, fields: [...(obj.fields || []), ...sysFields], sections: obj.sections || [], layout: ftFromOld(obj), html: (obj.form && obj.form.html) || [],
    gap: obj.form ? obj.form.gap ?? null : null,
    sel: null, dirty: false, frame: null, hadLayout: !!(obj.form && (obj.form.layout || []).length) };
  ft.undo = [ftState()];
  ft.redo = [];
  ft.saved = ft.undo[0];
  $editorHost.hidden = true;
  document.querySelectorAll("#workspace > .toolbar").forEach((n) => n.remove());
  $formDesigner.hidden = false;
  ftRender(true);
  ftLoadHandlers();
}

function closeFormDesigner() {
  if (ft && ft.dirty && !confirm(t("cfg.ft.discard"))) return;
  ft = null;
  $formDesigner.hidden = true;
  $formDesigner.replaceChildren();
  designerClosed();
  restoreFormOpenButtons();
}

// ftState - dizayner holatining surati: elementlar daraxti va bloklar oralig'i (saqlanadigan hamma narsa).
const ftState = (f = ft) => JSON.stringify([f.layout, f.gap]);

// Bekor qiliş / qaytariş (2026-12-20, forma dizayni 4-bosqiç; Ctrl+Z / Ctrl+Y): holat suratlari stegi (50 qadam,
// faqat sessiya xotirasida). Stek ustida doim joriy holat. Xossa maydoniga yozilayotgan matn (typing) 800 ms ichida
// bitta qadam bo'ladi, aks holda har harf alohida qadam bölardi.
const FT_UNDO_MAX = 50;
function ftRecord(typing) {
  if (!ft.undo) return;
  const s = ftState();
  const top = ft.undo[ft.undo.length - 1];
  if (s === top) return;
  const now = Date.now();
  if (typing && ft.lastTyping && now - ft.lastRec < 800 && ft.undo.length > 1) ft.undo[ft.undo.length - 1] = s;
  else ft.undo.push(s);
  if (ft.undo.length > FT_UNDO_MAX + 1) ft.undo.shift();
  ft.redo = [];
  ft.lastTyping = typing;
  ft.lastRec = now;
}
function ftRestore(s) {
  [ft.layout, ft.gap] = JSON.parse(s);
  if (ft.sel && !ftGet(ft.sel)) ft.sel = null;
  ft.multi = null;
  ft.dirty = s !== ft.saved;
  ft.lastTyping = false;
  ftRender(false);
}
function ftUndo() {
  if (!ft || !ft.undo || ft.undo.length < 2) return;
  ft.redo.push(ft.undo.pop());
  ftRestore(ft.undo[ft.undo.length - 1]);
}
function ftRedo() {
  if (!ft || !ft.redo || !ft.redo.length) return;
  const s = ft.redo.pop();
  ft.undo.push(s);
  ftRestore(s);
}

// ftKeys - dizayner klaviaturasi (1C kabi): Ctrl+↑/↓ - tartib, Delete - öçiriş, Insert - "Добавить" oynasi,
// Ctrl+Z / Ctrl+Y (Ctrl+Shift+Z) - bekor qiliş / qaytariş. Matn kiritiş maydonida brauzerning öz xatti-harakati
// qoladi. Jonli körinişda (iframe) bosilgan tugmalar ham şu yerga keladi (irmoq-form-key).
function ftKey(k) {
  if (!ft || $formDesigner.hidden || document.querySelector(".cfg-overlay")) return false;
  const ctrl = k.ctrlKey || k.metaKey;
  const key = k.key.length === 1 ? k.key.toLowerCase() : k.key;
  if (ctrl && (key === "s" || key === "ы") && !k.shiftKey) ftSave();
  else if (ctrl && k.key === "ArrowUp") ftShift(-1);
  else if (ctrl && k.key === "ArrowDown") ftShift(1);
  else if (ctrl && !k.shiftKey && (key === "c" || key === "с") && !String(getSelection())) ftCopy();
  else if (ctrl && !k.shiftKey && (key === "x" || key === "ч")) ftCopy(true);
  else if (ctrl && !k.shiftKey && (key === "v" || key === "м")) ftPaste();
  else if (!ctrl && k.key === "Delete") ftDelete();
  else if (!ctrl && k.key === "Insert") ftAddDialog();
  else if (ctrl && (key === "z" || key === "я") && !k.shiftKey) ftUndo();
  else if (ctrl && (key === "y" || key === "н" || ((key === "z" || key === "я") && k.shiftKey))) ftRedo();
  else return false;
  return true;
}
document.addEventListener("keydown", (e) => {
  // Ctrl+S - xossa maydoniga yozib turganda ham saqlaydi.
  const sk = e.key.length === 1 ? e.key.toLowerCase() : "";
  if ((e.ctrlKey || e.metaKey) && !e.shiftKey && (sk === "s" || sk === "ы") && ft && !$formDesigner.hidden && !document.querySelector(".cfg-overlay")) {
    e.preventDefault();
    ftSave();
    return;
  }
  const tag = (e.target && e.target.tagName) || "";
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || (e.target && e.target.isContentEditable)) return;
  if (ftKey(e)) e.preventDefault();
});

// ftAddDialog (2026-12-20, 1C "Тип элемента"): bitta "+ Добавить" - element turini tanlaş oynasi. Maydon va tabel qismi
// - joylanmaganlardan tanlanadi. Element tanlangan konteyner içiga yoki tanlangan elementdan keyin qöşiladi.
function ftAddDialog() {
  if (!ft || document.querySelector(".cfg-overlay")) return;
  const used = ftUsed();
  const restF = ft.fields.filter((f) => !used.f.has(f.name));
  const restS = ft.sections.filter((s) => !used.s.has(s.name));
  const sel = ft.sel ? ftGet(ft.sel) : null;
  const pageOK = !!sel && (sel.kind === "pages" || sel.kind === "page");
  const types = [
    { key: "group", label: t("cfg.ft.t_group") },
    { key: "group_plain", label: t("cfg.ft.t_group_plain") },
    { key: "group_h", label: t("cfg.ft.t_group_h") },
    { key: "pages", label: t("cfg.ft.t_pages") },
    { key: "page", label: t("cfg.ft.t_page"), off: !pageOK, why: t("cfg.ft.page_rule") },
    { key: "field", label: t("cfg.ft.t_field"), off: !restF.length, why: t("cfg.ft.all_placed") },
    { key: "section", label: t("cfg.ft.t_section"), off: !restS.length, why: t("cfg.ft.all_placed") },
    { key: "label", label: t("cfg.ft.t_label") },
  ];
  let cur = types.findIndex((x) => !x.off);
  const overlay = el("div", { class: "cfg-overlay" });
  const close = () => { overlay.remove(); document.removeEventListener("keydown", onKey, true); };
  const list = el("div", { class: "ft-add-list", role: "listbox" });
  const which = el("select", { class: "ft-add-which" });
  const whichRow = el("label", { class: "ft-add-whichrow" }, el("span", null, t("cfg.ft.add_which")), which);
  const ok = () => {
    const tp = types[cur];
    if (!tp || tp.off) return;
    close();
    if (tp.key === "group_plain") ftAddToSelected({ kind: "group", name: ftNewName("group"), hide_title: true, items: [] });
    else if (tp.key === "group_h") ftAddToSelected({ kind: "group", name: ftNewName("group"), direction: "horizontal", hide_title: true, items: [] });
    else if (tp.key === "field" || tp.key === "section") ftAddToSelected({ kind: tp.key, name: which.value });
    else ftAdd(tp.key);
  };
  const draw = () => {
    list.replaceChildren(...types.map((tp, i) => {
      const r = el("div", { class: "ft-add-item" + (i === cur ? " sel" : "") + (tp.off ? " off" : ""), role: "option", title: tp.off ? tp.why : "" }, tp.label);
      r.addEventListener("click", () => { if (!tp.off) { cur = i; draw(); } });
      r.addEventListener("dblclick", () => { if (!tp.off) { cur = i; ok(); } });
      return r;
    }));
    const tp = types[cur];
    const opts = tp && tp.key === "field" ? restF.map((f) => [f.name, ftSyn(f)]) : tp && tp.key === "section" ? restS.map((s) => [s.name, ftSyn(s)]) : [];
    which.replaceChildren(...opts.map(([v, l]) => el("option", { value: v }, l)));
    whichRow.hidden = !opts.length;
  };
  const move = (d) => {
    for (let j = cur + d; j >= 0 && j < types.length; j += d) if (!types[j].off) { cur = j; break; }
    draw();
  };
  const onKey = (e) => {
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(); }
    else if (e.key === "Enter") { e.preventDefault(); e.stopPropagation(); ok(); }
    else if ((e.key === "ArrowDown" || e.key === "ArrowUp") && e.target !== which) { e.preventDefault(); move(e.key === "ArrowDown" ? 1 : -1); }
  };
  document.addEventListener("keydown", onKey, true);
  overlay.addEventListener("click", (e) => { if (e.target === overlay) close(); });
  overlay.append(el("div", { class: "cfg-modal ft-add-modal" },
    el("div", { class: "cfg-modal-head" }, el("b", null, t("cfg.ft.add_title")), el("button", { type: "button", onclick: close }, "✕")),
    list, whichRow,
    el("div", { class: "ft-add-foot" },
      el("button", { type: "button", class: "primary", onclick: ok }, "OK"),
      el("button", { type: "button", onclick: close }, t("common.cancel")))));
  document.body.append(overlay);
  draw();
}

// ftDropStretch - stretch faqat gorizontal guruh içidagi maydonda (metadata şunday tekşiradi): maydon boşqa joyga
// köçirilsa xossa olib taşlanadi, aks holda saqlaş 400 berardi.
function ftDropStretch(items, inH) {
  for (const it of items || []) {
    if (it.kind === "field" && it.stretch && !inH) delete it.stretch;
    ftDropStretch(it.items, it.kind === "group" && it.direction === "horizontal");
  }
}

function ftChanged(rebuild = true) {
  ftDropStretch(ft.layout, false);
  ftRecord(!rebuild);
  ft.dirty = true;
  if (rebuild) ft.multi = null;
  if (rebuild) ftRender(false);
  else ftSendPreview();
}

let ftPreviewTimer = 0;
function ftSendPreview() {
  clearTimeout(ftPreviewTimer);
  ftPreviewTimer = setTimeout(() => {
    if (!ft || !ft.frame || !ft.frame.contentWindow) return;
    const form = { groups: [], sections: {}, html: ft.html, layout: ft.layout, gap: ft.gap };
    ft.frame.contentWindow.postMessage({ type: "irmoq-form", group: ft.kind === "catalog" ? "catalogs" : "documents", name: ft.name, form }, location.origin);
    ft.frame.contentWindow.postMessage({ type: "irmoq-form-select", path: ft.sel, paths: ftSelection() }, location.origin);
  }, 250);
}

window.addEventListener("message", (e) => {
  if (!ft || e.origin !== location.origin || !e.data) return;
  if (e.data.type === "irmoq-form-ready") ftSendPreview();
  if (e.data.type === "irmoq-form-key" && ft && ft.frame && e.source === ft.frame.contentWindow) ftKey(e.data);
  // Pastki rejimda iframe balandligi forma balandligiga moslaşadi (ichki aylantiriş yöq).
  if (e.data.type === "irmoq-form-height" && ft && ft.frame && e.source === ft.frame.contentWindow) {
    ft.frameH = Math.min(6000, Math.max(320, Math.ceil(e.data.h) + 8));
    ftApplyPreviewMode();
  }
  if (ft.frame && e.source === ft.frame.contentWindow) ftPreviewMessage(e.data);
  if (e.data.type === "irmoq-form-pick" && ftGet(e.data.path)) ftPick(e.data.path, e.data);
});

// ftSyn — sinonim joriy tilda (yoki ru, yoki birinçisi), bo'lmasa identifikator.
function ftSyn(o) {
  const s = o && o.synonyms;
  return (s && (s[i18n.lang] || s.ru || Object.values(s)[0])) || (o && (o.title || o.name)) || "";
}

function ftLabel(it) {
  const syn = it.synonyms && (it.synonyms[i18n.lang] || it.synonyms.ru || Object.values(it.synonyms)[0]);
  const f = it.kind === "field" ? ft.fields.find((x) => x.name === it.name) : null;
  switch (it.kind) {
    case "label": return "«" + (syn || it.text || "") + "»";
    case "field": return (it.title || syn || (f ? ftSyn(f) : it.name)) + (it.hidden ? " · " + t("cfg.ft.hidden") : "");
    case "section": return t("cfg.ft.section") + ": " + ftSyn(ft.sections.find((s) => s.name === it.name) || it);
    default: return (it.title || syn || it.name);
  }
}

const FT_ICON = { group: "▭", pages: "⧉", page: "▤", field: "▪", section: "☷", label: "T" };

function ftPathOf(node, items = ft.layout, prefix = "") {
  for (let i = 0; i < items.length; i++) {
    const p = prefix ? `${prefix}/${i}` : String(i);
    if (items[i] === node) return p;
    const r = ftPathOf(node, items[i].items || [], p);
    if (r) return r;
  }
  return null;
}

function ftTree() {
  const rows = [];
  const selSet = new Set(ftSelection());
  const walk = (items, prefix, depth) => items.forEach((it, i) => {
    const p = prefix ? `${prefix}/${i}` : String(i);
    const row = el("div", { class: "ft-row" + (selSet.has(p) ? " sel" : ""), draggable: "true", style: `padding-left: ${6 + depth * 16}px` },
      el("span", { class: "ft-ic" }, FT_ICON[it.kind] || "?"), el("span", null, ftLabel(it)));
    row.addEventListener("click", (ev) => ftPick(p, ev));
    row.addEventListener("dragstart", (e) => {
      ftDrag = { path: p };
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", p);
      if (it.kind === "page") e.dataTransfer.setData("irmoq/page", "1"); // jonli köriniş uçun
    });
    // Konteynerning yuqori çeti - oldiga, qolgani - içiga; boşqa element - yarmiga qarab oldiga yoki keyiniga.
    const posAt = (e) => {
      const r = row.getBoundingClientRect(), y = (e.clientY - r.top) / r.height;
      return FT_CONTAINERS.has(it.kind) ? (y < 0.3 ? "before" : "into") : y < 0.5 ? "before" : "after";
    };
    const clear = () => row.classList.remove("drop-into", "drop-before", "drop-after");
    row.addEventListener("dragover", (e) => { e.preventDefault(); clear(); row.classList.add("drop-" + posAt(e)); });
    row.addEventListener("dragleave", clear);
    row.addEventListener("drop", (e) => { e.preventDefault(); clear(); if (ftDrag) ftPlace(ftDrag, p, posAt(e)); ftDrag = null; });
    rows.push(row);
    if (it.items) walk(it.items, p, depth + 1);
  });
  walk(ft.layout, "", 0);
  const used = ftUsed();
  const restF = ft.fields.filter((f) => !used.f.has(f.name));
  const restS = ft.sections.filter((s) => !used.s.has(s.name));
  const chip = (kind, name, label) => {
    const c = el("span", { class: "fd-chip", draggable: "true", title: t("cfg.ft.add_hint") }, label);
    c.addEventListener("dragstart", (e) => { ftDrag = { add: { kind, name } }; e.dataTransfer.setData("text/plain", name); });
    c.addEventListener("dblclick", () => ftAddToSelected({ kind, name }));
    return c;
  };
  const rootDrop = el("div", { class: "ft-root-drop muted small" }, t("cfg.ft.drop_root"));
  rootDrop.addEventListener("dragover", (e) => e.preventDefault());
  rootDrop.addEventListener("drop", (e) => {
    e.preventDefault();
    if (ftDrag) ftPlace(ftDrag, null, "into");
    ftDrag = null;
  });
  return el("div", { class: "ft-tree" },
    el("div", { class: "ft-h" }, t("cfg.ft.elements")), ...rows, rootDrop,
    el("div", { class: "ft-h" }, t("cfg.ft.unplaced")),
    restF.length || restS.length
      ? el("div", { class: "ft-pool" }, ...restF.map((f) => chip("field", f.name, ftSyn(f))), ...restS.map((s) => chip("section", s.name, "☷ " + ftSyn(s))))
      : el("div", { class: "muted small" }, t("cfg.ft.all_placed")));
}

// Köp tanlaş (2026-12-20, forma dizayni 5-bosqiç; 1C'dagidek): Ctrl+bosiş - qöşiş/olib taşlaş, Shift+bosiş - oraliq.
// Faqat bitta konteynerdagi qöşni elementlar tanlanadi (boşqa konteynerdagi element tanlansa tanlov yangidan
// boşlanadi). ft.sel - asosiy element (xossalar şuniki), ft.multi - tanlanganlar yöli (2 va undan köp bo'lsa).
function ftParentPath(p) { return p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : ""; }
function ftIndexOf(p) { return Number(p.slice(p.lastIndexOf("/") + 1)); }
function ftSelection() {
  const list = ft.multi && ft.multi.length > 1 ? ft.multi.filter((x) => ftGet(x)) : ft.sel && ftGet(ft.sel) ? [ft.sel] : [];
  return list.sort((a, b) => ftIndexOf(a) - ftIndexOf(b));
}
function ftPick(p, ev) {
  const add = ev && (ev.ctrlKey || ev.metaKey), range = ev && ev.shiftKey;
  const pp = ftParentPath(p);
  const anchor = ft.anchor && ftGet(ft.anchor) && ftParentPath(ft.anchor) === pp ? ft.anchor : ft.sel;
  if (range && anchor && ftParentPath(anchor) === pp) {
    const a = ftIndexOf(anchor), z = ftIndexOf(p);
    const pre = pp ? pp + "/" : "";
    ft.multi = [];
    for (let i = Math.min(a, z); i <= Math.max(a, z); i++) ft.multi.push(pre + i);
    ft.sel = p;
  } else if (add && ft.sel && ftParentPath(ft.sel) === pp) {
    const cur = new Set(ftSelection());
    if (cur.has(p)) cur.delete(p); else cur.add(p);
    ft.multi = [...cur];
    ft.sel = cur.has(p) ? p : ft.multi[ft.multi.length - 1] || null;
    ft.anchor = p;
  } else {
    ft.multi = null;
    ft.sel = p;
    ft.anchor = p;
  }
  ftRender(false);
}

// ftGroup - "Сгруппировать": tanlangan element(lar) yangi oddiy guruhga olinadi, guruh birinçisining örnida turadi.
// Sahifalarni (page) guruhlab bo'lmaydi - ular faqat "Страницы" içida turadi.
function ftGroup() {
  const paths = ftSelection();
  if (!paths.length) return;
  const nodes = paths.map((x) => ftGet(x));
  if (nodes.some((n) => n.kind === "page")) { setStatus(t("cfg.ft.page_rule"), "err"); return; }
  const p = ftParent(paths[0]);
  const at = p.index;
  for (const i of paths.map((x) => ftParent(x).index).sort((a, b) => b - a)) p.arr.splice(i, 1);
  const g = { kind: "group", name: ftNewName("group"), title: t("cfg.ft.new_group"), items: nodes };
  p.arr.splice(at, 0, g);
  ft.sel = ftPathOf(g);
  ft.anchor = ft.sel;
  ftChanged();
}

function ftAddToSelected(node) { ftInsert([node]); }

function ftAdd(kind) {
  const sel = ft.sel ? ftGet(ft.sel) : null;
  if (kind === "page") {
    if (!sel || (sel.kind !== "pages" && sel.kind !== "page")) { setStatus(t("cfg.ft.page_rule"), "err"); return; }
    const pages = sel.kind === "pages" ? sel : ftGet(ftParent(ft.sel).parentPath);
    const pg = { kind: "page", name: ftNewName("page"), title: t("cfg.ft.new_page"), items: [] };
    pages.items.push(pg);
    ft.sel = ftPathOf(pg);
    ftChanged();
    return;
  }
  const node = kind === "group" ? { kind: "group", name: ftNewName("group"), title: t("cfg.ft.new_group"), items: [] }
    : kind === "pages" ? { kind: "pages", name: ftNewName("pages"), items: [{ kind: "page", name: ftNewName("page"), title: t("cfg.ft.new_page"), items: [] }] }
    : { kind: "label", text: t("cfg.ft.new_label") };
  if (kind === "pages") node.items[0].name = node.name + "_1";
  ftAddToSelected(node);
}

function ftDelete() {
  const paths = ftSelection();
  if (!paths.length) return;
  const p = ftParent(paths[0]);
  const idx = paths.map((x) => ftParent(x).index).sort((a, b) => b - a);
  for (const i of idx) p.arr.splice(i, 1); // maydon va tabel qismlari "joylanmagan"ga qaytadi
  ft.sel = null;
  ftChanged();
}

// ftShift - tanlangan element(lar)ni bir pog'ona suriş. Köp tanlaşda har biri qöşnisi tanlanmagan bo'lsa suriladi
// (tanlanganlar orasidagi tartib saqlanadi, çekkaga yetgani joyida qoladi).
function ftShift(d) {
  const paths = ftSelection();
  if (!paths.length) return;
  const p = ftParent(paths[0]);
  const nodes = paths.map((x) => ftGet(x));
  const sel = new Set(nodes);
  const order = d < 0 ? [...p.arr.keys()] : [...p.arr.keys()].reverse();
  let moved = false;
  for (const i of order) {
    const j = i + d;
    if (!sel.has(p.arr[i]) || j < 0 || j >= p.arr.length || sel.has(p.arr[j])) continue;
    [p.arr[i], p.arr[j]] = [p.arr[j], p.arr[i]];
    moved = true;
  }
  if (!moved) return;
  const primary = ftGet(ft.sel);
  ft.sel = ftPathOf(primary);
  const keep = nodes.length > 1 ? nodes.map((n) => ftPathOf(n)) : null;
  ftChanged();
  if (keep) { ft.multi = keep; ftRender(false); }
}

// ftProps — tanlangan element xossalari.
function ftProps() {
  const it = ft.sel ? ftGet(ft.sel) : null;
  if (!it) return el("div", { class: "ft-props muted" }, t("cfg.ft.select_hint"));
  const rows = [];
  const many = ftSelection().length;
  if (many > 1) rows.push(el("div", { class: "ft-multi" }, el("span", null, t("cfg.ft.multi", { n: many })),
    el("button", { type: "button", onclick: ftGroup }, t("cfg.ft.group_sel"))));
  const row = (label, ctl) => rows.push(el("label", { class: "ft-prop" }, el("span", null, label), ctl));
  const text = (key, ph, rebuild) => {
    const i = el("input", { value: it[key] || "", placeholder: ph || "" });
    i.addEventListener("input", () => { if (i.value) it[key] = i.value; else delete it[key]; ftChanged(false); if (rebuild) ftRenderTreeOnly(); });
    return i;
  };
  const num = (key, min, max) => {
    const i = el("input", { type: "number", min, max, value: it[key] || "" });
    i.addEventListener("input", () => { const v = Number(i.value); if (v) it[key] = v; else delete it[key]; ftChanged(false); });
    return i;
  };
  const chk = (key) => {
    const c = el("input", { type: "checkbox", checked: !!it[key] });
    c.addEventListener("change", () => { if (c.checked) it[key] = true; else delete it[key]; ftChanged(); });
    return c;
  };
  const sel = (key, opts) => {
    const s = el("select", null, ...opts.map(([v, l]) => el("option", { value: v, selected: (it[key] || opts[0][0]) === v }, l)));
    s.addEventListener("change", () => { if (s.value && s.value !== opts[0][0]) it[key] = s.value; else delete it[key]; ftChanged(); });
    return s;
  };
  const syn = () => {
    it.synonyms ||= {};
    for (const lang of ["ru", "uz-Cyrl", "uz-Latn", "en"]) {
      const i = el("input", { value: it.synonyms[lang] || "" });
      i.addEventListener("input", () => {
        if (i.value) it.synonyms[lang] = i.value; else delete it.synonyms[lang];
        if (!Object.keys(it.synonyms).length) delete it.synonyms;
        ftChanged(false);
        ftRenderTreeOnly();
        it.synonyms ||= {};
      });
      row(t("cfg.ft.title_in", { lang }), i);
    }
  };
  const f = it.kind === "field" ? ft.fields.find((x) => x.name === it.name) : null;
  rows.push(el("div", { class: "ft-kind" }, FT_ICON[it.kind] + " " + t("cfg.ft.k_" + it.kind) + (it.name ? " · " + it.name : "") + (f ? " · " + f.type : "")));
  if (FT_CONTAINERS.has(it.kind)) {
    const nameIn = el("input", { value: it.name });
    nameIn.addEventListener("change", () => {
      const v = nameIn.value.trim();
      if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(v)) { setStatus(t("cfg.ft.bad_name"), "err"); nameIn.value = it.name; return; }
      it.name = v;
      ftChanged();
    });
    row(t("cfg.ft.name"), nameIn);
  }
  if (it.kind === "label") row(t("cfg.ft.text"), text("text", "", true));
  else if (it.kind !== "section") row(t("cfg.ft.title"), text("title", f ? ftSyn(f) : "", true));
  if (it.kind !== "section") syn();
  if (it.kind === "group") {
    row(t("cfg.ft.direction"), sel("direction", [["vertical", t("cfg.ft.vertical")], ["horizontal", t("cfg.ft.horizontal")]]));
    row(t("cfg.ft.cols"), num("cols", 1, 4));
    row(t("cfg.ft.hide_title"), chk("hide_title"));
    row(t("cfg.ft.collapsible"), chk("collapsible"));
    if (it.collapsible) row(t("cfg.ft.collapsed"), chk("collapsed"));
  }
  if (it.kind === "field") {
    const canHide = ftCanHide(f);
    // "Вид" (2026-12-20, 1C): faqat maydon turiga mos körinişlar - label faqat bo'ş qolsa saqlaş buzilmaydigan
    // maydonda (readonly bilan bir xil şart), radio - enum va bool.
    const views = [["input", t("cfg.ft.view_input")]];
    if (canHide) views.push(["label", t("cfg.ft.view_label")]);
    if (f && (f.type === "enum" || f.type === "bool")) views.push(["radio", t("cfg.ft.view_radio")]);
    if (it.view && !views.some(([v]) => v === it.view)) views.push([it.view, it.view]);
    row(t("cfg.ft.view"), sel("view", views));
    if (it.view === "label") { delete it.readonly; delete it.multiline; }
    if (it.view === "radio") delete it.multiline;
    row(t("cfg.ft.width"), num("width", 1, 200));
    // "Растягивать по горизонтали" (2026-12-20) - faqat gorizontal guruh içida.
    const parent = ftParent(ft.sel).parentPath !== "" ? ftGet(ftParent(ft.sel).parentPath) : null;
    if (parent && parent.kind === "group" && parent.direction === "horizontal") row(t("cfg.ft.stretch"), chk("stretch"));
    if (f && f.type === "string" && (!it.view || it.view === "input")) row(t("cfg.ft.multiline"), num("multiline", 2, 30));
    row(t("cfg.ft.title_position"), sel("title_position", [["left", t("cfg.ft.tp_left")], ["top", t("cfg.ft.tp_top")], ["none", t("cfg.ft.tp_none")]]));
    row(t("cfg.ft.hint"), text("hint"));
    if (canHide) { if (it.view !== "label") row(t("cfg.ft.readonly"), chk("readonly")); row(t("cfg.ft.hidden"), chk("hidden")); }
    else rows.push(el("div", { class: "muted small" }, t("cfg.ft.required_note")));
    if (ft.onChange && f && !f.system && !f.formula) row("on_change", ftHandlerButton(it.name));
  }
  if (it.kind === "section") {
    const sec = ft.sections.find((s) => s.name === it.name);
    const order = it.columns && it.columns.length ? it.columns.slice() : (sec ? sec.fields.map((c) => c.name) : []);
    for (const c of sec ? sec.fields : []) if (!order.includes(c.name)) order.push(c.name);
    rows.push(el("div", { class: "ft-h" }, t("cfg.ft.columns_order")));
    order.forEach((c, i) => rows.push(el("div", { class: "ft-colrow" }, el("span", null, ftSyn(sec && sec.fields.find((x) => x.name === c)) || c), ftHandlerButton(it.name + "." + c, true),
      el("button", { type: "button", class: "fd-mini", disabled: i === 0, onclick: () => { [order[i - 1], order[i]] = [order[i], order[i - 1]]; it.columns = order; ftChanged(); } }, "↑"),
      el("button", { type: "button", class: "fd-mini", disabled: i === order.length - 1, onclick: () => { [order[i + 1], order[i]] = [order[i], order[i + 1]]; it.columns = order; ftChanged(); } }, "↓"))));
  }
  if (it.kind === "label") row(t("cfg.ft.style"), sel("style", [["text", t("cfg.ft.st_text")], ["note", t("cfg.ft.st_note")], ["header", t("cfg.ft.st_header")]]));
  return el("div", { class: "ft-props" }, ...rows);
}

let ftTreeHost = null, ftPropsHost = null, ftBarHost = null, ftMainEl = null;

// Jonli körinişning joyi (2026-12-20, forma dizayni 3-bosqiç): "below" - 1C'dagidek forma pastda, töliq kenglikda
// (standart), daraxt va xossalar tepada yonma-yon; "side" - avvalgidek o'rtada. Tanlov brauzerda saqlanadi.
const FT_PREVIEW_KEY = "irmoq_ft_preview";
function ftPreviewMode() {
  return localStorage.getItem(FT_PREVIEW_KEY) === "side" ? "side" : "below";
}
function ftPreviewSwitch() {
  const s = el("select", { class: "ft-preview-mode", title: t("cfg.ft.preview") },
    el("option", { value: "below", selected: ftPreviewMode() === "below" }, t("cfg.ft.preview_below")),
    el("option", { value: "side", selected: ftPreviewMode() === "side" }, t("cfg.ft.preview_side")));
  s.addEventListener("change", () => { localStorage.setItem(FT_PREVIEW_KEY, s.value); ftApplyPreviewMode(); });
  return s;
}
function ftApplyPreviewMode() {
  if (!ftMainEl) return;
  const below = ftPreviewMode() === "below";
  ftMainEl.classList.toggle("ft-below", below);
  if (ft && ft.frame) ft.frame.style.height = below && ft.frameH ? `${ft.frameH}px` : "";
}
function ftRenderTreeOnly() { if (ftTreeHost) ftTreeHost.replaceChildren(ftTree()); }

// ftGapSelect - hujjat formasi bloklari orasi (`form.gap`): böş - dastur standarti ("Общие" dagi `ui.form_gap`).
const FT_GAPS = [0, 4, 6, 8, 10, 12, 16, 20, 24]; // metadata.AppFormGaps
function ftGapSelect() {
  if (ft.kind !== "document") return null;
  return el("label", { class: "small ft-gap", title: t("cfg.ft.gap_hint") }, t("cfg.ft.gap") + " ",
    el("select", { "data-ft": "gap", onchange: (ev) => { ft.gap = ev.target.value === "" ? null : Number(ev.target.value); ftRecord(false); ft.dirty = true; ftRender(false); } },
      el("option", { value: "", selected: ft.gap == null }, t("cfg.default_value")),
      FT_GAPS.map((v) => el("option", { value: String(v), selected: ft.gap === v }, v + " px"))));
}

// ftRender — iframe bir marta yaratiladi va DOM'da köçirilmaydi (köçirilsa qayta yuklanadi): faqat panel, daraxt va
// xossalar yangilanadi.
function ftRender(first) {
  const bar = el("div", { class: "ft-bar" },
    el("button", { type: "button", class: "primary", title: "Ctrl+S", onclick: ftSave }, t("cfg.save")),
    el("button", { type: "button", title: t("cfg.ft.save_apply_hint"), onclick: ftSaveApply }, t("cfg.ft.save_apply")),
    el("button", { type: "button", onclick: closeFormDesigner }, t("cfg.close")),
    el("span", { class: "ft-sep" }),
    el("button", { type: "button", class: "primary", title: t("cfg.ft.add") + " (Insert)", onclick: ftAddDialog }, "+ " + t("cfg.ft.add")),
    el("button", { type: "button", title: t("cfg.ft.group_hint"), disabled: !ftSelection().length, onclick: ftGroup }, t("cfg.ft.group_sel")),
    el("button", { type: "button", onclick: () => ftAdd("group") }, "+ " + t("cfg.ft.k_group")),
    el("button", { type: "button", onclick: () => ftAdd("pages") }, "+ " + t("cfg.ft.k_pages")),
    el("button", { type: "button", onclick: () => ftAdd("page") }, "+ " + t("cfg.ft.k_page")),
    el("button", { type: "button", onclick: () => ftAdd("label") }, "+ " + t("cfg.ft.k_label")),
    el("span", { class: "ft-sep" }),
    el("button", { type: "button", title: t("cfg.up") + " (Ctrl+↑)", onclick: () => ftShift(-1) }, "↑"),
    el("button", { type: "button", title: t("cfg.down") + " (Ctrl+↓)", onclick: () => ftShift(1) }, "↓"),
    el("button", { type: "button", title: t("cfg.remove") + " (Delete)", onclick: ftDelete }, "🗑"),
    el("button", { type: "button", title: t("cfg.ft.copy") + " (Ctrl+C)", disabled: !ftSelection().length, "data-ft": "copy", onclick: () => ftCopy() }, "⧉"),
    el("button", { type: "button", title: t("cfg.ft.paste") + " (Ctrl+V)", "data-ft": "paste", onclick: ftPaste }, "📋"),
    el("button", { type: "button", "data-ft": "template", onclick: ftTemplateMenu }, t("cfg.ft.template") + " ▾"),
    el("span", { class: "ft-sep" }),
    el("button", { type: "button", title: t("cfg.ft.undo") + " (Ctrl+Z)", disabled: !(ft.undo && ft.undo.length > 1), onclick: ftUndo }, "↶"),
    el("button", { type: "button", title: t("cfg.ft.redo") + " (Ctrl+Y)", disabled: !(ft.redo && ft.redo.length), onclick: ftRedo }, "↷"),
    el("span", { class: "muted small" }, ft.dirty ? " ● " + t("cfg.ft.unsaved") : ""),
    el("span", { class: "muted small ft-what" }, `${ft.kind}: ${ft.name}`),
    ftGapSelect(), ftSizeSwitch(), ftPreviewSwitch());
  if (first || !ft.frame || !ft.frame.isConnected) {
    ft.frame = el("iframe", { class: "ft-frame", src: `/#/formpreview/${ft.kind}/${enc(ft.name)}`, title: t("cfg.ft.preview") });
    ftBarHost = el("div");
    ftTreeHost = el("div", { class: "ft-left" });
    ftPropsHost = el("div", { class: "ft-right" });
    ftMainEl = el("div", { class: "ft-main" }, ftTreeHost, el("div", { class: "ft-center" }, ft.frame,
      splitter("--w-left", () => ftTreeHost, 1), splitter("--w-right", () => ftPropsHost, -1), splitter("--h-top", () => ftTreeHost, 1)), ftPropsHost);
    $formDesigner.replaceChildren(ftBarHost, ftMainEl);
  }
  ftApplyPreviewMode();
  ftApplySize();
  ftBarHost.replaceChildren(bar);
  ftTreeHost.replaceChildren(ftTree());
  ftPropsHost.replaceChildren(ftProps());
  ftSendPreview();
}

// ftSave - saqlaşlar navbat bilan: keyingisi oldingisining javobidan keyin yuboriladi (nima saqlangani aniq bölsin).
function ftSave() {
  const me = ft; // javob kelgunça dizayner yopilişi yoki boşqa forma oçilişi mumkin
  // Navbatdagisi oldingisi kutilayotganda dizayner taşlab ketilgan bölsa yuborilmaydi.
  return (me.saving = me.saving ? me.saving.then(() => ft === me && ftSaveNow(me)) : ftSaveNow(me));
}

async function ftSaveNow(me) {
  const endpoint = `/api/v1/configurator/${me.kind === "catalog" ? "catalogs" : "documents"}/${enc(me.name)}/form`;
  const sent = ftState(me);
  try {
    // Tuzilma özgarmagan bölsa u yuborilmaydi: eski form.groups boşqa körinişga ötmaydi, faqat oraliq yoziladi.
    const [layout, gap] = JSON.parse(me.saved);
    const sameLayout = JSON.stringify(me.layout) === JSON.stringify(layout), sameGap = me.gap === gap;
    if (!sameLayout || !sameGap) {
      const res = await api("PUT", endpoint, { ...(sameLayout ? {} : { layout: me.layout }), ...(sameGap ? { keep_gap: true } : me.gap == null ? {} : { gap: me.gap }), rev: me.rev });
      me.rev = { ...me.rev, ...res.rev };
    }
    me.saved = sent; // yuborilgani: şu orada qilingan özgariş saqlanmagan bölib qoladi
    setStatus(t("cfg.ft.saved"), "ok");
    if (ft !== me) return true;
    ft.dirty = ftState() !== sent;
    ftRender(false);
    return true;
  } catch (err) {
    designerFailed(err, me.name);
    return false;
  }
}

// ftSaveApply - "Сохранить и применить" (1C "Обновить конфигурацию базы данных" tengdoşi forma uçun): saqlaş, so'ng
// sxemani qayta yuklaş (applySchema, "▶" bilan bir xil) - dasturda forma darhol yangi körinişda oçiladi.
async function ftSaveApply() {
  if (!ft) return;
  if (!(await ftSave())) return;
  await applySchema(t("cfg.ft.applied"));
}

// ---------------------------------------------------------------------------
// Röyxat va jurnal formasi muharriri (0.31, Forma muharriri 2). Röyxat: `list_form` (ustunlar tartibi va yaşirinlari,
// foydalanuvçi sozlamasi bo'lmasa işlaydi). Jurnal: hujjatlar, ustunlar (hujjat turiga qarab maydon), filtrlar,
// buyruqlar, davr, sana, pastdagi jami. Ikkalasida ham ortada jonli köriniş (iframe #/formpreview).
// ---------------------------------------------------------------------------

let lf = null; // röyxat formasi: {kind, name, cols:[{key,label}], order:[key], hidden:Set, frame, dirty}
let jd = null; // jurnal formasi: {name, props, frame, dirty, err}

function owFormsSwitch(pane, mode) {
  const kind = ow.kind, name = ow.name;
  const btn = (m, label) => el("button", { type: "button", class: "ow-chip" + (m === mode ? " active" : ""), onclick: () => { if (m !== mode) { if (designerDirty() && !confirm(t("cfg.confirm_unsaved"))) return; resetDesigners(); owFormsSwitch(pane, m); } } }, label);
  const strip = el("div", { class: "ow-strip" }, btn("item", t(kind === "document" ? "cfg.lf.doc_form" : "cfg.lf.item_form")), btn("list", t("cfg.lf.list_form")), btn("cmd", t("cfg.cp.title")));
  pane.replaceChildren(strip, $formDesigner);
  if (mode === "list") openListFormDesigner(kind, name);
  else if (mode === "cmd") openCmdPanelDesigner(kind, name);
  else openFormDesigner(kind, name);
}

async function openListFormDesigner(kind, name) {
  const obj = await dzGet(`/api/v1/configurator/object/${kind}/${enc(name)}`);
  if (!obj) return;
  const cur = (obj.props && obj.props.list_form) || {};
  lf = { kind, name, was: obj.props, cols: [], order: (cur.columns || []).slice(), hidden: new Set(cur.hidden || []), frame: null, dirty: false };
  $editorHost.hidden = true;
  $formDesigner.hidden = false;
  lfRender(true);
}

// Fayldagi, lekin jonli röyxatda körinmagan ustun ham qoladi (cpOrder kabi): aks holda saqlaşda uning sozlamasi yöqolardi.
function lfOrder() {
  const keys = lf.cols.map((c) => c.key).filter(Boolean);
  const out = [...new Set([...lf.order, ...lf.hidden])];
  for (const k of keys) if (!out.includes(k)) out.push(k);
  return out;
}

function lfPatch() {
  const order = lfOrder();
  return { list_form: { columns: order, hidden: order.filter((k) => lf.hidden.has(k)) } };
}

function lfSend() {
  if (!lf || !lf.frame || !lf.frame.contentWindow) return;
  lf.frame.contentWindow.postMessage({ type: "irmoq-form", group: lf.kind + "s", name: lf.name, patch: lfPatch() }, location.origin);
}

let lfListHost = null, lfBarHost = null;
function lfRender(first) {
  if (first) {
    lf.frame = el("iframe", { class: "ft-frame", src: `/#/formpreview/list-${lf.kind}/${enc(lf.name)}`, title: t("cfg.ft.preview") });
    lfBarHost = el("div");
    lfListHost = el("div", { class: "ft-left" });
    $formDesigner.replaceChildren(lfBarHost, el("div", { class: "ft-main lf-main" }, lfListHost, el("div", { class: "ft-center" }, lf.frame)));
  }
  lfBarHost.replaceChildren(el("div", { class: "ft-bar" },
    el("button", { type: "button", class: "primary", onclick: lfSave }, t("cfg.save")),
    el("button", { type: "button", onclick: async () => {
      if (!confirm(t("cfg.lf.reset_q"))) return;
      const me = lf;
      if (!(await designerWipe(() => objectSend(me, () => lf === me, me.kind, () => ({ list_form: null }))))) return;
      lf.order = []; lf.hidden = new Set(); setStatus(t("cfg.ft.saved"), "ok"); lfRender(false); lfSend();
    } }, t("cfg.lf.reset")),
    el("span", { class: "muted small" }, lf.dirty ? " ● " + t("cfg.ft.unsaved") : ""),
    el("span", { class: "muted small ft-what" }, t("cfg.lf.hint"))));
  const order = lfOrder();
  const label = new Map(lf.cols.map((c) => [c.key, c.label]));
  lfListHost.replaceChildren(el("div", { class: "ft-h" }, t("cfg.lf.columns")),
    ...(order.length ? order.map((k, i) => {
      const cb = el("input", { type: "checkbox", checked: !lf.hidden.has(k) });
      cb.addEventListener("change", () => { if (cb.checked) lf.hidden.delete(k); else lf.hidden.add(k); lfChanged(); });
      const move = (d) => () => { const o = lfOrder(); const j = i + d; if (j < 0 || j >= o.length) return; [o[i], o[j]] = [o[j], o[i]]; lf.order = o; lfChanged(); };
      return el("div", { class: "ft-colrow" }, cb, el("span", null, label.get(k) || k),
        el("button", { type: "button", class: "fd-mini", disabled: i === 0, onclick: move(-1) }, "↑"),
        el("button", { type: "button", class: "fd-mini", disabled: i === order.length - 1, onclick: move(1) }, "↓"));
    }) : [el("div", { class: "muted small" }, t("cfg.loading"))]));
}

function lfChanged() { lf.dirty = true; lfRender(false); lfSend(); }

async function lfSave() {
  const me = lf;
  if (!me.dirty) return; // ustunlar hali kelmagan bölsa ham: böş röyxat yozilmasin
  if (!(await objectSend(me, () => lf === me, me.kind, lfPatch))) return;
  setStatus(t("cfg.ft.saved"), "ok");
  lfRender(false);
}

window.addEventListener("message", (e) => {
  if (e.origin !== location.origin || !e.data) return;
  if (lf && e.data.type === "irmoq-list-cols" && e.source === (lf.frame && lf.frame.contentWindow)) {
    const keys = (e.data.cols || []).map((c) => c.key).join("|");
    if (keys !== lf.cols.map((c) => c.key).join("|")) { lf.cols = e.data.cols.filter((c) => c.key); lfRender(false); }
  }
  if (lf && e.data.type === "irmoq-form-ready" && e.source === (lf.frame && lf.frame.contentWindow)) lfSend();
  if (jd && e.data.type === "irmoq-form-ready" && e.source === (jd.frame && jd.frame.contentWindow)) jdPreview();
});

// --- Jurnal formasi ---------------------------------------------------------

async function openJournalDesigner(name) {
  const obj = await dzGet(`/api/v1/configurator/object/journal/${enc(name)}`);
  if (!obj) return;
  const p = JSON.parse(JSON.stringify(obj.props || {}));
  p.documents ||= [];
  p.columns = (p.columns || []).map((c) => (typeof c === "string" ? { name: c } : c));
  p.filters ||= [];
  p.commands ||= [];
  const cpv = p.command_panel || {};
  p.command_panel = { order: (cpv.order || []).slice(), hidden: new Set(cpv.hidden || []), more: new Set(cpv.more || []), titles: JSON.parse(JSON.stringify(cpv.titles || {})) };
  jd = { name, was: obj.props, props: p, frame: null, dirty: false, err: "" };
  jd.base = JSON.parse(JSON.stringify(jdProps()));
  $editorHost.hidden = true;
  $formDesigner.hidden = false;
  jdRender(true);
}

const jdDocs = () => (state.meta && state.meta.documents) || [];
const jdDoc = (n) => jdDocs().find((d) => d.name === n);
// jdFields — tanlangan hujjatlarning sarlavha maydonlari (birinçi uçragan şakli bilan).
function jdFields() {
  const out = new Map();
  for (const dn of jd.props.documents) for (const f of (jdDoc(dn) || {}).header || []) if (!out.has(f.name)) out.set(f.name, f);
  return [...out.values()];
}
const jdFieldLabel = (f) => (f.synonyms && (f.synonyms[i18n.lang] || f.synonyms.ru)) || f.name;

let jdPreviewTimer = 0;
function jdPreview() {
  clearTimeout(jdPreviewTimer);
  jdPreviewTimer = setTimeout(async () => {
    const me = jd;
    if (!me) return;
    try {
      const j = await api("POST", `/api/v1/configurator/journals/${enc(me.name)}/preview`, jdProps());
      if (jd !== me) return; // kutiş paytida dizayner yopildi yoki boşqa jurnal oçildi
      me.err = "";
      if (me.frame && me.frame.contentWindow) me.frame.contentWindow.postMessage({ type: "irmoq-form", group: "journals", name: me.name, patch: j }, location.origin);
    } catch (err) {
      if (jd !== me) return;
      me.err = err.message;
    }
    jdRenderBar();
  }, 300);
}

// jdProps — YAML şaklidagi xossalar (oddiy ustun - matn).
function jdProps() {
  const p = jd.props;
  const cols = p.columns.filter((c) => c.name).map((c) => (c.from && Object.keys(c.from).length) || (c.synonyms && Object.keys(c.synonyms).length) ? c : c.name);
  return { documents: p.documents, columns: cols, filters: p.filters, commands: p.commands, period: p.period || null, date_only: !!p.date_only, summary: p.summary || null, command_panel: jdPanelValue() };
}

// jdPanelKeys — jurnal tugmalari (0.31): avval yaratiş (turlar 5 tadan köp bo'lsa bitta "create" röyxati), keyin
// commands. Kalitlar metadata/cmdpanel.go linkJournalPanel bilan bir xil.
function jdPanelKeys() {
  const p = jd.props;
  const syn = (o) => (o && o.synonyms && (o.synonyms[i18n.lang] || o.synonyms.ru)) || (o && o.name) || "";
  const out = p.documents.length > 5 ? [{ key: "create", label: "+ " + t("cfg.cp.k_create") }]
    : p.documents.map((d) => ({ key: "create:" + d, label: "+ " + syn(jdDoc(d) || { name: d }) }));
  for (const c of p.commands) {
    const [kind, n] = c.split(".");
    const grp = kind === "Processor" ? "processors" : "reports";
    out.push({ key: kind.toLowerCase() + ":" + n, label: syn(((state.meta && state.meta[grp]) || []).find((x) => x.name === n) || { name: n }) });
  }
  return out;
}

function jdPanelOrder() {
  const keys = jdPanelKeys().map((c) => c.key);
  const out = jd.props.command_panel.order.filter((k) => keys.includes(k));
  for (const k of keys) if (!out.includes(k)) out.push(k);
  return out;
}

// jdPanelValue — saqlanadigan command_panel; özgariş yo'q bo'lsa null (kalit YAML'dan olib taşlanadi).
function jdPanelValue() {
  const cp = jd.props.command_panel;
  const keys = jdPanelKeys().map((c) => c.key);
  const touched = cp.order.some((k) => keys.includes(k)) || keys.some((k) => cp.hidden.has(k) || cp.more.has(k) || cp.titles[k]);
  if (!touched) return null;
  const order = jdPanelOrder();
  const titles = Object.fromEntries(Object.entries(cp.titles).filter(([k]) => order.includes(k)));
  return { order, hidden: order.filter((k) => cp.hidden.has(k)), more: order.filter((k) => cp.more.has(k)), titles };
}

function jdPanelEl() {
  const cp = jd.props.command_panel;
  const order = jdPanelOrder();
  if (!order.length) return [el("span", { class: "muted small" }, "—")];
  const label = new Map(jdPanelKeys().map((c) => [c.key, c.label]));
  return [el("div", { class: "cp-head muted small" }, el("span", null, t("cfg.cp.visible")), el("span", null, t("cfg.cp.in_more"))),
    ...order.map((k, i) => {
      const vis = el("input", { type: "checkbox", checked: !cp.hidden.has(k), title: t("cfg.cp.visible") });
      vis.addEventListener("change", () => { if (vis.checked) cp.hidden.delete(k); else cp.hidden.add(k); jdChanged(); });
      const mo = el("input", { type: "checkbox", checked: cp.more.has(k), title: t("cfg.cp.in_more") });
      mo.addEventListener("change", () => { if (mo.checked) cp.more.add(k); else cp.more.delete(k); jdChanged(); });
      const move = (d) => () => { const o = jdPanelOrder(); const j = i + d; if (j < 0 || j >= o.length) return; [o[i], o[j]] = [o[j], o[i]]; cp.order = o; jdChanged(); };
      const tr = panelTitleRow(cp.titles, k, label.get(k) || k, (changed) => { if (changed) jdChanged(); else jdRender(false); });
      return el("div", { class: "cp-item" }, el("div", { class: "ft-colrow" }, vis, mo, tr.name, tr.pen,
        el("button", { type: "button", class: "fd-mini", disabled: i === 0, onclick: move(-1) }, "↑"),
        el("button", { type: "button", class: "fd-mini", disabled: i === order.length - 1, onclick: move(1) }, "↓")), tr.editor);
    })];
}

function jdChanged() { jd.dirty = true; jdRender(false); jdPreview(); }

let jdBarHost = null, jdLeftHost = null;
function jdRenderBar() {
  if (!jdBarHost || !jd) return;
  jdBarHost.replaceChildren(el("div", { class: "ft-bar" },
    el("button", { type: "button", class: "primary", onclick: jdSave }, t("cfg.save")),
    el("span", { class: "muted small" }, jd.dirty ? " ● " + t("cfg.ft.unsaved") : ""),
    jd.err ? el("span", { class: "err small" }, jd.err) : null,
    el("span", { class: "muted small ft-what" }, "journal: " + jd.name)));
}

function jdRender(first) {
  if (first) {
    jd.frame = el("iframe", { class: "ft-frame", src: `/#/formpreview/journal/${enc(jd.name)}`, title: t("cfg.ft.preview") });
    jdBarHost = el("div");
    jdLeftHost = el("div", { class: "ft-left jd-left" });
    $formDesigner.replaceChildren(jdBarHost, el("div", { class: "ft-main lf-main" }, jdLeftHost, el("div", { class: "ft-center" }, jd.frame)));
  }
  jdRenderBar();
  const p = jd.props;
  const fields = jdFields();
  const chk = (checked, label, on) => {
    const c = el("input", { type: "checkbox", checked });
    c.addEventListener("change", () => on(c.checked));
    return el("label", { class: "bi-chk jd-chk" }, c, " ", label);
  };
  const toggle = (arr, v, on) => { const i = arr.indexOf(v); if (on && i < 0) arr.push(v); if (!on && i >= 0) arr.splice(i, 1); jdChanged(); };
  const h3 = (k) => el("div", { class: "ft-h" }, t(k));
  const docsEl = jdDocs().map((d) => chk(p.documents.includes(d.name), (d.synonyms && (d.synonyms[i18n.lang] || d.synonyms.ru)) || d.name, (on) => toggle(p.documents, d.name, on)));
  const fieldOpts = (cur) => [el("option", { value: "" }, "—"), ...fields.map((f) => el("option", { value: f.name, selected: f.name === cur }, jdFieldLabel(f)))];
  const colsEl = p.columns.map((c, i) => {
    const s = el("select", null, ...fieldOpts(c.name));
    s.addEventListener("change", () => { c.name = s.value; jdChanged(); });
    const per = chk(!!c.from, t("cfg.lf.per_doc"), (on) => { if (on) c.from = Object.fromEntries(p.documents.map((d) => [d, c.name])); else delete c.from; jdChanged(); });
    const fromEl = c.from ? el("div", { class: "jd-from" }, ...p.documents.map((dn) => {
      const ds = el("select", null, el("option", { value: "" }, "—"), ...((jdDoc(dn) || {}).header || []).map((f) => el("option", { value: f.name, selected: c.from[dn] === f.name }, jdFieldLabel(f))));
      ds.addEventListener("change", () => { if (ds.value) c.from[dn] = ds.value; else delete c.from[dn]; jdChanged(); });
      return el("label", { class: "ft-prop" }, el("span", null, dn), ds);
    })) : null;
    const mv = (d) => () => { const j = i + d; if (j < 0 || j >= p.columns.length) return; [p.columns[i], p.columns[j]] = [p.columns[j], p.columns[i]]; jdChanged(); };
    return el("div", { class: "jd-col" }, el("div", { class: "ft-colrow" }, s,
      el("button", { type: "button", class: "fd-mini", disabled: i === 0, onclick: mv(-1) }, "↑"),
      el("button", { type: "button", class: "fd-mini", disabled: i === p.columns.length - 1, onclick: mv(1) }, "↓"),
      el("button", { type: "button", class: "fd-mini", onclick: () => { p.columns.splice(i, 1); jdChanged(); } }, "✕")), per, fromEl);
  });
  const filterable = fields.filter((f) => ["ref", "enum", "string", "bool"].includes(f.type));
  const filtersEl = filterable.map((f) => chk(p.filters.includes(f.name), jdFieldLabel(f), (on) => toggle(p.filters, f.name, on)));
  const cmds = [...((state.meta && state.meta.processors) || []).map((x) => ["Processor." + x.name, x]), ...((state.meta && state.meta.reports) || []).map((x) => ["Report." + x.name, x])];
  const cmdsEl = cmds.map(([k, x]) => chk(p.commands.includes(k), (x.synonyms && (x.synonyms[i18n.lang] || x.synonyms.ru)) || x.name, (on) => toggle(p.commands, k, on)));
  const period = el("select", null, ...[["", t("cfg.lf.period_none")], ["day", t("cfg.lf.period_day")], ["month", t("cfg.lf.period_month")], ["all", t("cfg.lf.period_all")]].map(([v, l]) => el("option", { value: v, selected: (p.period || "") === v }, l)));
  period.addEventListener("change", () => { p.period = period.value || null; jdChanged(); });
  jdLeftHost.replaceChildren(
    h3("cfg.lf.documents"), el("div", { class: "jd-list" }, ...docsEl),
    h3("cfg.lf.columns"), ...colsEl,
    el("button", { type: "button", class: "fd-mini", onclick: () => { p.columns.push({ name: "" }); jdChanged(); } }, "+ " + t("cfg.lf.add_column")),
    h3("cfg.lf.filters"), el("div", { class: "jd-list" }, ...(filtersEl.length ? filtersEl : [el("span", { class: "muted small" }, "—")])),
    h3("cfg.lf.commands"), el("div", { class: "jd-list" }, ...(cmdsEl.length ? cmdsEl : [el("span", { class: "muted small" }, "—")])),
    h3("cfg.cp.title"), ...jdPanelEl(),
    h3("cfg.lf.view"),
    el("label", { class: "ft-prop" }, el("span", null, t("cfg.lf.period")), period),
    chk(!!p.date_only, t("cfg.lf.date_only"), (on) => { p.date_only = on; jdChanged(); }),
    p.summary ? el("div", { class: "muted small" }, t("cfg.lf.summary_note", { reg: p.summary.register })) : null);
}

async function jdSave() {
  const me = jd;
  if (!(await objectSend(me, () => jd === me, "journal", jdProps))) return;
  setStatus(t("cfg.ft.saved"), "ok");
  jdRenderBar();
}

// --- Buyruqlar paneli muharriri (0.31) ---------------------------------------
// Tugmalar röyxati jonli formadan (iframe oxirgi yozuvni oçadi va mavjud tugmalarni `irmoq-cmd-list` bilan yuboradi):
// körinadimi, "Ещё" menyusidami, tartibi. Saqlaş - command_panel (umumiy obyekt API).

let cp = null; // {kind, name, cmds:[{key,label}], order:[key], hidden:Set, more:Set, titles:{key:{til:matn}}, frame, dirty}

// Tugma sinonimi (0.32, command_panel.titles; 1C buyruq "Заголовок"): ✎ bosilsa 4 tilda matn maydonlari oçiladi.
// Bo'ş - standart matn (obyekt sinonimi). titles[key] bo'şasa - kalit öçiriladi.
const PANEL_LANGS = ["ru", "uz-Cyrl", "uz-Latn", "en"];
const panelTitleOpen = new Set();
const panelTitleOf = (titles, key) => { const sy = titles[key]; return sy && (sy[i18n.lang] || sy.en || Object.values(sy).find(Boolean)); };
function panelTitleRow(titles, key, defLabel, onChange) {
  const custom = panelTitleOf(titles, key);
  const name = el("span", { class: "cp-label" + (custom ? " cp-custom" : ""), title: key }, custom || defLabel);
  const pen = el("button", { type: "button", class: "fd-mini", title: t("cfg.cp.rename") }, "✎");
  pen.addEventListener("click", () => { if (panelTitleOpen.has(key)) panelTitleOpen.delete(key); else panelTitleOpen.add(key); onChange(false); });
  let editor = null;
  if (panelTitleOpen.has(key)) {
    editor = el("div", { class: "cp-titles" }, el("div", { class: "muted small" }, t("cfg.cp.key") + ": " + key),
      ...PANEL_LANGS.map((lg) => {
        const inp = el("input", { type: "text", value: (titles[key] || {})[lg] || "", placeholder: defLabel });
        inp.addEventListener("change", () => {
          const sy = { ...(titles[key] || {}) };
          if (inp.value.trim()) sy[lg] = inp.value.trim(); else delete sy[lg];
          if (Object.keys(sy).length) titles[key] = sy; else delete titles[key];
          onChange(true);
        });
        return el("label", { class: "ft-prop" }, el("span", null, lg), inp);
      }));
  }
  return { name, pen, editor };
}

async function openCmdPanelDesigner(kind, name) {
  const obj = await dzGet(`/api/v1/configurator/object/${kind}/${enc(name)}`);
  if (!obj) return;
  const cur = (obj.props && obj.props.command_panel) || {};
  cp = { kind, name, was: obj.props, cmds: cpKnown(kind, name), order: (cur.order || []).slice(), hidden: new Set(cur.hidden || []), more: new Set(cur.more || []), titles: JSON.parse(JSON.stringify(cur.titles || {})), frame: null, dirty: false };
  $editorHost.hidden = true;
  $formDesigner.hidden = false;
  cpRender(true);
}

// cpKnown — barça mumkin bo'lgan tugmalar (holatdan qat'iy nazar): standartlar, form_commands, bosma şakllar,
// "asosida kiritiş" maqsadlari. Jonli formadan kelgan röyxat yorliqlarni aniqlaştiradi.
function cpKnown(kind, name) {
  const syn = (o) => (o && o.synonyms && (o.synonyms[i18n.lang] || o.synonyms.ru)) || (o && (o.title || o.name)) || "";
  const std = kind === "document" ? ["save", "post", "post_close", "unpost", "mark", "copy", "attachments", "history", "structure", "moves", "list"] : ["save", "list", "mark", "attachments", "history"];
  const out = std.map((k) => ({ key: k, label: t("cfg.cp.k_" + k) }));
  const prints = (o) => (o.print_forms || []).map((pf) => ({ key: "print:" + pf.name, label: t("cfg.cp.print") + ": " + (((pf.translations || {})[i18n.lang] || {}).title || pf.title || pf.name) }));
  if (kind === "document") {
    const docs = (state.meta && state.meta.documents) || [];
    const d = docs.find((x) => x.name === name) || {};
    for (const c of d.form_commands || []) if (c.button !== false) out.push({ key: "cmd:" + c.name, label: syn(c) });
    out.push(...prints(d));
    for (const tg of docs.filter((x) => (x.based_on || []).includes(name))) out.push({ key: "based_on:" + tg.name, label: t("cfg.cp.based_on") + ": " + syn(tg) });
  } else out.push(...prints(metaObj(kind, name) || {}));
  return out;
}

// Fayldagi, lekin hali (yoki yaşirilgani uçun) formadan kelmagan tugma ham qoladi: aks holda saqlaşda uning sozlamasi yöqolardi.
function cpOrder() {
  const out = [...new Set([...cp.order, ...cp.hidden, ...cp.more, ...Object.keys(cp.titles)])];
  for (const k of cp.cmds.map((c) => c.key)) if (!out.includes(k)) out.push(k);
  return out;
}

function cpValue() {
  const order = cpOrder();
  const titles = Object.fromEntries(Object.entries(cp.titles).filter(([k]) => order.includes(k)));
  return { order, hidden: order.filter((k) => cp.hidden.has(k)), more: order.filter((k) => cp.more.has(k)), titles };
}

function cpSend() {
  if (!cp || !cp.frame || !cp.frame.contentWindow) return;
  cp.frame.contentWindow.postMessage({ type: "irmoq-form", group: cp.kind + "s", name: cp.name, patch: { command_panel: cpValue() } }, location.origin);
}

let cpListHost = null, cpBarHost = null;
function cpRender(first) {
  if (first) {
    cp.frame = el("iframe", { class: "ft-frame", src: `/#/formpreview/cmd-${cp.kind}/${enc(cp.name)}`, title: t("cfg.ft.preview") });
    cpBarHost = el("div");
    cpListHost = el("div", { class: "ft-left" });
    $formDesigner.replaceChildren(cpBarHost, el("div", { class: "ft-main lf-main" }, cpListHost, el("div", { class: "ft-center" }, cp.frame)));
  }
  cpBarHost.replaceChildren(el("div", { class: "ft-bar" },
    el("button", { type: "button", class: "primary", onclick: cpSave }, t("cfg.save")),
    el("button", { type: "button", onclick: async () => {
      if (!confirm(t("cfg.cp.reset_q"))) return;
      const me = cp;
      if (!(await designerWipe(() => objectSend(me, () => cp === me, me.kind, () => ({ command_panel: null }))))) return;
      cp.order = []; cp.hidden = new Set(); cp.more = new Set(); cp.titles = {}; setStatus(t("cfg.ft.saved"), "ok"); cpRender(false); cpSend();
    } }, t("cfg.cp.reset")),
    el("span", { class: "muted small" }, cp.dirty ? " ● " + t("cfg.ft.unsaved") : ""),
    el("span", { class: "muted small ft-what" }, t("cfg.cp.hint"))));
  const order = cpOrder();
  const label = new Map(cp.cmds.map((c) => [c.key, c.label]));
  cpListHost.replaceChildren(el("div", { class: "ft-h" }, t("cfg.cp.title")),
    el("div", { class: "cp-head muted small" }, el("span", null, t("cfg.cp.visible")), el("span", null, t("cfg.cp.in_more"))),
    ...(order.length ? order.map((k, i) => {
      const vis = el("input", { type: "checkbox", checked: !cp.hidden.has(k), title: t("cfg.cp.visible") });
      vis.addEventListener("change", () => { if (vis.checked) cp.hidden.delete(k); else cp.hidden.add(k); cpChanged(); });
      const mo = el("input", { type: "checkbox", checked: cp.more.has(k), title: t("cfg.cp.in_more") });
      mo.addEventListener("change", () => { if (mo.checked) cp.more.add(k); else cp.more.delete(k); cpChanged(); });
      const move = (d) => () => { const o = cpOrder(); const j = i + d; if (j < 0 || j >= o.length) return; [o[i], o[j]] = [o[j], o[i]]; cp.order = o; cpChanged(); };
      const tr = panelTitleRow(cp.titles, k, label.get(k) || k, (changed) => { if (changed) cpChanged(); else cpRender(false); });
      return el("div", { class: "cp-item" }, el("div", { class: "ft-colrow" }, vis, mo, tr.name, tr.pen,
        el("button", { type: "button", class: "fd-mini", disabled: i === 0, onclick: move(-1) }, "↑"),
        el("button", { type: "button", class: "fd-mini", disabled: i === order.length - 1, onclick: move(1) }, "↓")), tr.editor);
    }) : [el("div", { class: "muted small" }, t("cfg.loading"))]),
    el("div", { class: "muted small", style: "margin-top: 8px" }, t("cfg.cp.state_note")));
}

function cpChanged() { cp.dirty = true; cpRender(false); cpSend(); }

async function cpSave() {
  const me = cp;
  if (!me.dirty) return;
  if (!(await objectSend(me, () => cp === me, me.kind, () => ({ command_panel: cpValue() })))) return;
  setStatus(t("cfg.ft.saved"), "ok");
  cpRender(false);
}

window.addEventListener("message", (e) => {
  if (!cp || e.origin !== location.origin || !e.data || e.source !== (cp.frame && cp.frame.contentWindow)) return;
  if (e.data.type === "irmoq-form-ready") cpSend();
  if (e.data.type === "irmoq-cmd-list") {
    // Yaşirilganlar iframe'da yo'q - avvalgi röyxatdagilarni saqlab qolamiz.
    const prev = new Map(cp.cmds.map((c) => [c.key, c]));
    for (const c of e.data.cmds || []) prev.set(c.key, c);
    const keys = [...prev.keys()].join("|");
    if (keys !== cp.cmds.map((c) => c.key).join("|")) { cp.cmds = [...prev.values()]; cpRender(false); }
  }
});

// Faollik signali (app.js bilan bir xil): Konfigurator tab'i oçiq turganida dastur yopilmaydi.
setInterval(() => { fetch("/healthz", { cache: "no-store" }).catch(() => {}); }, 60000);
