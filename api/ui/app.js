"use strict";
// IRMOQ o'rnatilgan veb-interfeysi (2026-09-14).
//
// Butun interfeys sxemadan quriladi: GET /api/v1/metadata javobidagi maydon
// ta'riflari (tur, uzunlik, havola) bo'yicha menyu, jadval va formalar
// avtomatik chiziladi — sxemaga yangi spravochnik/hujjat qo'shilganda bu
// faylni o'zgartirish kerak emas. Faqat mavjud JSON API chaqiriladi, biznes
// qoida yo'q.
//
// Xavfsizlik: serverdan kelgan matn DOM'ga FAQAT textContent / DOM tugunlari
// orqali qo'yiladi (innerHTML ishlatilmaydi).
//
// Pul/miqdor: decimal qiymatlar butun yo'l davomida MATN bo'lib qoladi
// (JavaScript Number'ga aylantirilmaydi).
//
// Vaqt: timestamp "devor soati" sifatida ko'rsatiladi va yuboriladi
// (kiritilgan 2026-09-14 10:00 -> "2026-09-14T10:00:00Z") — brauzer vaqt
// zonasi bo'yicha siljitilmaydi, sana hech qachon kunga siljimaydi.

const $main = document.getElementById("main");
const $nav = document.getElementById("nav");
const $toast = document.getElementById("toast");

const state = {
  meta: null,
  refLbl: new Map(), // "katalog/id" -> nom (tanlov maydoni keshi, 2026-12-01)
  sub: "", // joriy podsistema (2026-12-01): "" — bosh sahifa, "__other" — bo'limga kirmaganlar
  refs: new Map(), // spravochnik nomi -> Promise<Map<id, nom>>
  renderSeq: 0,
  groupResult: null, // guruhlab ötkaziş xulosasi: {key: "document/<nom>", action, res, sel, node} (groupResult())
  openedForm: "", // on_open bajarilgan oçiq hujjat formasi ("<nom>/<id>"): saqlaşdan keyingi qayta çiziş oçiş emas
  flash: null, // keyingi chizishda ko'rsatiladigan xato (sahifa almashganda yo'qolmasin)
  calc: new Map(), // hisob-kitob registri davr filtri: nom -> {from, to}
  turnover: new Map(), // aylanma-saldo sozlamalari: registr nomi -> {from,to,account,by,hideZero}
  regAsOf: new Map(), // registr qoldig'i sanasi (ISO) — registr nomi -> qiymat (bo'sh: hozirgacha)
  ledgerAsOf: new Map(), // aylanma-saldo sanasi (ISO): buxgalteriya registri nomi -> qiymat
  regTurnover: new Map(), // registr "qoldiq va aylanmalar" sozlamalari: registr nomi -> {from,to,hideZero,period,by}
  pages: new Map(), // ro'yxat kaliti -> sahifa raqami (0 dan), qarang pagedQuery
  listQ: new Map(), // ro'yxat kaliti -> qidiruv matni (2026-12-01, server `?q=`)
  listF: new Map(), // hujjatlar ro'yxati filtri (2026-12-01): {posted, from, to, ref}
  listCols: new Map(), // ro'yxat ustunlari sozlamasi (B25): ro'yxat kaliti -> {order, hidden}
  listViews: new Map(), // B79: ro'yxat kaliti -> {mode: list|tree|tiles, panel: bool}
  treeOpen: new Map(), // B79: daraxt ko'rinishida ochiq guruhlar (ro'yxat kaliti -> Set)
  panelSel: new Map(), // B79: röyxatda tanlangan yozuv (ro'yxat kaliti -> id)
  nav: { user: {}, shared: {} }, // B81: menyu sozlamalari (shaxsiy va hamma uchun)
  catGroup: new Map(), // ierarxik ma'lumotnoma: ro'yxat kaliti -> joriy guruh id (2026-12-01)
  pageKey: "",
  showDeleted: false, // ma'lumotnoma va vazifalarda o'chirishga belgilanganlarni ham ko'rsatish (2026-09-18)
  showDeletedDocs: localStorage.getItem("irmoq_hide_marked_docs") !== "1", // hujjatlarda standart - ha (0.60.1, 1C kabi)
  charts: new Map(), // hisoblar rejasi nomi -> Promise<hisoblar ro'yxati> (2026-09-18)
};

const enc = encodeURIComponent;

// ---------------------------------------------------------------------------
// Tillar (2026-09-19, qarang CLAUDE.md "Til (i18n)"): interfeys matni kalit
// bo'yicha katalogdan olinadi. Katalog GET /api/v1/i18n/<til>.json (yadro +
// sxema papkasidagi til paketi). Zanjir: tanlangan til -> en -> kalitning o'zi.
// O'rinbosarlar {nom}. Identifikatorlar (kind, maydon nomlari) tarjima qilinmaydi.
// ---------------------------------------------------------------------------

const i18n = { lang: "ru", cat: {}, en: {}, languages: [] };

function t(key, params) {
  let s = i18n.cat[key];
  if (s === undefined) s = i18n.en[key];
  if (s === undefined) s = key;
  if (params) s = s.replace(/\{(\w+)\}/g, (m, k) => (k in params ? String(params[k]) : m));
  return s;
}

async function initI18n() {
  let idx = { default: "ru", languages: [] };
  try {
    const r = await fetch("/api/v1/i18n");
    if (r.ok) idx = await r.json();
  } catch (err) { /* aloqa yo'q — ru/kalit bilan davom etamiz */ }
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

// lbl — metadata obyektining ko'rinadigan nomi ({name, synonyms, title?}):
// tanlangan til -> en -> title -> identifikator (2026-09-19, `synonyms:`).
// Identifikator faqat zaxira: kod, YAML va API doim identifikator bilan ishlaydi.
function lbl(o) { return lblIn(o, i18n.lang); }
// lblIn - nom berilgan tilda. Alohida funksiya: names.map(lbl) ikkinçi argument qilib tartib raqamini uzatadi.
function lblIn(o, lang) {
  if (!o) return "";
  const sy = o.synonyms;
  const own = (sy && (sy[lang] || sy.en)) || o.title || o.name;
  return own || (sy && Object.values(sy).find(Boolean)) || ""; // dastur nomida title ham, name ham yöq: bor tildagisi (O207)
}

// secLbl (2026-12-06) — tabel qismi nomi: sinonim (til -> en); yo'q bo'lsa identifikator emas, "Табличная часть"
// (hujjatda bir nechta nomsiz qism bo'lsa - ajratish uchun identifikator qavsda).
function secLbl(sec) {
  const sy = sec && sec.synonyms;
  const own = sy && (sy[i18n.lang] || sy.en);
  if (own) return own;
  const doc = ((state.meta && state.meta.documents) || []).find((d) => (d.sections || []).includes(sec));
  const unnamed = ((doc && doc.sections) || []).filter((x) => !(x.synonyms && (x.synonyms[i18n.lang] || x.synonyms.en)));
  return unnamed.length > 1 ? `${t("doc.section")} (${sec.name})` : t("doc.section");
}

// valLbl — enum qiymati / hujjat holati nomi (`value_synonyms` / `state_synonyms`):
// til -> en -> qiymatning o'zi.
function valLbl(syn, v) {
  const s = syn && syn[v];
  return (s && (s[i18n.lang] || s.en)) || String(v);
}

// metaLbl — nomi bo'yicha (metadata guruhidan) ko'rinadigan nom.
function metaLbl(group, name) {
  const m = state.meta || {};
  const o = [...(m[group] || []), ...((m.feature_hidden || {})[group] || [])].find((x) => x.name === name);
  return o ? lbl(o) : name;
}

// subLbl - subkonto turi nomi (sinonim yoki ma'lumotnoma nomi, qarang /metadata subconto_types).
function subLbl(name) { return metaLbl("subconto_types", name); }
const subList = (names) => (names || []).map(subLbl).join(", ");

// Masshtab (B35, 2026-12-01): butun interfeys CSS `zoom` bilan kattalashtiriladi/kichraytiriladi — platforma
// darajasida, har qanday konfiguratsiyada; tanlov brauzerda (irmoq_zoom) eslab qolinadi. Ctrl+= / Ctrl+- / Ctrl+0.
const ZOOM_STEPS = [70, 80, 90, 100, 110, 125, 150, 175, 200];
let zoomPct = ZOOM_STEPS.includes(Number(localStorage.getItem("irmoq_zoom"))) ? Number(localStorage.getItem("irmoq_zoom")) : 100;
const zoomFactor = () => zoomPct / 100;
function applyZoom() {
  document.documentElement.style.zoom = zoomPct === 100 ? "" : String(zoomPct / 100);
  const v = document.querySelector("#zoom .zoom-val");
  if (v) v.textContent = zoomPct + "%";
}
function setZoom(pct) {
  zoomPct = pct;
  try { localStorage.setItem("irmoq_zoom", String(pct)); } catch (err) { /* private rejim */ }
  applyZoom();
}
const zoomStep = (dir) => {
  const i = ZOOM_STEPS.indexOf(zoomPct);
  setZoom(ZOOM_STEPS[Math.min(Math.max(i + dir, 0), ZOOM_STEPS.length - 1)]);
};
function setupZoom() {
  const box = document.getElementById("zoom");
  if (!box) return;
  const out = h("button", { type: "button", title: t("zoom.out") + " (Ctrl+-)", onclick: () => zoomStep(-1) }, "−");
  const val = h("button", { type: "button", class: "zoom-val", title: t("zoom.reset") + " (Ctrl+0)", onclick: () => setZoom(100) }, zoomPct + "%");
  const inn = h("button", { type: "button", title: t("zoom.in") + " (Ctrl+=)", onclick: () => zoomStep(1) }, "+");
  box.replaceChildren(out, val, inn);
  box.hidden = false;
  applyZoom();
}
applyZoom();

// Mavzu (B27, 2026-12-01): tizimdagidek (standart) / yorug' / qorong'i. Tanlov brauzerda (irmoq_theme) eslab
// qolinadi; majburiy mavzu html[data-theme] bilan beriladi, "tizimdagidek"da atribut olib tashlanadi va CSS
// prefers-color-scheme'ga ergashadi. Birinchi chizishdan oldin qo'llanadi (yaltirash bo'lmasligi uchun).
const THEMES = ["system", "light", "dark"];
let themeMode = (() => { try { const v = localStorage.getItem("irmoq_theme"); return THEMES.includes(v) ? v : "system"; } catch (err) { return "system"; } })();
function applyTheme() {
  if (themeMode === "system") document.documentElement.removeAttribute("data-theme");
  else document.documentElement.dataset.theme = themeMode;
}
applyTheme();
function renderThemeButton() {
  const btn = document.getElementById("theme");
  if (!btn) return;
  const ic = themeMode === "light" ? "sun" : themeMode === "dark" ? "moon" : "monitor";
  const label = t("theme." + themeMode);
  btn.title = label;
  btn.setAttribute("aria-label", label);
  btn.dataset.mode = themeMode;
  btn.replaceChildren(icon(ic));
  btn.hidden = false;
}
function setTheme(mode) {
  themeMode = mode;
  try { localStorage.setItem("irmoq_theme", mode); } catch (err) { /* private rejim */ }
  applyTheme();
  renderThemeButton();
}
function setupTheme() {
  const btn = document.getElementById("theme");
  if (!btn) return;
  btn.onclick = () => setTheme(THEMES[(THEMES.indexOf(themeMode) + 1) % THEMES.length]);
  renderThemeButton();
}
// Rang sxemasi va hujjat tugmalari joyi (2026-12-06): app.yaml `ui:` standarti -> administrator
// (settings/shared/ui/*) -> foydalanuvchi (settings/user/ui/*). Natija brauzerda keshlanadi (irmoq_scheme)
// va sahifa ochilishi bilan qo'llanadi - ranglar "sakramaydi". Yorug'/qorong'i rejim (data-theme) alohida.
const uiPrefs = { theme: "daftar", form_actions: "panel", density: "normal", number: { group: "", decimal: "", zeros: "hide" }, shared: {}, user: {} };
function applyScheme(name) {
  if (!name || name === "default") document.documentElement.removeAttribute("data-scheme");
  else document.documentElement.dataset.scheme = name;
}
// Zichlik (2026-12-08, app.yaml `ui.density`): compact - html[data-density="compact"] (style.css oxirida).
function applyDensity(name) {
  if (name === "compact") document.documentElement.dataset.density = "compact";
  else document.documentElement.removeAttribute("data-density");
}
try { applyScheme(localStorage.getItem("irmoq_scheme") || "daftar"); applyDensity(localStorage.getItem("irmoq_density") || ""); } catch (err) { /* private rejim */ }
function effectiveUI() {
  const ui = (state.meta && state.meta.ui) || {};
  const pick = (key, list, def) => [uiPrefs.user[key], uiPrefs.shared[key], ui[key]].find((v) => v && (list || []).includes(v)) || def;
  uiPrefs.theme = pick("theme", ui.themes, "daftar");
  uiPrefs.form_actions = pick("form_actions", ui.form_actions_values, "panel");
  uiPrefs.density = pick("density", ui.densities, "normal");
  // Sonlar ko'rinishi (2026-12-07): bo'sh group/decimal - interfeys tilining namunasi.
  uiPrefs.number = {
    group: pick("number_group", ui.number_groups, ""),
    decimal: pick("number_decimal", ui.number_decimals, ""),
    zeros: pick("number_zeros", ui.number_zeros_values, "hide"),
  };
  applyScheme(uiPrefs.theme);
  applyDensity(uiPrefs.density);
  try { localStorage.setItem("irmoq_scheme", uiPrefs.theme); localStorage.setItem("irmoq_density", uiPrefs.density); } catch (err) { /* private rejim */ }
}
async function loadUIPrefs() {
  const get = (path) => api("GET", path).then((v) => v || {}, () => ({}));
  const [st, sf, sn, sd, ut, uf, un, ud, br] = await Promise.all([
    get("/api/v1/settings/shared/ui/theme"), get("/api/v1/settings/shared/ui/form_actions"), get("/api/v1/settings/shared/ui/number"), get("/api/v1/settings/shared/ui/density"),
    get("/api/v1/settings/user/ui/theme"), get("/api/v1/settings/user/ui/form_actions"), get("/api/v1/settings/user/ui/number"), get("/api/v1/settings/user/ui/density"),
    get("/api/v1/settings/shared/ui/branding"),
  ]);
  uiPrefs.branding = br;
  const num = (n) => ({ number_group: n.group, number_decimal: n.decimal, number_zeros: n.zeros });
  uiPrefs.shared = { theme: st.theme, form_actions: sf.form_actions, density: sd.density, ...num(sn) };
  uiPrefs.user = { theme: ut.theme, form_actions: uf.form_actions, density: ud.density, ...num(un) };
  effectiveUI();
}

document.addEventListener("keydown", (e) => {
  if (!(e.ctrlKey || e.metaKey) || e.altKey) return;
  if (e.key === "=" || e.key === "+" || e.code === "NumpadAdd") { e.preventDefault(); zoomStep(1); }
  else if (e.key === "-" || e.code === "NumpadSubtract") { e.preventDefault(); zoomStep(-1); }
  else if (e.key === "0" || e.code === "Numpad0") { e.preventDefault(); setZoom(100); }
});

// langMenuBlock - "Система" menyusidagi til tanlagichi (2026-12-01: yuqori paneldan shu yerga ko'chdi).
function langMenuBlock() {
  const sel = document.getElementById("lang");
  sel.hidden = false;
  return h("div", { class: "sys-lang" }, h("span", { class: "muted small" }, t("app.language")), sel);
}

function setupLanguageSelect() {
  const sel = document.getElementById("lang");
  if (!sel) return;
  sel.setAttribute("aria-label", t("app.language"));
  sel.replaceChildren(...i18n.languages.map((l) => h("option", { value: l.tag }, l.name)));
  sel.value = i18n.lang;
  sel.addEventListener("change", () => {
    try { localStorage.setItem("irmoq_lang", sel.value); } catch (err) { /* private rejim */ }
    location.reload();
  });
}


// ---------------------------------------------------------------------------
// DOM yordamchilari
// ---------------------------------------------------------------------------

function h(tag, props, ...children) {
  const el = document.createElement(tag);
  if (props) {
    for (const [k, v] of Object.entries(props)) {
      if (v === undefined || v === null || v === false) continue;
      if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
      else if (k === "class") el.className = v;
      else if (k === "value") el.value = v;
      else if (k === "checked") el.checked = v;
      else el.setAttribute(k, v === true ? "" : v);
    }
  }
  for (const c of children.flat(Infinity)) {
    if (c === null || c === undefined || c === false) continue;
    el.append(c instanceof Node ? c : String(c));
  }
  return el;
}

// hotkey — tugmani klaviatura yorlig'i bilan belgilaydi (Ctrl+S: "save", Ctrl+Enter: "post").
function hotkey(name, btn) {
  btn.dataset.hotkey = name;
  btn.title = name === "save" ? "Ctrl+S" : "Ctrl+Enter";
  return btn;
}

function go(path, replace) {
  dirtyGuard = null; // dasturning o'zi (saqlash, nusxa) — ogohlantirishsiz
  const hash = "#/" + path.split("/").map(enc).join("/");
  const isNew = /\/new(\?[^/]*)?$/;
  if (isNew.test(location.hash) && !isNew.test(hash)) pendingTabClose = location.hash; // saqlandi - «yangi» yorliği yopiladi (D-L4)
  if (replace) location.replace(hash);
  else location.hash = hash;
}

function pageHead(title, kicker, ...actions) {
  return h("div", { class: "page-head" },
    h("div", null, h("div", { class: "kicker" }, kicker), h("h1", null, title)),
    h("div", { class: "actions" }, actions));
}

// listHead - röyxatlarning umumiy tepa qismi (0.59, 1C kabi): sarlavha ostida buyruqlar qatori - çapda asosiy
// buyruqlar (birinçisi yaratiş), öngda qidiruv va köriniş, kam işlatiladigani "Yana" menyusida.
function listHead(title, kicker, { left = [], right = [], more = [] }) {
  return h("div", { class: "page-head list-head" },
    h("div", null, h("div", { class: "kicker" }, kicker), h("h1", null, title)),
    h("div", { class: "actions list-cmd" }, left, h("span", { class: "spacer" }), right, dropMenu(t("form.more"), more, true)));
}

// --- Xato körsatiş (0.58, 1C kabi): Error.message - oddiy tildagi sabab, Error.tech - texnik matn va E-XXXXXX kodi
// («Batafsil» ostida), Error.el yoki Error.field - xato tegişli maydon (forma uni belgilaydi). ---

// errText - foydalanuvçiga körinadigan matn. Brauzerning öz xatosi (TypeError...) ham texnik matn hisoblanadi.
function errText(err) {
  if (!(err instanceof Error)) return String((err && err.message) || err);
  return err.name === "Error" ? err.message : t("errmsg.unknown");
}

function errTech(err) {
  const lines = (err && err.tech) || (err instanceof Error && err.name !== "Error" ? [`${err.name}: ${err.message}`] : []);
  return lines.length ? h("details", { class: "err-tech" }, h("summary", null, t("doc.group_details")), h("div", { class: "small" }, lines.join("\n"))) : null;
}

function errorBox(err) {
  return h("div", { class: "alert err" }, h("span", { class: "err-text" }, errText(err)),
    errAction(err), errTech(err));
}

function errAction(err) {
  return err && err.action ? [" ", h("a", { class: "err-action", href: err.action.href }, err.action.label)] : null;
}

function setError(slot, err) {
  slot.replaceChildren();
  if (err) slot.append(errorBox(err));
}

// showFormError - xatoni slot'da körsatadi va u maydonga tegişli bölsa şu maydonni belgilab, unga ötadi.
// slot.locate(err) - server xatosidagi maydon (err.field) uçun formadagi element; brauzer tekşiruvi err.el ni özi beradi.
// Bir neçta maydon böş bölsa (err.els yoki serverdan err.fields) hammasi belgilanadi, birinçisiga ötiladi.
function showFormError(slot, err) {
  const els = (err && (err.els || (err.fields && slot.locate ? err.fields.map((field) => slot.locate({ field, message: "" })).filter(Boolean) : null))) || [];
  const el = els[0] || (err && (err.el || (err.field && slot.locate ? slot.locate(err) : null))); // locate matndagi qator raqamini ham aniqlaydi
  setError(slot, err);
  if (!$toast.classList.contains("err")) $toast.hidden = true; // oldingi amalning "Saqlandi" xabari xatoga zid bölmasin
  for (const x of els.slice(1)) flagField(x);
  if (!el || !markField(el)) return;
  const r = slot.getBoundingClientRect();
  if (r.bottom <= 0 || r.top >= window.innerHeight) toast(err, "err"); // maydon pastda - sabab ekrandan çiqib ketgan
}

function clearFieldMarks() {
  for (const x of document.querySelectorAll(".field-err")) x.classList.remove("field-err");
  for (const x of document.querySelectorAll("[aria-invalid]")) x.removeAttribute("aria-invalid");
}

// markField - maydon yopiq vkladka yoki guruhda bölsa oçadi, belgilaydi va fokus qöyadi. Körinmaydigan maydon - false.
function markField(el) {
  for (let x = el.closest(".form-page"); x; x = x.parentElement.closest(".form-page")) if (x.fpShow) x.fpShow();
  for (let x = el.closest("details"); x; x = x.parentElement.closest("details")) x.open = true;
  if (!el.getClientRects().length) return false;
  const ctl = flagField(el);
  el.scrollIntoView({ block: "center" });
  ctl.focus({ preventScroll: true });
  return true;
}

// flagField - faqat belgilaydi (qiymat özgarguniça), maydonning kiritiş elementini qaytaradi.
function flagField(el) {
  const box = el.closest("td") || el;
  const ctl = el.matches("input,select,textarea") ? el : el.querySelector("input:not([type=hidden]):not([hidden]),select,textarea,[contenteditable=true]") || el;
  box.classList.add("field-err");
  ctl.setAttribute("aria-invalid", "true");
  const clear = () => { box.classList.remove("field-err"); ctl.removeAttribute("aria-invalid"); };
  for (const ev of ["input", "change"]) box.addEventListener(ev, clear, { once: true });
  return ctl;
}

// locateIn - bir qavatli forma uçun slot.locate: inputs - [[maydon, input()]].
function locateIn(group, object, inputs) {
  return (err) => {
    const f = err.field;
    const hit = f.group === group && f.object === object && inputs.find(([x]) => x.name === f.field);
    return hit ? hit[1].el : null;
  };
}

// whenShown - element sahifaga qöyilgaç (forma hali yiğilayotgan payt çaqirilsa).
function whenShown(el, fn, left = 200) {
  if (el.isConnected) fn();
  else if (left > 0) setTimeout(() => whenShown(el, fn, left - 1), 50);
}

let toastTimer = 0;
function toast(msg, kind, href) {
  const tech = msg instanceof Error ? errTech(msg) : null;
  $toast.textContent = msg instanceof Error ? errText(msg) : msg;
  if (tech) $toast.append(tech);
  // 2026-12-18: havolali bildirişnoma (notify(..., link.list(...))) - "Открыть" ilova ičidagi sahifani oçadi.
  if (href && String(href).startsWith("#/")) $toast.append(" ", h("a", { href, class: "toast-link", onclick: () => { $toast.hidden = true; } }, t("view.open")));
  $toast.className = "toast " + (kind || "ok");
  $toast.hidden = false;
  clearTimeout(toastTimer);
  const hide = () => { toastTimer = setTimeout(() => { $toast.hidden = true; }, kind === "err" || kind === "info" ? 8000 : 3000); };
  hide();
  if (tech) tech.addEventListener("toggle", () => { clearTimeout(toastTimer); if (!tech.open) hide(); }); // öqilayotganda yopilmasin
}

// showUserMessages — skriptdagi user_message(...) (2026-12-07, 1C "Сообщить"): toast'dan farqli, yopilguncha
// turadi va yangilari qo'shilib boradi (keyingi "Saqlandi" xabari ularni bosib ketmaydi).
// {text, href, warn, key}: warn - ogohlantiriş rangi; key - şu narsa haqidagi avvalgi xabar örniga qöyiladi.
// Oddiy matn - skript xabari: u turgan sahifaniki, boşqa formaga ötilganda yopiladi (moveUserMessages). Ekrandagi bilan bir xili
// qayta qöşilmaydi: ikki maydonning on_change'i bitta gapni ikki marta aytardi (O174).
function showUserMessages(list) {
  if (!Array.isArray(list) || !list.length) return;
  let box = document.getElementById("user-msgs");
  if (!box) {
    box = h("div", { id: "user-msgs", class: "user-msgs", role: "status" });
    document.querySelector(".layout").append(box); // sahifa mazmuni ostida, öz joyi bilan: tugma va ustunlarni yopmaydi
    new ResizeObserver(() => document.documentElement.style.setProperty("--umsg-h", box.offsetHeight + "px")).observe(box);
  }
  for (const m of list) {
    const page = typeof m === "string" ? pagePath() : "";
    const same = page && [...box.children].find((x) => x.msgPage && x.msgText === m);
    if (same) {
      Object.assign(same, { msgPage: page, msgAt: Date.now() });
      same.classList.remove("again");
      void same.offsetWidth; // animatsiya boşidan: xabar qaytadan kelgani bilinsin
      same.classList.add("again");
      continue;
    }
    // 2026-12-18: {text, href} - havolali bildirişnoma (notify(..., link.list(...))); bossa sahifa oçiladi, xabar yopiladi.
    const link = m && typeof m === "object" && String(m.href || "").startsWith("#/")
      ? h("a", { href: m.href, class: "toast-link", onclick: () => item.remove() }, t("view.open")) : null;
    const item = h("div", { class: "user-msg" + (m && m.warn ? " warn" : "") }, h("span", null, String(m && typeof m === "object" ? m.text : m), link ? " " : null, link),
      h("button", { type: "button", class: "icon-btn", title: t("common.close"), "aria-label": t("common.close"), onclick: () => item.remove() }, "✕"));
    if (m && m.key) item.dataset.key = m.key;
    if (page) Object.assign(item, { msgPage: page, msgText: m, msgAt: Date.now() });
    box.append(item);
  }
  while (box.children.length > 10) box.firstChild.remove();
  box.scrollTop = box.scrollHeight;
}

// pagePath - sahifa (tur, obyekt, yozuv): röyxatning отбор va sahifa raqami unga kirmaydi.
function pagePath() { return routeParts().slice(0, 3).join("/"); }

// moveUserMessages - sahifa almaşdi: skript xabarlari yopiladi. Yangi hujjat saqlanib öz manziliga ötsa (saved) hammasi qoladi,
// «Saqlaş va yopiş» kabi amaldan keyin esa hozirgina kelgani - foydalanuvçi uni hali öqimagan.
function moveUserMessages(saved) {
  const page = pagePath();
  for (const x of document.querySelectorAll("#user-msgs .user-msg")) {
    if (!x.msgPage || x.msgPage === page) continue;
    if (saved || Date.now() - x.msgAt < 3000) x.msgPage = page; else x.remove();
  }
}

// act — tugma bosilganda: xatoni tozalaydi, tugmalarni bloklaydi (ikki marta
// bosib ikki hujjat yaratib qo'ymaslik uchun), xatoni slot'da ko'rsatadi.
async function act(slot, buttons, fn) {
  const shown = slot.isConnected;
  setError(slot, null);
  clearFieldMarks();
  buttons.forEach((b) => { b.disabled = true; });
  try {
    await fn();
  } catch (err) {
    if (shown && !slot.isConnected) toast(err, "err"); // boşqa sahifaga ötilgan: xato körinmay qolmasin
    else showFormError(slot, err);
  } finally {
    buttons.forEach((b) => { b.disabled = false; });
  }
}

// writing - forma yozilayotganda maydonlari (els) yopiq turadi: şu orada yozilgani javobdan keyin forma qayta oçilganda
// jimgina yöqolardi. Klaviaturadan (Ctrl+S) boşlangan bölsa oxirgi maydon avval tasdiqlanadi - tugma bosilgandagi kabi.
async function writing(els, fn) {
  const at = document.activeElement, mine = els.some((e) => e.contains(at));
  const lock = (on) => { for (const e of els) e.inert = on; };
  if (mine) at.blur();
  lock(true);
  try {
    await fn();
    if (dirtyGuard) lock(false); // forma qoldi (amal bekor qilindi); aks holda örniga yangisi oçilyapti (formDone)
  } catch (err) {
    lock(false);
    if (mine && at.isConnected && document.activeElement === document.body && !at.matches(".ref-text")) at.focus({ preventScroll: true });
    throw err;
  }
}

// formDone - forma amali (saqlaş, ötkaziş, belgilaş) tugagandagi qadam. Sekin javobgaça boşqa sahifaga ötilgan bölsa u yerga
// tegilmaydi: qayta çizişda yangi formada yozilgani yöqolardi. Şu hujjatning özi qayta oçilgan bölsa - yangilaş taklif qilinadi.
function formDone(slot, id) {
  const at = location.hash, [kind, name] = routeParts();
  return (next) => {
    if (location.hash !== at) { liveRefreshList(kind, name); return; } // röyxat amal tugamasidan oldingi holatda qolmasin
    if (!slot.isConnected) { if (id) liveStaleBanner(); return; }
    dirtyGuard = null;
    next();
  };
}

// ---------------------------------------------------------------------------
// API
// ---------------------------------------------------------------------------

// B72: shu brauzer yorlig'ining belgisi (jonli hodisalarda o'z o'zgarishini ajratish uchun).
const CLIENT_ID = "c" + Math.random().toString(36).slice(2, 12) + Date.now().toString(36);

// Foydalanuvçi emas, sahifaning özi yuborgan sörov (forma taymeri va uning ortidan ketadiganlari): sessiya muddatini
// uzaytirmaydi va kiriş oynasini oçmaydi. bg.messages berilsa xabarlar darhol körsatilmaydi, çaqiruvçiga qaytadi; bg.signal -
// sörovni uziş uçun (AbortSignal), bg.limit - eng köp kutiş (ms; kiriş oynasidan keyingi qayta sörovda boşidan sanaladi);
// bg.user - foydalanuvçining öz sörovi, faqat uzişi bor; bg.key - takroriy sörov kaliti (Idempotency-Key).
let apiQuiet = false;
// quietly - fn ichida (kutişsiz) yuborilgan hamma sörov fon sörovi bölib ketadi: yangi havola nomi, rasm, formula hisobi.
function quietly(fn, quiet = true) {
  const was = apiQuiet;
  apiQuiet = was || quiet;
  try { return fn(); } finally { apiQuiet = was; }
}
// timerLimit - taymer sörovi va formula hisobi eng köpi bilan şunça kutiladi (ms): javobsiz qolgan sörov formadagi boşqa
// taymerlarni töxtatib qöymasin.
let timerLimit = 60000;
// computeSlow - formula hisobi şunça vaqtda (ms) javob bermasa yiqilgan sanaladi: buyruq va taymer uni kutmaydi, sörovning özi davom etadi.
let computeSlow = 10000;
const sleep = (ms) => new Promise((done) => setTimeout(done, ms));
// noAnswer - server natijani aytolmadi (aloqa, muddat, kiriş, ichki xato): qiymat töğri bölişi mumkin, qayta söralsa çiqadi.
// Qolgan xatolar - serverning javobi: qiymat yoki skript notöğri.
const noAnswer = (err) => !!err.offline || [401, 408, 429].includes(err.status) || err.status >= 500;

// RawBody - tayyor JSON matni: qölda yozilgan sonlar JSON.parse'dan ötib yaxlitlanmaydi (sörov konsoli).
class RawBody { constructor(text) { this.text = text; } }
// exactInt - 2^53 dan katta butun son matn bölib qoladi: JS soni uni yaxlitlardi. Eski brauzerda c yöq - avvalgidek.
function exactInt(k, v, c) { return typeof v === "number" && !Number.isSafeInteger(v) && c && /^-?\d+$/.test(c.source) ? c.source : v; }

async function api(method, path, body, bg) {
  if (!bg && apiQuiet) bg = {};
  const quiet = !!bg && !bg.user;
  const opts = { method, headers: {} };
  const token = localStorage.getItem("irmoq_token");
  if (token) opts.headers["Authorization"] = "Bearer " + token;
  opts.headers["Accept-Language"] = i18n.lang; // skript xabari (reject, user_message) interfeys tilida
  opts.headers["X-Irmoq-Client"] = CLIENT_ID; // B72: o'z o'zgarishimiz jonli hodisada qaytib kelmasin
  if (quiet) opts.headers["X-Irmoq-Background"] = "1";
  if (bg && bg.key) opts.headers["Idempotency-Key"] = bg.key; // takrorlangan sörov ikkinçi yozuv yaratmaydi
  if (bg && (bg.signal || bg.limit)) opts.signal = bg.signal || AbortSignal.timeout(bg.limit);
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = body instanceof RawBody ? body.text : JSON.stringify(body);
  }
  const offline = () => Object.assign(new Error(t("errors.no_connection")), { offline: true });
  let resp, text;
  try {
    resp = await fetch(path, opts);
  } catch (err) {
    throw offline();
  }
  const hdrMsgs = resp.headers.get("X-Irmoq-Messages");
  if (hdrMsgs) {
    try {
      const msgs = JSON.parse(decodeURIComponent(hdrMsgs.replace(/\+/g, " ")));
      if (bg && bg.messages) bg.messages.push(...msgs); else showUserMessages(msgs);
    } catch { /* buzilgan sarlavha - e'tiborsiz */ }
  }
  try { text = await resp.text(); } catch { throw offline(); } // javob yarim yölda uzildi
  let data = null;
  if (text) {
    try { data = JSON.parse(text, path === "/api/v1/query" ? exactInt : undefined); } catch (err) { data = text; }
  }
  if (resp.status === 401 && data && data.code === "auth_required" && !quiet) {
    if (await loginDialog()) return api(method, path, body, bg); // kirgach so'rovni qaytadan yuboramiz
  }
  if (!resp.ok) {
    const err = await apiError(data, resp.status);
    err.status = resp.status;
    if (err.incident) rememberIncident(err.incident, method, path, err.message);
    throw err;
  }
  return data;
}

// Xato kodlari (B47): har bir server xatosi `E-XXXXXX` kodi bilan keladi; shu seansdagi oxirgi kodlar
// "Сообщить об ошибке" formasida tanlash uchun saqlanadi (sessionStorage, 20 ta).
function sessionIncidents() {
  try { return JSON.parse(sessionStorage.getItem("irmoq_incidents") || "[]"); } catch { return []; }
}
function rememberIncident(code, method, path, message) {
  const list = sessionIncidents().filter((x) => x.code !== code);
  list.unshift({ code, method, path: String(path).split("?")[0], message, at: new Date().toISOString() });
  try { sessionStorage.setItem("irmoq_incidents", JSON.stringify(list.slice(0, 20))); } catch { /* to'la */ }
}

// apiError - server xatosini foydalanuvçi tilidagi Error'ga aylantiradi. data - xato javobi yoki natija içidagi sabab
// (qayta ötkaziş röyxati, import qatori, fon vazifasi): {error, code, detail, info, incident, unique}.
async function apiError(data, status) {
  const d = data && typeof data === "object" ? data : {};
  const x = await explainError(d, status);
  const err = new Error(x.text);
  err.tech = x.tech;
  err.field = (d.info && d.info.field) || null;
  err.phone = (d.info && d.info.phone) || "";
  err.fields = (d.info && d.info.fields) || null; // töldirilmagan maydonlar (incomplete_document)
  err.incident = d.incident;
  err.code = d.code;
  // Sababni tuzatadigan sahifa: qayta ötkazişni faqat administrator qiladi.
  const admin = ((state.meta || {}).me || {}).admin;
  // Navbat töxtagan: yetmayotgan qoldiq undagi ötkazilmagan kirimlardan bölişi mumkin. status - amalning öz javobi, qayta ötkaziş
  // sahifasidagi sabablar emas.
  const queue = d.code === "repost_stopped" || (status && state.repostStopped && d.info && (d.info.shortage || d.info.shortages));
  if (queue && d.code !== "repost_stopped") err.message += "\n" + t("errmsg.queue_stopped") + ". " + queueAdvice();
  if (queue && admin) err.action = { href: "#/repost", label: t("nav.repost") };
  if (d.info && d.info.sequence_from && admin) err.action = { href: "#/repost" + (d.info.sequence_to ? "?to=" + enc(d.info.sequence_to) : ""), label: t("nav.repost") };
  if (d.code === "unposted_in_period" && admin) err.action = { href: "#/repost", label: t("nav.repost") }; // navbatda boşqalari ham bölişi mumkin
  err.body = data; // to'liq javob (masalan import qator xatolari)
  return err;
}

// queueAdvice - töxtagan navbatni kim davom ettiradi.
function queueAdvice() {
  return t(((state.meta || {}).me || {}).admin ? "errmsg.queue_continue" : "errmsg.contact_admin");
}

// explainError - barça ekranlar uçun yagona: server xatosi -> {text, tech}. Matn `info` dan (api/errinfo.go) sinonimlar
// va maʼlumotnoma nomlari bilan, u bölmasa `err.<kod>` dan tuziladi. Serverning texnik matni (registr nomi, UUID,
// "posting: ...") hech qaçon text'ga tuşmaydi - faqat tech'da. info.restricted - texnik matnda foydalanuvçi
// körmaydigan nom bor: u ham körsatilmaydi, faqat xato kodi. reject("...") - sxema muallifining matni, özgarişsiz.
async function explainError(d, status) {
  const info = d.info || {};
  const raw = d.error || (status ? `HTTP ${status}` : "");
  let text = "";
  if (d.code === "rejected") text = raw;
  else if (info.commit) text = t("errmsg.commit_" + info.commit); // ötkazilgan hujjat tahriri: hujjat holati koddan muhimroq
  else if (info.edit) text = t("errmsg.edit_" + info.edit);
  else if (d.code === "repost_stopped") text = t("err.repost_stopped") + ". " + queueAdvice();
  else if (d.code === "unique_violation" && d.unique) text = uniqueText(d.unique);
  else if ((info.fields || []).length > 1) text = incompleteText(info.fields.map(fieldPlace), info.fields_total) || fieldErrorText(info.field);
  else if (info.field) text = fieldErrorText(info.field);
  else if (info.shortages) text = (await shortageLines(info.shortages, info.shortages_total, 10)).join("\n");
  else if (info.shortage) text = await shortageText(info.shortage);
  else if (info.document && d.code === "exchange_busy") text = t("errmsg.exchange_busy", { doc: docRefText(info.document) });
  else if (d.code === "unposted_in_period") text = info.document ? t("errmsg.unposted_in_period", { doc: docRefText(info.document) }) : t("err.unposted_in_period") + ". " + t("errmsg.contact_admin");
  else if (info.document) text = t("errmsg.later_document", { doc: docRefText(info.document) });
  else if (info.role_early) text = t("errmsg.role_lock_early", { role: lbl((state.lockRoles || []).find((x) => x.name === info.role_early) || { name: info.role_early }), lock: wallDate(info.lock_date) });
  else if (info.repost_to) text = t("errmsg.repost_beyond", { date: wallDate(info.doc_date), to: wallDate(info.repost_to) });
  else if (info.lock_date) text = t((info.lock_by_role ? "errmsg.period_locked_role" : "errmsg.period_locked") + (info.entry_date ? "_entry" : info.doc_date ? "_doc" : ""), { lock: wallDate(info.lock_date), date: wallDate(info.entry_date || info.doc_date) });
  else if (info.sequence_from) text = t("errmsg.sequence_broken", { date: wall(info.sequence_from) }) + (((state.meta || {}).me || {}).admin ? "" : ". " + t("errmsg.ask_admin"));
  else if (info.account_code) text = t("errmsg.account_code", { code: info.account_code });
  else if (info.entry) text = t("errmsg.entry_" + info.entry.reason, { account: info.entry.account, other: info.entry.other });
  else if (info.phone) text = t("errmsg.phone_" + info.phone, PHONE_WORDS);
  else if (info.credential) text = t("errmsg.credential_" + info.credential);
  else if (info.cell) text = t(info.cell.column ? "errmsg.cell_column" : "errmsg.cell_ref", { ...info.cell, max: fmtDec(info.cell.max) });
  else if (info.line) text = t("errmsg.query_at", { line: info.line, column: info.column });
  else if (info.denied) text = t("errmsg.denied_" + info.denied);
  if (!text && d.code && d.code !== "invalid_request") {
    const head = t("err." + d.code);
    if (head !== "err." + d.code) text = head;
  }
  if (text && d.detail && d.code === "external_failed") text += ": " + raw; // reject() taşqi tizim xatosi içida: error - muallif matni
  if (!text) text = t(info.restricted ? "errmsg.unknown_restricted" : "errmsg.unknown");
  const tech = [info.restricted ? "" : raw, info.restricted ? "" : d.detail, d.incident && `${t("report.code")}: ${d.incident}`].filter((x) => x && x !== text);
  return { text, tech };
}

// errorFieldDef - xatodagi maydonning metadata tavsifi; röyxatda bölmasa null (matnga identifikator çiqarilmaydi).
function errorFieldDef(f) {
  const m = state.meta || {};
  const by = (list) => (list || []).find((x) => x.name === f.object) || {};
  if (f.group === "constants") return (m.constants || []).find((x) => x.name === f.field);
  const o = by(m[f.group]);
  let fields = [...(o.header || []), ...(o.dimensions || []), ...(o.fields || [])];
  if (f.section) fields = ((o.sections || []).find((x) => x.name === f.section) || {}).fields || [];
  else if (f.group === "documents") fields.push({ name: "date", title: t("doc.col_date") });
  else if (f.group === "info_registers") fields.push({ name: "period", title: t("regturn.period_col") });
  return fields.find((x) => x.name === f.field) || null;
}

// incompleteText - «Töldirilmagan maydonlar: Mijoz; Tovarlar, 2-qator: Miqdor; yana 3 ta». places - maydon joylari
// (nomi körinmaydigani - ""), total - hammasi (berilmasa places soni).
const incompleteShown = 6;
function incompleteText(places, total) {
  const list = places.filter(Boolean).slice(0, incompleteShown);
  if (!list.length) return "";
  const more = (total || places.length) - list.length;
  return t("errmsg.incomplete", { fields: list.join("; ") + (more > 0 ? "; " + t("errmsg.and_more", { n: more }) : "") });
}

function placeText(sec, row, label) {
  return sec ? t("errmsg.place_row", { section: secLbl(sec), row, label }) : label;
}

function fieldPlace(f) {
  const def = f.field && errorFieldDef(f);
  if (!def) return "";
  const doc = f.section && (state.meta.documents || []).find((x) => x.name === f.object);
  return placeText(doc ? doc.sections.find((x) => x.name === f.section) : null, f.row, lbl(def));
}

// blanksText - serverdagi yarimta qoralama belgisi (draftInfo: {fields, total}) matni; belgi yöq yoki hamma maydon
// foydalanuvçidan yaşirilgan bölsa - "".
function blanksText(inc) {
  return inc ? incompleteText(inc.fields.map(fieldPlace), inc.total) : "";
}

// incompleteMark - holat yonidagi «Töliq emas» belgisi, ustiga borilganda nimalar yetişmasligi körinadi. icon - ixçam köriniş (jurnal).
function incompleteMark(inc, icon) {
  if (!inc) return null;
  const name = t("status.incomplete"), what = blanksText(inc);
  const title = what ? `${name}. ${what}` : name;
  return h("span", { class: icon ? "st-icon incomplete" : "badge warn incomplete", title, "aria-label": title }, icon ? "!" : name);
}

function fieldErrorText(f) {
  if (!f.field) return t("errmsg.hidden");
  const def = errorFieldDef(f);
  if (!def) return "";
  const label = lbl(def);
  let what;
  if (f.reason === "required") what = t(f.section ? "errmsg.required_cell" : "errmsg.required", { label });
  else if (f.reason === "too_long") what = t("errmsg.too_long", { label, max: f.max });
  else if (f.reason === "bad_ref") what = t("errmsg.bad_ref", { label });
  else what = def.pattern_message ? t("errors.bad_format", { label, hint: valLbl({ m: def.pattern_message }, "m") }) : t("errmsg.invalid", { label });
  if (!f.section) return what;
  const doc = (state.meta.documents || []).find((x) => x.name === f.object);
  const sec = doc && doc.sections.find((x) => x.name === f.section);
  return sec ? t(f.row ? "errmsg.at_row" : "errmsg.at_section", { section: secLbl(sec), row: f.row, what }) : what;
}

// shortageText - "«Asosiy ombor», «Olma»da yetmaydi: Miqdor, yetişmayapti 5". Nomini olib bölmagan ölçov taşlab ketiladi.
async function shortageText(sh) {
  const reg = (state.meta.registers || []).find((x) => x.name === sh.register);
  const res = reg && reg.resources.find((x) => x.name === sh.resource);
  if (!res) return "";
  const names = await Promise.all(reg.dimensions.map(async (d) => {
    const hit = sh.dims.find((x) => x.name === d.name);
    if (!hit) return "";
    try {
      const v = fmt(d, hit.value, await preloadRefs([d], [{ [d.name]: hit.value }]));
      return String(v && v.textContent !== undefined ? v.textContent : v).replace(/\s*…[0-9a-f]{8}$/i, "");
    } catch { return ""; }
  }));
  const what = names.filter(Boolean).map((n) => t("errmsg.name", { name: n })).join(", ");
  const text = t(what ? "errmsg.short" : "errmsg.short_plain", { what, resource: lbl(res), n: fmtDec(trimDecZeros(sh.missing)) });
  return sh.at ? `${wall(sh.at)}: ${text}` : text;
}

// shortageLines - har yetişmovçilik bitta qator, max tadan ortiği soni bilan. total - hammasi (berilmasa list soni).
async function shortageLines(list, total, max) {
  const lines = [...new Set((await Promise.all(list.slice(0, max).map((x) => (x ? shortageText(x) : "")))).filter(Boolean))];
  const more = (total || list.length) - max;
  return more > 0 ? [...lines, t("onec.sync_more", { n: more })] : lines;
}

// pastShortLines - amal ötdi, lekin oldingi sanada qoldiq yetmaydi (javobdagi `warnings`, 0.59): har yetişmovçilik bitta
// qator. null - ogohlantiriş yöq; böş röyxat - registr foydalanuvçiga körinmaydi. heads - har tur oldidan umumiy matni:
// hujjatning öz sanasida yetmagan (past_shortage) yoki tahrir va bekor qilişdan keyin minus paydo bölgan (past_negative).
async function pastShortLines(res, heads) {
  let out = null;
  for (const [code, head] of [["past_shortage", "doc.past_short"], ["past_negative", "doc.past_negative"]]) {
    const list = ((res && res.warnings) || []).filter((w) => w.code === code);
    if (list.length) out = [...(out || []), ...(heads ? [t(head)] : []), ...await shortageLines(list.map((w) => w.info && w.info.shortage), 0, 5)];
  }
  return out;
}

// dropUserMessages - key bilan körsatilgan (showUserMessages) xabarlarni yopadi.
function dropUserMessages(key) {
  document.querySelectorAll("#user-msgs .user-msg").forEach((x) => { if (x.dataset.key === key) x.remove(); });
}

// warnPastShort - bitta hujjat ötkazilgan yoki bekor qilingandan keyingi ogohlantiriş: yopilguniça turadi, hujjat bilan
// keyingi amalda yangilanadi.
async function warnPastShort(name, id, res) {
  const key = `past/${name}/${id}`;
  dropUserMessages(key);
  const lines = await pastShortLines(res, true);
  if (lines) showUserMessages([{ text: lines.join("\n"), href: `#/document/${enc(name)}/${enc(id)}`, warn: true, key }]);
}

function docRefText(d) {
  return [metaLbl("documents", d.name), d.number ? "№ " + d.number : "", d.date ? wall(d.date) : ""].filter(Boolean).join(" ");
}

// uniqueText - B66: band maydonlar foydalanuvçi tilida; nomi topilmagan maydon va havola qiymati (UUID) çiqarilmaydi.
function uniqueText(u) {
  const names = u.fields.map((n, i) => {
    const label = uniqueFieldLabel(n);
    const v = u.values && u.values[i];
    return label && v && !/^[0-9a-f]{8}-[0-9a-f-]{27}$/i.test(v) ? `${label} ${v}` : label;
  }).filter(Boolean);
  return t("err.unique_violation") + (names.length ? ": " + names.join(", ") : "");
}

function uniqueFieldLabel(column) {
  const m = state.meta || {};
  if (column === "number") return t("doc.col_number");
  const groups = [...(m.catalogs || []).map((c) => c.fields), ...(m.documents || []).map((d) => d.header), ...(m.info_registers || []).map((r) => [...r.dimensions, ...r.fields])];
  for (const fields of groups) {
    const f = (fields || []).find((x) => x.name.toLowerCase() === column);
    if (f) return lbl(f);
  }
  return "";
}

// postDocument — foydalanuvchi o'tkazishi (B67): hujjatning `post_question` savoli bo'lsa so'raladi, rozi bo'lsa
// confirmed bilan qayta yuboriladi; rad etsa - err.cancelled. group - röyxatda tanlanganlarni ötkaziş.
async function postDocument(name, id, period, group) {
  const url = `/api/v1/documents/${enc(name)}/${enc(id)}/post`;
  try {
    return await api("POST", url, { period, interactive: true, group });
  } catch (err) {
    if (err.code !== "confirm_required" || !err.body || !err.body.question) throw err;
    if (!window.confirm(err.body.question)) {
      const c = new Error(t("doc.post_cancelled"));
      c.cancelled = true;
      throw c;
    }
    return api("POST", url, { period, interactive: true, confirmed: true, group });
  }
}

// --- B69: rasm maydoni va formatlangan matn ---
// Rasm token bilan olinadi (img src Authorization yubora olmaydi) va blob manzil sifatida keshlanadi.
// Keş bitta kirişniki: token almaşsa (boşqa tabda ham) eski hisob rasmlari taşlanadi, huquq qayta tekşiriladi (O113).
const imageCache = new Map();
let imageCacheToken = null;
function imageURL(id) {
  const token = localStorage.getItem("irmoq_token");
  if (token !== imageCacheToken) {
    for (const old of imageCache.values()) old.then((u) => { if (u) URL.revokeObjectURL(u); });
    imageCache.clear();
    imageCacheToken = token;
  }
  if (!imageCache.has(id)) {
    const headers = {};
    if (token) headers["Authorization"] = "Bearer " + token;
    if (apiQuiet) headers["X-Irmoq-Background"] = "1"; // rasmni forma taymeri qöydi: foydalanuvçi faolligi emas
    const own = fetch(`/api/v1/images/${enc(id)}`, { headers }).then((r) => (r.ok ? r.blob() : null)).then((b) => (b ? URL.createObjectURL(b) : null)).catch(() => null)
      .then((u) => { if (!u && imageCache.get(id) === own) imageCache.delete(id); return u; }); // olinmagani eslab qolinmaydi: yozuv saqlangaç rasm oçilişi mumkin
    imageCache.set(id, own);
  }
  return imageCache.get(id);
}
function imageThumb(id, cls) {
  const img = h("img", { class: cls || "img-thumb", alt: "" });
  if (id) imageURL(id).then((u) => { if (u) img.src = u; else img.remove(); });
  return img;
}
async function uploadImage(file) {
  const headers = { "Content-Type": file.type || "application/octet-stream", "X-File-Name": encodeURIComponent(file.name || "image") };
  const token = localStorage.getItem("irmoq_token");
  if (token) headers["Authorization"] = "Bearer " + token;
  const r = await fetch("/api/v1/images", { method: "POST", headers, body: file });
  const data = await r.json().catch(() => null);
  if (!r.ok) throw await apiError(data, r.status);
  return data.id;
}
// Formatlangan matn: faqat ruxsat etilgan teglar DOM elementlari sifatida quriladi (innerHTML ishlatilmaydi).
const RICH_TAGS = new Set(["B", "STRONG", "I", "EM", "U", "P", "BR", "UL", "OL", "LI", "H3", "H4", "A", "DIV"]);
function richNodes(html) {
  const doc = new DOMParser().parseFromString(`<body>${html || ""}</body>`, "text/html");
  const walk = (src, dst) => {
    for (const n of src.childNodes) {
      if (n.nodeType === Node.TEXT_NODE) { dst.append(document.createTextNode(n.nodeValue)); continue; }
      if (n.nodeType !== Node.ELEMENT_NODE) continue;
      if (!RICH_TAGS.has(n.tagName)) { if (!/^(SCRIPT|STYLE|IFRAME|OBJECT|EMBED|TEMPLATE)$/.test(n.tagName)) walk(n, dst); continue; }
      const el = document.createElement(n.tagName.toLowerCase());
      if (n.tagName === "A") {
        const href = n.getAttribute("href") || "";
        if (/^(https?:|mailto:)/i.test(href.trim())) { el.setAttribute("href", href.trim()); el.setAttribute("target", "_blank"); el.setAttribute("rel", "noopener"); }
      }
      walk(n, el);
      dst.append(el);
    }
  };
  const frag = document.createDocumentFragment();
  walk(doc.body, frag);
  return frag;
}
function richHTML(root) { // muharrirdan saqlanadigan HTML: faqat ruxsat etilgan teglar
  const box = document.createElement("div");
  box.append(richNodes(root.innerHTML));
  return box.innerHTML.trim();
}
const richPlain = (html) => { const d = document.createElement("div"); d.append(richNodes(html)); return d.textContent.trim(); };

function metaOf(group, name) {
  const item = state.meta[group].find((x) => x.name === name);
  // Server huquqi yöq obyektni sxemada yubormaydi: "topilmadi" degan gap faqat administrator uçun töğri.
  if (!item) throw new Error((state.meta.me || {}).admin === false ? t("errors.no_access") : t("errors.not_in_schema", { name }));
  const o = state.formOverride; // 0.31: Konfigurator jonli körinişi - qoralama (forma, röyxat formasi, jurnal)
  if (o && o.group === group && o.name === name && document.body.classList.contains("form-preview")) return { ...item, ...o.patch };
  return item;
}

// refMeta - havola nişonining tavsifi: öçiq opsiya yaşirgan, lekin öqiş huquqi bor obyekt ham (feature_hidden) topiladi, aks
// holda nom örnida ID çiqardi. canRead - uni öqiş mumkinmi (sxemada yöq bölsa server 403 beradi, sörab ötirilmaydi).
function refMeta(group, name) {
  return ((state.meta.feature_hidden || {})[group] || []).find((x) => x.name === name) || metaOf(group, name);
}
function canRead(group, name) {
  return [...(state.meta[group] || []), ...((state.meta.feature_hidden || {})[group] || [])].some((x) => x.name === name);
}
// refDenied - maydon nişonini öqiş huquqi yöq: tanlov faqat öqiladi va eski qiymatini saqlaydi. Administratorda bunday bölmaydi.
const REF_GROUPS = { catalog: "catalogs", document: "documents", chart: "charts" };
function refDenied(f) {
  return !!(state.meta && state.meta.me && state.meta.me.admin === false && REF_GROUPS[f.ref_kind] && !canRead(REF_GROUPS[f.ref_kind], f.ref_name));
}

// selectValue - tanlovga qiymat qöyadi. Röyxatda yöq qiymat (hali yuklanmagan, huquq yöq, tarmoq xatosi) qisqa ID bilan
// qöşiladi: <select> notaniş qiymatni böş qilib qöyadi va saqlaş uni bazadan öçirardi.
function selectValue(el, v) {
  if (v && ![...el.options].some((o) => o.value === v)) el.append(h("option", { value: v }, "…" + shortId(v)));
  el.value = v || "";
}

// ---------------------------------------------------------------------------
// Qiymatlar: ko'rsatish va kiritish
// ---------------------------------------------------------------------------

const isNum = (f) => f.type === "decimal" || f.type === "int";
const shortId = (id) => String(id).slice(-8);

// wall — "devor soati" ko'rinishi. raw=true (CSV) — ISO sana; aks holda sana
// tilning namunasida (`fmt.date`: YYYY/MM/DD tokenlari).
// wallDate — hujjat sanasi vaqtsiz (jurnal `date_only`).
function wallDate(v) {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(String(v ?? ""));
  return m ? t("fmt.date").replace("YYYY", m[1]).replace("MM", m[2]).replace("DD", m[3]) : v == null ? "" : String(v);
}

function wall(v, raw) {
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}:\d{2})(:\d{2})?/.exec(String(v ?? ""));
  if (!m) return v == null ? "" : String(v);
  const date = raw ? `${m[1]}-${m[2]}-${m[3]}` : t("fmt.date").replace("YYYY", m[1]).replace("MM", m[2]).replace("DD", m[3]);
  return date + " " + m[4] + (m[5] && m[5] !== ":00" ? m[5] : "");
}

// localTime — HAQIQIY vaqt nuqtasi (created_at, updated_at, audit: server UTC'da yozadi) brauzer
// vaqt zonasida (2026-12-01, O1). Hujjat sanasi (`period`) esa "devor soati" — wall() bilan.
function localTime(v) {
  const d = new Date(v);
  if (v == null || v === "" || isNaN(d)) return v == null ? "" : String(v);
  const p2 = (n) => String(n).padStart(2, "0");
  return wall(`${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())}T${p2(d.getHours())}:${p2(d.getMinutes())}:${p2(d.getSeconds())}`);
}

// fmtDec — aniq decimal MATNINI tilning raqam namunasida ko'rsatadi (2026-09-19):
// faqat ajratgichlar (`fmt.group`, `fmt.decimal`) almashadi, raqamlar o'zgarmaydi —
// float'ga aylantirish YO'Q (AGENTS.md qoida 1). Kiritish maydonlari va CSV xom (nuqtali) qoladi.
function fmtDec(v) {
  const s = String(v);
  const m = /^(-?)(\d+)(?:\.(\d+))?$/.exec(s);
  if (!m) return s;
  const nf = numFmt();
  const int = m[2].replace(/\B(?=(\d{3})+(?!\d))/g, nf.group);
  // Nol kasr (2026-12-07, "590 000"): faqat kasr butunlay nol bo'lsa yashiriladi; "12,50" o'zgarmaydi.
  const frac = m[3] !== undefined && !(nf.zeros === "hide" && /^0+$/.test(m[3])) ? nf.decimal + m[3] : "";
  return m[1] + int + frac;
}

// numFmt — joriy sonlar ko'rinishi (2026-12-07): foydalanuvchi -> administrator -> app.yaml `ui.number_*`,
// berilmagani - interfeys tilining namunasi (`fmt.group`, `fmt.decimal`; "space" - ajralmaydigan bo'sh joy).
const NUM_GROUP_CHARS = { space: " ", none: "", comma: ",", dot: ".", apostrophe: "'" };
const NUM_DECIMAL_CHARS = { comma: ",", dot: "." };
function numFmt() {
  const p = uiPrefs.number || {};
  const lg = t("fmt.group");
  let group = p.group ? NUM_GROUP_CHARS[p.group] : (lg === "space" ? " " : lg);
  const decimal = (p.decimal ? NUM_DECIMAL_CHARS[p.decimal] : t("fmt.decimal")) || ".";
  if (group === decimal || group === undefined) group = " "; // bir xil belgi bilan son o'qib bo'lmaydi
  return { group, decimal, zeros: p.zeros === "show" ? "show" : "hide" };
}

// normNum — EKRANDAGI son matni (biz körsatgan yoki foydalanuvçi yozgan) -> xom ko'rinish ("590000.00"): bo'sh joy va
// apostrof olib tashlanadi, vergul - nuqta. Foydalanuvchi qaysi belgi bilan yozmasin ("12,5" ham "12.5" ham) to'g'ri
// o'qiladi. Ming ajratgichi nuqta yoki vergul bölsa, u quyidagi hollarda minglar deb öqiladi: kasr belgisi ham bor,
// takrorlangan, yoki undan keyin aynan uç raqam turibdi ("50,000" - fmtDec aynan şunday yozadi, O41).
// Xom qiymatga (server, hisob natijasi) qöllanmaydi: ajratgiçi nuqta bölgan formatda 1.234 undan 1234 bölib çiqardi.
function normNum(s) {
  let x = String(s ?? "").replace(/[\s '’]/g, "");
  const nf = numFmt();
  const g = nf.group;
  if ((g === "." || g === ",") && g !== nf.decimal && (x.includes(nf.decimal) || x.split(g).length > 2 || /^-?[1-9]\d{0,2}[.,]\d{3}$/.test(x))) x = x.split(g).join("");
  return x.replace(",", ".");
}

// wireNumInput — decimal kiritish maydoni (2026-12-07): fokussiz - formatlangan ("5 300 000"), tahrirlashda -
// ajratgichsiz, to'liq kasr bilan ("5300000,00"). Undan qiymat normNum orqali öqiladi, unga xom qiymat setNumInput
// orqali yoziladi.
const NUM_RAW_RE = /^-?\d+(\.\d+)?$/;
function setNumInput(el, raw) {
  const s = String(raw ?? "");
  if (!NUM_RAW_RE.test(s)) { el.value = s; return; }
  const v = padScale(s, Number(el.dataset.scale) || 0);
  el.value = document.activeElement === el ? v.replace(".", numFmt().decimal) : fmtDec(v);
}
// rereadNumInput - maydondagi matn holatiga (fokusda yoki yöq) mos körinişga keltiriladi; son bölmagan matn qoladi.
function rereadNumInput(el) {
  const n = normNum(el.value);
  if (NUM_RAW_RE.test(n)) setNumInput(el, n);
}
function wireNumInput(el, scale) {
  el.dataset.scale = String(scale || 0);
  selectOnEnter(el, () => rereadNumInput(el));
  el.addEventListener("blur", () => { if (document.activeElement !== el) rereadNumInput(el); });
  setNumInput(el, el.value);
}

// selectOnEnter - son katagiga kirilganda (Tab, siçqonça, Enter, strelka) butun qiymat belgilanadi: yozilgani eskisining
// örniga tuşadi, oxiriga qöşilmaydi. Fokusdagi katakka yana bosilsa kursor odatdagidek qöyiladi.
// prepare - belgilaşdan oldin qiymatni tahrir körinişiga keltiradi.
function selectOnEnter(el, prepare) {
  let inside = false, pressed = false;
  el.addEventListener("mousedown", () => { pressed = !inside; });
  el.addEventListener("focus", () => {
    if (inside) return; // boşqa oynadan qaytildi: yarim yozilgan son belgilanmasin
    inside = true;
    if (prepare) prepare();
    el.select();
  });
  el.addEventListener("blur", () => { if (document.activeElement !== el) inside = false; });
  el.addEventListener("mouseup", (e) => { // brauzer bosilgan joyga kursor qöyib, fokusdagi belgilaşni bekor qilgan
    if (!pressed) return;
    pressed = false;
    const n = el.selectionEnd - el.selectionStart;
    if (n && n < el.value.length) return; // sudrab bir qismini belgiladi
    e.preventDefault();
    el.select();
  });
}

function toLocalInput(v) {
  const m = /^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2})?)/.exec(String(v ?? ""));
  return m ? m[1] : "";
}

function fromLocalInput(v) {
  return (v.length === 16 ? v + ":00" : v) + "Z";
}

function nowLocalInput(d = new Date()) {
  const p = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`; // soniyasiz bir daqiqadagi hujjatlar tartibi yöqolardi
}

// labelField — spravochnik elementini ro'yxatda nima bilan ko'rsatish:
// title/name/description, bo'lmasa birinchi matn maydoni.
function labelField(cat) {
  const strs = cat.fields.filter((f) => f.type === "string");
  const pref = strs.find((f) => ["title", "name", "description"].includes(f.name));
  return (pref || strs[0] || {}).name || null;
}

// parseTSV (2026-12-06, buferdan qo'yish): 1C/Excel nusxasi - qatorlar yangi qator bilan, kataklar tab bilan;
// qo'shtirnoqli katak ichida tab/yangi qator va "" bo'lishi mumkin (Excel shunday yozadi). Bo'sh qatorlar tashlanadi.
function parseTSV(text) {
  const rows = [];
  let row = [], cell = "", q = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (q) {
      if (c === '"') {
        if (text[i + 1] === '"') { cell += '"'; i++; } else q = false;
      } else cell += c;
      continue;
    }
    if (c === '"' && cell === "") { q = true; continue; }
    if (c === "\t") { row.push(cell); cell = ""; continue; }
    if (c === "\r") continue;
    if (c === "\n") { row.push(cell); rows.push(row); row = []; cell = ""; continue; }
    cell += c;
  }
  if (cell !== "" || row.length) { row.push(cell); rows.push(row); }
  return rows.filter((r) => r.some((c) => c.trim() !== ""));
}

// postRows - matn qatorlarini import yöllariga yuboradi. "50,000" kabi son ikki xil öqilsa va jadvalning özidan bilinmasa,
// server ambiguous_number qaytaradi - foydalanuvçidan söraladi va javob src.decimal'da qoladi (O42). Javob faqat şu
// qatorlarniki: ustun mosligi yoki sarlavha belgisi özgarsa boşqa sonlar ketadi, ular haqida qaytadan söraladi.
// src.formatted - qatorlar ekran matni (buferdan nusxa, CSV). Foydalanuvçi voz keçsa - null.
async function postRows(url, body, src) {
  const rows = JSON.stringify(body.rows);
  if (src.rows !== rows) { src.rows = rows; src.decimal = null; }
  const send = () => api("POST", url, { ...body, group: src.formatted ? numFmt().group : undefined, decimal: src.decimal || undefined });
  try {
    return await send();
  } catch (err) {
    if (err.code !== "ambiguous_number") throw err;
    if (src.closed) return null; // import oynasi yopilgan: savol kimga ekani bilinmaydi
    src.decimal = await askNumber(err.body.info.number);
    return src.decimal ? send() : null;
  }
}

// askNumber - "50,000" nima ekanini söraydi: ikkala tugmada natija minglarsiz yoziladi (50000 | 50). Kasr belgisini
// qaytaradi, voz keçilsa - null. Tugma fokusda emas: tasodifiy Enter javob bölib ketmasin.
function askNumber(text) {
  return new Promise((resolve) => {
    const sep = text.includes(",") ? "," : ".";
    const [whole, frac] = text.replace(/\s/g, "").split(sep); // "- 50,000" ham keladi
    const tail = frac.replace(/0+$/, "");
    const done = (v) => { overlay.remove(); document.removeEventListener("keydown", onKey, true); resolve(v); };
    // capture: ostidagi import oynasi ham Escape bilan yopilib ketmasin
    const onKey = (e) => { if (e.key === "Escape") { e.stopPropagation(); e.preventDefault(); done(null); } };
    const option = (decimal, value, key) => h("button", { type: "button", class: "btn", "data-decimal": decimal, onclick: () => done(decimal) },
      h("b", null, value), "- " + t(key, { sep: t(sep === "," ? "number.comma" : "number.dot") }));
    const card = h("div", { class: "card about-dialog", role: "dialog", "aria-modal": "true", tabindex: "-1" },
      h("div", { class: "card-head" }, h("h2", null, t("number.ask_title", { value: text })), h("button", { type: "button", class: "icon-btn", onclick: () => done(null) }, "✕")),
      h("p", null, t("number.ask_text")),
      option(sep === "," ? "." : ",", whole + frac, "number.as_group"),
      option(sep, whole + (tail ? numFmt().decimal + tail : ""), "number.as_decimal"),
      h("div", { class: "actions" }, h("button", { type: "button", class: "btn", onclick: () => done(null) }, t("common.cancel"))));
    const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) done(null); } }, card);
    document.addEventListener("keydown", onKey, true);
    document.body.append(overlay);
    card.focus();
  });
}

// importDialog (2026-12-01, Excel/CSV import): fayl tanlanadi, server uni matn jadvaliga o'qiydi
// (/api/v1/import/parse), foydalanuvchi ustunlarni maydonlarga moslaydi (sarlavha nomi yoki sinonimi
// bo'yicha avtomatik). onSubmit(rows, dryRun, src) — [{maydon: matn}] bilan (src - postRows uçun); xato bo'lsa server ro'yxati ko'rsatiladi.
function importDialog(fields, { title, submitLabel, dryRunLabel, extra, onSubmit }) {
  fields = fields.filter((f) => !f.locked); // yozib bölmaydigan ustun taklif qilinmaydi
  const close = () => { src.closed = true; overlay.remove(); document.removeEventListener("keydown", onKey); };
  const onKey = (e) => { if (e.key === "Escape") close(); };
  const file = h("input", { type: "file", accept: ".xlsx,.csv,text/csv" });
  const headerCb = h("input", { type: "checkbox", checked: true });
  const body = h("div");
  const slot = h("div");
  let table = null, src = {}, reading = 0;
  const norm = (x) => String(x || "").trim().toLowerCase();
  const draw = () => {
    if (!table) { body.replaceChildren(); return; }
    const col = (i) => t("import.column", { n: i + 1 });
    const head = headerCb.checked ? table[0] : table[0].map((_, i) => col(i));
    // Bir xil sarlavhalarni faqat raqami farqlaydi: aks holda qaysi «narx» tanlangani bilinmaydi.
    const names = head.map(norm);
    const labels = head.map((c, i) => !c ? col(i) : names.indexOf(names[i]) === names.lastIndexOf(names[i]) ? c : `${c} (${col(i)})`);
    const data = headerCb.checked ? table.slice(1) : table;
    const sels = fields.map((f) => {
      const sel = h("select", null, h("option", { value: "" }, "—"), labels.map((c, i) => h("option", { value: String(i) }, c)));
      const own = [f.name, lbl(f), ...Object.values(f.synonyms || {}), ...(f.type === "timestamp" ? ["дата", "date", "sana", "сана"] : [])].map(norm);
      const hit = headerCb.checked ? names.findIndex((c) => own.includes(c)) : -1;
      sel.value = hit >= 0 ? String(hit) : "";
      return [f, sel];
    });
    const rowsOf = () => data.map((r) => Object.fromEntries(sels.filter(([, s]) => s.value !== "").map(([f, s]) => [f.name, r[Number(s.value)] ?? ""])));
    const preview = h("table", { class: "grid" },
      h("thead", null, h("tr", null, labels.map((c) => h("th", null, c)))),
      h("tbody", null, data.slice(0, 5).map((r) => h("tr", null, r.map((c) => h("td", null, c))))));
    const run = (dry) => async () => {
      // Javob kelgunça fayl, sarlavha va ustunlar ham özgarmaydi: javob aynan ekrandagi sozlamaniki bölsin (O47).
      act(slot, [file, headerCb, ...body.querySelectorAll("button, select, input")], async () => {
        if (dry) src.decimal = null; // tekşiruv qaytadan söraydi: xato javobni tuzatiş mumkin bölsin
        const res = await onSubmit(rowsOf(), dry, src);
        if (res === true) { close(); return; }
        slot.replaceChildren(res || "");
      });
    };
    body.replaceChildren(
      h("p", { class: "muted small" }, t("import.rows", { n: data.length })),
      formGrid(sels.map(([f, sel]) => [lbl(f) + (f.optional ? "" : " *"), sel])),
      extra || null,
      h("div", { class: "table-wrap" }, preview),
      h("div", { class: "form-actions" },
        dryRunLabel ? h("button", { type: "button", class: "btn", onclick: run(true) }, dryRunLabel) : null,
        h("button", { type: "button", class: "btn primary", onclick: run(false) }, submitLabel)));
  };
  const parse = async (f) => {
    const token = localStorage.getItem("irmoq_token");
    const resp = await fetch("/api/v1/import/parse", { method: "POST", body: f, headers: token ? { Authorization: "Bearer " + token } : {} });
    let d = null;
    try { d = await resp.json(); } catch { /* */ }
    if (!resp.ok) throw await apiError(d, resp.status);
    if (!d.rows.length) throw new Error(t("import.empty"));
    return d;
  };
  file.addEventListener("change", () => {
    const mine = ++reading;
    table = null; // avvalgi faylning jadvali va tugmalari darhol yöqoladi
    draw();
    act(slot, [], async () => {
      const f = file.files[0];
      if (!f) return;
      let d;
      try { d = await parse(f); } catch (err) { if (mine === reading) throw err; }
      if (mine !== reading) return; // orada boşqa fayl tanlangan
      table = d.rows;
      src = { formatted: d.formatted };
      draw();
    });
  });
  // Oldingi natija ham, "50,000" haqidagi javob ham boşqa ustunlarniki: yangi ustundagi sonlar aynan şunday bölişi mumkin.
  const changed = () => { src.decimal = null; slot.replaceChildren(); };
  headerCb.addEventListener("change", () => { changed(); draw(); });
  body.addEventListener("change", changed);
  const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
    h("div", { class: "card choose-list" },
      h("div", { class: "card-head" }, h("h2", null, title), h("button", { type: "button", class: "icon-btn", onclick: close }, "✕")),
      h("p", { class: "muted small" }, t("import.hint")),
      formGrid([[t("import.file"), file], [t("import.header_row"), headerCb]]),
      slot, body));
  document.addEventListener("keydown", onKey);
  document.body.append(overlay);
}

// importErrors - server qaytargan qator xatolari jadvali: ustun nomi va sabab foydalanuvçi tilida, texnik matn «Batafsil»da.
async function importErrors(err, fields, rows) {
  const list = err && err.body && Array.isArray(err.body.errors) ? err.body.errors : null;
  if (!list) return errorBox(err);
  const lines = await Promise.all(list.map(async (e) => {
    const f = fields.find((x) => x.name === e.field);
    const why = await importRowErr(e, f, rows);
    return h("tr", null, h("td", null, String(e.row)), h("td", null, f ? lbl(f) : ""), h("td", null, why.message, errTech(why)));
  }));
  return h("div", { class: "alert err" }, h("p", null, t("import.has_errors", { n: list.length })),
    h("table", { class: "grid" }, h("tbody", null, lines)));
}

// importRowErr - bitta qator xatosi Error sifatida (importRowError, api/import.go).
async function importRowErr(e, f, rows) {
  if (e.cause) return apiError(e.cause);
  const value = String(((rows || [])[e.row - 1] || {})[e.field] ?? "").trim();
  let text;
  if (f && f.ref_name && (e.code === "not_found" || e.code === "ambiguous")) {
    text = t(e.code === "ambiguous" ? "paste.ref_ambiguous" : "paste.ref_not_found", { value, name: metaLbl(f.ref_kind === "chart" ? "charts" : "catalogs", f.ref_name) });
  } else {
    const key = "import.err_" + e.code;
    text = t(key, { row: e.same, value });
    if (text === key) text = t("errmsg.unknown");
  }
  const x = new Error(text);
  x.tech = [e.error];
  return x;
}

// refCombo — ma'lumotnomaga havola uchun qidiruvli tanlov maydoni (2026-12-01, 1C uslubi):
// yozilgan matn nom va boshqa matn maydonlari (masalan STIR) bo'yicha qidiriladi, birinchi
// REF_LIMIT ta moslik ko'rsatiladi; pastda "Показать все" (qidiruvli to'liq ro'yxat oynasi) va
// "+" (yaratish, yozilgan matn nom maydoniga o'tadi); ⧉ — tanlangan elementni ochish.
// Qiymat yashirin `input` elementida (rawValueOf/setInputValue va change hodisalari shu orqali).
// choice_filter: setFilter(pred, keepCurrent) — avvalgidek.
const REF_LIMIT = 8;

// refRowLabel — ma'lumotnoma qatorining ko'rinadigan nomi (labelField, bo'lmasa qisqa id).
function refRowLabel(catalog, row) {
  const lf = labelField(refMeta("catalogs", catalog));
  const base = lf && row[lf] != null && row[lf] !== "" ? String(row[lf]) : "…" + shortId(row.id);
  return row.deleted ? base + t("ref.deleted_suffix") : base;
}

// refSearch — server tomonida qidiruv (2026-12-01, B2a; OneBase "server-side reference picker"):
// butun ma'lumotnoma brauzerga yuklanmaydi. Natija: qatorlar (o'chirishga belgilanganlarsiz).
// Qidiruv mumkinmi (2026-12-17, `search_fields`): e'lon qilinmagan bo'lsa - matn maydoni (hujjatda raqam ham) bor-yöqligi,
// e'lon qilingan bo'lsa - ro'yxat bo'ş emasligi (`search_fields: []` - qidiruv öçiq).
function catSearchable(cat) {
  return cat.search_fields ? cat.search_fields.length > 0 : cat.fields.some((f) => f.type === "string");
}
function docSearchable(doc) {
  return doc.search_fields ? doc.search_fields.length > 0 : !!doc.numbered || doc.header.some((f) => f.type === "string");
}

function refSearch(catalog, q, limit, extra) {
  const cm = refMeta("catalogs", catalog);
  if (cm && !catSearchable(cm)) q = ""; // qidiruv öçiq ma'lumotnomada `?q=` xato beradi
  const qs = `?limit=${limit}` + (q ? `&q=${enc(q)}` : "") + Object.entries(extra || {}).map(([k, v]) => `&${enc(k)}=${enc(v)}`).join("");
  return api("GET", `/api/v1/catalogs/${enc(catalog)}${qs}`);
}

// refServerFilter (2026-12-01): tanlov serverda toraytiriladi — choice_filter'ning o'zgarmas qiymatli
// shartlari va ierarxik ma'lumotnomada guruhlar chiqmaydi (o'zi guruh tanlaydigan `parent`dan tashqari).
function refServerFilter(f) {
  const out = {};
  for (const c of f.choice_filter || []) if (c.value !== undefined && c.value !== null) out[c.field] = c.value;
  let cat = null;
  try { cat = refMeta("catalogs", f.ref_name); } catch { cat = null; }
  if (cat && cat.hierarchical && !f.any_group && !("is_group" in out)) out.is_group = "false"; // any_group - hisobot otbori (O127)
  return out;
}

// refLabelOf — bitta elementning nomi: avval keshdan (state.refLbl, refLabels yuklangan bo'lsa
// undan), bo'lmasa id bo'yicha bitta so'rov.
async function refLabelOf(catalog, id) {
  if (!id) return "";
  const key = `${catalog}/${id}`, quiet = apiQuiet; // kutişdan keyin belgi yöqoladi
  if (state.refLbl.has(key)) return state.refLbl.get(key);
  if (state.refs.has(catalog)) {
    const m = await state.refs.get(catalog).catch(() => null);
    if (m && m.has(id)) { state.refLbl.set(key, m.get(id)); return m.get(id); }
  }
  try {
    const row = await quietly(() => api("GET", `/api/v1/catalogs/${enc(catalog)}/${enc(id)}`), quiet);
    const l = refRowLabel(catalog, row);
    state.refLbl.set(key, l);
    return l;
  } catch {
    return "…" + shortId(id);
  }
}

// warmRefLabels - köp qator birdan qöşilganda (qöyiş, Excel, Подбор) havola nomlari bitta-bitta emas, bölaklab olinadi.
// Olinmasa ham xato emas: har maydon nomini özi sörab oladi (refLabelOf).
async function warmRefLabels(fields, rows) {
  const names = [...new Set(fields.filter((f) => f.ref_kind === "catalog").map((f) => f.ref_name))];
  await Promise.all(names.map(async (n) => {
    const ids = rowRefIds(rows, fields, n, "catalog").filter((id) => !state.refLbl.has(`${n}/${id}`));
    if (ids.length > 1) await catalogLabelsFor(n, ids).catch(() => null);
  }));
}

function refCombo(f, value, opts, disabled, required) {
  const holder = h("input", { type: "hidden", value: value ?? "" });
  // Faqat o'qiş rejimida (ötkazilgan hujjat) bo'ş maydonda qidiruv taklifi emas, "—" (2026-12-12).
  const txt = h("input", { type: "text", class: "ref-text", disabled, autocomplete: "off", placeholder: disabled ? "—" : t("ref.search_placeholder") });
  const list = h("div", { class: "ref-list" });
  const items = h("div", { class: "ref-items" });
  list.hidden = true;
  let pred = null;
  let shown = []; // [{id, label}]
  let active = -1;
  let curLabel = "";
  let edited = false; // matnni foydalanuvçi özgartirgan: böş matn faqat şunda "tozalandi" degani, nomi hali kelmagan bölişi mumkin
  let seq = 0;
  let timer = null;
  const remember = (row) => { const l = refRowLabel(f.ref_name, row); state.refLbl.set(`${f.ref_name}/${row.id}`, l); return l; };
  const showLabel = async () => {
    const id = holder.value;
    const l = await refLabelOf(f.ref_name, id);
    if (holder.value === id) { curLabel = l; if (!edited || document.activeElement !== txt) txt.value = l; } // yozilayotgan matnga tegilmaydi
  };
  const setVal = (id, fire, l) => {
    holder.value = id || "";
    curLabel = id ? (l || curLabel) : "";
    txt.value = curLabel;
    if (id && !l) showLabel();
    if (fire) holder.dispatchEvent(new Event("change", { bubbles: true }));
  };
  holder.addEventListener("change", () => { showLabel(); });
  // Tinglovçi faqat röyxat oçiq payt bor: sahifa (window) öçirilgan qatorning maydonini xotirada uşlab qolmasin.
  const onScroll = () => { if (document.activeElement !== txt) close(); };
  // seq++ - yöldagi qidiruv javobi endi eskirgan: aks holda yopilgan röyxatni qayta oçib, pastdagi maydonni tösib qolardi.
  const close = () => { list.hidden = true; active = -1; clearTimeout(timer); seq++; window.removeEventListener("scroll", onScroll, true); };
  const place = () => {
    // position: fixed — jadval (overflow) ichida ham kesilmaydi; joy maydonga qarab.
    // Masshtabda (B35) fixed element koordinatalari zoom'ga ko'paytiriladi — shuning uchun bo'linadi.
    const z = zoomFactor();
    const r0 = txt.getBoundingClientRect();
    const r = { left: r0.left / z, top: r0.top / z, bottom: r0.bottom / z, width: r0.width / z };
    const vh = window.innerHeight / z;
    list.style.left = r.left + "px";
    list.style.width = Math.max(r.width, 280) + "px";
    const below = vh - r.bottom;
    if (below < 260 && r.top > below) { list.style.top = ""; list.style.bottom = (vh - r.top + 2) + "px"; } else { list.style.bottom = ""; list.style.top = (r.bottom + 2) + "px"; }
  };
  const draw = () => {
    active = Math.min(active, shown.length - 1);
    items.replaceChildren(...shown.map((it, i) => {
      const el = h("div", { class: "ref-item" + (i === active ? " active" : "") + (it.id === holder.value ? " current" : "") + (it.group ? " ref-group" : "") }, it.label);
      el.addEventListener("mousedown", (e) => { e.preventDefault(); setVal(it.id, true, it.label); close(); });
      return el;
    }));
    if (!shown.length) items.replaceChildren(h("div", { class: "ref-empty muted" }, t("ref.nothing_found")));
    place();
    list.hidden = false;
    window.addEventListener("scroll", onScroll, true);
  };
  const search = async () => {
    const my = ++seq;
    const typed = txt.value.trim();
    const q = typed === curLabel ? "" : typed; // ochilganda (nom yozilgan) — hammasi
    try {
      // choice_filter bo'lsa ko'proq olib, brauzerda toraytiramiz.
      const rows = await refSearch(f.ref_name, q, pred ? 100 : REF_LIMIT, refServerFilter(f));
      if (my !== seq) return; // eskirgan javob
      shown = rows.filter((r) => !pred || pred(r)).slice(0, REF_LIMIT).map((r) => ({ id: r.id, label: remember(r), group: !!r.is_group }));
      draw();
    } catch (err) {
      toast(err, "err");
    }
  };
  const searchSoon = () => { clearTimeout(timer); timer = setTimeout(search, 150); };
  const ready = showLabel();

  const create = async () => {
    close();
    const cat = refMeta("catalogs", f.ref_name);
    const lf = labelField(cat);
    const typed = txt.value.trim();
    const id = await quickCreate(f.ref_name, lf && typed && typed !== curLabel ? { [lf]: typed } : {});
    close(); // fokus maydonga qaytganda röyxat oçiladi, bu yerda u kerak emas
    if (!id) return;
    state.refs.delete(f.ref_name); // to'liq ro'yxat keshi eskirdi
    setVal(id, true);
  };
  const showAll = async () => {
    close();
    const id = await chooseFromList(f.ref_name, pred, opts.noCreate || disabled ? null : create, refServerFilter(f));
    if (id) setVal(id, true);
  };

  if (!disabled) {
    txt.addEventListener("focus", () => { edited = false; txt.select(); active = -1; search(); });
    txt.addEventListener("input", () => { edited = true; active = 0; searchSoon(); });
    txt.addEventListener("blur", () => {
      close();
      if (edited && txt.value.trim() === "") { if (holder.value) setVal("", true); return; }
      txt.value = curLabel; // tanlanmagan matn — oldingi qiymat qaytadi
    });
    txt.addEventListener("keydown", (e) => {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        if (list.hidden) { search(); return; }
        active = Math.max(0, Math.min(shown.length - 1, active + (e.key === "ArrowDown" ? 1 : -1)));
        draw();
      } else if (e.key === "Enter") {
        if (!list.hidden && shown[active]) { e.preventDefault(); setVal(shown[active].id, true, shown[active].label); close(); }
      } else if (e.key === "Escape") {
        if (!list.hidden) { e.preventDefault(); txt.value = curLabel; }
        close(); // röyxat hali oçilmagan bölsa ham: yöldagi javob uni keyin oçmasin
      }
    });
  }
  const foot = h("div", { class: "ref-foot" }, // tabindex -1: Tab keyingi maydonga ötsin, röyxat fokus ketişi bilan yopiladi
    h("a", { href: "#", tabindex: "-1", onmousedown: (e) => { e.preventDefault(); showAll(); } }, t("ref.show_all")),
    opts.noCreate || disabled ? null : h("button", { type: "button", class: "btn ref-create", tabindex: "-1", title: t("ref.create", { name: metaLbl("catalogs", f.ref_name) }),
      onmousedown: (e) => { e.preventDefault(); create(); } }, "+"));
  list.append(items, foot);
  const openBtn = h("button", { type: "button", class: "btn ref-open", title: t("ref.open") }, "⧉");
  openBtn.addEventListener("click", () => {
    if (holder.value) window.open(`#/catalog/${enc(f.ref_name)}/${enc(holder.value)}`, "_blank");
  });
  const el = h("div", { class: "ref-field" }, h("div", { class: "ref-box" }, txt, list), holder, opts.noCreate ? null : openBtn);
  return {
    el, input: holder, ready,
    get: () => (f.optional && holder.value === "" ? null : required(holder.value)), blank: () => holder.value === "",
    setFilter: async (p, keepCurrent) => {
      pred = p;
      if (keepCurrent || !holder.value || !pred) return;
      const row = await api("GET", `/api/v1/catalogs/${enc(f.ref_name)}/${enc(holder.value)}`).catch(() => null);
      if (row && !pred(row)) setVal("", false);
    },
  };
}

// chooseFromList — "Показать все": serverdan qidiruv bilan (birinchi CHOOSE_LIMIT ta);
// qator bosilsa tanlanadi. create — "+" (null bo'lsa ko'rsatilmaydi).
const CHOOSE_LIMIT = 100;
function chooseFromList(catalog, pred, create, extra) {
  const cat = refMeta("catalogs", catalog);
  const cols = cat.fields.filter((f) => f.type === "string" || f.type === "enum").slice(0, 4);
  return new Promise((resolve) => {
    const search = h("input", { type: "text", placeholder: t("ref.search_placeholder"), autocomplete: "off" });
    const tbody = h("tbody");
    const note = h("p", { class: "muted small" });
    let seq = 0;
    let timer = null;
    const close = (id) => { overlay.remove(); document.removeEventListener("keydown", onKey); resolve(id); };
    const onKey = (e) => { if (e.key === "Escape") close(null); };
    const draw = async () => {
      const my = ++seq;
      let rows;
      try { rows = await refSearch(catalog, search.value.trim(), CHOOSE_LIMIT + 1, extra); } catch (err) { toast(err, "err"); return; }
      if (my !== seq) return;
      note.textContent = rows.length > CHOOSE_LIMIT ? t("ref.first_n", { n: CHOOSE_LIMIT }) : "";
      rows = rows.slice(0, CHOOSE_LIMIT).filter((r) => !pred || pred(r));
      tbody.replaceChildren(...rows.map((r) => {
        const tr = h("tr", { class: "clickable" + (r.is_group ? " ref-group" : "") }, cols.map((c) => h("td", null, String(r[c.name] ?? ""))));
        tr.addEventListener("click", () => { state.refLbl.set(`${catalog}/${r.id}`, refRowLabel(catalog, r)); close(r.id); });
        return tr;
      }));
      if (!rows.length) tbody.replaceChildren(h("tr", null, h("td", { class: "muted", colspan: String(cols.length || 1) }, t("ref.nothing_found"))));
    };
    search.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(draw, 150); });
    const actions = [h("button", { type: "button", class: "btn", onclick: () => close(null) }, t("common.cancel"))];
    if (create) actions.unshift(h("button", { type: "button", class: "btn", onclick: () => { close(null); create(); } }, "+ " + t("common.create")));
    const overlay = h("div", { class: "overlay" }, h("div", { class: "card choose-list" },
      h("h2", null, lbl(cat)), search,
      h("div", { class: "table-wrap" }, h("table", { class: "grid" }, h("thead", null, h("tr", null, cols.map((c) => h("th", null, lbl(c))))), tbody)),
      note,
      h("div", { class: "form-actions" }, actions)));
    document.addEventListener("keydown", onKey);
    draw();
    document.body.append(overlay);
    search.focus();
  });
}

// pickDialog — Подбор (2026-12-07, P2; hujjat YAML'ida `pick:`): ma'lumotnomadan ko'plab element - har biriga
// miqdor, yonida qoldiq (balance registri, tovar kesimida) va narx (price_from rekviziti). Tanlov qidiruvlar
// orasida saqlanadi. Natija: tabel qismiga qo'yiladigan qatorlar (xom qiymatlar) yoki null.
function pickDialog(pick) {
  const cat = metaOf("catalogs", pick.catalog);
  const lf = labelField(cat);
  const chosen = new Map(); // id -> {row, qty}
  return new Promise((resolve) => {
    const search = h("input", { type: "text", placeholder: t("ref.search_placeholder"), autocomplete: "off" });
    const tbody = h("tbody");
    const note = h("p", { class: "muted small" });
    const count = h("span", { class: "muted" });
    const okBtn = h("button", { type: "button", class: "btn primary" }, t("pick.transfer"));
    let balances = null; // id -> qoldiq matni
    let seq = 0, timer = null;
    const close = (rows) => { overlay.remove(); document.removeEventListener("keydown", onKey); resolve(rows); };
    const onKey = (e) => { if (e.key === "Escape") close(null); };
    const showCount = () => { count.textContent = t("pick.selected", { n: chosen.size }); okBtn.disabled = !chosen.size; };
    const loadBalances = async () => {
      if (!pick.balance) return new Map();
      const b = pick.balance;
      const rows = await api("GET", `/api/v1/registers/${enc(b.register)}/balances?dimensions=${enc(b.dimension)}&resources=${enc(b.resource)}&hide_zero=true&limit=100000`);
      return new Map(rows.map((r) => [r.key[b.dimension], (r.resources || {})[b.resource]]));
    };
    const draw = async () => {
      const my = ++seq;
      let rows;
      try {
        if (!balances) balances = await loadBalances();
        rows = await refSearch(pick.catalog, search.value.trim(), CHOOSE_LIMIT + 1, cat.hierarchical ? { is_group: "false" } : {});
      } catch (err) { toast(err, "err"); return; }
      if (my !== seq) return;
      note.textContent = rows.length > CHOOSE_LIMIT ? t("ref.first_n", { n: CHOOSE_LIMIT }) : "";
      rows = rows.slice(0, CHOOSE_LIMIT);
      tbody.replaceChildren(...rows.map((r) => {
        const qty = h("input", { type: "text", inputmode: "decimal", class: "num", size: "8", value: chosen.has(r.id) ? chosen.get(r.id).qty.replace(".", numFmt().decimal) : "" });
        qty.addEventListener("input", () => {
          const v = normNum(qty.value);
          const ok = v === "" || /^\d+(\.\d+)?$/.test(v);
          qty.classList.toggle("invalid", !ok);
          if (ok && v !== "" && Number(v) !== 0) chosen.set(r.id, { row: r, qty: v });
          else chosen.delete(r.id);
          showCount();
        });
        const bal = balances.get(r.id);
        return h("tr", null,
          h("td", null, refRowLabel(pick.catalog, r)),
          pick.balance ? h("td", { class: "num" + (bal && bal.startsWith("-") ? " neg" : "") }, bal ? fmtDec(bal) : "") : null,
          pick.price_from ? h("td", { class: "num" }, r[pick.price_from] != null ? fmtDec(String(r[pick.price_from])) : "") : null,
          h("td", null, qty));
      }));
      if (!rows.length) tbody.replaceChildren(h("tr", null, h("td", { class: "muted", colspan: "4" }, t("ref.nothing_found"))));
    };
    search.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(draw, 150); });
    okBtn.addEventListener("click", () => {
      close([...chosen.values()].map(({ row, qty }) => {
        state.refLbl.set(`${pick.catalog}/${row.id}`, refRowLabel(pick.catalog, row));
        const out = { [pick.item]: row.id, [pick.quantity]: qty };
        if (pick.price && pick.price_from && row[pick.price_from] != null) out[pick.price] = String(row[pick.price_from]);
        return out;
      }));
    });
    const head = h("tr", null, h("th", null, lf ? lbl(cat.fields.find((f) => f.name === lf) || cat) : lbl(cat)),
      pick.balance ? h("th", { class: "num" }, t("pick.balance")) : null,
      pick.price_from ? h("th", { class: "num" }, t("pick.price")) : null,
      h("th", null, t("pick.quantity")));
    const overlay = h("div", { class: "overlay" }, h("div", { class: "card choose-list" },
      h("h2", null, t("pick.title", { name: lbl(cat) })), search,
      h("div", { class: "table-wrap" }, h("table", { class: "grid" }, h("thead", null, head), tbody)),
      note,
      h("div", { class: "form-actions" }, okBtn, h("button", { type: "button", class: "btn", onclick: () => close(null) }, t("common.cancel")), count)));
    document.addEventListener("keydown", onKey);
    showCount();
    draw();
    document.body.append(overlay);
    search.focus();
  });
}

// quickCreate — ma'lumotnoma elementini oynada yaratish (2026-12-01, havola maydonidagi "+").
// Natija: yangi element id'si yoki null (bekor qilindi).
// Yozilgan narsa sörovsiz yöqolmaydi; yopilgaç fokus oçgan maydonga qaytadi (O192).
function quickCreate(catalog, init = {}) {
  const cat = refMeta("catalogs", catalog);
  const back = document.activeElement;
  return new Promise((resolve) => {
    const inputs = cat.fields.map((f) => [f, input(f, f.locked ? undefined : init[f.name])]);
    const slot = h("div");
    slot.locate = locateIn("catalogs", catalog, inputs);
    const save = h("button", { type: "submit", class: "btn primary" }, t("common.save"));
    const cancel = h("button", { type: "button", class: "btn" }, t("common.cancel"));
    const title = t("ref.create", { name: lbl(cat) });
    const form = h("form", { class: "card quick-create", role: "dialog", "aria-modal": "true", "aria-label": title },
      h("h2", null, title), slot,
      formGrid(inputs.map(([f, i]) => [lbl(f), i.el])),
      h("div", { class: "form-actions" }, save, cancel));
    markRequired(inputs);
    const overlay = h("div", { class: "overlay" }, form);
    const snap = () => JSON.stringify(inputs.map(([f, i]) => rawValueOf(f, i)));
    const was = snap();
    const close = (id) => {
      if (!overlay.isConnected) return;
      overlay.remove();
      document.removeEventListener("keydown", onKey);
      if (back && back.isConnected) back.focus({ preventScroll: true });
      resolve(id);
    };
    overlay.dirty = () => snap() !== was || inputs.some(([, i]) => halfIn(i.el)); // isDirty ham söraydi
    overlay.gone = () => close(null); // boşqa sahifaga ötildi (onHashChange)
    const leave = () => { if (!overlay.dirty() || window.confirm(t("form.unsaved_action"))) close(null); };
    const onKey = (e) => { if (e.key === "Escape" && !e.defaultPrevented && isTopOverlay(overlay)) leave(); };
    document.addEventListener("keydown", onKey);
    cancel.addEventListener("click", leave);
    form.addEventListener("submit", (e) => {
      e.preventDefault();
      act(slot, [save], async () => {
        const missing = [], body = collect(sendable(inputs), missing, inputs);
        needFilled(missing);
        const res = await api("POST", `/api/v1/catalogs/${enc(catalog)}`, body);
        toast(t("common.saved"));
        close(res.id);
      });
    });
    document.body.append(overlay);
    const first = form.querySelector("input, select");
    if (first) first.focus();
  });
}

function refLabels(catalog) {
  if (!state.refs.has(catalog)) {
    // include_deleted=true: o'chirishga belgilangan element ham nomi bilan
    // ko'rinsin (eski hujjatlar unga havola qiladi); yangi tanlov
    // ro'yxatidan esa u chiqarib tashlanadi (map.deleted, qarang input()).
    const p = api("GET", `/api/v1/catalogs/${enc(catalog)}?include_deleted=true`).then((rows) => {
      const lf = labelField(refMeta("catalogs", catalog));
      const map = new Map();
      map.deleted = new Set();
      map.rows = new Map(); // choice_filter uchun: id -> to'liq qator
      for (const r of rows) {
        map.rows.set(r.id, r);
        let lbl = lf && r[lf] != null && r[lf] !== "" ? String(r[lf]) : "…" + shortId(r.id);
        if (r.deleted) {
          lbl += t("ref.deleted_suffix");
          map.deleted.add(r.id);
        }
        map.set(r.id, lbl);
      }
      return map;
    });
    p.catch(() => state.refs.delete(catalog));
    state.refs.set(catalog, p);
  }
  return state.refs.get(catalog);
}

// accountWithin (0.44) — choice_filter `in_hierarchy` (hisob nomlari): hisob o'zi yoki ota zanjiridagi biri
// ro'yxatda bo'lsa mos (ro'yxat ichida YOKI, shartlar orasida VA). Shart yo'q bo'lsa hammasi mos. `except` (0.67) -
// özi yoki otasi şu röyxatda bölgan hisob çiqarib taşlanadi.
function accountWithin(list, conds) {
  const hier = (conds || []).filter((c) => Array.isArray(c.in_hierarchy) && c.in_hierarchy.length);
  if (!hier.length) return () => true;
  const byId = new Map(list.map((a) => [a.id, a]));
  const chain = (a) => {
    const names = new Set();
    for (let x = a, guard = 0; x && guard < 100; x = byId.get(x.parent_id), guard++) if (x.name) names.add(x.name);
    return names;
  };
  return (a) => {
    const names = chain(a);
    return hier.every((c) => c.in_hierarchy.some((n) => names.has(n)) && !(c.except || []).some((n) => names.has(n)));
  };
}

// chooseAccount (0.67) - hisob tanlaş oynasi, 1C "План счетов" kabi: guruhlar daraxtda (tanlanmaydi), kod yoki nom
// böyiça qidiruv, ↑↓ va Enter. Faqat maydon şarti (choice_filter) ruxsat bergan hisoblar. Natija: hisob, "" - tozalaş,
// null - bekor.
function chooseAccount(f, current) {
  const back = document.activeElement;
  return new Promise((resolve) => {
    const search = h("input", { type: "text", placeholder: t("ref.search_placeholder"), autocomplete: "off" });
    const tbody = h("tbody");
    const within = { all: null, ok: null };
    let picks = []; // [{a, tr}] - tanlanadigan qatorlar, körinişdagi tartibda
    let active = -1;
    const close = (res) => {
      if (!overlay.isConnected) return; // keçikkan javob ikkinçi marta yopib, fokusni olib qöymasin
      overlay.remove();
      document.removeEventListener("keydown", onKey, true);
      window.removeEventListener("hashchange", cancel);
      if (back && back.isConnected) back.focus({ preventScroll: true });
      resolve(res);
    };
    const cancel = () => close(null);
    const setActive = (i) => {
      if (!picks.length) { active = -1; return; }
      active = Math.max(0, Math.min(picks.length - 1, i));
      picks.forEach((p, k) => { p.tr.classList.toggle("selected", k === active); p.tr.setAttribute("aria-selected", String(k === active)); });
      picks[active].tr.scrollIntoView({ block: "nearest" });
    };
    // Klaviş oynaniki: ostidagi forma va boşqa oynaga ötmaydi, Tab ham oyna içida aylanadi.
    const onKey = (e) => {
      if (!isTopOverlay(overlay) || e.isComposing) return;
      if (e.key === "Tab") {
        const els = [search, ...overlay.querySelectorAll("button")];
        const i = els.indexOf(document.activeElement);
        els[(i + (e.shiftKey ? els.length - 1 : 1)) % els.length].focus();
        e.preventDefault();
        return;
      }
      if (e.key === "Escape") cancel();
      else if (e.key === "ArrowDown" || e.key === "ArrowUp") setActive(active + (e.key === "ArrowDown" ? 1 : -1));
      else if (e.key === "Enter" && e.target === search && !e.ctrlKey && !e.metaKey && !e.altKey) { if (picks[active]) close(picks[active].a); }
      else return;
      e.preventDefault();
      e.stopPropagation();
    };
    const draw = () => {
      const list = within.all;
      if (!list) return;
      const q = search.value.trim().toLowerCase();
      const kids = new Map();
      const ids = new Set(list.map((a) => a.id));
      for (const a of list) { const p = ids.has(a.parent_id) ? a.parent_id : ""; if (!kids.has(p)) kids.set(p, []); kids.get(p).push(a); }
      const hit = (a) => a.code.toLowerCase().startsWith(q) || a.title.toLowerCase().includes(q);
      picks = [];
      // Guruh qatori faqat içida tanlanadigan hisob qolsa çiqadi; guruh topilsa içidagilari ham.
      const walk = (parent, depth, found) => (kids.get(parent) || []).flatMap((a) => {
        const match = found || !q || hit(a);
        const ok = match && (!a.is_group || f.any_group) && (a.is_active || f.any_account) && within.ok(a);
        const tr = h("tr", { class: (ok ? "clickable" : "acc-group") + (ok && a.is_group ? " ref-group" : "") },
          h("td", { class: "nowrap", style: `padding-left:${12 + Math.min(depth, 8) * 18}px` }, a.code),
          h("td", null, a.title, ok && !a.is_active ? [" ", h("span", { class: "badge draft" }, t("chart.inactive"))] : null));
        if (ok) { picks.push({ a, tr }); tr.addEventListener("click", () => close(a)); }
        const sub = walk(a.id, depth + 1, match);
        return ok || sub.length ? [tr, ...sub] : [];
      });
      const trs = walk("", 0, false);
      tbody.replaceChildren(...(trs.length ? trs : [h("tr", null, h("td", { class: "muted", colspan: "2" }, t("ref.nothing_found")))]));
      const cur = picks.findIndex((p) => p.a.id === current);
      setActive(cur >= 0 ? cur : 0);
    };
    search.addEventListener("input", draw);
    const overlay = h("div", { class: "overlay" }, h("div", { class: "card choose-list choose-account", role: "dialog", "aria-modal": "true", "aria-label": metaLbl("charts", f.ref_name) },
      h("h2", null, metaLbl("charts", f.ref_name)), search,
      h("div", { class: "table-wrap" }, h("table", { class: "grid" }, h("thead", null, h("tr", null, h("th", null, t("common.code")), h("th", null, t("common.name")))), tbody)),
      (f.choice_filter || []).length ? h("p", { class: "muted small" }, t("chart.only_allowed")) : null,
      h("div", { class: "form-actions" },
        current ? h("button", { type: "button", class: "btn", onclick: () => close("") }, t("sec.clear")) : null,
        h("button", { type: "button", class: "btn", onclick: cancel }, t("common.cancel")))));
    document.addEventListener("keydown", onKey, true);
    window.addEventListener("hashchange", cancel);
    document.body.append(overlay);
    search.focus();
    chartAccounts(f.ref_name).then((list) => { within.all = list; within.ok = accountWithin(list, f.choice_filter); draw(); })
      .catch((err) => { toast(err, "err"); cancel(); });
  });
}

// offBadge - balansdan taşqari hisob belgisi (röyxat, hisob kartoçkasi va aylanma-saldo bir xil körsatadi).
const offBadge = (a) => (a.off_balance ? h("span", { class: "badge draft", title: t("chart.off_balance_tip") }, t("chart.off_balance")) : null);

// chartAccounts — hisoblar rejasining bazadagi to'liq ro'yxati (oldindan
// belgilangan + dasturda qo'shilgan, 2026-09-18), kesh bilan; hisob qo'shilsa
// yoki tahrirlansa state.charts'dan o'chiriladi.
function chartAccounts(chart) {
  if (!state.charts.has(chart)) {
    const p = api("GET", `/api/v1/charts/${enc(chart)}`);
    p.catch(() => state.charts.delete(chart));
    state.charts.set(chart, p);
  }
  return state.charts.get(chart);
}

// preloadRefs — maydonlar havola qiladigan spravochnik va hisoblar
// rejalarining nom xaritalari: kalit — spravochnik nomi yoki "chart:<nom>".
// rowRefIds — qatorlardagi shu maydon qiymatlari (UUID): oddiy qator, hisobot `cells`, registr `dimensions`.
function rowRefIds(rows, fields, refName, kind) {
  const ids = new Set();
  const names = fields.filter((f) => f.ref_kind === kind && f.ref_name === refName).map((f) => f.name);
  for (const r of rows || []) {
    for (const src of [r, r.cells, r.dimensions, r.dims, r.key, r.fields]) {
      if (!src || typeof src !== "object") continue;
      for (const n of names) {
        const v = src[n];
        if (typeof v === "string" && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(v)) ids.add(v);
      }
    }
  }
  return [...ids];
}

// fetchByIds — `?ids=` bilan bo'laklab (URL uzunligi), o'chirishga belgilanganlar ham.
async function fetchByIds(kind, name, ids) {
  const out = [];
  for (let i = 0; i < ids.length; i += 150) {
    out.push(...(await api("GET", `/api/v1/${kind}/${enc(name)}?include_deleted=true&limit=1000&ids=${ids.slice(i, i + 150).join(",")}`)));
  }
  return out;
}

// catalogLabelsFor — faqat kerakli id'lar uchun nomlar xaritasi (to'liq kesh bo'lsa — undan).
async function catalogLabelsFor(catalog, ids) {
  if (state.refs.has(catalog)) return state.refs.get(catalog);
  const map = new Map();
  map.deleted = new Set();
  map.rows = new Map();
  for (const r of await fetchByIds("catalogs", catalog, ids)) {
    const l = refRowLabel(catalog, r);
    map.set(r.id, l);
    map.rows.set(r.id, r);
    if (r.deleted) map.deleted.add(r.id);
    state.refLbl.set(`${catalog}/${r.id}`, l);
  }
  return map;
}

// trimDecZeros — decimal matndagi kasr oxiridagi nollarni olib tashlaydi ("30.000" -> "30", "2.50" -> "2.5"):
// diagramma yorlig'ida ru/uz formatida "30,000" ming deb o'qilmasin. Faqat matn ustida, float yo'q.
function trimDecZeros(v) {
  const t = String(v);
  return /^-?\d+\.\d+$/.test(t) ? t.replace(/0+$/, "").replace(/\.$/, "") : t;
}

// preloadRefs — havola maydonlari nomlari. rows berilsa (2026-12-01, O2b) — faqat shu qatorlardagi
// id'lar so'raladi (katta ma'lumotnomani brauzerga to'liq yuklamaslik uchun); berilmasa — avvalgidek to'liq.
async function preloadRefs(fields, rows) {
  // Öqiş huquqi yöq maʼlumotnoma yoki hisoblar rejasi söralmaydi (server 403 beradi): sahifa oçiladi, nom örnida qisqa ID çiqadi.
  const names = [...new Set(fields.filter((f) => f.ref_kind === "catalog" && canRead("catalogs", f.ref_name)).map((f) => f.ref_name))];
  const charts = [...new Set(fields.filter((f) => f.ref_kind === "chart" && canRead("charts", f.ref_name)).map((f) => f.ref_name))];
  // Hujjatga havola (2026-12-01, masalan partiya = kirim hujjati): raqamlangan hujjat raqami bilan ko'rinadi.
  const docs = [...new Set(fields.filter((f) => f.ref_kind === "document").map((f) => f.ref_name))]
    .filter((d) => canRead("documents", d) && refMeta("documents", d).numbered);
  const maps = await Promise.all(names.map((n) => (rows ? catalogLabelsFor(n, rowRefIds(rows, fields, n, "catalog")) : refLabels(n))));
  const chartLists = await Promise.all(charts.map(chartAccounts));
  const docLists = await Promise.all(docs.map((d) => (rows
    ? fetchByIds("documents", d, rowRefIds(rows, fields, d, "document"))
    : api("GET", `/api/v1/documents/${enc(d)}?include_deleted=true`))));
  const out = new Map(names.map((n, i) => [n, maps[i]]));
  charts.forEach((c, i) => out.set("chart:" + c, new Map(chartLists[i].map((a) => [a.id, `${a.code} ${a.title}`]))));
  docs.forEach((d, i) => out.set("doc:" + d, new Map(docLists[i].map((x) => [x.id, x.number]))));
  return out;
}

// choice_filter (2026-10-01): ref maydon tanlovini boshqa maydon qiymatiga yoki o'zgarmas qiymatga
// qarab cheklaydi. Bog'lovchi maydon bo'sh bo'lsa shart qo'llanmaydi. Faqat interfeys yordamchisi.
function rawValue(inp) {
  const el = inp.input || inp.el;
  return el.type === "checkbox" ? String(el.checked) : el.value;
}

function choicePred(f, sibling) {
  return (row) => (f.choice_filter || []).every((c) => {
    const want = c.equals_field ? sibling(c.equals_field) : c.value;
    if (c.equals_field && (want === undefined || want === "")) return !c.required; // B70: egasi tanlanmagan - bo'sh
    return String(row[c.field] ?? "").toLowerCase() === String(want ?? "").toLowerCase();
  });
}

// wireChoiceFilters — fields/inputsByName: bir xil obyektdagi (forma sarlavhasi yoki tabel qator) maydonlar.
function wireChoiceFilters(fields, inputsByName) {
  for (const f of fields) {
    if (!f.choice_filter || !f.choice_filter.length) continue;
    const me = inputsByName.get(f.name);
    if (!me || !me.setFilter) continue;
    const sibling = (n) => { const i = inputsByName.get(n); return i ? rawValue(i) : undefined; };
    const pred = choicePred(f, sibling);
    const deps = f.choice_filter.map((c) => inputsByName.get(c.equals_field)).filter(Boolean);
    Promise.all([me.ready, ...deps.map((d) => d.ready)]).then(() => me.setFilter(pred, true));
    for (const d of deps) d.el.addEventListener("change", () => me.setFilter(pred, false));
  }
}

function fmt(f, v, refs, raw) {
  if (v === null || v === undefined) return "";
  if (f.format === "image") return raw ? v : (v ? imageThumb(v) : ""); // B69
  if (f.format === "richtext") return richPlain(v);
  switch (f.type) {
    case "ref":
      if (f.ref_kind === "catalog") {
        const m = refs && refs.get(f.ref_name);
        return (m && m.get(v)) || "…" + shortId(v);
      }
      if (f.ref_kind === "document") {
        const num = refs && refs.get("doc:" + f.ref_name) && refs.get("doc:" + f.ref_name).get(v);
        return h("a", { href: `#/document/${enc(f.ref_name)}/${enc(v)}` },
          num ? `${metaLbl("documents", f.ref_name)} ${num}` : `${metaLbl("documents", f.ref_name)} …${shortId(v)}`);
      }
      if (f.ref_kind === "chart") {
        const m = refs && refs.get("chart:" + f.ref_name);
        return (m && m.get(String(v).toLowerCase())) || "…" + shortId(v);
      }
      if (f.ref_kind === "chart_of_characteristics") { // ПВХ: xususiyatlar obyekti -> "nom: qiymat, ..."
        const parts = (f.chars || []).filter((c) => v[c.name] !== undefined && v[c.name] !== null)
          .map((c) => [`${lbl(c)}: `, fmt(c, v[c.name], refs, raw)]);
        if (parts.some(([, x]) => x instanceof Node)) return h("span", null, parts.flatMap((x, i) => (i ? [", ", ...x] : x))); // rasm xususiyati
        return parts.map((x) => x.join("")).join(", ");
      }
      return String(v);
    case "bool":
      return v ? t("common.yes") : t("common.no");
    case "timestamp":
      return wall(v, raw);
    case "decimal":
      return raw ? String(v) : fmtDec(v);
    case "enum":
      return valLbl(f.value_synonyms, v);
    default:
      if (typeof v === "object") return JSON.stringify(v);
      return String(v);
  }
}

// Muddat maydoni (2026-12-17, `deadline_warn`): qiymat "devor soati" (zona belgisi tashlanadi, brauzer soati
// böyiça). Muddatgaça `deadline_warn` daqiqadan kam - "soon" (sariq), ötgan - "over" (qizil), aks holda "".
function deadlineState(f, v) {
  if (!f || !f.deadline_warn || !v) return "";
  const d = new Date(String(v).replace(/(Z|[+-]\d\d:\d\d)$/, "").slice(0, 19));
  if (Number.isNaN(d.getTime())) return "";
  const left = d.getTime() - Date.now();
  return left < 0 ? "over" : left <= f.deadline_warn * 60000 ? "soon" : "";
}
// deadlineCell - ro'yxat kataği: bajarilgan topşiriq va öçirişga belgilangan yozuv belgilanmaydi.
function deadlineCell(f, r, content) {
  const st = r && !r.completed && !r.deleted ? deadlineState(f, r[f.name]) : "";
  return st ? h("span", { class: "deadline-" + st, title: t("deadline." + st) }, content) : content;
}
// deadlineWatch - formadagi kiritiş elementi: qiymat özgarganda va har 30 soniyada (element sahifada ekan).
function deadlineWatch(f, el, getValue) {
  if (!f.deadline_warn) return;
  const upd = () => {
    const st = deadlineState(f, getValue());
    el.classList.toggle("deadline-soon", st === "soon");
    el.classList.toggle("deadline-over", st === "over");
    el.title = st ? t("deadline." + st) : "";
  };
  el.addEventListener("input", upd);
  el.addEventListener("change", upd);
  upd();
  let idle = 0; // forma yopilgaç (element sahifadan çiqqaç) taymer töxtaydi
  const timer = setInterval(() => { if (el.isConnected) { idle = 0; upd(); } else if (++idle > 1) clearInterval(timer); }, 30000);
}

// input — maydon turiga mos kiritish elementi: {el, get(), blank()}.
// get() noto'g'ri yoki bo'sh qiymatda tushunarli xabar bilan xato tashlaydi
// (barcha maydonlar bazada majburiy).
// sendable - yuboriladigan maydonlar: `locked` - foydalanuvçi köradi, lekin yoza olmaydi (server 403 beradi).
const sendable = (inputs) => inputs.filter(([f]) => !f.locked);

function input(f, value, opts = {}) {
  const inp = buildInput(f, value, opts);
  const get = inp.get;
  inp.get = () => {
    try { return get(); } catch (err) { err.el = err.el || inp.el; throw err; } // forma şu maydonni belgilaydi
  };
  nameControls(inp.el, opts.label || lbl(f), !f.optional && !f.formula && f.type !== "bool");
  return inp;
}

// nameControls (O193) - ekran öqigiç uçun maydon nomi: yorliq yonidagi katakda (jadvalda - ustun boşida) turadi, brauzer uni özi bog'lamaydi.
function nameControls(el, label, required) {
  const q = "input:not([type=hidden]), select, textarea, [contenteditable]";
  for (const c of el.matches(q) ? [el] : el.querySelectorAll(q)) {
    if (c.hidden || c.hasAttribute("aria-label")) continue; // xususiyatlar guruhida har maydon öz nomini oldi
    c.setAttribute("aria-label", label);
    if (required) c.setAttribute("aria-required", "true");
  }
}

// emptyField - maydon töldirilmagan; cell - tabel qismi katagi uçun qisqaroq matn (sectionEditor).
function emptyField(label) {
  const err = new Error(t("errmsg.required", { label }));
  err.cell = t("errmsg.required_cell", { label });
  return err;
}

// halfDate - sana maydoni çala töldirilgan (masalan soati yöq): brauzer bunda böş qiymat beradi. Böş deb olinsa yozilgan sana
// jimgina yöqolardi. dateVal - maydon qiymati, çala bölsa xato.
const halfDate = (el) => !!(el && el.validity && el.validity.badInput && /^date/.test(el.type));
function dateVal(el, label) {
  if (!halfDate(el)) return el.value;
  const key = el.type === "date" ? "errmsg.date_partial" : "errmsg.datetime_partial";
  const err = new Error(t(key, { label }));
  err.cell = t(key + "_cell", { label });
  err.el = el;
  throw err;
}

// halfIn - el özi yoki uning içidagi (xususiyatlar guruhi) çala sana; needWhole - şunday maydon bölsa xato.
const halfIn = (el) => (halfDate(el) ? el : el && el.querySelectorAll ? [...el.querySelectorAll("input")].find(halfDate) : undefined);
const needWhole = (inps) => { for (const i of inps) if (halfIn(i.el)) i.get(); };

// draftGet - yarimta qoralama uçun qiymat (incomplete_drafts): böş maydon xato emas, notögri yozilgani - xato. Majburiysi
// miss() ga aytiladi.
function draftGet(f, inp, miss) {
  if (f.type === "bool" || f.ref_kind === "chart_of_characteristics" || !inp.blank()) return inp.get();
  if (!f.optional) miss(f, inp);
  return f.type === "string" ? "" : null;
}

// collect - forma qiymatlari (pairs: [[maydon, input()]]); böş majburiylari missing ga yiğiladi. group - guruh yozuvi: nomidan boşqa
// maydonlari böş qolişi mumkin. all - şartli majburiylik (required_when) uçun hamma maydon, yuborilmaydiganlari ham.
function collect(pairs, missing, all = pairs, group = false) {
  const miss = (f, inp) => missing.push({ el: inp.el, place: lbl(f) });
  const raw = pairs.some(([f]) => f.required_when) ? Object.fromEntries(all.map(([f, i]) => [f.name, rawValueOf(f, i)])) : null;
  return Object.fromEntries(pairs.map(([f, i]) => {
    if (group && f.group_optional && i.blank()) return [f.name, null];
    if (f.required_when && i.blank() && reqMet(f.required_when, raw, all.map(([x]) => x))) miss(f, i);
    return [f.name, draftGet(f, i, miss)];
  }));
}

// needFilled - böş majburiy maydonlarning hammasi bitta xatoda aytiladi va belgilanadi (actErr, err.els).
function needFilled(missing) {
  if (!missing.length) return;
  const err = missing.length === 1 ? emptyField(missing[0].place) : new Error(incompleteText(missing.map((x) => x.place)));
  err.els = missing.map((x) => x.el);
  throw err;
}

// markRequired (O191) - majburiy maydon yorliğida "*". Şartli majburiylikni (required_when) wireFieldLogic özi qöyadi. group - collect dagi kabi.
function markRequired(pairs, group = false) {
  for (const [f, i] of pairs) {
    if (f.optional || f.formula || f.locked || f.type === "bool" || f.ref_kind === "chart_of_characteristics") continue;
    const lab = fieldLabel(i.el);
    if (lab) lab.classList.toggle("req", !(group && f.group_optional));
  }
}

// fieldBox - maydonning formadagi eng taşqi örami, fieldLabel - yorliği (gridda oldingi katak, örama içida - özining yorliği).
const fieldBox = (el) => el.closest(".form-hfield") || el.closest(".field-top") || el.closest(".fp-field") || el;
const cellLabel = (box) => { const p = box.previousElementSibling; return p && p.tagName === "LABEL" ? p : null; };
function fieldLabel(el) {
  const box = fieldBox(el), cell = cellLabel(box);
  return (box !== el && box.querySelector(":scope > label, :scope > .field-top > label")) || (cell && cell.textContent ? cell : null);
}

// charsOf - xususiyatlar qiymati: obyekt yoki uning JSON matni (skript va baza şunday beradi). Buzuq matn - null.
function charsOf(v) {
  if (typeof v === "string" && v) try { v = JSON.parse(v); } catch { return null; }
  return v && typeof v === "object" ? v : {};
}

function buildInput(f, value, opts) {
  const denied = refDenied(f);
  const disabled = !!opts.disabled || denied || !!f.locked;
  const label = opts.label || lbl(f);
  const required = (v) => {
    if (!f.optional && String(v).trim() === "") throw emptyField(label); // faqat böş joy ham böş (server ham şunday)
    return v;
  };

  // Ishlov parametri `type: file` (2026-12-08): get() File obyektini beradi, yuborishdan oldin fileParam() bilan
  // {name, data: base64} ga aylantiriladi (processorParamValues).
  if (f.format === "file") {
    const el = h("input", { type: "file", disabled });
    return { el, get: () => { const file = el.files && el.files[0]; if (!file) throw emptyField(label); return file; }, blank: () => !(el.files && el.files.length) };
  }
  if (f.type === "bool") {
    const el = h("input", { type: "checkbox", checked: !!value, disabled });
    return { el, get: () => el.checked, blank: () => !el.checked };
  }
  if (f.type === "enum") {
    const el = h("select", { disabled }, h("option", { value: "" }, "—"), (f.values || []).map((v) => h("option", { value: v }, valLbl(f.value_synonyms, v))));
    el.value = value ?? "";
    return { el, get: () => (f.optional && el.value === "" ? null : required(el.value)), blank: () => el.value === "" };
  }
  if (f.type === "ref" && f.ref_kind === "chart_of_characteristics") {
    // ПВХ (2026-10-02): har xususiyat uchun o'z kiritish elementi; bo'sh qoldirilganlar saqlanmaydi.
    const cur = charsOf(value) || {};
    const subs = (f.chars || []).map((c) => [c, input(c, cur[c.name], { disabled })]);
    const el = formGrid(subs.map(([c, i]) => [lbl(c), i.el]));
    const val = (c, i) => { try { return i.get(); } catch { return rawValueOf(c, i); } }; // hali çala yozilgan bölişi mumkin
    // said - "yöq" deb aniq berilgan belgilar (saqlangan, skript qöygan yoki foydalanuvçi olib taşlagan): berilmaganidan farqli.
    const said = new Set(subs.filter(([c]) => c.type === "bool" && cur[c.name] != null).map(([c]) => c.name));
    for (const [c, i] of subs) if (c.type === "bool") i.el.addEventListener("change", () => said.add(c.name));
    const given = () => subs.filter(([c, i]) => !i.blank() || said.has(c.name));
    return {
      el, blank: () => !given().length,
      // Skriptga bazadagidek JSON matn boradi: kalitlar tartiblangan, <, > va & belgilari \u bilan (api/chars.go, Go json.Marshal).
      raw: () => {
        const set = given().sort(([a], [b]) => (a.name < b.name ? -1 : 1));
        return set.length ? JSON.stringify(Object.fromEntries(set.map(([c, i]) => [c.name, val(c, i)]))).replace(/[<>&\u2028\u2029]/g, (s) => "\\u" + s.charCodeAt(0).toString(16).padStart(4, "0")) : "";
      },
      put: (v) => {
        const o = charsOf(v);
        if (!o) return;
        for (const [c, i] of subs) {
          setInputValue(c, i, o[c.name] ?? (c.type === "bool" ? false : ""));
          if (c.type === "bool") { if (o[c.name] != null) said.add(c.name); else said.delete(c.name); }
        }
      },
      get: () => Object.fromEntries(given().map(([c, i]) => [c.name, i.get()])),
    };
  }
  if (f.type === "ref" && f.ref_kind === "catalog") {
    const inp = refCombo(f, value, denied ? { ...opts, noCreate: true } : opts, disabled, required);
    if (denied) inp.el.title = t("errors.no_access");
    return inp;
  }
  if (f.type === "ref" && f.ref_kind === "document") {
    // Hujjatga havola (2026-12-01, masalan sotuvdagi "Заказ покупателя"): oxirgi 200 ta hujjat
    // raqami va sanasi bilan; joriy qiymat ro'yxatda bo'lmasa ham saqlanadi.
    const el = h("select", { disabled }, h("option", { value: "" }, f.optional ? "—" : t("common.select")));
    selectValue(el, value);
    if (denied) el.title = t("errors.no_access");
    const target = canRead("documents", f.ref_name) ? refMeta("documents", f.ref_name) : null;
    const ready = denied ? Promise.resolve() : api("GET", `/api/v1/documents/${enc(f.ref_name)}?sort=date&order=desc&limit=200`).then((list) => {
      const cur = el.value;
      [...el.options].slice(1).forEach((o) => o.remove());
      for (const d of list) {
        if (d.deleted && d.id !== cur) continue;
        el.append(h("option", { value: d.id }, `${d.number || "…" + shortId(d.id)} — ${wall(d.date)}${d.posted || (target && target.postable === false) ? "" : " (" + t("status.draft") + ")"}`));
      }
      selectValue(el, cur);
    }).catch((err) => toast(err, "err"));
    return {
      el, ready,
      get: () => (f.optional && el.value === "" ? null : required(el.value)), blank: () => el.value === "",
    };
  }
  if (f.type === "ref" && f.ref_kind === "chart") {
    // Hisob tanlash (2026-09-18): faqat provodka yoziladigan (barg), faol
    // hisoblar; joriy qiymat nofaol/guruh bo'lsa ham ko'rinib qoladi. Bosilganda brauzer röyxati emas, hisoblar
    // rejasi oynasi oçiladi (0.67); fokusda kod yozib tanlaş avvalgidek işlaydi. Otborda nofaollari ham (anyAccount).
    const accText = (a) => `${a.code} ${a.title}${a.is_active ? "" : ` (${t("chart.inactive")})`}`;
    const el = h("select", { disabled }, h("option", { value: "" }, t("common.select_account")));
    selectValue(el, value ? String(value).toLowerCase() : "");
    if (denied) el.title = t("errors.no_access");
    else chartAccounts(f.ref_name).then((list) => {
      const cur = el.value;
      [...el.options].slice(1).forEach((o) => o.remove());
      const within = accountWithin(list, f.choice_filter);
      for (const a of list) {
        if (((a.is_group && !f.any_group) || !(a.is_active || f.any_account) || !within(a)) && a.id !== cur) continue;
        el.append(h("option", { value: a.id }, accText(a)));
      }
      selectValue(el, cur);
    }).catch((err) => toast(err, "err"));
    const choose = async () => {
      const a = await chooseAccount(f, el.value);
      if (a === null || !el.isConnected || el.disabled || (a ? a.id : "") === el.value) return; // oyna oçiqligida skript maydonni yopgan bölişi mumkin
      if (a && ![...el.options].some((o) => o.value === a.id)) el.append(h("option", { value: a.id }, accText(a)));
      el.value = a ? a.id : "";
      el.dispatchEvent(new CustomEvent("change", { bubbles: true, detail: "picked" }));
    };
    const opens = (e) => (e.type === "mousedown" ? e.button === 0 : e.key === "F4" || e.key === " " || (e.altKey && e.key === "ArrowDown"));
    for (const ev of ["mousedown", "keydown"]) el.addEventListener(ev, (e) => {
      if (el.disabled || denied || !opens(e)) return;
      e.preventDefault();
      el.focus();
      choose();
    });
    return { el, get: () => (f.optional && el.value === "" ? null : required(el.value)), blank: () => el.value === "" };
  }
  if (f.type === "timestamp" && f.last_day) return lastDayInput(value, label, disabled);
  if (f.type === "timestamp") {
    const el = h("input", { type: "datetime-local", step: "1", disabled });
    el.value = toLocalInput(value);
    deadlineWatch(f, el, () => el.value); // 2026-12-17: muddat maydoni
    const get = () => { const v = dateVal(el, label); return f.optional && v === "" ? null : fromLocalInput(required(v)); };
    return { el, get, blank: () => el.value === "" && !halfDate(el) };
  }
  if (f.type === "int") {
    const el = h("input", { type: "text", inputmode: "numeric", class: "num", value: value ?? "", disabled });
    selectOnEnter(el);
    return {
      el,
      blank: () => el.value.trim() === "",
      get: () => {
        if (f.optional && el.value.trim() === "") return null; // ixtiyoriy (2026-12-01) — NULL
        const s = required(el.value.trim());
        if (!/^-?\d+$/.test(s) || !Number.isSafeInteger(Number(s))) throw new Error(t("errors.enter_integer", { label }));
        return Number(s);
      },
    };
  }
  if (f.type === "decimal") {
    const scale = f.scale || 0;
    const el = h("input", {
      type: "text", inputmode: "decimal", class: "num", value: value ?? "", disabled,
      placeholder: scale ? "0" + numFmt().decimal + "0".repeat(scale) : "0",
    });
    wireNumInput(el, scale);
    return {
      el,
      blank: () => el.value.trim() === "",
      get: () => {
        if (f.optional && el.value.trim() === "") return null; // ixtiyoriy (2026-12-01) — NULL
        const s = required(normNum(el.value));
        const m = /^-?\d+(?:\.(\d+))?$/.exec(s);
        if (!m) throw new Error(t("errors.enter_number", { label }));
        // Ko'p xonali kasr bazada jim yumaloqlanib ketmasligi uchun.
        if (m[1] && m[1].replace(/0+$/, "").length > scale) {
          throw new Error(t("errors.too_many_decimals", { label, scale }));
        }
        return s;
      },
    };
  }
  if (f.format === "image") {
    // B69: rasm - ko'rinish, yuklash, olib tashlash; qiymat - rasm identifikatori.
    let cur = value || "", turn = 0; // turn - qiymat necha marta almaşgani: keçikkan yuklaş keyingi tanlovni bosmaydi
    const view = h("div", { class: "img-field" });
    view.rawState = () => cur;
    const file = h("input", { type: "file", accept: "image/png,image/jpeg,image/gif,image/webp", hidden: true });
    const pick = h("button", { type: "button", class: "btn", disabled }, t("image.choose"));
    const clear = h("button", { type: "button", class: "btn", disabled }, "✕");
    const show = () => {
      view.replaceChildren(cur ? imageThumb(cur, "img-preview") : h("span", { class: "muted" }, t("image.none")));
      clear.classList.toggle("img-none", !cur); // hidden emas: örni saqlansin (style.css, .img-input)
    };
    // Skript (on_change) yangi qiymatni olişi uçun "change" yuklaşdan KEYIN ketadi; fayl maydonining özinikini forma körmaydi.
    const set = (v) => { turn++; cur = v; show(); for (const ev of ["input", "change"]) view.dispatchEvent(new Event(ev, { bubbles: true })); };
    pick.addEventListener("click", () => file.click());
    clear.addEventListener("click", () => set(""));
    file.addEventListener("change", async (e) => {
      e.stopPropagation();
      const fl = file.files && file.files[0];
      file.value = "";
      if (!fl) return;
      pick.disabled = true;
      const my = ++turn;
      try { const id = await uploadImage(fl); if (my === turn) set(id); }
      catch (err) { toast(err, "err"); }
      finally { pick.disabled = disabled; }
    });
    show();
    const el = h("div", { class: "img-input" }, h("div", { class: "img-actions" }, pick, clear, file), view);
    return { el, get: () => required(cur), blank: () => cur === "", raw: () => cur, put: (v) => { if (cur !== (v || "")) { turn++; cur = v || ""; show(); } } };
  }
  if (f.format === "richtext") {
    // B69: formatlangan matn - qalin, kursiv, tagiga chizilgan, ro'yxatlar.
    const ed = h("div", { class: "rich-edit", role: "textbox", "aria-multiline": "true", contenteditable: disabled ? "false" : "true" });
    ed.append(richNodes(value || ""));
    const cmd = (c, label, title) => {
      const b = h("button", { type: "button", class: "btn rich-btn", title, disabled }, label);
      b.addEventListener("mousedown", (e) => { e.preventDefault(); document.execCommand(c); ed.dispatchEvent(new Event("input", { bubbles: true })); });
      return b;
    };
    const bar = h("div", { class: "rich-bar" }, cmd("bold", h("b", null, "B"), t("rich.bold")), cmd("italic", h("i", null, "I"), t("rich.italic")),
      cmd("underline", h("u", null, "U"), t("rich.underline")), cmd("insertUnorderedList", "•", t("rich.ul")), cmd("insertOrderedList", "1.", t("rich.ol")));
    const el = h("div", { class: "rich-input" }, disabled ? null : bar, ed);
    const raw = () => (ed.textContent.trim() === "" ? "" : richHTML(ed));
    ed.rawState = raw;
    let entered = raw(); // contenteditable "change" bermaydi: çiqişda matn almaşgan bölsa şu yerda beriladi (on_change)
    ed.addEventListener("focus", () => { entered = raw(); });
    ed.addEventListener("blur", () => { if (ed.isConnected && raw() !== entered) { entered = raw(); ed.dispatchEvent(new Event("change", { bubbles: true })); } });
    return { el, get: () => required(raw()), blank: () => ed.textContent.trim() === "", raw,
      put: (v) => { const next = h("div", null, richNodes(v || "")); if (richHTML(next) !== richHTML(ed)) { ed.replaceChildren(...next.childNodes); entered = raw(); } } }; // skript qöygani foydalanuvçi tahriri emas
  }
  if (f.multiline) {
    // Ko'p qatorli matn (2026-12-01, `multiline: true`).
    const ta = h("textarea", { rows: 3, disabled, maxlength: f.length || null });
    ta.value = value ?? "";
    return { el: ta, get: () => required(ta.value), blank: () => ta.value.trim() === "" };
  }
  const el = h("input", { type: "text", value: value ?? "", disabled, maxlength: f.length || null });
  // Format (B61, `pattern:`): saqlashdan oldin tekshiriladi; JS RegExp ifodani tushunmasa - faqat server tekshiradi.
  let re = null;
  if (f.pattern) { try { re = new RegExp(f.pattern, "u"); } catch { re = null; } }
  if (f.pattern_message) el.title = valLbl({ m: f.pattern_message }, "m");
  return {
    el, blank: () => el.value.trim() === "",
    get: () => {
      const v = el.value;
      if (re && !(v === "" && (f.optional || f.group_optional)) && !re.test(v)) {
        throw new Error(t("errors.bad_format", { label, hint: f.pattern_message ? valLbl({ m: f.pattern_message }, "m") : f.pattern }));
      }
      return required(v);
    },
  };
}

function formGrid(rows, columns) {
  const cls = "form-grid" + (columns > 1 ? ` cols-${columns}` : "");
  const grid = h("div", { class: cls }, rows.map(([label, el]) => [h("label", null, label), el]));
  if (columns > 1) fitColumns(grid, columns);
  return grid;
}

// fitColumns - eʼlon qilingan ustunlar sig'masa (maydon minField dan tor), ularni kamaytiradi; joy çiqsa qaytaradi. Media sörov bunga
// yetmaydi: joy oynadan taşqari yorliqlar uzunligi, çap menyu va masştabga ham bog'liq.
function fitColumns(grid, max) {
  // Maydonning eng tor kengligi: sana kesilmasin, havolada tugmadan taşqari nomga ham joy qolsin; şartli otborda yonida şart tanlovi
  // (.cond-op) ham bor. Hisobga kirmaydi: davr (.filter-range) - butun qatorda, yaşirin maydon (visible_when) - joy olmaydi. Otbor şartida
  // (O127) esa yaşirin qiymat ham hisobda: «böş» tanlansa ustunlar sakramasin.
  const need = (cell) => {
    const has = (sel) => [cell, ...cell.querySelectorAll("*")].some((e) => e.matches(sel) && (e.closest(".cond-value") || !e.closest("[hidden]")));
    return (has("input[type=datetime-local]") ? 195 : has(".ref-field") ? 160 : has("input[type=date]") ? 130 : 100) + (has(".filter-cond") ? 134 : 0);
  };
  const fit = () => {
    if (!grid.clientWidth) return; // hali sahifada emas yoki yopiq sahifada
    const minField = Math.max(100, ...[...grid.children].filter((c) => c.offsetWidth && !c.matches("label, .filter-range, .fit-ruler")).map(need));
    for (let n = max; n >= 1; n--) {
      for (let i = 2; i <= max; i++) grid.classList.toggle(`cols-${i}`, i === n);
      const w = getComputedStyle(grid).gridTemplateColumns.split(" ").map(parseFloat); // yorliq, maydon, yorliq, maydon...
      if (w.length <= 2 || (w.every((x, i) => i % 2 === 0 || x >= minField) && grid.scrollWidth <= grid.clientWidth)) return;
    }
  };
  // Kenglik öz balandligi bilan özgarmaydigan elementda kuzatiladi: gridning özi kuzatilsa har moslaş kuzatuvçini qayta uyg'otardi.
  const ruler = h("span", { class: "fit-ruler" });
  grid.append(ruler);
  new ResizeObserver(fit).observe(ruler);
  // visible_when - hidden, required_when - yorliqda "*" (class). fit gridning öz class'ini özgartiradi: u hisobga olinmaydi, aks holda takror çaqirilardi.
  new MutationObserver((ms) => ms.some((m) => m.attributeName === "hidden" || m.target.tagName === "LABEL") && fit())
    .observe(grid, { subtree: true, attributes: true, attributeFilter: ["hidden", "class"] });
}

// headerGroups — schema.form (metadata.FormDef, 2026-09-18, "Forma
// dizayneri") bo'lsa, sarlavha maydonlarini e'lon qilingan guruhlarga
// bo'ladi; `form` yo'q bo'lsa (yoki guruhlar bo'sh) — hammasi bitta,
// sarlavhasiz guruhda (eski, flat xulq — pay-as-you-go). Formada
// TILGA OLINMAGAN maydonlar (yangi qo'shilgan atribut kabi) yo'qolib
// qolmasligi uchun oxirida sarlavhasiz qo'shimcha guruhga tushadi.
function headerGroups(fields, form) {
  // Sarlavhasiz (2026-12-06): 1C kabi, yagona standart guruhda "Шапка" yozuvi chiqmaydi.
  if (!form || !form.groups.length) return [{ title: "", columns: 1, fields }];
  const rest = new Map(fields.map((f) => [f.name, f]));
  const groups = form.groups.map((g) => {
    const gf = [];
    for (const n of g.fields) {
      const f = rest.get(n);
      if (f) { gf.push(f); rest.delete(n); }
    }
    return { title: g.title, columns: g.columns || 1, fields: gf, page: g.page || "" };
  });
  if (rest.size) groups.push({ title: t("common.other"), columns: 1, fields: [...rest.values()], page: "" });
  return groups;
}

// formPages (2026-12-01): guruhlarda `page` bo'lsa — vkladkalar (bo'sh page — birinchi "Основное"
// sahifasi); bo'lmasa elementlar o'zgarishsiz. els[i] — groups[i] ning DOM elementi.
function formPages(groups, els) {
  if (!groups.some((g) => g.page)) return els;
  const names = [];
  groups.forEach((g) => { const n = g.page || ""; if (!names.includes(n)) names.push(n); });
  if (names.includes("")) { names.splice(names.indexOf(""), 1); names.unshift(""); }
  const panes = names.map((n) => h("div", { class: "form-page" }, els.filter((_, i) => (groups[i].page || "") === n)));
  const tabs = names.map((n, i) => h("button", { type: "button", class: "form-tab" + (i === 0 ? " active" : "") }, n || t("form.main_page")));
  const show = (k) => {
    panes.forEach((p, i) => { p.hidden = i !== k; });
    tabs.forEach((b, i) => b.classList.toggle("active", i === k));
  };
  tabs.forEach((b, i) => { b.addEventListener("click", () => show(i)); panes[i].fpShow = () => show(i); });
  show(0);
  return [h("div", { class: "form-tabs" }, tabs), ...panes];
}

// formSectionOrder — schema.form.sections[name].columns bo'yicha
// TARTIBLAYDI (hech qachon YASHIRMAYDI — tabel qismi maydonlari hujjat
// saqlashda majburiy, birortasini UI'dan yashirish saqlashni buzardi).
// Ro'yxatda yo'q maydonlar oxirida, o'z tartibida qoladi.
function formSectionOrder(fields, form, sectionName) {
  const order = form && form.sections && form.sections[sectionName] && form.sections[sectionName].columns;
  if (!order || !order.length) return fields;
  const rest = new Map(fields.map((f) => [f.name, f]));
  const out = [];
  for (const n of order) {
    const f = rest.get(n);
    if (f) { out.push(f); rest.delete(n); }
  }
  out.push(...rest.values());
  return out;
}

// formGroupsEl — headerGroups()ni kartalar (har guruh — sarlavha + N
// ustunli grid) sifatida chizadi. `inputOf(f)` — {el,get,blank} qaytaradi
// (mavjud `input()` funksiyasi bilan bir xil shartnoma).
// autoSingleOf (2026-12-06, 1C "Несколько организаций"): `auto_single` maydonlar havola qilgan ma'lumotnomalarda
// AYNAN bitta faol element (o'chirishga belgilanmagan, guruh emas, foydalanuvchiga ko'rinadigan) bo'lsa - Map
// ma'lumotnoma -> shu elementning id'si. Har ma'lumotnomaga bitta so'rov (limit=2). Xato bo'lsa - yo'q (maydon
// odatdagidek). singleFields - shu natijadan Map maydon nomi -> id.
async function autoSingleOf(fields) {
  const targets = [...new Set(fields.filter((f) => f.auto_single && f.ref_kind === "catalog").map((f) => f.ref_name))];
  if (!targets.length) return new Map();
  return new Map(await Promise.all(targets.map(async (c) => {
    const cm = (state.meta.catalogs || []).find((x) => x.name === c);
    const qs = new URLSearchParams({ limit: "2" });
    if (cm && cm.hierarchical) qs.set("is_group", "false");
    try {
      const list = await api("GET", `/api/v1/catalogs/${enc(c)}?${qs}`);
      return [c, list.length === 1 ? list[0].id : null];
    } catch {
      return [c, null];
    }
  })));
}

function singleFields(fields, cats) {
  const out = new Map();
  for (const f of fields) if (f.auto_single && f.ref_kind === "catalog" && cats.get(f.ref_name)) out.set(f.name, cats.get(f.ref_name));
  return out;
}

// applyAutoSingle - YANGI yozuvda bo'sh maydonga yagona elementni qo'yadi va formadan yashiriladigan maydonlar
// to'plamini qaytaradi: qiymat yagona elementga teng bo'lsa. Saqlangan yozuvda boshqa qiymat (yoki bo'sh) turgan
// bo'lsa maydon ko'rinadi - foydalanuvchi uni ko'rishi va o'zgartirishi kerak, jim to'ldirilmaydi.
function applyAutoSingle(single, values, isNew) {
  const hidden = new Set();
  for (const [name, id] of single) {
    if (isNew && (values[name] == null || values[name] === "")) values[name] = id;
    if (values[name] === id) hidden.add(name);
  }
  return hidden;
}

function formGroupsEl(fields, form, inputOf) {
  if (!fields.length) return null;
  const groups = headerGroups(fields, form).filter((g) => g.fields.length); // auto_single yashirgan guruh chiqmaydi
  return formPages(groups, groups.map((g) => h("section", { class: "card" },
    g.title ? h("h2", { class: "form-group-title" }, g.title) : null,
    formGrid(g.fields.map((f) => [lbl(f), inputOf(f).el]), g.columns))));
}

// formGroupsInline — formGroupsEl'ga o'xshaydi, lekin har guruhni alohida
// `.card`ga O'RAMAYDI (chaqiruvchi allaqachon o'z kartasi ichida —
// catalogForm). `form:` yo'q bo'lsa — eski, sarlavhasiz flat formGrid
// (catalogForm'ning avvalgi ko'rinishi, pay-as-you-go).
function formGroupsInline(fields, form, inputOf) {
  if (!fields.length) return null;
  if (!form || !form.groups.length) return formGrid(fields.map((f) => [lbl(f), inputOf(f).el]));
  const groups = headerGroups(fields, form).filter((g) => g.fields.length);
  return formPages(groups, groups.map((g) => h("div", { class: "form-group" },
    g.title ? h("h3", { class: "form-group-title" }, g.title) : null,
    formGrid(g.fields.map((f) => [lbl(f), inputOf(f).el]), g.columns))));
}

// ---------------------------------------------------------------------------
// Buyruqlar paneli (0.31, metadata/cmdpanel.go): forma tugmalari kalit bilan (data-cmd), konfiguratsiyadagi
// command_panel {order, hidden, more} - tartib (har konteyner içida), yaşiriş, "Ещё" menyusiga olib qo'yiş.
// ---------------------------------------------------------------------------

// keepMenuInView - tugma çap çetga tuşganda oçilgan menyu ekrandan çiqib ketmaydi. Ölçov ekran pikselida, `right` esa
// masştabga köpaytiriladi - şuning uçun bölinadi (B35).
function keepMenuInView(menu, list) {
  menu.addEventListener("toggle", () => {
    list.style.right = "";
    const over = menu.open ? 8 - list.getBoundingClientRect().left : 0;
    if (over > 0) list.style.right = -over / zoomFactor() + "px";
  });
}

// dropMenu (2026-12-12) - bir neçta tugmani "Nom ▾" röyxatiga yiğadi; bitta bo'lsa özi, bo'ş bo'lsa null.
// Elementlar data-cmd bilan qoladi - buyruqlar paneli sozlamasi (yaşiriş, tartib) ularga ham ta'sir qiladi.
function dropMenu(label, items, always) {
  items = (items || []).filter(Boolean);
  if (!items.length) return null;
  if (items.length === 1 && !always) return items[0]; // always - bitta buyruq ham menyu içida
  const list = h("div", { class: "cmd-more-list" }, items);
  const menu = h("details", { class: "cmd-more doc-drop" }, h("summary", { class: "btn" }, label.replace(/ ▾$/, "") + " ▾"), list);
  list.addEventListener("click", () => { menu.open = false; });
  const outside = (e) => { if (!menu.contains(e.target)) menu.open = false; };
  keepMenuInView(menu, list);
  menu.addEventListener("toggle", () => {
    if (menu.open) document.addEventListener("click", outside);
    else document.removeEventListener("click", outside);
  });
  return menu;
}

// relatedLinks (2026-12-18, metadata/related.go `related:`): formadagi "Перейти" - boşqa röyxat yoki hisobot şu yozuv
// böyiça отбор bilan ("#/document/Sale?customer=<id>"). Qiymat: $id - yozuv id'si, $<maydon> - yozuv maydoni, aks holda
// matn. Nişonni öqiş huquqi bo'lmasa tugma çiqmaydi; maydon böş bo'lsa tugma faol emas.
function relatedLinks(list, id, rec) {
  return (list || []).filter((r) => objVisible(r.kind, r.object)).map((r) => {
    const q = new URLSearchParams();
    let missing = false;
    for (const [k, v] of Object.entries(r.filter || {})) {
      const val = v === "$id" ? id : String(v).startsWith("$") ? (rec || {})[v.slice(1)] : v;
      if (val === undefined || val === null || val === "") missing = true;
      else q.set(k, String(val));
    }
    const title = r.synonyms ? lbl(r) : objLabel(r.kind, r.object);
    if (missing) return cmdTag("related:" + r.name, h("button", { type: "button", class: "btn", disabled: true, title: t("related.empty") }, title));
    return cmdTag("related:" + r.name, h("a", { class: "btn", href: `#/${r.kind}/${enc(r.object)}?${q}` }, title));
  });
}

function cmdTag(key, el) {
  if (el && el.dataset) el.dataset.cmd = key;
  return el;
}

function applyCmdPanel(root, cp) {
  const els = [...root.querySelectorAll("[data-cmd]")];
  if (document.body.classList.contains("form-preview")) {
    const seen = new Map();
    for (const e of els) if (e.dataset.cmd !== "movements" && !seen.has(e.dataset.cmd)) seen.set(e.dataset.cmd, e.textContent.trim() || e.title || e.dataset.cmd);
    parent.postMessage({ type: "irmoq-cmd-list", cmds: [...seen].map(([key, label]) => ({ key, label })) }, location.origin);
  }
  if (!cp) return;
  // Tugma matni (0.32, titles): til -> en -> birinçi berilgani; select (köp hujjatli "create") - birinçi bandi.
  for (const e of els) {
    const sy = (cp.titles || {})[e.dataset.cmd];
    const txt = sy && (sy[i18n.lang] || sy.en || Object.values(sy).find(Boolean));
    if (!txt) continue;
    if (e.setTitle) e.setTitle(txt);
    else if (e.tagName === "SELECT") { if (e.options[0]) e.options[0].textContent = txt; } else e.textContent = txt;
  }
  const hidden = new Set(cp.hidden || []), more = new Set(cp.more || []), order = cp.order || [];
  for (const e of els) if (hidden.has(e.dataset.cmd)) e.remove();
  const live = els.filter((e) => e.parentNode); // view hali sahifaga qöşilmagan bo'lishi mumkin - isConnected emas
  const rank = (e) => { const i = order.indexOf(e.dataset.cmd); return i < 0 ? order.length : i; };
  for (const p of new Set(live.map((e) => e.parentNode))) {
    const kids = [...p.children].filter((c) => c.dataset && c.dataset.cmd);
    const sorted = kids.map((e, i) => [e, i]).sort((a, b) => rank(a[0]) - rank(b[0]) || a[1] - b[1]).map((x) => x[0]);
    const marks = kids.map((k) => { const m = document.createComment("c"); p.insertBefore(m, k); return m; });
    kids.forEach((k) => k.remove());
    marks.forEach((m, i) => m.replaceWith(sorted[i]));
  }
  let moved = live.filter((e) => e.parentNode && more.has(e.dataset.cmd)).sort((a, b) => rank(a) - rank(b));
  // form_actions: both - tepadagi qator pastkisining nusxasi (mirrorBar): menyuga asli tuşadi, nusxasi olinadi.
  const copies = moved.filter((e) => e.closest(".top-actions") && moved.some((o) => o !== e && o.dataset.cmd === e.dataset.cmd && !o.closest(".top-actions")));
  for (const e of copies) e.remove();
  moved = moved.filter((e) => !copies.includes(e));
  if (!moved.length) return;
  const list = h("div", { class: "cmd-more-list" });
  const menu = h("details", { class: "cmd-more" }, h("summary", { class: "btn" }, t("form.more")), list);
  for (const e of moved) list.append(e);
  list.addEventListener("click", () => { menu.open = false; });
  keepMenuInView(menu, list);
  const host = root.querySelector(".page-head .actions") || root;
  host.append(menu);
}

// ---------------------------------------------------------------------------
// Forma muharriri 2 (0.31, metadata/formlayout.go): form.layout - elementlar daraxti. Joylaşuv avtomatik: vertikal
// guruh - yorliq+maydon juftlari N ustunda, gorizontal guruh - bolalar yonma-yon, sahifalar - vkladkalar, yiğiladigan
// guruh - <details>. Har element ildizida data-fpath (Konfigurator jonli körinişida bosiş uçun). Formada joylanmagan
// maydon va tabel qismi yo'qolmaydi - oxirida çiziladi.
// ---------------------------------------------------------------------------

// layoutSectionsForm — form.layout'dagi section ustunlari tartibi eski form.sections şaklida (sectionEditor uçun).
function layoutSectionsForm(form) {
  if (!form || !(form.layout || []).length) return form;
  const sections = {};
  const walk = (items) => (items || []).forEach((it) => {
    if (it.kind === "section" && (it.columns || []).length) sections[it.name] = { columns: it.columns };
    walk(it.items);
  });
  walk(form.layout);
  return { ...form, sections };
}

// setFieldWidth — kenglik belgilarda (+2 - çekkalar uçun). Havola maydonida kenglik butun blokniki: içidagi matnga ham
// berilsa "tanlaş" tugmasi blokdan çiqib, körinmay qolardi.
function setFieldWidth(el, w) {
  for (const x of el.classList.contains("ref-field") ? [el] : [el, ...el.querySelectorAll("input, select, textarea")]) x.style.width = `${w + 2}ch`;
}

// formTreeEl — daraxtni çizadi. inputOf(f) -> {el}; sectionEls - Map tabel qismi nomi -> DOM; card - yuqori guruhlar kartada.
// sysFields (2026-12-20) - layout'da joylanishi mumkin bo'lgan tizim maydonlari (hujjat: date, number); joylanmagani
// "Boşqa" guruhiga tuşmaydi - uni çaqiruvçi özi çizadi (hujjat sanasi qatori).
function formTreeEl(form, fields, inputOf, sectionEls, card, sysFields = []) {
  const byName = new Map([...sysFields, ...fields].map((f) => [f.name, f]));
  const usedF = new Set(), usedS = new Set();
  const titleOf = (it, fallback) => (it.synonyms || it.title ? lbl({ name: fallback || it.name, title: it.title, synonyms: it.synonyms }) : fallback);
  const fieldParts = (it, path) => {
    usedF.add(it.name);
    const f = byName.get(it.name);
    if (!f || it.hidden) return null;
    const inp = inputOf(f);
    let el = inp.el;
    if (it.multiline > 1 && el.tagName === "INPUT") {
      const ta = h("textarea", { rows: it.multiline });
      ta.value = el.value;
      ta.addEventListener("input", () => { el.value = ta.value; el.dispatchEvent(new Event("input", { bubbles: true })); });
      el.hidden = true;
      el = h("span", { class: "field-ml" }, el, ta);
    }
    // Körinişi (`view`, 2026-12-20; 1C "Вид"): label - matn, radio - radio tugmalar (faqat enum va bool).
    if (it.view === "label") el = fieldViewLabel(f, inp, el);
    else if (it.view === "radio" && (f.type === "enum" || f.type === "bool")) el = fieldViewRadio(f, inp, el);
    if (it.readonly || f.locked) for (const x of [el, ...el.querySelectorAll("input, select, textarea, button")]) if ("disabled" in x) x.disabled = true;
    if (it.width > 0) setFieldWidth(el, it.width);
    const label = titleOf(it, lbl(f));
    const hint = it.hint ? h("div", { class: "muted small field-hint" }, it.hint) : null;
    if (it.hint) el.title = it.hint;
    const box = h("div", { class: "fp-field", "data-fpath": path, "data-fkind": "field" }, el, hint);
    if (it.title_position === "top") return ["", h("div", { class: "field-top", "data-fpath": path, "data-fkind": "field" }, h("label", null, label), el, hint)];
    return [it.title_position === "none" ? "" : label, box];
  };
  // hField (2026-12-20, forma dizayni 2-bosqiç) - gorizontal guruhdagi maydon 1C'dagidek ixçam: yorliq çapda, maydon
  // öz kengligida (width bo'lsa - şu), `stretch` - qatorning qolgan joyini egallaydi; joy yetmasa keyingi qatorga ötadi.
  // Yorliq çapda faqat şu yerda: vertikal guruhlarning körinişi özgarmaydi.
  const hField = ([label, box], it) => {
    const w = h("div", { class: "form-hfield" + (it.stretch ? " stretch" : "") }, label ? h("label", null, label) : null, box);
    if (it.width > 0 && !it.stretch) box.style.width = `${it.width + 2}ch`;
    return w;
  };
  // vertikal blok: ketma-ket maydonlar bitta grid'ga, qolganlari alohida blok.
  const vertical = (items, path, cols) => {
    const out = [];
    let rows = [];
    const flush = () => { if (rows.length) out.push(formGrid(rows, cols)); rows = []; };
    items.forEach((it, i) => {
      const p = `${path}/${i}`;
      if (it.kind === "field") {
        const r = fieldParts(it, p);
        if (r) rows.push(r);
        return;
      }
      flush();
      const n = node(it, p, false);
      if (n) out.push(n);
    });
    flush();
    return out;
  };
  const node = (it, path, top) => {
    switch (it.kind) {
      case "field": {
        const r = fieldParts(it, path);
        return r ? formGrid([r], 1) : null;
      }
      case "section": {
        usedS.add(it.name);
        const el = sectionEls.get(it.name);
        if (el) el.dataset.fpath = path;
        return el || null;
      }
      case "label": {
        const text = lbl({ name: "", title: it.text, synonyms: it.synonyms });
        return h(it.style === "header" ? "h3" : "div", { class: "form-label form-label-" + (it.style || "text"), "data-fpath": path }, text);
      }
      case "pages": {
        const pages = (it.items || []).map((pg, i) => ({ pg, body: vertical(pg.items || [], `${path}/${i}`, 1) }));
        // Vkladkada yolg'iz tabel qismi (2026-12-12): sarlavhasi vkladka nomini takrorlamaydi, ikkinçi karta çizilmaydi.
        for (const { pg } of pages) {
          const only = (pg.items || []).length === 1 && pg.items[0].kind === "section" ? sectionEls.get(pg.items[0].name) : null;
          if (only) only.classList.add("sec-in-tab");
        }
        const tabs = pages.map(({ pg }, i) => h("button", { type: "button", class: "form-tab" + (i === 0 ? " active" : ""), "data-fpath": `${path}/${i}`, "data-fkind": "page" }, titleOf(pg, pg.name)));
        const panes = pages.map(({ body }, i) => h("div", { class: "form-page", "data-fpane": `${path}/${i}` }, ...body));
        const show = (k) => { panes.forEach((p, i) => { p.hidden = i !== k; }); tabs.forEach((b, i) => b.classList.toggle("active", i === k)); };
        tabs.forEach((b, i) => { b.addEventListener("click", () => show(i)); b.fpShow = panes[i].fpShow = () => show(i); });
        show(0);
        return h("div", { class: (top && card ? "card " : "") + "form-pages", "data-fpath": path, "data-fkind": "pages" }, h("div", { class: "form-tabs" }, tabs), ...panes);
      }
      case "group": {
        const title = it.hide_title ? "" : titleOf(it, "");
        let body;
        if (it.direction === "horizontal") {
          body = h("div", { class: "form-hgroup" }, ...(it.items || []).map((c, i) => {
            const p = `${path}/${i}`;
            if (c.kind === "field") { const r = fieldParts(c, p); return r ? hField(r, c) : null; }
            const n = node(c, p, false);
            return n ? h("div", { class: "form-hcol" }, n) : null;
          }).filter(Boolean));
        } else {
          body = h("div", { class: "form-vgroup" }, ...vertical(it.items || [], path, it.cols || 1));
        }
        const cls = (top && card ? "card " : "form-group ") + "fp-group";
        const fdata = { "data-fpath": path, "data-fkind": "group", "data-fdir": it.direction === "horizontal" || it.cols > 1 ? "h" : "v" };
        if (it.collapsible) {
          const d = h("details", { class: cls, ...fdata, open: !it.collapsed }, h("summary", { class: "form-group-title" }, title || it.name), body);
          return d;
        }
        return h(top && card ? "section" : "div", { class: cls, ...fdata },
          title ? h(top && card ? "h2" : "h3", { class: "form-group-title" }, title) : null, body);
      }
    }
    return null;
  };
  const out = (form.layout || []).map((it, i) => node(it, String(i), true)).filter(Boolean);
  const restF = fields.filter((f) => !usedF.has(f.name));
  if (restF.length) {
    const g = formGrid(restF.map((f) => [lbl(f), inputOf(f).el]), 1);
    out.push(card ? h("section", { class: "card" }, h("h2", { class: "form-group-title" }, t("common.other")), g) : h("div", { class: "form-group" }, h("h3", { class: "form-group-title" }, t("common.other")), g));
  }
  for (const [n, el] of sectionEls) if (!usedS.has(n)) out.push(el);
  return out;
}

// loadMeta — sxema. Forma dizaynerining jonli körinişida öçiq opsiya yaşirgan maydonlar ham keladi: dizayner daraxtida
// ular bor, körinişda bölmasa joylab bölmasdi.
function loadMeta() { return api("GET", "/api/v1/metadata" + (location.hash.startsWith("#/formpreview/") ? "?all=1" : "")); }

// wireFormDesign — jonli körinişda siçqonça bilan joylaş (2026-12-26): elementni suriş, maydonning öng çetini tortib
// kengligini özgartiriş, Konfiguratordagi daraxtdan taşlaş. Bu yerda hiç narsa saqlanmaydi: natija xabar bölib
// Konfiguratorga ketadi (configurator_forms.js, ftPreviewMessage), u qoralamani özgartirib qayta yuboradi.
function wireFormDesign() {
  const post = (m) => parent.postMessage(m, location.origin);
  const active = () => document.body.classList.contains("form-preview");
  const up = (p) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "");
  const byPath = (p) => document.querySelector(`[data-fpath="${CSS.escape(p)}"]`);
  const mark = h("div", { class: "fp-drop", hidden: true });
  const grip = h("div", { class: "fp-grip", hidden: true });
  const size = h("div", { class: "fp-size", hidden: true });
  document.body.append(mark, grip, size);
  let drag = null; // {path, page, x, y, on, drop} yoki {resize: path, ...}
  let gripOf = null, moved = false;

  // hit - nuqtadagi element; maydonning yorliği ham maydonning özi hisoblanadi.
  const hit = (x, y) => {
    const e = document.elementFromPoint(x, y);
    const lab = e && e.closest("label"), next = lab && lab.nextElementSibling;
    const box = next && (next.matches("[data-fpath]") ? next : next.querySelector("[data-fpath]"));
    return box || (e && e.closest("[data-fpath]")) || null;
  };
  const rectOf = (el) => { // yorliği bilan
    const r = el.getBoundingClientRect(), lab = el.previousElementSibling;
    if (!el.classList.contains("fp-field") || !lab || lab.tagName !== "LABEL") return r;
    const l = lab.getBoundingClientRect();
    return new DOMRect(Math.min(l.left, r.left), Math.min(l.top, r.top), r.right - Math.min(l.left, r.left), Math.max(l.bottom, r.bottom) - Math.min(l.top, r.top));
  };
  const beside = (el, x, y) => {
    const r = rectOf(el), box = up(el.dataset.fpath) !== "" && byPath(up(el.dataset.fpath));
    const horiz = el.classList.contains("form-tab") || (box && box.dataset.fdir === "h");
    const after = horiz ? x > r.left + r.width / 2 : y > r.top + r.height / 2;
    return { to: el.dataset.fpath, pos: after ? "after" : "before", rect: r, horiz };
  };
  // inside - konteyner içidagi böş joy: eng yaqin bolaning yoniga, bola bölmasa - içiga.
  const inside = (root, path, x, y) => {
    let best = null, dist = Infinity;
    for (const c of root.querySelectorAll("[data-fpath]")) {
      if (up(c.dataset.fpath) !== path || !c.offsetParent) continue;
      const r = rectOf(c), d = Math.hypot(Math.max(r.left - x, 0, x - r.right), Math.max(r.top - y, 0, y - r.bottom));
      if (d < dist) { dist = d; best = c; }
    }
    return best ? beside(best, x, y) : { to: path, pos: "into", rect: root.getBoundingClientRect() };
  };
  // dropAt - şu nuqtaga qöyilsa qayerga tuşadi. page - sahifa surilyapti (u faqat boşqa sahifa yoniga tuşadi).
  const dropAt = (x, y, page) => {
    const el = hit(x, y);
    if (page) return el && el.classList.contains("form-tab") ? beside(el, x, y) : null;
    if (!el) {
      const last = [...document.querySelectorAll("[data-fpath]")].filter((e) => !e.dataset.fpath.includes("/")).pop();
      return last ? { ...beside(last, x, 1e6), horiz: false } : { to: null, pos: "into", rect: document.querySelector("main").getBoundingClientRect() };
    }
    const path = el.dataset.fpath, kind = el.dataset.fkind;
    if (el.classList.contains("form-tab")) return { to: path, pos: "into", rect: el.getBoundingClientRect() };
    if (kind !== "group" && kind !== "pages") return beside(el, x, y);
    const r = el.getBoundingClientRect();
    if (y < r.top + 8 || y > r.bottom - 8) return beside(el, x, y);
    if (kind === "group") return inside(el, path, x, y);
    const pane = [...el.children].find((c) => c.dataset.fpane && !c.hidden);
    return pane ? inside(pane, pane.dataset.fpane, x, y) : null;
  };
  const show = (d) => {
    mark.hidden = !d;
    if (!d) return;
    const { rect: r, pos } = d;
    mark.classList.toggle("into", pos === "into");
    const line = pos === "into" ? [r.left, r.top, r.width, r.height]
      : d.horiz ? [(pos === "after" ? r.right : r.left) - 2, r.top, 3, r.height] : [r.left, (pos === "after" ? r.bottom : r.top) - 1, r.width, 3];
    ["left", "top", "width", "height"].forEach((k, i) => { mark.style[k] = line[i] + "px"; });
  };
  const allowed = (d) => d && !(drag && d.to !== null && (d.to === drag.path || d.to.startsWith(drag.path + "/"))) ? d : null;

  // --- Kenglik ---
  const control = (el) => (el.classList.contains("field-top") ? el.children[1] : el.firstElementChild);
  const placeGrip = (el) => {
    const c = el && el.isConnected && (el.classList.contains("fp-field") || el.classList.contains("field-top")) ? control(el) : null;
    grip.hidden = !c;
    gripOf = c ? el : null;
    if (!c) return;
    const r = c.getBoundingClientRect();
    grip.style.left = r.right - 4 + "px"; grip.style.top = r.top + "px"; grip.style.height = r.height + "px";
  };
  const charWidth = (c) => {
    const probe = h("span", { style: "position:absolute;visibility:hidden;white-space:pre" }, "0".repeat(50));
    probe.style.font = getComputedStyle(c.matches("input,select,textarea,.ref-field") ? c : c.querySelector("input,select,textarea") || c).font;
    document.body.append(probe);
    const w = probe.getBoundingClientRect().width / 50;
    probe.remove();
    return w;
  };
  const resizeTo = (x) => {
    const c = control(drag.el), w = Math.max(1, Math.min(200, Math.round((drag.width + x - drag.x) / drag.ch) - 2)); // +2 - fieldParts dagi zaxira
    drag.value = w;
    setFieldWidth(c, w);
    if (drag.el.parentElement.classList.contains("form-hfield")) drag.el.style.width = `${w + 2}ch`;
    placeGrip(drag.el);
    size.hidden = false; size.textContent = w;
    size.style.left = grip.style.left; size.style.top = parseFloat(grip.style.top) - 22 + "px";
  };
  grip.addEventListener("dblclick", () => { if (gripOf) post({ type: "irmoq-form-width", path: gripOf.dataset.fpath, width: 0 }); });

  const stop = () => { drag = null; show(null); size.hidden = true; document.body.classList.remove("fp-dragging"); };
  const capture = (id) => { try { document.body.setPointerCapture(id); } catch { /* sinovdagi sunʼiy hodisa */ } };
  document.addEventListener("mousedown", (e) => { // fokus va oçiladigan röyxatlar kerak emas, klaviş hodisalari kerak
    if (active() && (e.target === grip || e.target.closest("[data-fpath], label"))) { e.preventDefault(); window.focus(); }
  }, true);
  document.addEventListener("pointerdown", (e) => {
    if (!active() || e.button !== 0) return;
    moved = false;
    if (e.target === grip && gripOf) {
      const c = control(gripOf);
      drag = { resize: gripOf.dataset.fpath, el: gripOf, x: e.clientX, width: c.getBoundingClientRect().width, ch: charWidth(c) };
      capture(e.pointerId);
      return;
    }
    const el = hit(e.clientX, e.clientY);
    if (el) drag = { path: el.dataset.fpath, page: el.classList.contains("form-tab"), x: e.clientX, y: e.clientY };
  }, true);
  document.addEventListener("pointermove", (e) => {
    if (!active()) return;
    if (!drag) { if (e.target !== grip) placeGrip(hit(e.clientX, e.clientY)); return; }
    if (drag.resize) { moved = true; resizeTo(e.clientX); return; }
    if (!drag.on) {
      if (Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 6) return;
      drag.on = moved = true;
      placeGrip(null);
      document.body.classList.add("fp-dragging");
      capture(e.pointerId);
    }
    drag.drop = allowed(dropAt(e.clientX, e.clientY, drag.page));
    show(drag.drop);
  }, true);
  document.addEventListener("pointerup", () => {
    if (!drag) return;
    const d = drag;
    stop();
    if (d.resize && d.value) post({ type: "irmoq-form-width", path: d.resize, width: d.value });
    if (d.on && d.drop) post({ type: "irmoq-form-move", from: d.path, to: d.drop.to, pos: d.drop.pos });
  }, true);
  document.addEventListener("pointercancel", stop, true);
  document.addEventListener("keydown", (e) => { if (e.key === "Escape" && drag) { stop(); post({ type: "irmoq-form-ready" }); } }, true);
  window.addEventListener("scroll", () => placeGrip(null), true);
  document.addEventListener("dragstart", (e) => { if (active()) e.preventDefault(); }, true);
  // Konfigurator daraxtidan (boşqa oyna - HTML5 drag): nima surilayotganini Konfigurator biladi.
  document.addEventListener("dragover", (e) => { if (!active()) return; e.preventDefault(); show(dropAt(e.clientX, e.clientY, e.dataTransfer.types.includes("irmoq/page"))); }, true);
  document.addEventListener("dragleave", (e) => { if (active() && !e.relatedTarget) show(null); }, true);
  document.addEventListener("drop", (e) => {
    if (!active()) return;
    e.preventDefault();
    show(null);
    const d = dropAt(e.clientX, e.clientY, e.dataTransfer.types.includes("irmoq/page"));
    if (d) post({ type: "irmoq-form-drop", to: d.to, pos: d.pos });
  }, true);
  return { hit, moved: () => moved, reset: () => placeGrip(null) };
}

// formPreviewView — Konfigurator jonli körinişi (iframe): forma qoralamasi postMessage bilan keladi, yangi yozuv
// formasi şu qoralama bilan çiziladi; bosiş saqlamaydi - elementni Konfiguratorda tanlaydi.
async function formPreviewView(kind, objName) {
  document.body.classList.add("form-preview");
  if (!state.fpWired) {
    state.fpWired = true;
    const design = wireFormDesign();
    let sel = null;
    const select = () => {
      for (const x of document.querySelectorAll(".fp-sel")) x.classList.remove("fp-sel");
      if (!sel) return;
      for (const p of [...(sel.paths || []), sel.path]) {
        const el = p != null ? document.querySelector(`[data-fpath="${CSS.escape(p)}"]`) : null;
        if (!el) continue;
        el.classList.add("fp-sel");
        if (p !== sel.path) continue;
        // Tanlangan element yopiq vkladkada bölsa u oçiladi (qayta çizilganda doim birinçisi oçiq bölardi).
        if (el.fpShow) el.fpShow();
        for (let x = el.closest(".form-page"); x; x = x.parentElement.closest(".form-page")) if (x.fpShow) x.fpShow();
        el.scrollIntoView({ block: "nearest" });
      }
    };
    window.addEventListener("message", async (e) => {
      if (e.origin !== location.origin || e.source !== parent || !e.data) return;
      if (e.data.type === "irmoq-form") {
        state.formOverride = { group: e.data.group, name: e.data.name, patch: e.data.patch || { form: e.data.form } };
        design.reset();
        await render(); // asinxron: tanlov xabari undan oldin kelsa, belgi eski DOM'da qolardi
        select();
      }
      if (e.data.type === "irmoq-form-select") { sel = e.data; select(); }
      if (e.data.type === "irmoq-report") {
        const y = scrollY, old = state.reportPreview; // kiritilgan parametrlar yangi taʼrifga ötadi
        state.reportPreview = Object.assign({}, e.data, { saved: old ? (old.values ? old.values() : old.saved) : {}, half: old ? (old.halves ? old.halves() : old.half) : {}, wait: !e.data.auto || !!(old && old.wait) });
        await render();
        scrollTo(0, y);
      }
      if (e.data.type === "irmoq-print") { const y = scrollY; state.printPreview = e.data; await render(); scrollTo(0, y); }
    });
    document.addEventListener("click", (e) => {
      if (!document.body.classList.contains("form-preview")) return;
      if (state.reportPreview) { // hisobotda forma işlaydi; havola oynadan olib çiqib ketmaydi
        if (e.target.closest("a[href]")) { e.preventDefault(); e.stopPropagation(); }
        return;
      }
      const tab = e.target.closest(".form-tab");
      const el = design.hit(e.clientX, e.clientY) || e.target.closest("[data-fpath]");
      if (!tab || design.moved()) { e.preventDefault(); e.stopPropagation(); }
      if (el && !design.moved()) parent.postMessage({ type: "irmoq-form-pick", path: el.dataset.fpath, ctrlKey: e.ctrlKey || e.metaKey, shiftKey: e.shiftKey }, location.origin);
    }, true);
    document.addEventListener("submit", (e) => { if (document.body.classList.contains("form-preview")) e.preventDefault(); }, true);
    // Dizayner tugmalari (2026-12-20): körinişda fokus bo'lsa ham Ctrl+↑/↓, Delete, Insert, Ctrl+Z/Y işlasin.
    document.addEventListener("keydown", (e) => {
      if (!document.body.classList.contains("form-preview") || state.reportPreview) return;
      const ctrl = e.ctrlKey || e.metaKey;
      const k = e.key.length === 1 ? e.key.toLowerCase() : e.key;
      const mine = (ctrl && (e.key === "ArrowUp" || e.key === "ArrowDown" || "zyянsыcvxсмч".includes(k))) || (!ctrl && (e.key === "Delete" || e.key === "Insert"));
      if (!mine) return;
      e.preventDefault();
      parent.postMessage({ type: "irmoq-form-key", key: e.key, ctrlKey: e.ctrlKey, metaKey: e.metaKey, shiftKey: e.shiftKey }, location.origin);
    }, true);
    // Forma balandligi Konfiguratorga (2026-12-20): pastki rejimda iframe şu balandlikda bo'ladi.
    const main = document.querySelector("main");
    if (main && "ResizeObserver" in window) {
      new ResizeObserver(() => parent.postMessage({ type: "irmoq-form-height", h: main.getBoundingClientRect().height }, location.origin)).observe(main);
    }
    parent.postMessage({ type: "irmoq-form-ready" }, location.origin);
  }
  if (kind === "print-document" || kind === "print-catalog") return printPreviewBody(kind === "print-catalog" ? "catalogs" : "documents", objName);
  if (kind === "cmd-document" || kind === "cmd-catalog") { // buyruqlar paneli: oxirgi yozuv (barça tugmalar körinsin)
    const g = kind === "cmd-document" ? "documents" : "catalogs";
    let last = null;
    try { const l = await api("GET", `/api/v1/${g}/${enc(objName)}?limit=1&order=desc${(metaOf(g, objName) || {}).hierarchical ? "&is_group=false" : ""}`); last = l && l[0] && l[0].id; } catch { last = null; }
    return g === "documents" ? documentForm(objName, last) : catalogForm(objName, last);
  }
  if (kind === "catalog") return catalogForm(objName, null);
  if (kind === "list-catalog") return catalogList(objName);
  if (kind === "list-document") return documentList(objName);
  if (kind === "journal") return journalView(objName);
  if (kind === "report") return reportPreviewBody(objName);
  return documentForm(objName, null);
}

// reportPreviewBody - Konfigurator «Köriş» (O120): saqlanmagan hisobot taʼrifi xabar bilan keladi, parametrlar va natijani haqiqiy
// hisobot ekrani çizadi.
function reportPreviewBody(name) {
  const d = state.reportPreview;
  return d && d.def ? reportView(name, d) : h("p", { class: "muted empty" }, (d && d.note) || "");
}

// printPreviewBody - Konfigurator «Köriş» (O107): tayyor javob (print-preview) xabar bilan keladi, çizadigan kod haqiqiy
// çop etişniki.
async function printPreviewBody(group, objName) {
  const d = state.printPreview;
  if (!d) return h("div", { class: "print-preview" });
  const warn = d.blanks ? h("div", { class: "alert warn print-hide" }, t("doc.print_incomplete", { fields: blanksText(d.blanks) })) : null;
  if (d.html != null) return h("div", { class: "print-preview" }, warn, htmlFrame(d.html, "print-html"));
  if (d.sheet) return h("div", { class: "print-preview" }, warn, sheetView(d.sheet));
  if (!d.record) return h("div", { class: "print-preview" }); // tozalangan
  const refs = new Map(Object.entries(d.refs || {}).map(([k, v]) => [k, new Map(Object.entries(v))]));
  const doc = printMeta(group, objName), hidden = d.hidden || []; // sarlavhasi ham körinmaydi, haqiqiy çop etişdagidek
  return h("div", { class: "print-preview" }, warn, await simplePrintPage({ ...doc, header: doc.header.filter((f) => !hidden.includes(f.name)) }, d.form, d.record, d.values || {}, refs));
}

// ---------------------------------------------------------------------------
// Jadval
// ---------------------------------------------------------------------------

function table(columns, rows, opts = {}) {
  if (!rows.length) return h("p", { class: "muted empty" }, opts.empty || t("common.no_records_yet"));
  const head = h("tr", null, columns.map((c) => {
    if (!(opts.sort && c.sortKey)) return h("th", { class: [c.num ? "num" : "", c.cls || ""].join(" ").trim() || null }, c.label);
    const on = opts.sort.cur && opts.sort.cur.field === c.sortKey;
    const th = h("th", { class: (c.num ? "num " : "") + "sortable" + (on ? " sorted" : ""), title: t("list.sort_hint") },
      c.label, h("span", { class: "sort-mark" }, on ? (opts.sort.cur.dir === "asc" ? " ↑" : " ↓") : " ↕"));
    th.addEventListener("click", () => opts.sort.onSort(c.sortKey));
    return th;
  }));
  const body = rows.map((r) => {
    const cls = [opts.onClick ? "clickable" : "", r.deleted ? "deleted" : "", opts.selected && (r === opts.selected || r.id === opts.selected) ? "selected" : ""].join(" ").trim();
    // Şartli rang (2026-12-07, list_format): qator yoki bitta ustun uslubi.
    const fmtHit = opts.format ? (opts.format.rules || []).filter((x) => condsMet(x.when, r, opts.format.fields)) : [];
    const rowCls = fmtHit.filter((x) => !x.field).map((x) => "lf-" + x.style);
    const cellCls = (c) => fmtHit.filter((x) => x.field && x.field === c.key).map((x) => "lf-" + x.style).join(" ");
    if (opts.rowCls) rowCls.push(opts.rowCls(r)); // röyxatning öz belgisi (masalan guruhlab ötkazişda ötmagan hujjat)
    const tr = h("tr", { class: [cls, ...rowCls].join(" ").trim() || null, "data-id": opts.rowCls ? r.id : null },
      columns.map((c) => h("td", { class: [c.num ? "num" : "", c.cls || "", cellCls(c)].join(" ").trim() || null }, c.value(r))));
    if (opts.onClick) {
      tr.addEventListener("click", (ev) => {
        if (ev.target.closest("a, input, label, button")) return;
        if (opts.touchOpen && (ev.pointerType || lastPointer) === "touch") opts.onOpen(r); // barmoqda ikki marta bosiş noqulay
        else opts.onClick(r, tr);
      });
    }
    // Qator amallari menyusi (2026-12-08): o'ng tugma.
    if (opts.onContext) {
      tr.addEventListener("contextmenu", (ev) => {
        if (ev.target.closest("a, input, button")) return;
        ev.preventDefault();
        opts.onContext(r, ev.clientX, ev.clientY, tr);
      });
    }
    // B79: yon panel yoqilganda bitta bosish - tanlash, ikki marta - ochish.
    if (opts.onOpen) {
      tr.addEventListener("dblclick", (ev) => {
        if (!ev.target.closest("a, input, label, button")) opts.onOpen(r);
      });
    }
    return tr;
  });
  // Jami qatori (B23, 2026-12-01): ustunda `total(rows)` bo'lsa — tfoot; yozuv — jamisiz birinchi nomli ustunda.
  let foot = null;
  if (columns.some((c) => c.total)) {
    const li = columns.findIndex((c) => !c.total && c.label);
    foot = h("tfoot", null, h("tr", { class: "sec-total" },
      columns.map((c, i) => h("td", { class: [c.num ? "num" : "", c.cls || ""].join(" ").trim() || null }, c.total ? c.total(rows) : i === li ? opts.footLabel || t("common.total") : ""))));
  }
  return h("div", { class: "table-wrap" }, h("table", { class: "grid" }, h("thead", null, head), h("tbody", null, body), foot));
}

// lastPointer - ayrim brauzerlarda click da pointerType yöq (oddiy MouseEvent): bosiş nima bilan ekanini pointerdown aytadi.
let lastPointer = "";
document.addEventListener("pointerdown", (e) => { lastPointer = e.pointerType; }, true);

// selectRow - röyxatda bitta tanlangan qator (fon rangi bilan).
function selectRow(tr) {
  tr.parentElement.querySelectorAll(".selected").forEach((x) => x.classList.remove("selected"));
  tr.classList.add("selected");
}

// gridKeys (0.67) - tanlanadigan jadvalda klaviatura, 1C kabi: ↑↓ Home End - tanlov, Enter yoki F2 - oçiş, Delete - öçirişga
// belgilaş. Amaldan keyin sahifa qayta çizilganda fokus şu jadvalga qaytadi (render, data-grid).
function gridKeys(wrap, key, rows, { pick, open, mark }) {
  if (!rows.length) return wrap;
  const trs = [...wrap.querySelectorAll("tbody > tr")];
  wrap.tabIndex = 0;
  wrap.dataset.grid = key;
  wrap.addEventListener("keydown", (e) => {
    if (document.querySelector(".overlay, .search-overlay")) return; // ustida oyna oçiq
    if (e.target !== wrap || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
    const i = trs.findIndex((x) => x.classList.contains("selected"));
    const to = { ArrowDown: Math.min(i + 1, rows.length - 1), ArrowUp: Math.max(i - 1, 0), Home: 0, End: rows.length - 1 }[e.key];
    if (to !== undefined) { pick(rows[to], trs[to]); trs[to].scrollIntoView({ block: "nearest" }); }
    else if (i >= 0 && (e.key === "Enter" || e.key === "F2")) open(rows[i]);
    else if (i >= 0 && e.key === "Delete") mark(rows[i]);
    else return;
    e.preventDefault();
  });
  return wrap;
}

// rowBusy - amali ketayotgan hujjatlar (busyKey: turi va id - bir xil ID ikki turda bölişi mumkin): qator qayta tanlansa
// yoki röyxat yangilansa ham şu hujjatga ikkinçi amal (tugma, menyu, Delete) boşlanmaydi.
const rowBusy = new Set();
const busyKey = (doc, r) => `${doc.name}/${r.id}`;
function setRowBusy(keys, on) {
  for (const k of keys) if (on) rowBusy.add(k); else rowBusy.delete(k);
  syncRowBars();
}
// syncRowBars - ekrandagi röyxat yoki jurnal tugmalari (syncRows): amal davomida jadval qayta çizilgan bölişi mumkin, şuning
// uçun amalni boşlagan tugmalar emas, hozir körinib turganlari yangilanadi.
function syncRowBars() {
  for (const el of $main.querySelectorAll(".row-list")) el.syncRows();
}
// refreshRows - qator amali tugadi: at - u boşlangan röyxat yoki jurnal. Odam şu orada boşqa formani oçgan bölsa unga
// tegilmaydi (yozilgani yöqolardi); boşqa röyxatda şu hujjat ham bölişi mumkin - u odatdagi jonli yangilanişga qoladi.
async function refreshRows(at) {
  const [kind, name, id] = routeParts();
  if (id) return;
  if (`${kind}/${name}` === at) await render();
  else if (kind === "document" || kind === "journal") liveScheduleRefresh();
}

// rowCommands (0.67) - tanlangan qator tugmalari: amallar qator menyusidagi bilan bir xil (docRowItems). pick() - {doc, r}
// yoki null; sync() tanlov özgarganda va amal boşlanib tugaganda (syncRowBars) çaqiriladi. slim - buyruqlar qatori tor (hujjatlar röyxati): "Öçirişga belgilaş" belgi bilan,
// yozuvda u "Выбрано: N" çiqqanda ikkinçi qatorga tuşib, jadvalni surardi.
function rowCommands(keys, pick, led, slim) {
  const names = { open: "view.open", copy: "doc.copy", post: "doc.post_action", unpost: "doc.unpost", moves: "doc.effects", mark: "deletion.mark" };
  const items = () => { const x = pick(); return x ? docRowItems(x.doc, x.doc.name, x.r).filter((it) => it !== "-") : []; };
  const find = (key) => items().find((it) => it.key === key || (key === "mark" && it.key === "unmark"));
  const btns = keys.map((key) => h("button", { type: "button", class: "btn" + (key === "moves" && led ? " dtkt" : ""), "data-row-cmd": key, "aria-label": key === "moves" || (key === "mark" && slim) ? t(names[key]) : null,
    onclick: () => { const it = find(key); if (it) it.onClick(); } },
    key === "mark" && slim ? markIcon() : key !== "moves" ? t(names[key]) : led ? [h("span", { class: "dt" }, t("doc.dt")), h("span", { class: "kt" }, t("doc.kt"))] : t("reg.movements")));
  const sync = () => {
    const x = pick();
    const list = items();
    for (const b of btns) {
      const key = b.dataset.rowCmd;
      const it = list.find((x) => x.key === key || (key === "mark" && x.key === "unmark"));
      b.disabled = !it || rowBusy.has(busyKey(x.doc, x.r));
      b.title = !list.length ? t("doc.row_hint") : key === "moves" ? t(names[key]) : "";
      if (key !== "mark") continue;
      const label = it ? it.label : t(names.mark);
      if (!slim) { b.textContent = label; continue; }
      b.setAttribute("aria-label", label);
      b.title = list.length ? label : `${label}. ${t("doc.row_hint")}`;
    }
  };
  sync();
  return { btns, sync };
}

// markIcon - varaq va qizil X (1C "Пометить на удаление" belgisi).
function markIcon() {
  const svg = svgEl("svg", { viewBox: "0 0 16 16", width: 16, height: 16, "aria-hidden": "true", class: "mark-icon" });
  svg.append(svgEl("path", { d: "M3 1.5h6l3 3V8M3 1.5v13h4.5", fill: "none", stroke: "currentColor", "stroke-width": 1.4 }),
    svgEl("path", { d: "M9.5 10l5 5M14.5 10l-5 5", fill: "none", class: "x", "stroke-width": 2 }));
  return svg;
}

// markByKey - Delete klavişi: tasodifan bosilişi oson, şuning uçun belgilaşdan oldin söraladi (tugma va menyuda savol yöq).
function markByKey(doc, r) {
  const it = docRowItems(doc, doc.name, r).find((x) => x.key === "mark" || x.key === "unmark");
  if (it && (it.key === "unmark" || window.confirm(t("doc.confirm_mark", { name: `${lbl(doc)} ${r.number || wall(r.date)}` })))) it.onClick();
}

const SORTABLE = new Set(["string", "int", "timestamp", "enum", "bool"]);
const fieldCol = (f, refs) => ({ key: f.name, label: lbl(f), num: isNum(f), sortKey: SORTABLE.has(f.type) ? f.name : null, value: (r) => f.deadline_warn ? deadlineCell(f, r, fmt(f, r[f.name], refs)) : fmt(f, r[f.name], refs) });

// Ustun bo'yicha saralash (B37, 2026-12-01): ro'yxat kaliti bo'yicha {field, dir}, brauzerda eslab qolinadi.
// Server: `?sort=maydon&order=asc|desc` (decimal va havola saralanmaydi).
function listSort(pkey) {
  try { return JSON.parse(localStorage.getItem("irmoq_sort_" + pkey) || "null"); } catch { return null; }
}
function sortOpts(pkey) {
  const cur = listSort(pkey);
  return {
    cur,
    onSort: (field) => {
      const next = !cur || cur.field !== field ? { field, dir: "asc" } : cur.dir === "asc" ? { field, dir: "desc" } : null;
      if (next) localStorage.setItem("irmoq_sort_" + pkey, JSON.stringify(next)); else localStorage.removeItem("irmoq_sort_" + pkey);
      state.pages.delete(pkey);
      render();
    },
  };
}
const sortExtra = (pkey) => { const c = listSort(pkey); return c ? { sort: c.field, order: c.dir } : {}; };

// recorderLink — registr/provodka qatoridagi hujjat havolasi. Hujjat turida
// raqamlash bo'lsa (2026-09-18) — raqami bilan ("Sale SAL-2026-000001"),
// aks holda qisqa id bilan. Raqamlar preloadRecorderNumbers() orqali
// jadval chizilishidan OLDIN yuklanadi.
function recorderLink(r) {
  if (!r.recorder_id) return "";
  const nums = state.recNums && state.recNums.get(r.recorder_type);
  const num = nums && nums.get(r.recorder_id);
  return h("a", { href: `#/document/${enc(r.recorder_type)}/${enc(r.recorder_id)}` },
    num ? `${metaLbl("documents", r.recorder_type)} ${num}` : `${metaLbl("documents", r.recorder_type)} …${shortId(r.recorder_id)}`);
}

async function preloadRecorderNumbers(rows) {
  const types = [...new Set(rows.map((r) => r.recorder_type).filter(Boolean))]
    .filter((t) => { try { return metaOf("documents", t).numbered; } catch { return false; } });
  const lists = await Promise.all(types.map((t) => api("GET", `/api/v1/documents/${enc(t)}?include_deleted=true`)));
  state.recNums = new Map(types.map((t, i) => [t, new Map(lists[i].map((d) => [d.id, d.number]))]));
}

// statusIcon — ixcham holat belgisi (jurnal, 2026-12-08): ✓ o'tkazilgan, ○ qoralama, ✕ o'chirishga belgilangan;
// matni - title va aria-label'da.
function statusIcon(posted, deleted) {
  const [cls, title, ch] = deleted ? ["del", t("status.marked_deleted"), "\u2715"] : posted ? ["ok", t("status.posted"), "\u2713"] : ["draft", t("status.draft"), "\u25CB"];
  return h("span", { class: "st-icon " + cls, title, "aria-label": title }, ch);
}

// statusBadge - holat yozuvi belgi bilan (2026-12-08): rang bilan birga ✓ / ○ / ✕ - rangsiz ham o'qiladi.
function statusBadge(posted, deleted) {
  const [cls, ic, txt] = deleted ? ["del", "✕", t("status.marked_deleted")]
    : posted ? ["ok", "✓", t("status.posted")] : ["draft", "○", t("status.draft")];
  return h("span", { class: "badge " + cls }, h("span", { class: "badge-ic", "aria-hidden": "true" }, ic), txt);
}

// docStatus - hujjat holati. Ötkazilmaydigan turda (metadata/docposting.go) "Qoralama" yozilmaydi: ötkaziş qadami yöq.
function docStatus(doc, posted, deleted, el = statusBadge) {
  return doc && doc.postable === false && !posted && !deleted ? "" : el(posted, deleted);
}

// rowMenu - qator amallari menyusi (2026-12-08): "⋯" tugmasi yoki o'ng tugma. items: [{label, onClick, danger}]
// yoki "-" (ajratgich). Bitta menyu: tashqarini bosish, Esc, aylantirish yoki sahifa almashishi yopadi.
let openRowMenu = null;
function closeRowMenu() { if (openRowMenu) { openRowMenu(); openRowMenu = null; } }
function rowMenu(x, y, items) {
  closeRowMenu();
  const opener = document.activeElement;
  const menu = h("div", { class: "row-menu", role: "menu" }, items.map((it) => it === "-" ? h("hr") :
    h("button", { type: "button", role: "menuitem", class: it.danger ? "danger" : null, onclick: () => { closeRowMenu(); it.onClick(); } }, it.label)));
  document.body.append(menu);
  const r = menu.getBoundingClientRect();
  menu.style.left = Math.max(8, Math.min(x, innerWidth - r.width - 8)) + "px";
  menu.style.top = Math.max(8, Math.min(y, innerHeight - r.height - 8)) + "px";
  const onDown = (e) => { if (!menu.contains(e.target)) closeRowMenu(); };
  const onKey = (e) => {
    if (e.key === "Escape") { closeRowMenu(); return; }
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    e.preventDefault();
    const bs = [...menu.querySelectorAll("button")];
    const i = bs.indexOf(document.activeElement);
    bs[(i + (e.key === "ArrowDown" ? 1 : bs.length - 1)) % bs.length].focus();
  };
  setTimeout(() => { if (!menu.isConnected) return; document.addEventListener("mousedown", onDown); document.addEventListener("keydown", onKey); addEventListener("scroll", closeRowMenu, true); addEventListener("hashchange", closeRowMenu); });
  openRowMenu = () => {
    const had = menu.contains(document.activeElement);
    menu.remove();
    if (had && opener && opener.isConnected && opener !== document.body) opener.focus({ preventScroll: true });
    document.removeEventListener("mousedown", onDown); document.removeEventListener("keydown", onKey);
    removeEventListener("scroll", closeRowMenu, true); removeEventListener("hashchange", closeRowMenu);
  };
  const first = menu.querySelector("button");
  if (first) first.focus();
}

// O'chirish belgisi (2026-09-18): API va ma'lumotnoma ro'yxati standart holda belgilanganlarni ko'rsatmaydi. Hujjat esa
// belgilangandan keyin ham röyxatda, çizilgan holda qoladi (0.60.1). Qoralama filtrida ular yöq: sanagiçi ham sanamaydi.
function showMarked(key) {
  if (!key.startsWith("document/")) return state.showDeleted;
  return state.showDeletedDocs && (state.listF.get(key) || {}).posted !== "false";
}

// Sahifalash (2026-09-19): ro'yxat bir so'rovda emas, PAGE_SIZE'lik bo'laklarda
// (`limit=N+1&offset=..&order=desc`; ortiqcha bitta qator — "keyingisi bor"mi
// belgisi). Sahifa raqami ro'yxat kaliti (`kind/nom`) bo'yicha saqlanadi va
// boshqa ro'yxatga o'tganda tozalanadi (render()).
// Sahifa hajmi (B24, 2026-12-01): 20 / 50 / 100, tanlov brauzerda eslab qolinadi (hamma ro'yxatlar uchun bitta).
const PAGE_SIZES = [20, 50, 100];
let PAGE_SIZE = PAGE_SIZES.includes(Number(localStorage.getItem("irmoq_page_size"))) ? Number(localStorage.getItem("irmoq_page_size")) : 50;
const pageOf = (key) => state.pages.get(key) || 0;
// opts.deleted — "belgilanganlarni ko'rsatish" bayrog'i faqat o'chirish belgisi bor
// ro'yxatlarda (ma'lumotnoma, hujjat) yuboriladi; registr/ledger uchun bu 400.
// opts.extra — qo'shimcha query parametrlari (masalan hide_zero).
function pagedQuery(key, desc, opts = {}) {
  const p = new URLSearchParams();
  p.set("limit", String(PAGE_SIZE + 1));
  p.set("offset", String(pageOf(key) * PAGE_SIZE));
  if (desc) p.set("order", "desc");
  if (opts.deleted && showMarked(key)) p.set("include_deleted", "true");
  for (const [k, v] of Object.entries(opts.extra || {})) p.set(k, v);
  return "?" + p.toString();
}
// pageRows — ortiqcha qatorni kesadi; pagerEl — "oldingi/keyingi" (kerak bo'lmasa null).
const pageRows = (rows) => rows.slice(0, PAGE_SIZE);
// total (O198) - jami qatorlar sonini beruvçi funksiya: faqat sahifalaş kerak bölganda çaqiriladi, röyxat uni kutmaydi.
function pagerEl(key, rows, total) {
  const page = pageOf(key);
  const hasNext = rows.length > PAGE_SIZE;
  // Hajm tanlovi eng kichik hajmdan ko'p qator bo'lsa ham ko'rinadi (100 tanlangan bo'lsa qaytarib bo'lsin).
  if (page === 0 && !hasNext && rows.length <= PAGE_SIZES[0]) return null;
  const go2 = (n) => { state.pages.set(key, n); render(); };
  const size = h("select", { class: "pager-size", title: t("pager.size") }, PAGE_SIZES.map((n) => h("option", { value: String(n) }, String(n))));
  size.value = String(PAGE_SIZE);
  size.addEventListener("change", () => {
    PAGE_SIZE = Number(size.value);
    localStorage.setItem("irmoq_page_size", size.value);
    state.pages.clear();
    render();
  });
  const sizeEl = h("label", { class: "muted pager-size-l" }, t("pager.size"), " ", size);
  if (page === 0 && !hasNext) return h("div", { class: "pager" }, sizeEl);
  const prev = h("button", { type: "button", class: "btn", disabled: page === 0 }, t("pager.prev"));
  const next = h("button", { type: "button", class: "btn", disabled: !hasNext }, t("pager.next"));
  prev.addEventListener("click", () => go2(page - 1));
  next.addEventListener("click", () => go2(page + 1));
  const edge = (text, title, to, disabled) => h("button", { type: "button", class: "btn pager-edge", title: t(title), "aria-label": t(title), disabled, onclick: () => go2(to()) }, text);
  let end = page; // oxirgi sahifa: son kelguniça nomaʼlum
  const first = edge("«", "pager.first", () => 0, page === 0), last = total ? edge("»", "pager.last", () => end, true) : null;
  const info = h("span", { class: "muted pager-total" }); // tugmalardan keyin: son kelganda ular joyidan siljimaydi
  const el = h("div", { class: "pager" }, first, prev, h("span", { class: "muted" }, t("pager.page", { n: page + 1 })), next, last, info, sizeEl);
  if (total) Promise.resolve(total()).then((n) => {
    if (!Number.isFinite(n) || n <= page * PAGE_SIZE) return; // röyxat oralig'ida özgargan: notögri son yozilmaydi
    end = Math.ceil(n / PAGE_SIZE) - 1;
    last.disabled = end === page;
    info.textContent = t("pager.total", { pages: fmtDec(String(end + 1)), total: fmtDec(String(n)) });
  }, () => { /* sanalmasa sahifa raqami yetarli */ });
  return el;
}

// listSearch (2026-12-01): ro'yxat qidiruvi — matn maydonlarida (va hujjat raqamida) qism-satr, serverda.
// Enter yoki maydondan chiqqanda qo'llanadi; sahifalash boshidan.
function listSearch(pkey) {
  const inp = h("input", { type: "search", class: "list-search", placeholder: t("common.search"), value: state.listQ.get(pkey) || "" });
  const apply = () => {
    const v = inp.value.trim();
    if (v === (state.listQ.get(pkey) || "")) return;
    if (v) state.listQ.set(pkey, v); else state.listQ.delete(pkey);
    state.pages.delete(pkey);
    render();
  };
  inp.addEventListener("keydown", (e) => { if (e.key === "Enter") apply(); });
  inp.addEventListener("change", apply);
  return inp;
}
const listQExtra = (pkey) => (state.listQ.get(pkey) ? { q: state.listQ.get(pkey) } : {});

// wireAutoFilter - filtr tanlangan zahoti qöllanadi ("Qöllaş" tugmasisiz). Sana klaviaturada yozilayotganda brauzer
// har raqamda change yuboradi ("15" ning "1" idayoq) - şuning uçun yozilgan sana Enter bosilganda yoki maydondan
// çiqilganda qöllanadi, taqvimdan tanlangani darhol.
const markHalf = (els) => {
  els.forEach(flagField);
  const cell = els[0].closest("label");
  try { dateVal(els[0], cell ? cell.textContent.trim() : t("dash.period")); } catch (err) { toast(err, "err"); }
};

// Çala sana qöllanmaydi: filtr avvalgiça qoladi, maydon belgilanadi.
function wireAutoFilter(bar, applyAll) {
  const dates = [...bar.querySelectorAll("input[type=date], input[type=datetime-local]")];
  const apply = () => {
    const half = dates.filter(halfDate);
    for (const el of dates) if (!half.includes(el)) { el.classList.remove("field-err"); el.removeAttribute("aria-invalid"); }
    if (half.length) markHalf(half); else applyAll();
  };
  dates.forEach((el) => {
    let typing = false;
    el.addEventListener("pointerdown", () => { typing = false; });
    el.addEventListener("keydown", (e) => { if (e.key === "Enter") apply(); else typing = true; });
    el.addEventListener("blur", () => { typing = false; if (bar.isConnected) apply(); });
    el.addEventListener("change", (e) => { if (typing) e.stopPropagation(); });
  });
  // Havola maydonining qidiruv matni (.ref-text) o'zi qiymat emas - tanlov yashirin maydon orqali keladi.
  bar.addEventListener("change", (e) => { if (!e.target.closest(".actions-bar") && !e.target.classList.contains("ref-text")) apply(); });
}

// foldFilter - telefonda (760 px gaça) otbor maydonlari "Otbor" tugmasi ostida: röyxatning özi ekranda körinsin (O179).
// Otbor qöyilgan bölsa oçiq. Keng ekranda tugma yöq, maydonlar doim körinadi (style.css).
function foldFilter(bar, active) {
  const btn = h("button", { type: "button", class: "btn filter-fold", "aria-expanded": String(!!active) }, t("common.filter") + " \u25be");
  bar.classList.toggle("folded", !active);
  btn.addEventListener("click", () => btn.setAttribute("aria-expanded", String(!bar.classList.toggle("folded"))));
  const first = bar.querySelector(":scope > .doc-counters");
  if (first) first.after(btn); else bar.prepend(btn);
  return bar;
}

// docListFilter (2026-12-01): hujjatlar ro'yxati filtri - holat (sanagichlar, docCounters), sana oralig'i va
// birinchi ma'lumotnoma havolasi (masalan kontragent). Qiymatlar ro'yxat kaliti bo'yicha eslab qolinadi.
function docListFilter(doc, pkey, counts) {
  const f = state.listF.get(pkey) || {};
  const refField = doc.header.find((x) => x.type === "ref" && x.ref_kind === "catalog");
  const from = h("input", { type: "date", value: f.from || "" });
  const to = h("input", { type: "date", value: f.to || "" });
  const ref = refField ? input({ ...refField, optional: true }, f.ref || undefined, { noCreate: true }) : null;
  const reset = h("button", { type: "button", class: "btn" }, t("doc.filter_reset"));
  const apply = () => {
    const nf = { posted: f.posted || "", from: from.value, to: to.value, ref: ref && !ref.blank() ? ref.get() : "", only_deleted: f.only_deleted || "" };
    if (["from", "to", "ref"].every((k) => nf[k] === (f[k] || ""))) return;
    if (Object.values(nf).some(Boolean)) state.listF.set(pkey, nf); else state.listF.delete(pkey);
    state.pages.delete(pkey);
    render();
  };
  reset.addEventListener("click", () => { state.listF.delete(pkey); state.pages.delete(pkey); render(); });
  const bar = h("div", { class: "card doc-filter list-filter" },
    docCounters(doc, pkey, counts), h("span", { class: "spacer" }),
    h("label", null, t("doc.filter_from"), from),
    h("label", null, t("doc.filter_to"), to),
    ref ? h("label", { class: "doc-filter-ref" }, lbl(refField), ref.el) : null,
    state.listF.has(pkey) ? h("div", { class: "actions-bar" }, reset) : null);
  wireAutoFilter(bar, apply);
  return foldFilter(bar, f.from || f.to || f.ref);
}

// dayAfter - «gaça» sanasining qatʼiy yuqori çegarasi: keyingi kun boşi. "23:59:59" oxirgi soniya kasridagi hujjatni tuşirib qoldirardi.
const dayAfter = (day) => new Date(Date.parse(day + "T00:00:00Z") + 864e5).toISOString().slice(0, 10) + "T00:00:00Z";

// docListExtra — filtr qiymatlari server parametrlariga (sana — mahalliy kun boshi/oxiri UTC'da).
function docListExtra(doc, pkey) {
  const f = state.listF.get(pkey);
  if (!f) return {};
  const out = {};
  if (f.posted) out.posted = f.posted;
  if (f.only_deleted) out.only_deleted = "true";
  // Hujjat sanasi (2026-12-06) - "devor soati", kun boshi/oxiri vaqt zonasiz.
  if (f.from) out.date__from = f.from + "T00:00:00Z";
  if (f.to) out.date__before = dayAfter(f.to);
  const refField = doc.header.find((x) => x.type === "ref" && x.ref_kind === "catalog");
  if (f.ref && refField) out[refField.name] = f.ref;
  return out;
}

// listEmpty - böş röyxat matni: qidiruv yoki filtr bölsa "topilmadi", aks holda birinçi yozuvni yaratiş taklifi.
const listEmpty = (hint, ...filters) => (filters.some((f) => Object.keys(f).length) ? t("search.nothing") : hint);

// docCounters (B38, 2026-12-01): ro'yxat ustida sanagich kartochkalari (Hammasi / O'tkazilgan / Qoralama /
// O'chirishga belgilangan). Sonlar ro'yxat bilan BIR XIL qidiruv va filtrlar bo'yicha (holat filtridan tashqari);
// kartochka bosilsa holat filtri o'rnatiladi, faol kartochka ajratib ko'rsatiladi. c yo'q (sonlar olinmadi) - sonsiz:
// bu holatning yagona filtri (0.59).
function docCounters(doc, pkey, c) {
  c = c || {};
  const f = state.listF.get(pkey) || {};
  const active = f.only_deleted ? "marked" : f.posted === "true" ? "posted" : f.posted === "false" ? "draft" : "all";
  const pick = (key) => {
    const nf = { ...f, posted: key === "posted" ? "true" : key === "draft" ? "false" : "", only_deleted: key === "marked" ? "true" : "" };
    if (Object.values(nf).some(Boolean)) state.listF.set(pkey, nf); else state.listF.delete(pkey);
    state.pages.delete(pkey);
    render();
  };
  const total = c.total != null && state.showDeletedDocs ? c.total + (c.deleted || 0) : c.total; // röyxatdagi qatorlar soni
  const items = [["all", t("doc.filter_all"), total], ["posted", t("doc.filter_posted"), c.posted], ["draft", t("doc.count_draft"), c.draft]];
  if (doc.postable === false && !c.posted && active !== "posted" && active !== "draft") items.splice(1, 2); // ötkazilmaydigan tur
  if (c.deleted > 0 || active === "marked") items.push(["marked", t("doc.count_marked"), c.deleted]);
  return h("div", { class: "doc-counters" }, items.map(([key, label, n]) => {
    const b = h("button", { type: "button", class: "doc-counter" + (key === active ? " active" : ""), "aria-pressed": key === active ? "true" : "false" },
      h("span", { class: "doc-counter-label" }, label), n == null ? null : h("span", { class: "doc-counter-n" }, fmtDec(String(n))));
    b.addEventListener("click", () => pick(key));
    return b;
  }));
}

// listXlsxButton (B21, 2026-12-01): ro'yxatni joriy filtr/qidiruv bilan Excel'ga (sahifalashsiz, server tomonida).
// columns (B25) - foydalanuvchi sozlagan ko'rinadigan ustunlar kalitlari (tartib bilan); bo'sh/null - serverning standarti.
function listXlsxButton(key, extra, fileName, columns) {
  const btn = h("button", { type: "button", class: "btn", title: t("list.xlsx_title") }, t("list.xlsx"));
  btn.addEventListener("click", async () => {
    btn.disabled = true;
    try {
      const p = new URLSearchParams({ format: "xlsx", lang: i18n.lang });
      if (showMarked(key)) p.set("include_deleted", "true");
      for (const [k, v] of Object.entries(extra || {})) p.set(k, v);
      if (columns && columns.length) p.set("columns", columns.join(","));
      const [kind, name] = key.split("/");
      const token = localStorage.getItem("irmoq_token");
      const resp = await fetch(`/api/v1/${kind}s/${enc(name)}?${p}`, { headers: token ? { Authorization: "Bearer " + token } : {} });
      if (!resp.ok) { let d = null; try { d = await resp.json(); } catch { /* */ } throw await apiError(d, resp.status); }
      const url = URL.createObjectURL(await resp.blob());
      const a = h("a", { href: url, download: `${fileName}.xlsx` });
      document.body.append(a); a.click(); a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 5000);
    } catch (err) { toast(err, "err"); } finally { btn.disabled = false; }
  });
  return btn;
}

// Ro'yxat ustunlari sozlamasi (B25, 2026-12-01): foydalanuvchi ustunni yashiradi va tartiblaydi.
// Sozlama serverda (`settings/user/list/<kind>.<nom>`: {order:[kalit], hidden:[kalit]}), xotirada keshlanadi;
// so'rov xato bersa - jim standart. Ustun kaliti: maydon nomi yoki o'rnatilgan kalit (number, posted, state,
// created_at, jami kaliti). Kalitsiz ustunlar (belgilash katagi, guruh belgisi, tahrir havolasi, o'chirish
// belgisi) sozlanmaydi: `pos: "end"` bo'lsa oxirida, aks holda boshida turadi.
const listColName = (pkey) => pkey.replace("/", ".");
async function listColSettings(pkey) {
  // 0.31: konfiguratsiyadagi röyxat formasi (list_form) - foydalanuvçi sozlamasi bo'lmasa (yoki jonli körinişda).
  const [k, n] = pkey.split("/");
  let cfg = null;
  try { const m = (k === "document" || k === "catalog") ? metaOf(k + "s", n) : null; cfg = m && m.list_form; } catch { cfg = null; }
  const cfgSt = cfg ? { order: cfg.columns || [], hidden: cfg.hidden || [], fromConfig: true } : {};
  if (document.body.classList.contains("form-preview")) return cfgSt;
  if (state.listCols.has(pkey)) return state.listCols.get(pkey);
  let st = {};
  try { st = (await api("GET", `/api/v1/settings/user/list/${enc(listColName(pkey))}`)) || {}; } catch { st = {}; }
  if (!((st.order || []).length || (st.hidden || []).length)) st = cfgSt;
  state.listCols.set(pkey, st);
  return st;
}

// arrangeCols - ustunlarni sozlama bo'yicha joylaydi: shown (jadvalga), all (sozlanadigan, joriy tartibda),
// visible (ko'rinadigan kalitlar), custom (sozlama bor). Yangi (sozlamada yo'q) ustun oxirida ko'rinadi,
// yo'qolgan kalitlar e'tiborsiz; hammasi yashirilgan bo'lsa - hammasi ko'rsatiladi.
function arrangeCols(cols, st) {
  const byKey = new Map(cols.filter((c) => c.key).map((c) => [c.key, c]));
  const all = [];
  for (const k of (st && st.order) || []) {
    const c = byKey.get(k);
    if (c) { all.push(c); byKey.delete(k); }
  }
  all.push(...byKey.values());
  const hidden = new Set((st && st.hidden) || []);
  // hiddenByDefault (2026-12-06): foydalanuvchi sozlamasida tartibga kiritilmaguncha yashirin ustun.
  for (const c of all) if (c.hiddenByDefault && !((st && st.order) || []).includes(c.key)) hidden.add(c.key);
  let vis = all.filter((c) => !hidden.has(c.key));
  if (!vis.length) vis = all;
  if (document.body.classList.contains("form-preview")) { // 0.31: Konfigurator röyxat formasi muharririga mavjud ustunlar
    parent.postMessage({ type: "irmoq-list-cols", cols: all.map((c) => ({ key: c.key, label: c.label instanceof Node ? c.label.textContent : String(c.label) })) }, location.origin);
  }
  const fixed = (end) => cols.filter((c) => !c.key && (c.pos === "end") === end);
  const custom = !!(st && ((st.order || []).length || (st.hidden || []).length));
  // blank (O176): sahifadagi hamma qatorda böş ixtiyoriy ustun, sozlama bölmasa jadvalga çiqmaydi. `visible` da qoladi: bu
  // foydalanuvçi tanlovi emas, oynada belgilangan turadi.
  const isBlank = (c) => !custom && c.blank;
  return {
    shown: [...fixed(false), ...vis.filter((c) => !isBlank(c)), ...fixed(true)],
    all,
    visible: vis.map((c) => c.key),
    blank: new Set(vis.filter(isBlank).map((c) => c.key)),
    custom,
  };
}

// listExportKeys - Excel uchun ustun kalitlari (sozlama bo'lmasa null: server standarti); extra - jadvalda
// ko'rinmaydigan, lekin eksportda doim bo'ladigan ustunlar (ierarxiya: is_group, parent).
const listExportKeys = (arr, extra) => (arr.custom ? [...arr.visible, ...(extra || [])] : null);

function listColsButton(pkey, arr) {
  return h("button", { type: "button", class: "btn", onclick: () => listColsDialog(pkey, arr) }, t("list.cols_title"));
}

function listColsDialog(pkey, arr) {
  const items = arr.all.map((c) => c.key);
  const label = new Map(arr.all.map((c) => [c.key, c.label]));
  const shownKeys = new Set(arr.visible);
  const hidden = new Set(items.filter((k) => !shownKeys.has(k)));
  const close = () => { overlay.remove(); document.removeEventListener("keydown", onKey); };
  const onKey = (e) => { if (e.key === "Escape") close(); };
  const slot = h("div");
  const list = h("div", { class: "cols-list" });
  const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
  const reset = h("button", { type: "button", class: "btn" }, t("list.cols_reset"));
  const sync = () => { save.disabled = hidden.size >= items.length; };
  const draw = () => {
    list.replaceChildren(...items.map((k, i) => {
      const cb = h("input", { type: "checkbox", checked: !hidden.has(k) });
      cb.addEventListener("change", () => { if (cb.checked) hidden.delete(k); else hidden.add(k); sync(); });
      const move = (d) => () => {
        const j = i + d;
        if (j < 0 || j >= items.length) return;
        [items[i], items[j]] = [items[j], items[i]];
        draw();
      };
      return h("label", { class: "setup-row" }, cb, h("span", null, label.get(k), arr.blank.has(k) ? h("span", { class: "muted small" }, " - ", t("list.cols_empty")) : null),
        h("button", { type: "button", class: "cols-move", disabled: i === 0, title: "\u2191", onclick: move(-1) }, "\u2191"),
        h("button", { type: "button", class: "cols-move", disabled: i === items.length - 1, title: "\u2193", onclick: move(1) }, "\u2193"));
    }));
    sync();
  };
  const store = async (st) => {
    await api("PUT", `/api/v1/settings/user/list/${enc(listColName(pkey))}`, st);
    state.listCols.set(pkey, st);
    close();
    render();
  };
  save.addEventListener("click", () => act(slot, [save, reset], () => store({ order: items.slice(), hidden: items.filter((k) => hidden.has(k)) })));
  reset.addEventListener("click", () => act(slot, [save, reset], () => store({})));
  draw();
  const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
    h("div", { class: "card cols-dialog" },
      h("div", { class: "card-head" }, h("h2", null, t("list.cols_title")), h("button", { type: "button", class: "icon-btn", onclick: close }, "\u2715")),
      h("p", { class: "muted small" }, t("list.cols_hint")), slot, list,
      h("div", { class: "form-actions" }, save, reset, h("span", { class: "spacer" }), h("button", { type: "button", class: "btn", onclick: close }, t("common.cancel")))));
  document.addEventListener("keydown", onKey);
  document.body.append(overlay);
}

// docs - hujjat röyxati va jurnallar: ikkalasida bitta sozlama (brauzerda eslanadi).
function deletedToggle(docs) {
  const cb = h("input", { type: "checkbox", checked: docs ? state.showDeletedDocs : state.showDeleted });
  cb.addEventListener("change", () => {
    if (docs) {
      state.showDeletedDocs = cb.checked;
      localStorage.setItem("irmoq_hide_marked_docs", cb.checked ? "" : "1");
    } else state.showDeleted = cb.checked;
    state.pages.clear();
    render();
  });
  return h("label", { class: "toggle muted" }, cb, t("deletion.show_marked"));
}

// trashLink - belgilanganlar körinib turganda administrator ularni butunlay öçiriş sahifasini röyxatning özidan topadi (A7).
function trashLink(marked) {
  if (!marked || !((state.meta || {}).me || {}).admin) return null;
  return h("a", { class: "btn trash-link", href: "#/trash" }, t("nav.trash") + " \u2192");
}

// markedText - belgilaş natijasi. Hujjatda savol yöq (0.60.1): ötkaziş özi bekor bölgani şu yerda aytiladi, belgi esa
// olib taşlanadi va hujjat qayta ötkaziladi.
const markedText = (posted) => t(posted ? "doc.marked_unposted_toast" : "deletion.marked_toast");

// deletionMarkButton — "O'chirishga belgilash" / "Belgini olib tashlash".
// path — elementning API yo'li (…/{id}); slot — xato ko'rsatiladigan joy;
// confirmText — belgilashdan oldingi tasdiq savoli (bo'sh bo'lsa so'ralmaydi);
// onDone(javob) — muvaffaqiyatdan keyin; posted (faqat hujjatda) — ekrandagi holat: ötkazilganini belgilaş uni bekor ham
// qiladi, qoralama deb turganini boşqa odam ötkazib qöygan bölsa server rad etadi (stale_state) va yangilaş taklif qilinadi.
function deletionMarkButton(path, deleted, slot, confirmText, onDone, posted) {
  const b = h("button", { type: "button", class: "btn " + (deleted ? "" : "danger") },
    deleted ? t("deletion.unmark") : t("deletion.mark"));
  b.addEventListener("click", () => {
    if (!discardOk() || !deleted && confirmText && !window.confirm(confirmText)) return;
    act(slot, [b], async () => {
      let res;
      try {
        res = await api("POST", path + "/deletion-mark", { deleted: !deleted, ...(deleted || posted === undefined ? {} : { posted }) });
      } catch (err) {
        if (err.code === "stale_state" && slot.isConnected) liveStaleBanner(); // formada yozilgani joyida qoladi
        throw err;
      }
      toast(deleted ? t("deletion.unmarked_toast") : markedText(posted));
      onDone(res);
    });
  });
  return b;
}

// subcontoText — provodkadagi subkonto ({Tur: id, ...}) ni o'qiladigan
// ko'rinishga keltiradi: id o'rniga spravochnikdagi nom (subLabels —
// preloadSubcontoLabels() natijasi), tur nomi — sichqoncha ustida.
function subcontoText(v, subLabels) {
  if (!v || typeof v !== "object") return v ?? "";
  const parts = Object.entries(v).map(([type, id]) => {
    const maps = (subLabels && subLabels.get(type)) || [];
    const lbl = maps.map((m) => m.get(id)).find(Boolean) || "…" + shortId(id);
    return h("span", { title: subLbl(type) }, lbl);
  });
  return parts.flatMap((p, i) => (i ? [", ", p] : [p]));
}

// preloadSubcontoLabels — har subkonto turi uchun unga ruxsat etilgan
// spravochniklarning nom xaritalari (refLabels keshidan).
async function preloadSubcontoLabels() {
  const types = state.meta.subconto_types || [];
  const out = new Map();
  await Promise.all(types.map(async (st) => {
    const cats = st.refs.filter((r) => r.kind === "catalog" && canRead("catalogs", r.name)).map((r) => r.name); // huquq yöq - ID çiqadi
    out.set(st.name, await Promise.all(cats.map(refLabels)));
  }));
  return out;
}

function registerColumns(reg, refs, withRecorder) {
  const cols = [{ label: t("common.date"), value: (r) => wall(r.period) }];
  if (withRecorder) cols.push({ label: t("common.document"), value: recorderLink });
  // Yo'nalish (2026-09-19): receipt = kirim (+), expense = chiqim (−); resurs qiymati kiritilganicha.
  cols.push({ label: t("reg.movement_kind"), value: (r) => (r.movement_kind ? t("movement." + r.movement_kind) : "") });
  return cols.concat([...reg.dimensions, ...reg.resources, ...reg.attributes].map((f) => fieldCol(f, refs)));
}

function infoColumns(ir, refs, withRecorder) {
  const cols = [];
  if (ir.periodic) cols.push({ label: t("common.date"), value: (r) => wall(r.period) });
  if (withRecorder && ir.recorder) cols.push({ label: t("common.document"), value: recorderLink });
  return cols.concat([...ir.dimensions, ...ir.fields].map((f) => fieldCol(f, refs)));
}

// accountLabels — hisoblar rejasi: id -> {code, title}. Provodka jadvalida
// faqat KOD ko'rsatiladi (1C jurnalidagidek, jadval ekranga sig'sin), to'liq
// nomi — sichqoncha ustida.
async function accountLabels(chart) {
  if (!canRead("charts", chart)) return new Map(); // rejaga huquq yöq - hisob örnida qisqa ID
  const list = await api("GET", `/api/v1/charts/${enc(chart)}`);
  return new Map(list.map((a) => [a.id, { code: a.code, title: a.title }]));
}

function accountCell(accounts, id) {
  const a = accounts.get(id);
  return a ? h("span", { title: `${a.code} ${a.title}` }, a.code) : id ? "…" + shortId(id) : "";
}

function ledgerColumns(lg, accounts, refs, withRecorder, subLabels) {
  const cols = [{ label: t("common.date"), value: (r) => wall(r.period) }];
  if (withRecorder) cols.push({ label: t("common.document"), value: recorderLink });
  cols.push(
    { label: t("ledger.debit"), value: (r) => accountCell(accounts, r.debit_account) },
    { label: t("ledger.subconto_dt"), value: (r) => subcontoText(r.subconto_dt, subLabels) },
    { label: t("ledger.credit"), value: (r) => accountCell(accounts, r.credit_account) },
    { label: t("ledger.subconto_ct"), value: (r) => subcontoText(r.subconto_ct, subLabels) },
  );
  return cols.concat([...lg.resources, ...lg.attributes].map((f) => fieldCol(f, refs)));
}

// ---------------------------------------------------------------------------
// Sahifalar
// ---------------------------------------------------------------------------

async function homeView() {
  // Bosh sahifa dashbordi (2026-12-01, `kind: app` -> home_dashboard).
  const app = state.meta.app;
  if (app && app.home_dashboard && state.meta.dashboards.some((d) => d.name === app.home_dashboard)) {
    return dashboardView(app.home_dashboard, lbl(app));
  }
  const m = state.meta;
  const counts = [
    [m.catalogs.length, t("nav.catalogs")], [m.documents.length, t("nav.documents")],
    [m.registers.length, t("nav.registers")], [m.info_registers.length, t("nav.info_registers")],
    [m.charts.length, t("nav.charts")], [m.ledgers.length, t("nav.ledgers")], [m.reports.length, t("nav.reports")], [m.dashboards.length, t("nav.dashboards")],
  ].filter(([n]) => n > 0).map(([n, what]) => `${what}: ${n}`).join(", ");
  return h("div", null,
    pageHead(t("home.welcome"), "IRMOQ"),
    h("section", { class: "card" },
      h("p", null, t("home.built_from_schema"), counts || t("home.schema_empty"), "."),
      h("h2", null, t("home.how_to")),
      h("ol", { class: "steps" },
        h("li", null, t("home.step1")),
        h("li", null, t("home.step2")),
        h("li", null, t("home.step3")),
        h("li", null, t("home.step4")))));
}

// ---------------------------------------------------------------------------
// B79 (2026-12-06; OneBase "Режимы отображения списков", "Боковая панель деталей записи"): ro'yxat ko'rinishi -
// jadval, daraxt (ierarxik ma'lumotnoma: chapda guruhlar daraxti) yoki plitka (rasm maydoni bor ma'lumotnoma) -
// va yon tafsilot paneli (bitta bosish - panelda ko'rish, ikki marta - ochish). Foydalanuvchi sozlamasi:
// `settings/user/list/<kind>.<nom>.view` = {mode, panel}.
// ---------------------------------------------------------------------------
async function listViewSettings(pkey) {
  if (state.listViews.has(pkey)) return state.listViews.get(pkey);
  let st = {};
  try { st = (await api("GET", `/api/v1/settings/user/list/${enc(listColName(pkey))}.view`)) || {}; } catch { st = {}; }
  state.listViews.set(pkey, st);
  return st;
}

async function setListView(pkey, patch) {
  const st = { ...(state.listViews.get(pkey) || {}), ...patch };
  state.listViews.set(pkey, st);
  try { await api("PUT", `/api/v1/settings/user/list/${enc(listColName(pkey))}.view`, st); } catch (err) { toast(err, "err"); }
  render();
}

function viewModeSwitch(pkey, modes, cur) {
  if (modes.length < 2) return null;
  return h("div", { class: "seg", role: "group", "aria-label": t("view.mode") }, modes.map((m) =>
    h("button", { type: "button", class: "seg-btn" + (m === cur ? " active" : ""), "aria-pressed": m === cur ? "true" : "false",
      title: t("view." + m), onclick: () => { if (m !== cur) setListView(pkey, { mode: m }); } }, t("view." + m))));
}

function panelToggle(pkey, on) {
  return h("button", { type: "button", class: "btn" + (on ? " active" : ""), "aria-pressed": on ? "true" : "false", title: t("view.panel_hint"),
    onclick: () => setListView(pkey, { panel: !on }) }, (on ? "✓ " : "") + t("view.panel"));
}

// listPanel - yon panel: tanlangan yozuvni ko'rsatadi; show(row) - panelni to'ldiradi.
function listPanel(pkey, render1) {
  const aside = h("aside", { class: "card list-panel" });
  const empty = () => aside.replaceChildren(h("p", { class: "muted" }, t("view.panel_empty")));
  const show = (r) => {
    state.panelSel.set(pkey, r.id);
    aside.replaceChildren(...render1(r));
  };
  empty();
  return { aside, show };
}

// fieldPairs - yon panel uchun "nom: qiymat" qatorlari (rasm - katta).
function fieldPairs(fields, r, refs) {
  return h("dl", { class: "panel-fields" }, fields.flatMap((f) => {
    if (f.format === "image") return r[f.name] ? [h("dt", null, lbl(f)), h("dd", null, imageThumb(r[f.name], "img-panel"))] : [];
    const v = fmt(f, r[f.name], refs);
    return [h("dt", null, lbl(f)), h("dd", null, v === "" ? "-" : v)];
  }));
}

// groupTree - ierarxik ma'lumotnoma guruhlari daraxti (B79 "daraxt" ko'rinishi).
function groupTree(name, pkey, groups, cur, enter) {
  const open = state.treeOpen.get(pkey) || new Set();
  state.treeOpen.set(pkey, open);
  const live = groups.filter((g) => !g.deleted);
  const kids = (pid) => live.filter((g) => (g.parent || "") === pid);
  // Joriy guruhgacha bo'lgan yo'l ochiq bo'lsin.
  const byId = new Map(live.map((g) => [g.id, g]));
  for (let c = byId.get(cur), d = 0; c && d < 64; c = byId.get(c.parent), d++) if (c.parent) open.add(c.parent);
  const node = (g, depth) => {
    const ch = kids(g.id);
    const isOpen = open.has(g.id);
    const tog = h("button", { type: "button", class: "tree-tog", "aria-label": isOpen ? t("view.collapse") : t("view.expand") }, ch.length ? (isOpen ? "▾" : "▸") : "");
    tog.disabled = !ch.length;
    tog.addEventListener("click", (e) => { e.stopPropagation(); if (open.has(g.id)) open.delete(g.id); else open.add(g.id); render(); });
    const row = h("div", { class: "tree-row" + (g.id === cur ? " current" : ""), style: `padding-left:${depth * 14}px` },
      tog, h("a", { href: "#", onclick: (e) => { e.preventDefault(); enter(g.id); } }, "📁 " + refRowLabel(name, g)));
    return [row, ...(isOpen ? ch.flatMap((c) => node(c, depth + 1)) : [])];
  };
  return h("nav", { class: "card group-tree", "aria-label": t("view.tree") },
    h("div", { class: "tree-row" + (cur ? "" : " current") }, h("span", { class: "tree-tog" }),
      h("a", { href: "#", onclick: (e) => { e.preventDefault(); enter(""); } }, t("catalog.all_groups"))),
    ...kids("").flatMap((g) => node(g, 1)));
}

// tilesView - plitka ko'rinishi: rasm, nom va ikki maydon.
function tilesView(name, rows, imgField, fields, refs, onClick, empty, onOpen) {
  if (!rows.length) return h("p", { class: "muted empty" }, empty);
  const extra = fields.filter((f) => f !== imgField && f.format !== "richtext").slice(0, 3);
  return h("div", { class: "tiles" }, rows.map((r) => {
    const pic = r.is_group ? h("div", { class: "tile-pic folder" }, "📁") : r[imgField.name] ? imageThumb(r[imgField.name], "tile-pic") : h("div", { class: "tile-pic none" });
    const tile = h("button", { type: "button", class: "tile" + (r.deleted ? " deleted" : "") + (state.panelSel.get(`catalog/${name}`) === r.id ? " selected" : "") },
      pic, h("div", { class: "tile-title" }, refRowLabel(name, r)),
      r.is_group ? null : h("div", { class: "tile-sub muted small" }, extra.slice(1).map((f) => { const v = fmt(f, r[f.name], refs); return v === "" ? null : h("div", null, v); })));
    tile.addEventListener("click", () => onClick(r, tile));
    if (onOpen && !r.is_group) tile.addEventListener("dblclick", () => onOpen(r));
    return tile;
  }));
}

async function catalogList(name) {
  const cat = metaOf("catalogs", name);
  const pkey = `catalog/${name}`;
  // Ierarxik ma'lumotnoma (2026-12-01): joriy guruh ichidagilar (ichki guruhlar va elementlar); ildizda — hammasi.
  const fx = routeFilter();
  const curGroup = cat.hierarchical && !Object.keys(fx).length ? state.catGroup.get(pkey) || "" : ""; // отбор - butun ma'lumotnoma böyiça
  const groups = cat.hierarchical ? await api("GET", `/api/v1/catalogs/${enc(name)}?is_group=true&limit=1000`) : [];
  const conds = { ...listQExtra(pkey), ...(curGroup ? { parent: curGroup } : {}), ...fx };
  const all = await api("GET", `/api/v1/catalogs/${enc(name)}${pagedQuery(pkey, false, { deleted: true, extra: { ...conds, ...sortExtra(pkey) } })}`);
  const total = () => api("GET", `/api/v1/catalogs/${enc(name)}/count?${new URLSearchParams({ ...(showMarked(pkey) ? { include_deleted: "true" } : {}), ...conds })}`).then((r) => r.total);
  const refs = await preloadRefs(cat.fields, pageRows(all));
  if (!all.length && pageOf(pkey) > 0) { state.pages.delete(pkey); return catalogList(name); } // sahifa bo'shab qoldi
  const rows = pageRows(all);
  const hierCols = cat.hierarchical ? cat.fields.filter((f) => f.name !== "is_group" && f.name !== "parent") : cat.fields;
  // 1C GUID (onec: kaliti, 2026-12-07) ro'yxatda ko'rsatilmaydi - formada bor.
  const cols = hierCols.filter((f) => f.name !== cat.onec_key).map((f) => fieldCol(f, refs));
  if (cat.hierarchical) {
    cols.unshift({ label: "", value: (r) => (r.is_group ? h("span", { class: "folder", title: t("catalog.group") }, "📁") : "") });
    cols.push({ label: "", pos: "end", value: (r) => (r.is_group ? h("a", { href: `#/catalog/${enc(name)}/${enc(r.id)}`, class: "small" }, "✎") : "") });
  }
  if (state.showDeleted) cols.push({ label: "", pos: "end", value: (r) => (r.deleted ? statusBadge(false, true) : "") });
  const arr = arrangeCols(cols, await listColSettings(pkey)); // B25: foydalanuvchi ustunlari
  const enterGroup = (id) => { if (id) state.catGroup.set(pkey, id); else state.catGroup.delete(pkey); state.pages.delete(pkey); render(); };
  // B79: ko'rinish va yon panel.
  const vs = await listViewSettings(pkey);
  const imgField = cat.fields.find((f) => f.format === "image");
  const modes = ["list", ...(cat.hierarchical ? ["tree"] : []), ...(imgField ? ["tiles"] : [])];
  const mode = modes.includes(vs.mode) ? vs.mode : "list";
  const panel = vs.panel ? listPanel(pkey, (r) => [
    h("div", { class: "card-head" }, h("h3", null, refRowLabel(name, r)), h("button", { type: "button", class: "icon-btn", title: t("common.cancel"), onclick: () => { state.panelSel.delete(pkey); render(); } }, "✕")),
    fieldPairs(hierCols, r, refs),
    h("div", { class: "form-actions" }, h("a", { class: "btn primary", href: `#/catalog/${enc(name)}/${enc(r.id)}` }, t("view.open"))),
  ]) : null;
  const pick = (r, el) => {
    if (cat.hierarchical && r.is_group) { enterGroup(r.id); return; }
    if (!panel) { go(`catalog/${name}/${r.id}`); return; }
    el.parentElement.querySelectorAll(".selected").forEach((x) => x.classList.remove("selected"));
    el.classList.add("selected");
    panel.show(r);
  };
  let crumbs = null;
  if (cat.hierarchical && mode !== "tree") {
    const byId = new Map(groups.map((g) => [g.id, g]));
    const path = [];
    for (let c = byId.get(curGroup), d = 0; c && d < 64; c = byId.get(c.parent), d++) path.unshift(c);
    const children = groups.filter((g) => (g.parent || "") === curGroup && !g.deleted);
    crumbs = h("div", { class: "card cat-groups" },
      h("div", { class: "crumbs" },
        h("a", { href: "#", onclick: (e) => { e.preventDefault(); enterGroup(""); } }, t("catalog.all_groups")),
        path.map((g) => [" / ", h("a", { href: "#", onclick: (e) => { e.preventDefault(); enterGroup(g.id); } }, refRowLabel(name, g))])),
      children.length ? h("div", { class: "chips" }, children.map((g) => h("button", { type: "button", class: "btn", onclick: () => enterGroup(g.id) }, "📁 " + refRowLabel(name, g)))) : null);
  }
  const selId = state.panelSel.get(pkey);
  const emptyText = listEmpty(t("catalog.empty_hint"), listQExtra(pkey), fx);
  const body = mode === "tiles"
    ? h("section", { class: "card" }, tilesView(name, rows, imgField, hierCols, refs, pick, emptyText, panel ? (r) => go(`catalog/${name}/${r.id}`) : null))
    : h("section", { class: "card flush" },
      table(arr.shown, rows, {
        sort: sortOpts(pkey),
        onClick: pick,
        onOpen: panel ? (r) => go(`catalog/${name}/${r.id}`) : null,
        selected: panel ? selId : null,
        empty: emptyText,
        format: { rules: (cat.list_format || []).filter((r) => !r.section), fields: cat.fields },
      }));
  let content = h("div", { class: "list-main" }, body, pagerEl(pkey, all, total));
  if (panel) {
    content = h("div", { class: "list-with-panel" }, content, panel.aside);
    const sel = rows.find((r) => r.id === selId);
    if (sel) panel.show(sel);
  }
  if (mode === "tree") content = h("div", { class: "tree-layout" }, groupTree(name, pkey, groups, curGroup, enterGroup), content);
  return h("div", null,
    listHead(lbl(cat), t("catalog.kicker"), {
      left: [h("a", { class: "btn primary", href: `#/catalog/${enc(name)}/new` }, t("common.new"))],
      right: [catSearchable(cat) ? listSearch(pkey) : null, viewModeSwitch(pkey, modes, mode)],
      more: [
        listXlsxButton(pkey, { ...listQExtra(pkey), ...(curGroup ? { parent: curGroup } : {}) }, lbl(cat), listExportKeys(arr, cat.hierarchical ? ["is_group", "parent"] : [])),
        catalogImportButton(cat), onecSyncButton(cat), panelToggle(pkey, !!panel), listColsButton(pkey, arr), deletedToggle(), trashLink(state.showDeleted),
      ],
    }),
    crumbs,
    content);
}

async function catalogForm(name, id) {
  const cat = metaOf("catalogs", name);
  const rec = id ? await api("GET", `/api/v1/catalogs/${enc(name)}/${enc(id)}`) : {};
  // default_constant (2026-12-01, O5): yangi elementda standart qiymat konstantadan (hujjat formasidagi kabi).
  const constVals = !id && cat.fields.some((f) => f.default_constant) ? (await api("GET", "/api/v1/constants")).values : {};
  const initOf = (f) => {
    if (id) return rec[f.name];
    if (f.locked) return undefined; // yuborilmaydi
    // Ierarxik (2026-12-01): ro'yxatda tanlangan guruh ichida yaratilsa — shu guruh.
    if (cat.hierarchical && f.name === "parent") return state.catGroup.get(`catalog/${name}`) || undefined;
    // B70: ega elementi sahifasidan "qo'shish" - egasi to'ldirilgan.
    if (cat.owner && f.name === "owner" && state.ownerPrefill && state.ownerPrefill.hash === location.hash) return state.ownerPrefill.id;
    return f.default_constant && constVals[f.default_constant] != null ? constVals[f.default_constant] : undefined;
  };
  // auto_single (2026-12-06): yagona element bo'lsa yangi elementda o'zi tanlanadi va maydon yashiriladi.
  const initVals = Object.fromEntries(cat.fields.map((f) => [f.name, initOf(f)]));
  const hiddenAttrs = applyAutoSingle(singleFields(cat.fields, await autoSingleOf(cat.fields)), initVals, !id);
  const inputs = cat.fields.map((f) => [f, input(f, initVals[f.name])]);
  const inputByName = new Map(inputs.map(([f, i]) => [f.name, i]));
  wireChoiceFilters(cat.fields, inputByName);
  wireFieldLogic(cat.fields, inputByName); // 2026-12-07: visible_when / required_when / readonly_when
  const slot = h("div"), done = formDone(slot, id);
  slot.locate = locateIn("catalogs", name, inputs);
  const save = hotkey("save", h("button", { class: "btn primary", type: "submit" }, t("common.save")));
  // O'chirish belgisi (2026-09-18): bazadan o'chirmaydi — element eski
  // hujjatlarda nomi bilan ko'rinib turadi, faqat yangi tanlovda chiqmaydi.
  const markBtn = id
    ? deletionMarkButton(`/api/v1/catalogs/${enc(name)}/${enc(id)}`, !!rec.deleted, slot,
      t("catalog.confirm_mark"),
      () => { state.refs.delete(name); done(render); })
    : null;
  const form = h("form", { class: "card" },
    slot,
    rec.deleted ? h("div", { class: "alert info" }, t("catalog.marked_notice")) : null,
    cat.form && (cat.form.layout || []).length // 0.31: elementlar daraxti
      ? formTreeEl(cat.form, cat.fields.filter((f) => !hiddenAttrs.has(f.name)), (f) => inputByName.get(f.name), new Map(), false)
      : formGroupsInline(cat.fields.filter((f) => !hiddenAttrs.has(f.name)), cat.form, (f) => inputByName.get(f.name)),
    h("div", { class: "form-actions" }, cmdTag("save", save), cmdTag("list", h("a", { class: "btn", href: `#/catalog/${enc(name)}` }, t("common.cancel"))),
      markBtn ? h("span", { class: "spacer" }) : null, cmdTag("mark", markBtn)));
  // Ierarxik ma'lumotnoma guruhi (2026-12-01): nomdan boshqa maydonlar bo'sh qolishi mumkin.
  const grpBox = cat.hierarchical && inputByName.get("is_group") ? inputByName.get("is_group").el : null;
  const marks = () => markRequired(inputs, !!(grpBox && grpBox.checked));
  if (grpBox) grpBox.addEventListener("change", marks);
  marks();
  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    act(slot, [save], () => writing(inputs.map(([, i]) => i.el), async () => {
      const missing = [], body = collect(sendable(inputs), missing, inputs, !!(grpBox && grpBox.checked));
      needFilled(missing);
      if (id) {
        body.version = rec.version;
        await api("PUT", `/api/v1/catalogs/${enc(name)}/${enc(id)}`, body);
      } else {
        await api("POST", `/api/v1/catalogs/${enc(name)}`, body);
      }
      state.refs.delete(name);
      toast(t("common.saved"));
      done(() => go(`catalog/${name}`));
    }));
  });
  const subs = id ? await subordinateLists(name, id) : [];
  return h("div", null, pageHead(id ? refRowLabel(name, rec) : t("catalog.new_item", { name: lbl(cat) }), t("catalog.page_kicker", { name: lbl(cat) }), id && !(cat.hierarchical && rec.is_group) ? printMenu("catalogs", cat, id) : null, id ? dropMenu(t("related.menu"), relatedLinks(cat.related, id, rec)) : null, id ? cmdTag("attachments", attachmentsButton("catalogs", name, id)) : null, id ? cmdTag("history", historyButton("catalog", name, id)) : null), form, ...formHTMLBlocks("catalogs", name, id, cat.form), ...subs);
}

// subordinateLists — B70: ega elementi sahifasida bo'ysunuvchi ma'lumotnomalar (masalan kontragent shartnomalari):
// ro'yxat (ruxsat bo'lsa) va egasi to'ldirilgan yangi element.
async function subordinateLists(owner, id) {
  const out = [];
  for (const sub of state.meta.catalogs.filter((c) => c.owner === owner)) {
    let rows;
    try { rows = await api("GET", `/api/v1/catalogs/${enc(sub.name)}?owner=${enc(id)}&limit=200`); } catch { continue; } // ruxsat yo'q
    const cols = sub.fields.filter((f) => f.name !== "owner" && f.name !== "is_group").slice(0, 4);
    const refs = await preloadRefs(cols, rows);
    const add = h("a", { class: "btn", href: `#/catalog/${enc(sub.name)}/new` }, t("common.new"));
    add.addEventListener("click", () => { state.ownerPrefill = { hash: `#/catalog/${enc(sub.name)}/new`, id }; });
    out.push(h("div", { class: "card subordinate" },
      h("div", { class: "card-head" }, h("h3", null, lbl(sub)), add),
      rows.length
        ? h("table", { class: "grid" }, h("thead", null, h("tr", null, cols.map((f) => h("th", null, lbl(f))))),
          h("tbody", null, rows.map((r) => {
            const tr = h("tr", { class: "clickable" + (r.deleted ? " deleted" : "") }, cols.map((f) => h("td", null, fmt(f, r[f.name], refs))));
            tr.addEventListener("click", () => go(`catalog/${sub.name}/${r.id}`));
            return tr;
          })))
        : h("p", { class: "muted" }, t("catalog.empty_hint"))));
  }
  return out;
}

// downloadAuthed - faylni token bilan (Authorization) yuklab oladi; nom server Content-Disposition'idan.
async function downloadAuthed(url) {
  const headers = {};
  const token = localStorage.getItem("irmoq_token");
  if (token) headers["Authorization"] = "Bearer " + token;
  const resp = await fetch(url, { headers });
  if (!resp.ok) {
    let data = null;
    try { data = JSON.parse(await resp.text()); } catch { /* matn emas */ }
    throw await apiError(data, resp.status);
  }
  const cd = resp.headers.get("Content-Disposition") || "";
  const m = cd.match(/filename\*=UTF-8''([^;]+)/);
  const name = m ? decodeURIComponent(m[1]) : "fayl";
  const href = URL.createObjectURL(await resp.blob());
  const a = h("a", { href, download: name });
  document.body.append(a); a.click(); setTimeout(() => { URL.revokeObjectURL(href); a.remove(); }, 0);
}

// attachmentsSection (2026-12-12, OneBase kabi): hujjat formasining pastida "Вложения" bölimi - röyxat va yuklaş.
// keep - ötkazilgan hujjat: fayl qöşiladi, lekin öçirilmaydi (server ham rad etadi).
function attachmentsSection(kind, name, id, readOnly, keep) {
  let title = t("files.title"), count = 0;
  const head = h("h2", null, title);
  const draw = () => { head.textContent = count ? `${title} (${count})` : title; };
  const panel = attachmentsPanel(kind, name, id, readOnly, (n) => { count = n; draw(); }, keep);
  panel.refresh();
  const el = h("section", { class: "card attachments-card", "data-cmd": "attachments" }, h("div", { class: "card-head" }, head), panel.el);
  el.setTitle = (v) => { title = v; draw(); }; // command_panel.titles: bölimning özi emas, sarlavhasi almaşadi
  return el;
}

// attachmentsButton (B29, 2026-12-01; 1C "Присоединенные файлы"): obyektga biriktirilgan fayllar oynasi -
// ro'yxat, yuklash (20 MB gacha), yuklab olish, rasm/PDF'ni ko'rish, o'chirish. kind: catalogs | documents | tasks.
function attachmentsButton(kind, name, id, readOnly) {
  const btn = h("button", { type: "button", class: "btn" }, t("files.title"));
  btn.addEventListener("click", () => {
    const close = () => { overlay.remove(); document.removeEventListener("keydown", onKey); };
    const onKey = (e) => { if (e.key === "Escape") close(); };
    const panel = attachmentsPanel(kind, name, id, readOnly, (n) => { btn.textContent = n ? `${t("files.title")} (${n})` : t("files.title"); });
    const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
      h("div", { class: "card choose-list" },
        h("div", { class: "card-head" }, h("h2", null, t("files.title")), h("button", { type: "button", class: "icon-btn", onclick: close }, "✕")),
        panel.el));
    document.addEventListener("keydown", onKey);
    document.body.append(overlay);
    panel.refresh();
  });
  return btn;
}

// attachmentsPanel - fayllar röyxati va yuklaş (oyna va bölim uçun umumiy). onCount(n) - fayllar soni özgarganda.
function attachmentsPanel(kind, name, id, readOnly, onCount, keep) {
  const base = `/api/v1/${kind}/${enc(name)}/${enc(id)}/attachments`;
  const size = (n) => (n >= 1048576 ? (n / 1048576).toFixed(1) + " MB" : Math.max(1, Math.ceil(n / 1024)) + " KB");
  // Yuklab olish token bilan (Authorization sarlavhasi) - fetch + Blob orqali.
  const fetchFile = async (a, inline) => {
    const headers = {};
    const token = localStorage.getItem("irmoq_token");
    if (token) headers["Authorization"] = "Bearer " + token;
    const resp = await fetch(`${base}/${enc(a.id)}${inline ? "?inline=1" : ""}`, { headers });
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
    const url = URL.createObjectURL(new Blob([await resp.arrayBuffer()], { type: resp.headers.get("Content-Type") || "application/octet-stream" }));
    if (inline) { window.open(url, "_blank", "noopener"); setTimeout(() => URL.revokeObjectURL(url), 60000); return; }
    const link = h("a", { href: url, download: a.file_name });
    document.body.append(link); link.click(); setTimeout(() => { URL.revokeObjectURL(url); link.remove(); }, 0);
  };
  {
    const listEl = h("div", { class: "table-wrap" });
    const slot = h("div");
    let turn = 0;
    const refresh = async () => {
      const my = ++turn; // jonli hodisa va öz amalimiz ketma-ket çaqirsa, keçikkan eski javob yangisini bosmasin
      let files = [];
      try { files = await api("GET", base); } catch (err) { if (my === turn) setError(slot, err); return; }
      if (my !== turn) return;
      onCount(files.length);
      listEl.replaceChildren(files.length ? h("table", { class: "grid" },
        h("thead", null, h("tr", null, h("th", null, t("files.name")), h("th", { class: "num" }, t("files.size")), h("th", null, t("files.added")), h("th", null, ""))),
        h("tbody", null, files.map((a) => h("tr", null,
          h("td", null, h("a", { href: "#", onclick: (e) => { e.preventDefault(); fetchFile(a, false).catch((err) => toast(err, "err")); } }, a.file_name)),
          h("td", { class: "num" }, size(a.size)),
          h("td", null, localTime(a.created_at) + (a.created_by ? ` · ${a.created_by}` : "")),
          h("td", null,
            /^(image\/(png|jpeg|gif|webp)|application\/pdf)$/.test(a.content_type)
              ? h("button", { type: "button", class: "btn small", onclick: () => fetchFile(a, true).catch((err) => toast(err, "err")) }, t("files.view")) : null,
            readOnly || keep ? null : h("button", { type: "button", class: "btn small danger", onclick: async () => {
              if (!confirm(t("files.confirm_delete", { name: a.file_name }))) return;
              try { await api("DELETE", `${base}/${enc(a.id)}`); refresh(); } catch (err) { toast(err, "err"); }
            } }, "✕"))))))
        : h("p", { class: "muted" }, t("files.empty")));
    };
    const fileInp = h("input", { type: "file", hidden: true });
    const up = h("button", { type: "button", class: "btn" }, t("files.attach"));
    up.addEventListener("click", () => fileInp.click());
    fileInp.addEventListener("change", () => {
      const f = fileInp.files && fileInp.files[0];
      if (!f) return;
      if (f.size > 20 * 1048576) { slot.replaceChildren(h("div", { class: "alert err" }, t("files.too_big"))); return; }
      act(slot, [up], async () => {
        const fd = new FormData();
        fd.append("file", f, f.name);
        const headers = { "X-Irmoq-Client": CLIENT_ID };
        const token = localStorage.getItem("irmoq_token");
        if (token) headers["Authorization"] = "Bearer " + token;
        const resp = await fetch(base, { method: "POST", body: fd, headers });
        const text = await resp.text();
        let data = null;
        try { data = JSON.parse(text); } catch { data = text; }
        if (!resp.ok) throw await apiError(data, resp.status);
        fileInp.value = "";
        toast(t("files.uploaded"));
        await refresh();
      });
    });
    const el = h("div", { class: "attachments" },
      slot,
      listEl,
      readOnly ? null : h("div", { class: "form-actions" }, fileInp, up, h("span", { class: "muted small" }, t("files.limit"))));
    // Fayl boşqa oynada özgardi (liveDispatch). id bölmasa - qator çeklovi bor foydalanuvçi: qaysi obyektligi aytilmaydi.
    el.addEventListener("irmoq-files", ({ detail: ev }) => { if (ev.kind + "s" === kind && ev.object === name && (!ev.id || ev.id === id)) refresh(); });
    return { el, refresh };
  }
}

// versionsBlock (2026-12-07): versiyalar ro'yxati - har biri ochiladi: sarlavha maydonlari (bor edi -> bo'ldi)
// va tabel qismi qatorlari (qo'shildi / o'chirildi / o'zgardi). Qiymatlar forma kabi formatlanadi (havola - nomi).
// opts - şu körinişdagi boşqa farqlar uçun (almaşuvda uçraşgan tahrirlar): title, summary(v), before, after, foot(v).
async function versionsBlock(kind, meta, versions, opts = {}) {
  if (!versions.length) return h("p", { class: "muted" }, t("history.no_versions"));
  const sys = {
    date: { name: "date", type: "timestamp", label: t("doc.col_date") },
    number: { name: "number", type: "string", label: t("doc.col_number") },
    posted: { name: "posted", type: "bool", label: t("history.f_posted") },
    deleted: { name: "deleted", type: "bool", label: t("history.f_deleted") },
    state: { name: "state", type: "string", label: t("doc.col_stage") },
  };
  const headerDefs = kind === "catalog" ? meta.fields : meta.header;
  const secOf = (n) => (meta.sections || []).find((x) => x.name === n) || { name: n, fields: [] };
  const fieldOf = (defs, n) => defs.find((f) => f.name === n) || sys[n] || { name: n, type: "string" };
  const fieldLbl = (f) => f.label || lbl(f);
  // Havola nomlari: barcha eski/yangi qiymatlardan bir yo'la.
  const hdrRows = [];
  const secRows = {};
  for (const v of versions) {
    for (const c of v.fields) hdrRows.push({ [c.name]: c.old }, { [c.name]: c.new });
    for (const sd of v.sections) {
      const list = secRows[sd.name] || (secRows[sd.name] = []);
      list.push(...sd.added, ...sd.removed);
      for (const rc of sd.changed) for (const c of rc.fields) list.push({ [c.name]: c.old }, { [c.name]: c.new });
    }
  }
  const refs = await preloadRefs(headerDefs, hdrRows);
  const secRefs = {};
  for (const [sec, rows] of Object.entries(secRows)) secRefs[sec] = await preloadRefs(secOf(sec).fields, rows);
  const val = (f, v, r) => { const x = fmt(f, v, r); return x === "" ? "—" : x; };
  const changeRows = (defs, changes, r) => changes.map((c) => {
    const f = fieldOf(defs, c.name);
    return h("tr", null, h("td", null, fieldLbl(f)), h("td", { class: "ver-old" }, val(f, c.old, r)), h("td", { class: "ver-new" }, val(f, c.new, r)));
  });
  const secBlock = (sd) => {
    const defs = secOf(sd.name).fields;
    // Hujjatga havola - DOM elementi, matnga qöşib bölmaydi.
    const rowText = (row) => defs.filter((f) => row[f.name] !== undefined && row[f.name] !== null && row[f.name] !== "")
      .flatMap((f, i) => [`${i ? "; " : ""}${fieldLbl(f)}: `, fmt(f, row[f.name], secRefs[sd.name])]);
    const secTitle = lbl(secOf(sd.name));
    return h("div", { class: "ver-sec" },
      h("div", { class: "ver-sec-title" }, secTitle),
      sd.added.map((r) => h("div", { class: "ver-add" }, `+ ${t("history.row", { n: r.line_no })}: `, rowText(r))),
      sd.removed.map((r) => h("div", { class: "ver-del" }, `− ${t("history.row", { n: r.line_no })}: `, rowText(r))),
      sd.changed.map((rc) => h("div", null, h("div", { class: "ver-chg" }, t("history.row", { n: rc.line_no })),
        h("table", { class: "grid ver-table" }, h("tbody", null, changeRows(defs, rc.fields, secRefs[sd.name]))))));
  };
  return h("div", { class: "versions" },
    h("h3", null, opts.title || t("history.versions")),
    versions.map((v, i) => h("details", { class: "ver", open: i === 0 },
      h("summary", null, opts.summary ? opts.summary(v) : `${t("history.version", { n: v.version })} · ${localTime(v.at)} · ${v.user || "—"}` +
        (v.created ? ` · ${t("history.v_created")}` : "")),
      v.fields.length ? h("table", { class: "grid ver-table" },
        h("thead", null, h("tr", null, h("th", null, t("history.field")), h("th", null, opts.before || t("history.old")), h("th", null, opts.after || t("history.new")))),
        h("tbody", null, changeRows(headerDefs, v.fields, refs))) : null,
      v.sections.map(secBlock),
      opts.foot ? opts.foot(v) : null)));
}

// unpostedBlock (B60; 2026-12-27): ötkazişdan çiqarişda öçirilgan harakatlar - registr nomi va odatdagi ustunlari bilan.
async function unpostedBlock(ulog) {
  const groups = { registers: "registers", info_registers: "info_registers", ledgers: "ledgers", calc_registers: "calc_registers" };
  const part = async (tbl, src, rows) => {
    const meta = src && (state.meta[src.group] || []).find((x) => x.name === src.name);
    if (!meta) return { title: tbl, n: rows.length, el: h("pre", null, JSON.stringify(rows, null, 1)) }; // sxemada endi yöq
    let cols;
    if (src.group === "ledgers") {
      const [accounts, refs, subs] = await Promise.all([accountLabels(meta.chart), preloadRefs([...meta.resources, ...meta.attributes], rows), preloadSubcontoLabels()]);
      cols = ledgerColumns(meta, accounts, refs, false, subs);
    } else if (src.group === "info_registers") {
      cols = infoColumns(meta, await preloadRefs([...meta.dimensions, ...meta.fields], rows), false);
    } else if (src.group === "calc_registers") {
      const defs = [...meta.attributes, ...meta.resources];
      const refs = await preloadRefs(defs, rows);
      cols = defs.map((f) => fieldCol(f, refs));
    } else {
      cols = registerColumns(meta, await preloadRefs([...meta.dimensions, ...meta.resources, ...meta.attributes], rows), false);
    }
    return { title: lbl(meta), n: rows.length, el: h("div", { class: "table-wrap" }, table(cols, rows)) };
  };
  const items = await Promise.all(ulog.map(async (u) => {
    const parts = await Promise.all(Object.entries(u.rows).map(([tbl, rows]) => part(tbl, (u.sources || {})[tbl], rows)));
    return h("details", { class: "unpost-log" },
      h("summary", null, `${localTime(u.created_at)} · ${u.user || "—"} · ${t("history.reason_" + u.reason)} · ` + parts.map((p) => `${p.title}: ${p.n}`).join(", ")),
      parts.map((p) => h("div", null, h("h4", null, p.title), p.el)));
  }));
  return h("div", null, h("h3", null, t("history.unposted_rows")), items);
}

// isTopOverlay - oyna eng ustkisimi: ustida boşqa oyna yoki qidiruv (Ctrl+K) oçiq bölsa, klaviş ostkisiga tegişli emas.
const isTopOverlay = (overlay) => [...document.querySelectorAll(".overlay, .search-overlay")].pop() === overlay;

// Tab (O192) - fokus eng ustki oyna içida aylanadi: aks holda u orqadagi sahifaga ötib, körinmaydigan tugma bosilişi mumkin edi.
document.addEventListener("keydown", (e) => {
  if (e.key !== "Tab" || e.defaultPrevented || e.ctrlKey || e.altKey || e.metaKey) return;
  const top = [...document.querySelectorAll(".overlay")].pop();
  if (!top || !isTopOverlay(top)) return;
  const els = [...top.querySelectorAll("button, a[href], input, select, textarea, summary, iframe, [tabindex]")].filter((x) => !x.disabled && x.tabIndex >= 0 && x.offsetParent);
  if (!els.length) return;
  const edge = e.shiftKey ? els[0] : els[els.length - 1];
  if (document.activeElement !== edge && top.contains(document.activeElement)) return;
  e.preventDefault();
  (e.shiftKey ? els[els.length - 1] : els[0]).focus();
});

// historyButton (2026-12-01; 1C "История изменений"): obyekt tarixi oynasi — kim, qachon, nima qildi.
function historyButton(kind, name, id) {
  return h("button", {
    type: "button", class: "btn",
    onclick: async () => {
      const at = location.hash; // javob keçiksa, oyna boşqa sahifada oçilmaydi
      let evs = [];
      try { evs = await api("GET", `/api/v1/history/${kind}/${enc(name)}/${enc(id)}`); } catch (err) { toast(err, "err"); return; }
      // To'liq versiyalar (2026-12-07): `history: true` obyektlarda - har versiyada oldingisidan farqi.
      let versEl = null;
      const objMeta = (() => { try { return metaOf(kind === "catalog" ? "catalogs" : "documents", name); } catch { return null; } })();
      if (objMeta && objMeta.history) {
        try {
          const res = await api("GET", `/api/v1/history/${kind}/${enc(name)}/${enc(id)}/versions`);
          versEl = await versionsBlock(kind, objMeta, res.versions || []);
        } catch (err) { toast(err, "err"); }
      }
      // O'tkazishdan chiqarish izi (B60): o'chirilgan harakatlar nusxasi - faqat admin.
      let ulog = [];
      if (kind === "document" && (!state.meta.me || state.meta.me.admin !== false)) {
        try { ulog = await api("GET", `/api/v1/documents/${enc(name)}/${enc(id)}/unpost-log`); } catch { ulog = []; }
      }
      let ulogEl = null;
      if (ulog.length) {
        try { ulogEl = await unpostedBlock(ulog); } catch (err) { toast(err, "err"); }
      }
      if (location.hash !== at) return;
      const close = () => { overlay.remove(); document.removeEventListener("keydown", onKey); window.removeEventListener("hashchange", close); };
      const onKey = (e) => { if (e.key === "Escape" && isTopOverlay(overlay)) close(); };
      const body = evs.length
        ? h("table", { class: "grid" },
          h("thead", null, h("tr", null, h("th", null, t("history.at")), h("th", null, t("history.user")), h("th", null, t("history.action")))),
          h("tbody", null, evs.map((e) => h("tr", null,
            h("td", null, localTime(e.at)),
            h("td", null, e.user || "—"),
            h("td", null, t("history." + e.action) + (e.detail ? ` · ${e.action === "post" ? wall(e.detail) : e.detail}` : ""))))))
        : h("p", { class: "muted" }, t("history.empty"));
      const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
        h("div", { class: "card choose-list" },
          h("div", { class: "card-head" }, h("h2", null, t("history.title")), h("button", { type: "button", class: "icon-btn", onclick: close }, "✕")),
          h("div", { class: "table-wrap" }, versEl, versEl ? h("h3", null, t("history.actions")) : null, body, ulogEl)));
      document.addEventListener("keydown", onKey);
      window.addEventListener("hashchange", close);
      document.body.append(overlay);
    },
  }, t("history.title"));
}

// catalogImportButton — ma'lumotnomaga Excel/CSV'dan import (2026-12-01): avval tekshirish (dry_run), keyin
// yozish; "takrorlanmasin" maydoni berilsa shu qiymatli mavjud elementlar o'tkazib yuboriladi.
function catalogImportButton(cat) {
  const fields = cat.fields.filter((f) => f.ref_kind !== "chart_of_characteristics");
  return h("button", {
    type: "button", class: "btn",
    onclick: () => {
      const keySel = h("select", null, h("option", { value: "" }, "—"),
        fields.filter((f) => f.type === "string").map((f) => h("option", { value: f.name }, lbl(f))));
      importDialog(fields, {
        title: t("import.catalog_title", { name: lbl(cat) }), submitLabel: t("import.run"), dryRunLabel: t("import.check"),
        extra: formGrid([[t("import.key"), keySel]]),
        onSubmit: async (rows, dry, src) => {
          try {
            const res = await postRows(`/api/v1/catalogs/${enc(cat.name)}/import`, { rows, key: keySel.value, dry_run: dry }, src);
            if (!res) return null;
            if (dry) return h("div", { class: "alert info" }, t("import.check_ok", { n: res.created, skipped: res.skipped }));
            state.refs.delete(cat.name);
            toast(t("import.done", { n: res.created, skipped: res.skipped }));
            render();
            return true;
          } catch (err) {
            return importErrors(err, fields, rows);
          }
        },
      });
    },
  }, t("import.from_excel"));
}

// onecSyncButton - 1C bilan sinxronlash (2026-12-07, onec: e'loni): avval tekshirish (dry_run, hech narsa
// yozilmaydi), keyin sinxronlash. Natija - har ma'lumotnoma bo'yicha sonlar va o'tkazib yuborilganlar sababi.
function onecSyncButton(cat) {
  if (!cat.onec || !onecReady(cat.onec.source)) return null;
  return h("button", {
    type: "button", class: "btn",
    onclick: () => {
      const close = () => { overlay.remove(); document.removeEventListener("keydown", onKey); };
      const onKey = (e) => { if (e.key === "Escape") close(); };
      const slot = h("div");
      const out = h("div");
      const names = (cat.onec.with || [cat.name]).map((n) => { const c = state.meta.catalogs.find((x) => x.name === n); return c ? lbl(c) : n; });
      const notes = (list, more) => list && list.length ? h("ul", { class: "small onec-notes" },
        list.map((x) => h("li", null, (x.title || x.key) + ": " + x.reason)),
        more > list.length ? h("li", { class: "muted" }, t("onec.sync_more", { n: more - list.length })) : null) : null;
      const show = (res) => {
        out.replaceChildren(
          h("div", { class: "alert " + (res.dry_run ? "info" : "ok") }, res.dry_run ? t("onec.sync_checked") : t("onec.sync_done")),
          h("div", { class: "table-wrap" }, h("table", { class: "grid" },
            h("thead", null, h("tr", null, [t("onec.sync_catalog"), t("onec.sync_read"), t("onec.sync_created"), t("onec.sync_updated"), t("onec.sync_unchanged"), t("onec.sync_marked"), t("onec.sync_skipped")].map((c) => h("th", null, c)))),
            h("tbody", null, res.catalogs.map((r) => {
              const c = state.meta.catalogs.find((x) => x.name === r.catalog);
              return h("tr", null, [c ? lbl(c) : r.catalog, r.read, r.created, r.updated, r.unchanged, r.marked, r.skipped_count].map((v) => h("td", null, String(v))));
            })))),
          h("div", null, res.catalogs.map((r) => (r.skipped_count || r.warnings_count) ? h("div", { class: "onec-sync-notes" },
            h("h3", null, (state.meta.catalogs.find((x) => x.name === r.catalog) ? lbl(state.meta.catalogs.find((x) => x.name === r.catalog)) : r.catalog)),
            r.skipped_count ? [h("p", { class: "small" }, t("onec.sync_skipped_list", { n: r.skipped_count })), notes(r.skipped, r.skipped_count)] : null,
            r.warnings_count ? [h("p", { class: "small" }, t("onec.sync_warnings", { n: r.warnings_count })), notes(r.warnings, r.warnings_count)] : null) : null)));
      };
      const run = (dry) => {
        act(slot, [...overlay.querySelectorAll(".form-actions button")], async () => {
          const res = await api("POST", `/api/v1/catalogs/${enc(cat.name)}/onec-sync`, { dry_run: dry });
          show(res);
          if (!dry) { (cat.onec.with || [cat.name]).forEach((n) => state.refs.delete(n)); render(); }
        });
      };
      const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
        h("div", { class: "card choose-list onec-sync-dialog" },
          h("div", { class: "card-head" }, h("h2", null, t("onec.sync_title", { name: lbl(cat) })), h("button", { type: "button", class: "icon-btn", onclick: close }, "✕")),
          h("p", { class: "muted small" }, t("onec.sync_hint", { object: cat.onec.object, list: names.join(", ") })),
          h("div", { class: "form-actions" },
            h("button", { type: "button", class: "btn", onclick: () => run(true) }, t("onec.sync_check")),
            h("button", { type: "button", class: "btn primary", onclick: () => run(false) }, t("onec.sync_run"))),
          slot, out));
      document.addEventListener("keydown", onKey);
      document.body.append(overlay);
    },
  }, t("onec.sync_button"));
}

// 1C'dan to'ldirish (2026-12-07, based_on: onec): hujjatlar ro'yxatida "Из 1С" tugmasi -> 1C hujjatlarini
// tanlash oynasi -> qoralama (hech narsa saqlanmaydi) -> forma. Topilmagan elementlar formada (onecFillPanel).
function onecFillButtons(doc) {
  const srcs = (doc.onec_based_on || []).filter((s) => onecReady(s.onec));
  if (!doc.can_write || !srcs.length) return null;
  return srcs.map((src) => h("button", { type: "button", class: "btn", title: onecObjectLabel(src.object), onclick: () => onecChooseDialog(doc, src) },
    srcs.length > 1 ? t("onec.fill_button", { object: onecObjectLabel(src.object) }) : t("onec.fill_short")));
}

// 1C hujjatlarini ommaviy sinxronlash (2026-12-07, 5-bosqich): ro'yxatda "Синхронизировать с 1С" -> davr va
// manba -> "Проверить" (hech narsa yozilmaydi; 1C da yo'q maydonlar uchun standart qiymatlar so'raladi) ->
// "Синхронизировать" (yangi hujjatlar yaratiladi, ixtiyoriy - o'tkaziladi). Faqat `key` e'lon qilingan manbalar.
function onecDocSyncButton(doc) {
  const srcs = (doc.onec_based_on || []).filter((s) => s.key && onecReady(s.onec));
  if (!doc.can_write || !srcs.length) return null;
  return h("button", { type: "button", class: "btn", onclick: () => onecDocSyncDialog(doc, srcs) }, t("onec.sync_button"));
}

function onecDocSyncDialog(doc, srcs) {
  let changed = false;
  const close = () => { overlay.remove(); document.removeEventListener("keydown", onKey); if (changed) render(); };
  const onKey = (e) => { if (e.key === "Escape") close(); };
  const slot = h("div");
  const out = h("div");
  const defsBox = h("div");
  const p2 = (n) => String(n).padStart(2, "0");
  const iso = (d) => `${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())}`;
  const today = new Date();
  const from = h("input", { type: "date", value: iso(new Date(today.getFullYear(), today.getMonth(), 1)) });
  const to = h("input", { type: "date", value: iso(today) });
  const src = h("select", null, srcs.map((s, i) => h("option", { value: String(i) }, onecObjectLabel(s.object))));
  const post = h("input", { type: "checkbox" });
  const runBtn = h("button", { type: "button", class: "btn primary", disabled: true }, t("onec.sync_run"));
  const checkBtn = h("button", { type: "button", class: "btn" }, t("onec.sync_check"));
  let defInputs = []; // [[f, inp]]
  const fieldOf = (n) => doc.header.find((f) => f.name === n);
  const defaults = () => {
    const d = {};
    needWhole(defInputs.map(([, i]) => i));
    for (const [f, inp] of defInputs) {
      const v = rawValueOf(f, inp);
      if (v === "" || v == null) continue;
      d[f.name] = f.type === "int" ? Number(v) : v;
    }
    return d;
  };
  const body = (dry) => {
    const s = srcs[Number(src.value)];
    return { onec: s.onec, object: s.object, from: dateVal(from, t("doc.filter_from")), to: dateVal(to, t("doc.filter_to")), defaults: defaults(), dry_run: dry, post: post.checked };
  };
  const errTable = (res) => (res.errors || []).length ? h("div", null,
    h("p", { class: "small" }, t("onec.dsync_errors_list", { n: res.errors_count })),
    h("div", { class: "table-wrap" }, h("table", { class: "grid" },
      h("thead", null, h("tr", null, [t("onec.col_number"), t("onec.col_date"), t("onec.dsync_col_error")].map((c) => h("th", null, c)))),
      h("tbody", null, res.errors.map((e) => h("tr", null, h("td", null, e.number), h("td", null, wall(e.date)), h("td", { class: "small" }, e.error)))))),
    res.errors_count > res.errors.length ? h("p", { class: "muted small" }, t("onec.sync_more", { n: res.errors_count - res.errors.length })) : null) : null;
  const catLbl = (c) => { const m = state.meta.catalogs.find((x) => x.name === c); return m ? lbl(m) : c; };
  // Skript bo'sh qoldirgan majburiy maydonlar - standart qiymat kiritish (oldingi kiritilgani saqlanadi).
  const showDefaults = (res) => {
    const half = new Map(defInputs.filter(([, i]) => halfIn(i.el)).map((x) => [x[0].name, x])); // javob kelguniça yozila boşlagan sana qoladi
    defInputs = defInputs.filter((x) => !half.has(x[0].name));
    const keep = defaults();
    const names = Object.keys(res.missing_fields || {}).filter(fieldOf);
    for (const n of [...Object.keys(keep), ...half.keys()]) if (!names.includes(n)) names.push(n);
    defInputs = names.map((n) => { const f = fieldOf(n); return half.get(n) || [f, input(f, keep[n] ?? (res.constant_defaults || {})[n] ?? "", { label: lbl(f) })]; });
    defsBox.replaceChildren(...[defInputs.length ? h("div", { class: "onec-dsync-defaults" },
      h("p", { class: "small" }, t("onec.dsync_defaults")),
      h("div", { class: "form-grid" }, defInputs.flatMap(([f, inp]) => [h("label", null, lbl(f)), inp.el]))) : null].filter(Boolean));
  };
  const show = (res) => {
    const els = Object.entries(res.create_elements || {});
    if (res.dry_run) {
      out.replaceChildren(...[
        h("div", { class: "alert info" }, t("onec.sync_checked")),
        h("ul", { class: "onec-dsync-stats" },
          h("li", null, t("onec.dsync_read", { n: res.read })), h("li", null, t("onec.dsync_existing", { n: res.existing })),
          h("li", null, t("onec.dsync_new", { n: res.new })), h("li", null, h("b", null, t("onec.dsync_ready", { n: res.ready }))),
          res.errors_count ? h("li", { class: "onec-dsync-err" }, t("onec.dsync_errors", { n: res.errors_count })) : null),
        els.length ? h("p", { class: "small" }, t("onec.dsync_elements"), " ", els.map(([c, n]) => `${catLbl(c)}: ${n}`).join(", ")) : null,
        res.elements_error ? h("div", { class: "alert warn small" }, res.elements_error) : null,
        res.remaining ? h("p", { class: "muted small" }, t("onec.dsync_limit", { n: res.new - res.remaining })) : null,
        errTable(res)].filter(Boolean));
      showDefaults(res);
      canRun = res.ready > 0;
      return;
    }
    out.replaceChildren(...[
      h("div", { class: "alert " + (res.errors_count ? "warn" : "ok") }, t("onec.sync_done"), " ", t("onec.dsync_created", { n: res.created, posted: res.posted })),
      res.remaining ? h("div", { class: "alert info" }, t("onec.dsync_remaining", { n: res.remaining })) : null,
      (res.documents || []).length ? h("div", { class: "table-wrap" }, h("table", { class: "grid" },
        h("thead", null, h("tr", null, [t("onec.col_number"), t("onec.col_date"), ""].map((c) => h("th", null, c)))),
        h("tbody", null, res.documents.map((d) => h("tr", null,
          h("td", null, h("a", { href: `#/document/${enc(doc.name)}/${enc(d.id)}`, onclick: close }, d.onec_number || shortId(d.id))),
          h("td", null, wall(d.date)),
          h("td", { class: "small" }, d.posted ? statusBadge(true, false) : d.post_error ? h("span", { class: "badge warn", title: d.post_error }, t("onec.dsync_not_posted") + ": " + d.post_error) : "")))))) : null,
      errTable(res)].filter(Boolean));
  };
  // "Синхронизировать" faqat oxirgi tekshiruvda tayyor hujjat bo'lsa (davr yoki manba o'zgarsa - qayta tekshirish).
  let canRun = false;
  const reset = () => { canRun = false; runBtn.disabled = true; out.replaceChildren(); };
  for (const el of [from, to, src]) el.addEventListener("change", reset);
  checkBtn.addEventListener("click", async () => {
    await act(slot, [checkBtn, runBtn], async () => {
      canRun = false;
      show(await api("POST", `/api/v1/documents/${enc(doc.name)}/onec-sync`, body(true)));
    });
    runBtn.disabled = !canRun;
  });
  runBtn.addEventListener("click", async () => {
    await act(slot, [checkBtn, runBtn], async () => {
      const res = await api("POST", `/api/v1/documents/${enc(doc.name)}/onec-sync`, body(false));
      if (res.created) { changed = true; state.refs.clear(); }
      canRun = false;
      show(res);
    });
    runBtn.disabled = !canRun;
  });
  const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
    h("div", { class: "card choose-list onec-sync-dialog" },
      h("div", { class: "card-head" }, h("h2", null, t("onec.dsync_title", { doc: lbl(doc) })), h("button", { type: "button", class: "icon-btn", onclick: close }, "✕")),
      h("p", { class: "muted small" }, t("onec.dsync_hint", { doc: lbl(doc) })),
      h("div", { class: "onec-fill-filter" }, srcs.length > 1 ? src : h("b", null, onecObjectLabel(srcs[0].object)), from, h("span", null, "—"), to),
      defsBox,
      doc.can_post !== false ? h("label", { class: "inline onec-dsync-post" }, post, " " + t("onec.dsync_post")) : null,
      h("div", { class: "form-actions" }, checkBtn, runBtn),
      slot, out));
  document.addEventListener("keydown", onKey);
  document.body.append(overlay);
}

// onecReady (O196) - ulaniş manzili kiritilgan; aks holda 1C tugmalari körsatilmaydi.
const onecReady = (name) => (state.meta.onec_sources || []).some((s) => s.configured && s.name.toLowerCase() === String(name).toLowerCase());

// onecObjectLabel - "Document_РеализацияТоваровУслуг" -> "Реализация товаров услуг" (1C nomi so'zlarga bo'linadi).
function onecObjectLabel(obj) {
  const n = String(obj).replace(/^Document_/, "").replace(/([а-яёa-z])([А-ЯЁA-Z])/g, "$1 $2");
  return n.charAt(0) + n.slice(1).toLowerCase();
}

function onecColLabel(c) {
  const k = "onec.col_" + c;
  const v = t(k);
  return v === k ? c : v;
}

function onecChooseDialog(doc, src) {
  const close = () => { overlay.remove(); document.removeEventListener("keydown", onKey); };
  const onKey = (e) => { if (e.key === "Escape") close(); };
  const slot = h("div");
  const out = h("div", { class: "table-wrap" });
  const today = new Date();
  const p2 = (n) => String(n).padStart(2, "0");
  const iso = (d) => `${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())}`;
  const from = h("input", { type: "date", value: iso(new Date(today.getFullYear(), today.getMonth() - 3, 1)) });
  const to = h("input", { type: "date", value: iso(today) });
  const q = h("input", { type: "search", placeholder: t("onec.fill_number") });
  let skip = 0;
  const pick = (row) => act(slot, [], async () => {
    const res = await api("POST", `/api/v1/documents/${enc(doc.name)}/based-on`, { onec: src.onec, object: src.object, key: row.key });
    state.prefill = { doc: doc.name, header: res.header, sections: res.sections, onec: { ...res, object: src.object } };
    close();
    go(`document/${doc.name}/new`, true);
  });
  const load = (at) => act(slot, [], async () => {
    const qs = new URLSearchParams({ onec: src.onec, object: src.object, from: dateVal(from, t("doc.filter_from")), to: dateVal(to, t("doc.filter_to")), q: q.value.trim(), skip: String(at) });
    const res = await api("GET", `/api/v1/documents/${enc(doc.name)}/onec-choices?${qs}`);
    skip = at;
    const cols = res.columns.filter((c) => c !== "number" && c !== "date");
    const val = (v) => (v == null ? "" : /^-?\d+(\.\d+)?$/.test(String(v)) ? fmtDec(v) : /^\d{4}-\d{2}-\d{2}T/.test(String(v)) ? wall(v) : String(v));
    out.replaceChildren(h("table", { class: "grid" },
      h("thead", null, h("tr", null, [t("onec.col_number"), t("onec.col_date"), ...cols.map(onecColLabel), ""].map((c) => h("th", null, c)))),
      h("tbody", null, res.rows.length ? res.rows.map((r) => h("tr", { class: "clickable", onclick: () => pick(r) },
        h("td", null, r.number), h("td", null, wall(r.date)), ...cols.map((c) => h("td", { class: /^-?\d+(\.\d+)?$/.test(String(r.values[c] ?? "")) ? "num" : null }, val(r.values[c]))),
        h("td", null, r.imported ? h("span", { class: "badge warn", title: t("onec.fill_imported_tip") }, t("onec.fill_imported")) : null)))
        : h("tr", null, h("td", { colspan: String(cols.length + 3), class: "muted" }, t("onec.fill_empty"))))),
      h("div", { class: "form-actions" },
        skip > 0 ? h("button", { type: "button", class: "btn", onclick: () => load(Math.max(0, skip - 50)) }, "←") : null,
        res.more ? h("button", { type: "button", class: "btn", onclick: () => load(skip + 50) }, "→") : null));
  });
  const find = () => load(0);
  q.addEventListener("keydown", (e) => { if (e.key === "Enter") find(); });
  const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
    h("div", { class: "card choose-list onec-sync-dialog" },
      h("div", { class: "card-head" }, h("h2", null, t("onec.fill_title", { object: onecObjectLabel(src.object) })), h("button", { type: "button", class: "icon-btn", onclick: close }, "✕")),
      h("p", { class: "muted small" }, t("onec.fill_hint", { doc: lbl(doc) })),
      h("div", { class: "onec-fill-filter" }, from, h("span", null, "—"), to, q, h("button", { type: "button", class: "btn", onclick: find }, t("onec.fill_find"))),
      slot, out));
  document.addEventListener("keydown", onKey);
  document.body.append(overlay);
  find();
}

// onecFillPanel - 1C'dan to'ldirilgan qoralama: manba, avval olinganlar, topilmagan elementlar (missing) va
// yaratiladiganlar (pending). ask - har biri uchun tanlov (yaratish / mavjudini tanlash / qatorlarni olib tashlash);
// tanlov qoralamani joriy qiymatlar bilan qayta chizadi. capture() - formadagi joriy qiymatlar {header, sections}.
function onecFillPanel(name, info, capture) {
  const catLbl = (c) => { const m = state.meta.catalogs.find((x) => x.name === c); return m ? lbl(m) : c; };
  const redraw = (fn, undo) => {
    let cur;
    try { cur = capture(); } catch (err) { undo(); showFormError(h("div"), err); return; }
    fn(cur);
    state.prefill = { doc: name, header: cur.header, sections: cur.sections, onec: info };
    render();
  };
  const replaceId = (cur, from, to) => {
    for (const [k, v] of Object.entries(cur.header)) if (v === from) cur.header[k] = to;
    for (const rows of Object.values(cur.sections)) for (const r of rows) for (const [k, v] of Object.entries(r)) if (v === from) r[k] = to;
  };
  const items = (info.pending || []).map((p) => {
    let ctl = null;
    if (info.missing_policy === "ask") {
      const sel = h("select", null,
        h("option", { value: "", selected: !p.decision }, t("onec.fill_choose")),
        h("option", { value: "create", selected: p.decision === "create" }, t("onec.fill_create")),
        h("option", { value: "pick" }, t("onec.fill_pick")),
        h("option", { value: "drop" }, t("onec.fill_drop")));
      const pickHolder = h("span");
      const undo = () => { sel.value = p.decision || ""; pickHolder.replaceChildren(); };
      sel.addEventListener("change", () => {
        if (sel.value === "create" || sel.value === "") { p.decision = sel.value || undefined; pickHolder.replaceChildren(); return; }
        if (sel.value === "drop") {
          redraw((cur) => {
            for (const k of Object.keys(cur.header)) if (cur.header[k] === p.id) cur.header[k] = "";
            for (const s of Object.keys(cur.sections)) cur.sections[s] = cur.sections[s].filter((r) => !Object.values(r).includes(p.id));
            info.pending = info.pending.filter((x) => x !== p);
          }, undo);
          return;
        }
        const rc = refCombo({ name: "pick", type: "ref", ref_kind: "catalog", ref_name: p.catalog }, "", { noCreate: true }, false, (v) => v);
        rc.input.addEventListener("change", () => {
          const v = rc.input.value;
          if (!v) return;
          redraw((cur) => { replaceId(cur, p.id, v); info.pending = info.pending.filter((x) => x !== p); }, undo);
        });
        pickHolder.replaceChildren(rc.el);
      });
      ctl = h("span", { class: "onec-fill-ctl" }, sel, pickHolder);
    } else {
      ctl = h("span", { class: "badge ok" }, t("onec.fill_will_create"));
    }
    return h("li", null, h("b", null, catLbl(p.catalog)), ": ", p.title || p.guid, " ", ctl);
  });
  return h("div", { class: "card onec-fill-panel" },
    h("div", { class: "alert info" }, t("onec.fill_from", { object: onecObjectLabel(info.object), number: (info.based_on && info.based_on.number) || "" })),
    (info.duplicates || []).length ? h("div", { class: "alert warn" }, t("onec.fill_duplicate"), " ",
      info.duplicates.map((d) => h("a", { href: `#/document/${enc(name)}/${enc(d.id)}` }, d.number || shortId(d.id)))) : null,
    (info.missing || []).length ? h("div", { class: "alert warn" }, t("onec.fill_missing"),
      h("ul", { class: "small" }, info.missing.map((m) => h("li", null, catLbl(m.catalog) + " " + m.guid + ": " + m.reason)))) : null,
    items.length ? h("div", null, h("p", null, info.missing_policy === "ask" ? t("onec.fill_pending_ask") : t("onec.fill_pending_auto")), h("ul", { class: "onec-fill-list" }, items)) : null);
}

// onecCreateList - saqlashda yaratiladigan elementlar (formada hali ishlatilayotgani); ask - tanlovsiz qolgani xato.
function onecCreateList(info, body) {
  if (!info || !(info.pending || []).length) return undefined;
  const used = new Set();
  for (const v of Object.values(body.header)) used.add(v);
  for (const rows of Object.values(body.sections)) for (const r of rows) for (const v of Object.values(r)) used.add(v);
  const live = info.pending.filter((p) => used.has(p.id));
  if (info.missing_policy === "ask" && live.some((p) => p.decision !== "create")) throw new Error(t("onec.fill_need_choice"));
  return live.map((p) => ({ catalog: p.catalog, guid: p.guid, id: p.id }));
}

// Ichki topshiriq (Task, 2026-10-02): ro'yxat (bajarilgan belgisi bilan) va forma ("Bajarildi" tugmasi).
async function taskList(name) {
  const task = metaOf("tasks", name);
  const pkey = `task/${name}`;
  const fx = routeFilter();
  const all = await api("GET", `/api/v1/tasks/${enc(name)}${pagedQuery(pkey, false, { deleted: true, extra: fx })}`);
  const refs = await preloadRefs(task.fields, pageRows(all));
  if (!all.length && pageOf(pkey) > 0) { state.pages.delete(pkey); return taskList(name); }
  const rows = pageRows(all);
  const cols = [{ label: t("task.col_done"), value: (r) => (r.completed ? h("span", { class: "badge ok" }, t("task.col_done")) : "") }, ...task.fields.map((f) => fieldCol(f, refs))];
  if (state.showDeleted) cols.push({ label: "", value: (r) => (r.deleted ? statusBadge(false, true) : "") });
  return h("div", null,
    listHead(lbl(task), t("task.kicker"), {
      left: [h("a", { class: "btn primary", href: `#/task/${enc(name)}/new` }, t("common.new"))],
      more: [deletedToggle(), trashLink(state.showDeleted)],
    }),
    await fixedFilterBar(task.fields, fx),
    h("section", { class: "card flush" },
      table(cols, rows, { onClick: (r) => go(`task/${name}/${r.id}`), empty: t("task.empty") })),
    pagerEl(pkey, all));
}

async function taskForm(name, id) {
  const task = metaOf("tasks", name);
  const rec = id ? await api("GET", `/api/v1/tasks/${enc(name)}/${enc(id)}`) : {};
  const inputs = task.fields.map((f) => [f, input(f, rec[f.name])]);
  const slot = h("div"), done = formDone(slot, id);
  slot.locate = locateIn("tasks", name, inputs);
  const save = h("button", { class: "btn primary", type: "submit" }, t("common.save"));
  const doneBtn = id ? h("button", { class: "btn", type: "button" }, rec.completed ? t("task.reopen") : t("task.complete")) : null;
  if (doneBtn) {
    doneBtn.addEventListener("click", () => act(slot, [doneBtn], async () => {
      await api("POST", `/api/v1/tasks/${enc(name)}/${enc(id)}/complete`, { completed: !rec.completed });
      toast(t("common.saved"));
      done(render);
    }));
  }
  const markBtn = id ? deletionMarkButton(`/api/v1/tasks/${enc(name)}/${enc(id)}`, !!rec.deleted, slot, t("catalog.confirm_mark"), () => done(render)) : null;
  const form = h("form", { class: "card" },
    slot,
    rec.completed ? h("div", { class: "alert info" }, t("task.done_notice")) : null,
    formGroupsInline(task.fields, null, (f) => (inputs.find(([x]) => x.name === f.name) || [])[1]),
    h("div", { class: "form-actions" }, save, doneBtn, h("a", { class: "btn", href: `#/task/${enc(name)}` }, t("common.cancel")),
      markBtn ? h("span", { class: "spacer" }) : null, markBtn));
  markRequired(inputs);
  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    act(slot, [save], () => writing(inputs.map(([, i]) => i.el), async () => {
      const missing = [], body = collect(inputs, missing);
      needFilled(missing);
      if (id) {
        body.version = rec.version;
        await api("PUT", `/api/v1/tasks/${enc(name)}/${enc(id)}`, body);
      } else {
        await api("POST", `/api/v1/tasks/${enc(name)}`, body);
      }
      toast(t("common.saved"));
      done(() => go(`task/${name}`));
    }));
  });
  return h("div", null, pageHead(id ? t("task.edit") : t("task.new", { name: lbl(task) }), t("task.page_kicker", { name: lbl(task) }), id ? attachmentsButton("tasks", name, id) : null), form);
}

// Ishlov (Processor, 2026-10-02): parametrlar formasi + "Bajarish"; natija — log va yaratilgan elementlar soni.
// fileParam — tanlangan fayl -> {name, data: base64} (ishlov parametri, server 8 MB gacha qabul qiladi).
async function fileParam(file) {
  if (file.size > 8 * 1024 * 1024) throw new Error(t("processor.file_too_big", { name: file.name }));
  const bytes = new Uint8Array(await file.arrayBuffer());
  let bin = "";
  for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
  return { name: file.name, data: btoa(bin) };
}

// processorParamValues — forma qiymatlari; fayl parametrlari o'qilib base64 qilinadi.
async function processorParamValues(inputs) {
  const out = {};
  for (const [f, i] of inputs) {
    const v = i.get();
    out[f.name] = f.format === "file" ? await fileParam(v) : v;
  }
  return out;
}

// pastShortNote - işlov ötkazgan hujjat yonidagi ogohlantiriş (matni nomlar yuklangaç çiqadi).
function pastShortNote(res) {
  if (!(res.warnings || []).length) return null;
  const el = h("div", { class: "past-short" });
  pastShortLines(res, true).then((lines) => { el.textContent = (lines || []).join("\n"); });
  return el;
}

async function processorView(name) {
  const pr = metaOf("processors", name);
  const inputs = pr.fields.map((f) => [f, input(f, undefined)]);
  const slot = h("div");
  slot.locate = locateIn("processors", name, inputs);
  const out = h("div");
  const run = h("button", { class: "btn primary", type: "submit" }, t(pr.result ? "processor.read" : "processor.run"));
  const form = h("form", { class: "card" }, slot, formGrid(inputs.map(([f, i]) => [lbl(f), i.el])), h("div", { class: "form-actions" }, run));
  const showResult = (res) => {
    state.refs.clear();
    // 2026-12-07: ishlov hujjat ham yaratadi (documents.X.add) - hujjatlar havola va o'tkazish holati bilan.
    const docs = (res.items || []).filter((it) => it.document);
    out.replaceChildren(h("section", { class: "card" },
      h("h3", null, t("processor.result")),
      h("p", null, t("processor.created", { n: res.created - docs.length })),
      docs.length ? h("p", null, t("processor.documents", { n: docs.length, posted: res.posted || 0 })) : null,
      docs.length ? h("div", { class: "table-wrap" }, h("table", { class: "grid" },
        h("tbody", null, docs.map((d) => h("tr", null,
          h("td", null, h("a", { href: `#/document/${enc(d.document)}/${enc(d.id)}` }, metaLbl("documents", d.document) + " " + shortId(d.id))),
          h("td", { class: "small" }, d.posted ? [statusBadge(true, false), pastShortNote(d)]
            : d.post_error ? h("span", { class: "badge warn", title: d.post_error }, t("onec.dsync_not_posted") + ": " + d.post_error) : "")))))) : null,
      (res.log || []).length ? h("pre", { class: "code" }, res.log.join("\n")) : null,
      // open_list / open_report / open_form (2026-12-18): bitta sahifa - darhol oçiladi, bir neçtasi - havolalar.
      (res.open || []).length > 1 ? h("div", { class: "form-actions" }, h("span", { class: "muted" }, t("processor.open_links")),
        res.open.map((href) => h("a", { class: "btn", href }, linkLabel(href)))) : null));
    toast(res.not_posted ? t("processor.not_posted", { n: res.not_posted }) : t("processor.done"));
    if ((res.open || []).length === 1) location.hash = res.open[0];
  };
  // 2026-12-07: fon ishlovi - holat har soniyada so'raladi, "Bekor qilish" ishlayotgan ishni to'xtatadi.
  let watching = null;
  const watch = async (id) => {
    watching = id;
    const prog = h("div", { class: "onec-all-progress" });
    const cancel = h("button", { type: "button", class: "btn" }, t("processor.cancel"));
    cancel.addEventListener("click", () => act(slot, [cancel], async () => { await api("POST", `/api/v1/background/${enc(id)}/cancel`, {}); }));
    out.replaceChildren(h("section", { class: "card" }, h("h3", null, t("processor.bg_running")), prog, h("div", { class: "form-actions" }, cancel)));
    for (;;) {
      if (watching !== id || !document.body.contains(prog)) return;
      let job;
      try { job = await api("GET", `/api/v1/background/${enc(id)}`); } catch (err) { setError(slot, err); return; }
      const frac = job.total ? Math.min(1, job.done / job.total) : 0;
      prog.replaceChildren(
        h("div", { class: "onec-all-bar" + (job.total ? "" : " indeterminate") }, h("div", { style: `width:${job.total ? Math.round(frac * 100) : 100}%` })),
        h("p", { class: "small muted" }, [job.total ? t("processor.bg_progress", { done: job.done, total: job.total }) : (job.done ? String(job.done) : ""),
          job.stage === "write" ? t("processor.bg_writing") : job.message || ""].filter(Boolean).join(" · ")));
      cancel.disabled = job.stage === "write";
      if (job.state === "done") { run.disabled = false; showResult(job.result || {}); return; }
      if (job.state !== "running") {
        run.disabled = false;
        const why = job.state === "canceled" ? null : await apiError(job);
        out.replaceChildren(h("div", { class: "alert " + (why ? "err" : "warn") }, why ? [t("processor.bg_failed", { err: why.message }), errTech(why)] : t("processor.bg_canceled")));
        return;
      }
      await new Promise((res) => setTimeout(res, 1000));
    }
  };
  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    act(slot, [run], async () => {
      const params = await processorParamValues(inputs);
      if (pr.result) {
        // 2026-12-08: natija jadvali - avval o'qish, hech narsa yozilmaydi.
        const res = await api("POST", `/api/v1/processors/${enc(name)}/run`, { params, mode: "preview" });
        out.replaceChildren(await processorResultTable(pr, res, slot, async (selected) => {
          const done = await api("POST", `/api/v1/processors/${enc(name)}/run`, { params: await processorParamValues(inputs), selected });
          showResult(done);
        }));
        return;
      }
      const res = await api("POST", `/api/v1/processors/${enc(name)}/run`, { params });
      if (res.job) { toast(t("processor.bg_started"), "info"); run.disabled = true; watch(res.job); return; }
      showResult(res);
    });
  });
  if (pr.background) {
    // Sahifaga qaytilganda shu ishlovning ishlayotgan fon ishi ko'rsatiladi.
    api("GET", "/api/v1/background").then((list) => {
      const cur = (list || []).find((j) => j.kind === "processor" && j.object === name && j.state === "running");
      if (cur) { run.disabled = true; watch(cur.id); }
    }).catch(() => {});
  }
  return h("div", null, pageHead(lbl(pr), t("processor.kicker")), pr.background ? h("p", { class: "muted small" }, t("processor.bg_hint")) : null, form, out);
}

// processorResultTable — ishlov natija jadvali (2026-12-08, 1C "Загрузка банковской выписки" kabi): har qator
// belgi, holat, ustunlar va izoh bilan; "Отметить все" / "Снять все", "Только требующие внимания" filtri va
// "Выполнить" - belgilangan kalitlar bilan ishlov qayta bajariladi. Xato holatidagi qator belgilanmaydi.
async function processorResultTable(pr, res, slot, execute) {
  const rows = res.rows || [];
  const marks = new Map(rows.map((r) => [r.key, !!r.mark]));
  const flat = rows.map((r) => ({ ...r.fields }));
  const refs = await preloadRefs(pr.result, flat);
  let onlyAttention = false;
  const body = h("tbody");
  const counter = h("span", { class: "muted small" });
  const exec = h("button", { type: "button", class: "btn primary" }, t("processor.execute"));
  const count = () => {
    const n = rows.filter((r) => marks.get(r.key)).length;
    counter.textContent = t("processor.marked", { n, total: rows.length });
    exec.disabled = n === 0;
  };
  const stLabel = (st) => h("span", { class: "res-st res-st-" + st }, t("processor.st_" + st));
  const draw = () => {
    const shown = rows.filter((r) => !onlyAttention || r.status === "attention" || r.status === "error");
    body.replaceChildren(...shown.map((r, i) => {
      const cb = h("input", { type: "checkbox", checked: marks.get(r.key), disabled: r.status === "error" });
      cb.addEventListener("change", () => { marks.set(r.key, cb.checked); count(); });
      return h("tr", { class: "res-row res-" + r.status },
        h("td", null, cb), h("td", null, stLabel(r.status)),
        pr.result.map((f) => h("td", { class: isNum(f) ? "num" : null }, fmt(f, (r.fields || {})[f.name], refs))),
        h("td", { class: "small muted" }, r.note || ""));
    }));
    count();
  };
  const setAll = (v) => { for (const r of rows) if (r.status !== "error") marks.set(r.key, v); draw(); };
  const filter = h("input", { type: "checkbox" });
  filter.addEventListener("change", () => { onlyAttention = filter.checked; draw(); });
  exec.addEventListener("click", () => act(slot, [exec], async () => {
    const selected = rows.filter((r) => marks.get(r.key) && r.status !== "error").map((r) => r.key);
    if (!selected.length) throw new Error(t("processor.nothing_marked"));
    await execute(selected);
  }));
  draw();
  return h("div", null,
    (res.messages || []).length ? h("div", { class: "alert warn" }, res.messages.join("\n")) : null,
    h("section", { class: "card flush" },
      h("div", { class: "group-bar res-bar" },
        h("button", { type: "button", class: "btn", onclick: () => setAll(true) }, t("processor.mark_all")),
        h("button", { type: "button", class: "btn", onclick: () => setAll(false) }, t("processor.unmark_all")),
        h("label", null, filter, " ", t("processor.only_attention")),
        h("span", { class: "spacer" }), counter, exec),
      rows.length ? h("div", { class: "table-wrap" }, h("table", { class: "grid res-grid" },
        h("thead", null, h("tr", null, h("th", null, ""), h("th", null, t("processor.col_status")),
          pr.result.map((f) => h("th", { class: isNum(f) ? "num" : null }, lbl(f))), h("th", null, t("processor.col_note")))),
        body)) : h("p", { class: "muted empty" }, t("processor.no_rows"))),
    (res.log || []).length ? h("pre", { class: "code" }, res.log.join("\n")) : null);
}

// Hisob-kitob registri (2026-10-02): haqiqiy davrlar (siqib chiqarish hisobga olingan) va bazaviy yig'indi.
async function calcRegisterView(name) {
  const cr = metaOf("calc_registers", name);
  const chart = (state.meta.calc_charts || []).find((c) => c.name === cr.chart) || { types: [] };
  const typeLbl = (n) => { const x = chart.types.find((t) => t.name === n); return x ? lbl(x) : n; };
  const qs = new URLSearchParams();
  const range = state.calc.get(name) || {};
  if (range.from) qs.set("from", range.from);
  if (range.to) qs.set("to", range.to);
  const q = qs.toString() ? "?" + qs.toString() : "";
  const [rows, base, refs] = await Promise.all([
    api("GET", `/api/v1/calc-registers/${enc(name)}/effective${q}`),
    api("GET", `/api/v1/calc-registers/${enc(name)}/base${q}${q ? "&" : "?"}by=${(cr.displace_by.length ? cr.displace_by : cr.attributes.map((a) => a.name)).join(",")}`),
    preloadRefs(cr.attributes),
  ]);
  const from = h("input", { type: "date", value: range.from ? range.from.slice(0, 10) : "" });
  const to = h("input", { type: "date", value: range.to ? range.to.slice(0, 10) : "" });
  const apply = h("button", { class: "btn", type: "button" }, t("calc.apply"));
  apply.addEventListener("click", () => act(h("div"), [apply], async () => {
    const a = dateVal(from, t("calc.from")), b = dateVal(to, t("calc.to"));
    state.calc.set(name, { from: a ? `${a}T00:00:00Z` : "", to: b ? `${b}T23:59:59Z` : "" });
    render();
  }));
  // Перерасчет (faqat admin): prorate turlar uchun tuzatish yozuvlari.
  let recalcBtn = null;
  const recalcSlot = h("div");
  if (!state.meta.me || state.meta.me.admin !== false) {
    recalcBtn = h("button", { class: "btn", type: "button" }, t("calc.recalc"));
    recalcBtn.addEventListener("click", () => act(recalcSlot, [recalcBtn], async () => {
      const res = await api("POST", `/api/v1/calc-registers/${enc(name)}/recalculate`, {});
      toast(t("calc.recalc_done", { n: res.created, m: res.orphans_removed }) + (res.orphans_locked ? "; " + t("calc.recalc_locked", { n: res.orphans_locked }) : ""));
      render();
    }));
  }
  const day = (v) => wall(v).slice(0, 10);
  const cols = [
    { label: t("calc.type"), value: (r) => typeLbl(r.calculation_type) },
    ...cr.attributes.map((f) => fieldCol(f, refs)),
    { label: t("calc.period"), value: (r) => `${day(r.period_start)} — ${day(r.period_end)}` },
    { label: t("calc.actual"), value: (r) => (r.actual.length ? r.actual.map((a) => `${day(a.start)} — ${day(a.end)}`).join("; ") : h("span", { class: "muted" }, t("calc.displaced"))) },
    ...cr.resources.map((f) => fieldCol(f, refs)),
  ];
  const by = cr.displace_by.length ? cr.displace_by : cr.attributes.map((a) => a.name);
  const baseCols = [
    ...by.map((n) => { const f = cr.attributes.find((a) => a.name === n); return { label: lbl(f), value: (g) => fmt(f, g.key[n], refs) }; }),
    ...cr.resources.map((f) => ({ label: lbl(f), value: (g) => fmt({ ...f, type: "decimal" }, g.resources[f.name]), cls: "num" })),
    { label: t("calc.count"), value: (g) => String(g.count) },
  ];
  return h("div", null,
    pageHead(lbl(cr), t("calc.kicker"), recalcBtn), recalcSlot,
    h("section", { class: "card" }, h("div", { class: "form-actions" }, h("label", null, t("calc.from")), from, h("label", null, t("calc.to")), to, apply)),
    h("h3", null, t("calc.records")),
    h("section", { class: "card flush" }, table(cols, rows, { empty: t("calc.empty") })),
    h("h3", null, t("calc.base")),
    h("section", { class: "card flush" }, table(baseCols, base, { empty: t("calc.empty") })));
}

// Multi-COA tarjimasi (2026-10-02): manba reja provodkalari nishon rejaga (agregat, hisobot ko'rinishi).
async function mappingView(name) {
  const mp = metaOf("chart_mappings", name);
  const ledgers = (state.meta.ledgers || []).filter((l) => l.chart === mp.source_chart);
  const cfg = state.calc.get("map:" + name) || { ledger: ledgers[0] ? ledgers[0].name : "", from: "", to: "" };
  let result = null;
  if (cfg.ledger) {
    const qs = new URLSearchParams({ ledger: cfg.ledger, aggregate: "true" });
    if (cfg.from) qs.set("from", cfg.from);
    if (cfg.to) qs.set("to", cfg.to);
    result = await api("GET", `/api/v1/chart-mappings/${enc(name)}/translate?${qs}`);
  }
  const ledgerSel = h("select", null, ledgers.map((l) => h("option", { value: l.name }, lbl(l))));
  ledgerSel.value = cfg.ledger;
  const from = h("input", { type: "date", value: cfg.from ? cfg.from.slice(0, 10) : "" });
  const to = h("input", { type: "date", value: cfg.to ? cfg.to.slice(0, 10) : "" });
  const apply = h("button", { class: "btn", type: "button" }, t("calc.apply"));
  apply.addEventListener("click", () => act(h("div"), [apply], async () => {
    const a = dateVal(from, t("calc.from")), b = dateVal(to, t("calc.to"));
    state.calc.set("map:" + name, { ledger: ledgerSel.value, from: a ? `${a}T00:00:00Z` : "", to: b ? `${b}T23:59:59Z` : "" });
    render();
  }));
  // Nishon leder'ga yozish (faqat admin): tarjima natijasi bazaga yoziladi (idempotent).
  const targets = (state.meta.ledgers || []).filter((l) => l.chart === mp.target_chart);
  let writeBox = null;
  if (targets.length && cfg.ledger && (!state.meta.me || state.meta.me.admin !== false)) {
    const into = h("select", null, targets.map((l) => h("option", { value: l.name }, lbl(l))));
    const wr = h("button", { class: "btn", type: "button" }, t("mapping.write"));
    const slot = h("div");
    wr.addEventListener("click", () => act(slot, [wr], async () => {
      dateVal(from, t("calc.from")); // çala sana qöllanmagan: yoziş eski (kengroq) davr bilan ketmasin
      dateVal(to, t("calc.to"));
      if (!confirm(t("mapping.confirm_write"))) return;
      const body = { ledger: cfg.ledger, into: into.value };
      if (cfg.from) body.from = cfg.from;
      if (cfg.to) body.to = cfg.to;
      const res = await api("POST", `/api/v1/chart-mappings/${enc(name)}/materialize`, body);
      toast(t("mapping.written", { n: res.written, m: res.untranslated.length }));
    }));
    writeBox = h("section", { class: "card" }, slot, h("div", { class: "form-actions" }, h("label", null, t("mapping.into")), into, wr));
  }
  const acc = (a) => `${a.code || ""} ${a.title || a.name}`.trim();
  const resNames = result && result.aggregate.length ? Object.keys(result.aggregate[0].resources) : [];
  const cols = [
    { label: t("mapping.debit"), value: (g) => acc(g.debit) },
    { label: t("mapping.credit"), value: (g) => acc(g.credit) },
    ...resNames.map((n) => ({ label: n, value: (g) => fmtDec(g.resources[n]), cls: "num" })),
    { label: t("calc.count"), value: (g) => String(g.count) },
  ];
  return h("div", null,
    pageHead(lbl(mp), t("mapping.kicker", { source: mp.source_chart, target: mp.target_chart })),
    ledgers.length
      ? h("section", { class: "card" }, h("div", { class: "form-actions" }, ledgerSel, h("label", null, t("calc.from")), from, h("label", null, t("calc.to")), to, apply))
      : h("div", { class: "alert info" }, t("mapping.no_ledger")),
    result ? h("section", { class: "card flush" }, table(cols, result.aggregate, { empty: t("calc.empty") })) : null,
    writeBox,
    result && result.untranslated.length ? h("div", { class: "alert info" }, t("mapping.untranslated", { n: result.untranslated.length })) : null);
}

// groupOrder - guruhlab ötkaziş xronologik (eskisidan yangisiga, bir xil sanada yaratiliş tartibida), bekor qiliş
// teskari (oxirgi ötkazilgani birinçi). Röyxat yangisi tepada turadi - şu tartibda ötkazilsa kirim çiqimdan keyin
// ötar, bir xil sanali hujjatlar esa teskari yozilib qolardi (0.56.1).
function groupOrder(docs, action) {
  const cmp = (a, b) => (a < b ? -1 : a > b ? 1 : 0);
  const time = (v) => new Date(v || 0).getTime();
  const asc = [...docs].sort((a, b) => time(a.date) - time(b.date)
    || (action === "post" ? 0 : cmp(a.updated_at || "", b.updated_at || "")) || cmp(a.id, b.id));
  return action === "post" ? asc : asc.reverse();
}

// Guruhlab ötkaziş xulosasi (0.58; 0.59 dan - röyxat ostidagi panelda, 1C «Окно сообщений»): neçtasi ötkazildi, neçtasi
// avvaldan şunday edi, qaysilari nima uçun ötmadi. state.groupResult'da turadi: röyxat yangilanganda va hujjatni oçib
// qaytganda ham ekranda qoladi. {key, action, res, sel, node}: sel - qayta urinişga belgilangan holda qoladiganlar.
function groupSum(action, res) {
  return [
    ["doc.group_ok_" + action, res.ok], ["doc.group_skip_" + action, res.skipped], ["doc.group_failed_" + action, res.failed.length, "group-bad"],
    ["doc.group_marked", res.marked.length], ["doc.group_cancelled", res.cancelled],
  ].filter((x) => x[1]).flatMap(([key, n, cls], i) => [i ? ", " : "", h("span", { class: cls || null }, t(key, { n }))]);
}

function groupResult(doc, action, res) {
  const list = (cls, items, why) => h("ul", { class: cls }, items.map((x) => {
    const li = h("li", { "data-id": x.r.id }, h("a", { href: `#/document/${enc(doc.name)}/${enc(x.r.id)}` }, x.r.number || lbl(doc)), ", ", wall(x.r.date), ": ",
      h("span", { class: "group-reason" }, why(x)), x.err ? [errAction(x.err), errTech(x.err)] : null);
    li.addEventListener("click", (ev) => { if (!ev.target.closest("a, details")) showMsgRow(x.r.id); });
    return li;
  }));
  const node = h("div", { id: "group-result", class: "msg-panel", role: "status" },
    h("div", { class: "group-head" }, h("strong", null, t("doc.group_messages")), h("span", { class: "group-sum" }, groupSum(action, res)),
      h("button", { type: "button", class: "icon-btn", title: t("common.close"), "aria-label": t("common.close"), onclick: () => {
        state.groupResult = null;
        node.remove();
        for (const tr of $main.querySelectorAll("tr.post-failed, tr.msg-row")) tr.classList.remove("post-failed", "msg-row");
      } }, "✕")),
    h("div", { class: "msg-list" },
      res.stopped ? h("p", { class: "group-stopped" }, t("doc.group_stopped")) : null,
      res.failed.length ? list("group-failed", res.failed, (x) => errText(x.err)) : null,
      res.marked.length ? list("group-marked", res.marked, () => t("doc.group_marked_hint")) : null,
      res.past.length ? h("div", { class: "group-past" }, h("p", null, t(action === "post" ? "repost.late" : "doc.group_past_negative", { n: res.past.length })), list(null, res.past, (x) => x.past.join("; "))) : null));
  // Burçakdagi bildirişnomalar panelning ustida tursin.
  new ResizeObserver(() => document.documentElement.style.setProperty("--msg-h", node.offsetHeight + "px")).observe(node);
  return node;
}

// showMsgRow - paneldagi xabar bosilganda jadvalda şu hujjat ajratiladi.
function showMsgRow(id) {
  for (const tr of $main.querySelectorAll(".doc-list tbody tr[data-id]")) {
    tr.classList.toggle("msg-row", tr.dataset.id === id);
    if (tr.dataset.id === id) tr.scrollIntoView({ block: "center" });
  }
}

// groupSettle - boşqa joyda tuzatilgan hujjat (ötkazilgan, belgisi olingan) paneldan va belgilanganlardan çiqadi. Şu
// sahifada körinmagan hujjat haqida heç narsa maʼlum emas: xabari qoladi.
function groupSettle(doc, pkey, rows) {
  const gr = state.groupResult;
  if (!gr || gr.key !== pkey) return null;
  const now = new Map(rows.map((r) => [r.id, r]));
  const done = (r) => r.posted === (gr.action === "post");
  const { res } = gr;
  const size = () => res.failed.length + res.marked.length + res.past.length;
  const was = size();
  const keep = (list, ok) => list.filter(({ r }) => !now.has(r.id) || ok(now.get(r.id)));
  res.failed = keep(res.failed, (r) => !done(r));
  res.marked = keep(res.marked, (r) => r.deleted && !done(r));
  res.past = keep(res.past, done);
  for (const id of [...gr.sel]) if (!now.has(id) || done(now.get(id))) gr.sel.delete(id);
  if (!size() && !(res.stopped && gr.sel.size)) return (state.groupResult = null);
  if (!gr.node || size() !== was) gr.node = groupResult(doc, gr.action, res);
  return gr;
}

// listedCount - sanagiçlardan şu sörovli röyxatda körinadiganlari. Bayroq server öqigandek: 1, t yoki true. Belgilangan hujjat
// doim ötkazilmagan.
function listedCount(q, counts) {
  const on = (k) => /^(1|t|true)$/i.test(q.get(k) || "");
  const posted = on("posted");
  if (on("only_deleted")) return posted ? 0 : counts.deleted;
  const marked = on("include_deleted") && !posted ? counts.deleted : 0;
  return (posted ? counts.posted : q.has("posted") ? counts.draft : counts.total) + marked;
}

async function documentList(name) {
  const doc = metaOf("documents", name);
  const pkey = `document/${name}`;
  // Sanagichlar ro'yxat bilan parallel olinadi; xato bo'lsa (ruxsat, eski server) kartochkalar chizilmaydi.
  const fx = routeFilter();
  const cextra = { ...listQExtra(pkey), ...docListExtra(doc, pkey), ...fx };
  delete cextra.posted;
  delete cextra.only_deleted;
  const listQ = pagedQuery(pkey, !doc.order_by, { deleted: true, extra: { ...listQExtra(pkey), ...docListExtra(doc, pkey), ...fx, ...sortExtra(pkey) } });
  const [all, counts] = await Promise.all([
    api("GET", `/api/v1/documents/${enc(name)}${listQ}`),
    api("GET", `/api/v1/documents/${enc(name)}/counts?${new URLSearchParams(cextra)}`).catch(() => null),
  ]);
  const total = counts && (() => listedCount(new URLSearchParams(listQ), counts));
  const refs = await preloadRefs(doc.header, pageRows(all));
  if (!all.length && pageOf(pkey) > 0) { state.pages.delete(pkey); return documentList(name); } // sahifa bo'shab qoldi
  const rows = pageRows(all); // eng yangisi tepada (order=desc) yoki sxemaning order_by tartibi (B65)
  const cols = [];
  // Raqam (2026-09-17) — sxemada `numbering:` bo'lsa, eng chap ustun: 1C'dagi
  // kabi foydalanuvchi hujjatni aynan shu bo'yicha taniydi.
  // Hujjat sanasi (2026-12-06, 1C "Дата") - eng chap ustun, ro'yxat shu bo'yicha tartiblanadi.
  cols.push({ key: "date", label: t("doc.col_date"), sortKey: "date", value: (r) => wall(r.date) });
  if (doc.numbered) cols.push({ key: "number", label: t("doc.col_number"), sortKey: "number", value: (r) => r.number ?? "" });
  if (doc.postable !== false || rows.some((r) => r.posted || r.deleted)) cols.push({ key: "posted", label: t("doc.col_status"), sortKey: "posted", value: (r) => [docStatus(doc, r.posted, r.deleted), incompleteMark(r._blanks)] });
  if (doc.states.length) cols.push({ key: "state", label: t("doc.col_stage"), value: (r) => (r.state == null ? "" : valLbl(doc.state_synonyms, r.state)) });
  // 1C GUID (based_on: onec kaliti) ustuni standart holda yaşirin, sozlamadan yoqiladi.
  const guids = new Set((doc.onec_based_on || []).map((o) => o.key).filter(Boolean));
  const head = doc.header.map((f) => ({ ...fieldCol(f, refs), hiddenByDefault: guids.has(f.name),
    blank: f.optional && rows.length > 0 && rows.every((r) => r[f.name] == null || r[f.name] === "") })); // O176
  cols.push(...head, { key: "created_at", label: t("doc.col_created"), sortKey: "created_at", value: (r) => localTime(r.created_at), hiddenByDefault: true });
  // Hujjat summasi (B23): `list_totals` — server hisoblagan tabel qismi yig'indisi, pastida jami (aniq, BigInt).
  // Ixtiyoriy havolalardan (şartnoma, buyurtma) oldin turadi: tor ekranda ham körinadi (O176).
  const optRef = doc.header.findIndex((f, i) => i > 0 && f.optional && f.ref_name);
  let sumAt = optRef < 0 ? cols.length : cols.indexOf(head[optRef]);
  for (const lt of doc.list_totals || []) {
    const sc = lt.field.scale || 0;
    cols.splice(sumAt++, 0, {
      key: lt.key, label: lbl(lt.field), num: true,
      value: (r) => (r._totals && r._totals[lt.key] != null ? fmtDec(r._totals[lt.key]) : ""),
      total: (rs) => fmtDec(decSum(rs.filter((r) => !r.deleted).map((r) => r._totals && r._totals[lt.key]), sc)),
    });
  }

  const arr = arrangeCols(cols, await listColSettings(pkey)); // B25: foydalanuvchi ustunlari
  const tcols = arr.shown;
  // B79: yon panel - sarlavha maydonlari, holat va "Ochish".
  const vs = await listViewSettings(pkey);
  const panel = vs.panel ? listPanel(pkey, (r) => [
    h("div", { class: "card-head" }, h("h3", null, r.number ? `${lbl(doc)} ${r.number}` : lbl(doc)), h("button", { type: "button", class: "icon-btn", title: t("common.cancel"), onclick: () => { state.panelSel.delete(pkey); render(); } }, "✕")),
    h("p", null, docStatus(doc, r.posted, r.deleted), incompleteMark(r._blanks), doc.states.length && r.state != null ? [" ", h("span", { class: "muted" }, valLbl(doc.state_synonyms, r.state))] : null),
    h("p", null, t("doc.col_date"), ": ", wall(r.date)),
    fieldPairs(doc.header, r, refs),
    h("p", { class: "muted small" }, t("doc.col_created"), ": ", localTime(r.created_at)),
    h("div", { class: "form-actions" }, h("a", { class: "btn primary", href: `#/document/${enc(name)}/${enc(r.id)}` }, t("view.open"))),
  ]) : null;
  const fixedBar = await fixedFilterBar(doc.header, fx); // tanlov (selId) kutişdan keyin öqiladi: eski jadvalda bosilgan qator yöqolmasin

  // Guruhlab o'tkazish/bekor qilish (2026-12-01, 1C "Групповое перепроведение"): belgilangan hujjatlar ketma-ket,
  // natija har biri bo'yicha; har hujjat O'Z sanasi bilan o'tkaziladi (2026-12-06, 1C kabi).
  const gr = groupSettle(doc, pkey, rows);
  const sel = gr ? gr.sel : new Set(); // ötmaganlari belgilangan holda qoladi: tuzatib, tugmani yana bosiş kifoya
  const failedIds = new Set(gr ? gr.res.failed.map((x) => x.r.id) : []);
  // 0.59: tugmalar buyruqlar qatorida doim turadi, qator belgilanmaguniça faol emas.
  const bar = h("span", { class: "group-bar", role: "group" });
  const boxes = new Map(); // id -> belgi (birinçi ustun)
  // Belgi qöyilmagan bölsa tugmalar tanlangan qatorga işlaydi (0.67). Bitta belgi doim tanlangan qatorda (pick): tugmalarning
  // hammasi bir hujjatniki.
  if (sel.size === 1) state.panelSel.set(pkey, [...sel][0]);
  const selId = state.panelSel.get(pkey);
  const curRow = () => rows.find((r) => r.id === state.panelSel.get(pkey));
  // Bitta hujjatlik amallar - yoniq qatorga; bir neçta belgi qöyilgan bölsa qaysi biri ekani noaniq, amal yöq.
  const oneRow = () => (sel.size > 1 ? null : curRow());
  const runAll = (action) => async () => {
    if (!sel.size) { // bitta tanlangan qator - oddiy ötkaziş: menyu va jurnaldagidek, `group` siz
      const it = curRow() && docRowItems(doc, name, curRow()).find((x) => x.key === action);
      if (it) await it.onClick();
      return;
    }
    const post = action === "post";
    const res = { ok: 0, skipped: 0, cancelled: 0, marked: [], failed: [], past: [] };
    const queue = groupOrder(rows.filter((x) => sel.has(x.id) && !rowBusy.has(busyKey(doc, x))), action);
    const keys = queue.map((r) => busyKey(doc, r));
    setRowBusy(keys, true);
    const again = new Set(); // yana uriniş kerak bölganlar
    for (const [i, r] of queue.entries()) {
      if (r.deleted && !r.posted && post) { res.marked.push({ r }); continue; }
      if (r.posted === post) { res.skipped++; continue; }
      try {
        const past = await pastShortLines(post ? await postDocument(name, r.id, undefined, true) // period berilmaydi - server hujjat sanasini oladi
          : await api("POST", `/api/v1/documents/${enc(name)}/${enc(r.id)}/unpost`));
        if (past) res.past.push({ r, past });
        res.ok++;
      } catch (err) {
        if (err.cancelled) res.cancelled++;
        else if (err.code === (post ? "already_posted" : "not_posted")) res.skipped++; // röyxat oçilgandan keyin boşqa odam bajargan
        else if (err.code === "marked_for_deletion") res.marked.push({ r });
        else { res.failed.push({ r, err }); again.add(r.id); }
        if (err.code === "repost_running") { // qolganlari ham şu sabab bilan rad etilardi
          res.stopped = true;
          for (const x of queue.slice(i + 1)) if (x.posted !== post) again.add(x.id);
          break;
        }
      }
    }
    setRowBusy(keys, false);
    const bad = res.failed.length || res.marked.length || res.past.length;
    const here = routeParts().slice(0, 2).join("/") === pkey && !routeParts()[2];
    state.groupResult = bad ? { key: pkey, action, res, sel: again, node: null } : null;
    // Bitta joyda aytiladi: muammo bölsa - panelda, bölmasa yoki odam boşqa sahifaga ötgan bölsa - burçakda.
    if (!bad || !here) toast(groupSum(action, res).map((x) => (x.textContent ?? x)).join(""), bad ? "err" : "ok", bad ? "#/" + pkey : null);
    if (here) render(); // holatlar xato bölganda ham yangilanadi
  };
  // "Дт/Кт" (2026-12-30) va qator tugmalari: bitta belgilangan qator, belgilanmagan bölsa - tanlangani.
  const movesBtn = movementsButton(doc, oneRow);
  const cmds = rowCommands(["open", "copy", "mark"].filter((k) => k !== "copy" || (doc.can_write !== false && doc.can_create !== false)).filter((k) => k !== "mark" || doc.can_write !== false),
    () => { const r = oneRow(); return r ? { doc, r } : null; }, false, true);
  const cmdBtn = (key) => cmds.btns.find((b) => b.dataset.rowCmd === key) || null;
  const count = h("span", { class: "muted" });
  const allCb = h("input", { type: "checkbox", title: t("doc.group_all") });
  const canUnpost = doc.can_unpost !== false && (doc.postable !== false || rows.some((r) => r.posted));
  bar.append(...[
    doc.can_post !== false ? h("button", { type: "button", class: "btn", "data-act": "post", onclick: runAll("post") }, t("doc.group_post")) : null,
    canUnpost ? h("button", { type: "button", class: "btn", "data-act": "unpost", onclick: runAll("unpost") }, t("doc.group_unpost")) : null, count].filter(Boolean));
  const syncBar = () => {
    count.textContent = sel.size ? t("doc.group_selected", { n: sel.size }) : "";
    const cur = sel.size ? null : curRow();
    bar.querySelectorAll("button").forEach((b) => {
      b.disabled = sel.size ? [...sel].some((id) => rowBusy.has(busyKey(doc, { id }))) : !cur || rowBusy.has(busyKey(doc, cur)) || (b.dataset.act === "post" ? cur.posted || cur.deleted : !cur.posted);
      b.title = sel.size || cur ? "" : t("doc.group_hint");
    });
    if (movesBtn) { movesBtn.disabled = !oneRow(); movesBtn.title = movesBtn.disabled ? t("doc.moves_hint") : t("doc.effects"); }
    cmds.sync();
    allCb.checked = sel.size > 0 && sel.size === rows.length;
    allCb.indeterminate = sel.size > 0 && !allCb.checked;
  };
  syncBar();
  if (rows.length && (doc.can_post !== false || canUnpost || movesBtn)) { // belgilaş ustuni faqat şu tugmalar uçun
    allCb.addEventListener("change", () => {
      const on = allCb.checked;
      for (const [id, cb] of boxes) { cb.checked = on; if (on) sel.add(id); else sel.delete(id); }
      if (on && rows.length === 1) pick(rows[0], boxes.get(rows[0].id).closest("tr")); else syncBar(); // bitta qator - tanlangan qator ham şu
    });
    tcols.unshift({
      label: allCb,
      value: (r) => {
        const cb = h("input", { type: "checkbox", "aria-label": `${lbl(doc)} ${r.number || wall(r.date)}` });
        cb.checked = sel.has(r.id);
        boxes.set(r.id, cb);
        cb.addEventListener("change", () => { // yoniq qator belgiga ergaşadi: Delete, tugmalar va yon panel bir hujjatga işlaydi
          if (cb.checked) sel.add(r.id); else sel.delete(r.id);
          const on = cb.checked ? r : sel.size === 1 ? rows.find((x) => sel.has(x.id)) : null;
          if (on) pick(on, boxes.get(on.id).closest("tr")); else syncBar();
        });
        return cb;
      },
    });
  }
  const pick = (r, tr) => {
    // 1C kabi (0.67): bosiş tanlaydi, ikki marta bosiş yoki Enter oçadi. Yagona belgi boşqa qator bosilsa olinadi (aks holda
    // "Oçiş" biriga, "Ötkaziş" boşqasiga ketardi); bir neçtasi guruh amali uçun joyida qoladi.
    if (sel.size === 1 && !sel.has(r.id)) {
      for (const id of sel) if (boxes.has(id)) boxes.get(id).checked = false;
      sel.clear();
    }
    selectRow(tr);
    state.panelSel.set(pkey, r.id);
    if (panel) panel.show(r);
    syncBar();
  };
  const openDoc = (r) => { state.panelSel.set(pkey, r.id); go(`document/${name}/${r.id}`); };
  // Qator amallari (2026-12-08): o'ngda qotirilgan "⋯" ustuni va o'ng tugma - bir xil menyu.
  const menu = (r, x, y, tr) => { pick(r, tr); docRowMenu(doc, name, r, x, y); };
  tcols.push(rowActCol(menu));
  let content = h("div", { class: "list-main" },
    h("section", { class: "card flush" },
      gridKeys(table(tcols, rows, { sort: sortOpts(pkey), onClick: pick, touchOpen: !panel, rowCls: (r) => (failedIds.has(r.id) ? "post-failed" : ""), onContext: menu, onOpen: openDoc, selected: selId, empty: listEmpty(t("doc.empty_hint"), listQExtra(pkey), docListExtra(doc, pkey), fx), format: { rules: (doc.list_format || []).filter((r) => !r.section), fields: [...doc.header, { name: "posted", type: "bool" }] }, footLabel: all.length > PAGE_SIZE || pageOf(pkey) > 0 ? t("list.total_page") : t("common.total") }), pkey, rows, { pick, open: openDoc, mark: () => { const r = oneRow(); if (r) markByKey(doc, r); } })),
    pagerEl(pkey, all, total));
  if (panel) {
    content = h("div", { class: "list-with-panel" }, content, panel.aside);
    const sel = rows.find((r) => r.id === selId);
    if (sel) panel.show(sel);
  }
  const view = h("div", { class: "doc-list row-list" },
    listHead(lbl(doc), t("doc.list_kicker"), {
      left: [
        doc.can_create !== false ? h("a", { class: "btn primary", href: `#/document/${enc(name)}/new`, title: t("common.new_document").replace(/^\+ /, "") }, t("common.new")) : null,
        onecFillButtons(doc), doc.pos ? h("a", { class: "btn", href: `#/pos/${enc(name)}` }, t("pos.open_screen")) : null,
        rows.length ? cmdBtn("open") : null, doc.can_post !== false || canUnpost ? bar : null, movesBtn, rows.length ? cmdBtn("mark") : null,
      ],
      right: [docSearchable(doc) ? listSearch(pkey) : null],
      more: [
        rows.length ? cmdBtn("copy") : null,
        listXlsxButton(pkey, { ...listQExtra(pkey), ...docListExtra(doc, pkey), ...fx }, lbl(doc), listExportKeys(arr)),
        onecDocSyncButton(doc), panelToggle(pkey, !!panel), listColsButton(pkey, arr), deletedToggle(true), trashLink((counts && counts.deleted > 0) || (state.listF.get(pkey) || {}).only_deleted),
      ],
    }),
    fixedBar,
    docListFilter(doc, pkey, counts),
    content);
  view.syncRows = syncBar;
  if (gr) view.onCommit = () => view.append(gr.node); // panel hozir eski körinişda: bunisi qöyilmay qolsa undan yöqolmasin
  return view;
}

// Hujjatlar jurnali (2026-12-01, `kind: journal`): ruxsat etilgan hujjat turlarining yozuvlari
// bitta ro'yxatda, yaratilgan vaqti bo'yicha (eng yangisi tepada), sahifalab.
// journalDefaults — jurnal davri (1C "Банковские выписки" kabi): day - bugun, month - joriy oy (mahalliy sana).
function journalDefaults(j) {
  const d = new Date();
  const ymd = (x) => `${x.getFullYear()}-${String(x.getMonth() + 1).padStart(2, "0")}-${String(x.getDate()).padStart(2, "0")}`;
  if (j.period === "day") return { from: ymd(d), to: ymd(d), f: {} };
  if (j.period === "month") return { from: ymd(new Date(d.getFullYear(), d.getMonth(), 1)), to: ymd(new Date(d.getFullYear(), d.getMonth() + 1, 0)), f: {} };
  return { from: "", to: "", f: {} };
}

// journalWhere (2026-12-20, `where:`): jurnal qat'iy sharti - maydon -> ruxsat etilgan ma'lumotnoma id'lari
// (masalan "Документы по банку": cash_account - faqat bank turidagi hisoblar). Shart yo'q - bo'sh Map.
async function journalWhere(j, docs) {
  const out = new Map();
  for (const [field, conds] of Object.entries(j.where || {})) {
    const f = docs.map((d) => d.header.find((x) => x.name === field)).find(Boolean);
    if (!f || !f.ref_name) continue;
    // Maʼlumotnomani öqiş huquqi yöq: şartni server özi qöllaydi (`?journal=`), id'lar berilmaydi.
    if (refDenied(f)) {
      out.set(field, { conds: null, ids: null });
      continue;
    }
    const qs = new URLSearchParams({ ...conds, limit: "1000" });
    const rows = await api("GET", `/api/v1/catalogs/${enc(f.ref_name)}?${qs}`);
    out.set(field, { conds, ids: rows.map((r) => r.id) });
  }
  return out;
}

// anyAccount - otbor maydoni: kiritişdagi hisob çeklovi (in_hierarchy, except) va hisobning nofaolligi oldingi yozuvlarni
// yaşirmaydi.
const anyAccount = (f) => (f.ref_kind === "chart" ? { ...f, choice_filter: null, any_account: true } : f);

// withWhereChoice — maydon tanlovi jurnal sharti bilan toraytiriladi (choice_filter'ga qo'shiladi).
function withWhereChoice(f, conds) {
  if (!conds) return f;
  return { ...f, choice_filter: [...(f.choice_filter || []), ...Object.entries(conds).map(([field, value]) => ({ field, value }))] };
}

// momentKey - vaqtni matn sifatida soliştiriş uçun bir xil uzunlikdagi yoziluv: server butun soniyada kasr yozmaydi
// ("00Z" va "00.5Z"), oddiy soliştirişda tartib serverdagidan farq qilib, sahifalar orasida hujjat yöqolardi.
const momentKey = (s) => String(s || "").replace(/(?:\.(\d+))?Z$/, (_, f) => "." + (f || "").padEnd(9, "0") + "Z");
const cmpText = (a, b) => (a < b ? -1 : a > b ? 1 : 0);

async function journalView(name) {
  const j = metaOf("journals", name);
  const docs = j.documents.filter((d) => state.meta.documents.some((x) => x.name === d)).map((d) => metaOf("documents", d));
  const jkey = `journal/${name}`;
  // Davr va filtrlar (2026-12-06): jurnal kaliti bo'yicha eslab qolinadi.
  if (!state.journalF) state.journalF = new Map();
  const jf = state.journalF.get(jkey) || journalDefaults(j);
  const headerOf = (d, field) => d.header.find((x) => x.name === field);
  const fieldFor = (field) => { for (const d of docs) { const f = headerOf(d, field); if (f) return f; } return null; };
  // Ustunlar: `cols` (yangi shakl - umumiy maydon yoki hujjat turiga qarab `from`), eski shaklda `columns`.
  const colDefs = (j.cols && j.cols.length ? j.cols : (j.columns || []).map((c) => ({ name: c })))
    .map((c) => {
      if (!c.from) { const f = fieldFor(c.name); return f ? { c, f, of: (d) => (headerOf(d, c.name) ? c.name : null) } : null; }
      const first = Object.entries(c.from).map(([d, fld]) => { const dm = docs.find((x) => x.name === d); return dm && headerOf(dm, fld); }).find(Boolean);
      return first ? { c, f: first, of: (d) => (c.from[d.name] || null) } : null;
    }).filter(Boolean);
  // Sahifalash (2026-12-01, O6): k-sahifa uchun har turdan eng yangi (k+1)*PAGE_SIZE+1 ta olinadi,
  // birlashtirilib saralanadi (id — UUIDv7, yaratilish tartibi) va k-sahifa kesiladi — to'g'ri natija,
  // xarajat sahifa raqami bilan chiziqli o'sadi (jurnal odatda birinchi sahifalarda ko'riladi).
  const page = pageOf(jkey);
  const need = (page + 1) * PAGE_SIZE + 1;
  // Filtr o'rnatilgan maydoni yo'q hujjat turi jurnalda ko'rinmaydi (1C kabi: "банковский счет" filtri kassa hujjatlarini chiqarmaydi).
  const active = Object.entries(jf.f).filter(([, v]) => v !== "" && v !== undefined);
  const shown = docs.filter((d) => active.every(([fld]) => headerOf(d, fld)));
  const where = await journalWhere(j, docs);
  const qOf = (d) => {
    const qs = new URLSearchParams({ sort: "date", order: "desc", limit: String(need) });
    if (state.showDeletedDocs) qs.set("include_deleted", "true"); // hujjat röyxatidagidek: qator çizilgan holda qoladi
    if (jf.from) qs.set("date__from", jf.from + "T00:00:00Z");
    if (jf.to) qs.set("date__before", dayAfter(jf.to));
    for (const [fld, v] of active) qs.set(fld, v);
    for (const [fld, w] of where) if (w.ids) qs.set(fld + "__in", w.ids.join(",")); else qs.set("journal", name);
    return qs.toString();
  };
  const lists = await Promise.all(shown.map((d) => api("GET", `/api/v1/documents/${enc(d.name)}?${qOf(d)}`)));
  const merged = lists.flatMap((list, i) => list.map((r) => ({ ...r, __doc: shown[i] })))
    .sort((a, b) => cmpText(momentKey(b.date), momentKey(a.date)) || cmpText(b.id, a.id));
  const slice = merged.slice(page * PAGE_SIZE, (page + 1) * PAGE_SIZE + 1);
  if (!slice.length && page > 0) { state.pages.delete(jkey); return journalView(name); }
  const rows = pageRows(slice);
  const filterFields = (j.filters || []).map(fieldFor).filter(Boolean).map(anyAccount).map((f) => withWhereChoice(f, where.get(f.name) && where.get(f.name).conds));
  // Filtr qiymati tanlangan umumiy ustun (2026-12-08) jadvalda takrorlanmaydi: qiymati hamma qatorda bir xil.
  const filtered = new Set(active.map(([fld]) => fld));
  const visCols = colDefs.filter(({ c }) => c.from || !filtered.has(c.name));
  const refs = await preloadRefs([...colDefs.map((x) => x.f), ...filterFields], rows);
  const cols = [
    { label: "", value: (r) => [docStatus(r.__doc, r.posted, r.deleted, statusIcon), incompleteMark(r._blanks, true)] },
    { label: t("doc.col_date"), cls: "nowrap", value: (r) => (j.date_only ? wallDate(r.date) : wall(r.date)) },
    { label: t("journal.col_type"), value: (r) => lbl(r.__doc) },
    { label: t("doc.col_number"), cls: "nowrap", value: (r) => r.number ?? "" },
    ...visCols.map(({ c, f, of }) => ({ label: c.from ? lbl(c) : lbl(c.synonyms ? c : f), num: isNum(f), cls: f.type === "timestamp" ? "nowrap" : "",
      value: (r) => { const fld = of(r.__doc); return fld ? fmt(headerOf(r.__doc, fld) || f, r[fld], refs) : ""; } })),
  ];
  // Hujjat röyxatidagi qator menyusi (2026-12-28): öng tugma va "⋯", amallar qatorning öz hujjat turi böyiça.
  const menu = (r, x, y, tr) => { pick(r, tr); docRowMenu(r.__doc, r.__doc.name, r, x, y); };
  cols.push(rowActCol(menu));
  const summary = await journalSummary(j, jf, where); // tanlov kutişdan keyin öqiladi: eski jadvalda bosilgan qator yöqolmasin
  // 1C "Банковские выписки" kabi (0.67): bosiş qatorni tanlaydi, tugmalar tanlangan qatorga işlaydi, ikki marta bosiş oçadi.
  const rowKey = (r) => `${r.__doc.name}/${r.id}`; // almaşinuvdan kelgan hujjatlarda ID turlar orasida takrorlanişi mumkin
  const curRow = () => rows.find((r) => rowKey(r) === state.panelSel.get(jkey));
  const writes = docs.some((d) => d.can_write !== false);
  const cmds = rowCommands(["open", writes ? "copy" : "", docs.some((d) => d.can_post !== false) ? "post" : "", docs.some((d) => d.can_unpost !== false && d.postable !== false) || rows.some((r) => r.posted && r.__doc.can_unpost !== false) ? "unpost" : "",
    docs.some(hasMovements) ? "moves" : "", writes ? "mark" : ""].filter(Boolean), () => { const r = curRow(); return r ? { doc: r.__doc, r } : null; }, docs.some((d) => movementTargets(d).ledgers.length));
  const pick = (r, tr) => { selectRow(tr); state.panelSel.set(jkey, rowKey(r)); cmds.sync(); };
  const openDoc = (r) => { state.panelSel.set(jkey, rowKey(r)); go(`document/${r.__doc.name}/${r.id}`); };
  const grid = gridKeys(table(cols, rows, { onClick: pick, onOpen: openDoc, touchOpen: true, selected: curRow(), onContext: menu, empty: t("doc.empty_hint") }),
    jkey, rows, { pick, open: openDoc, mark: (r) => markByKey(r.__doc, r) });
  grid.classList.add("journal-grid");
  const view = h("div", { class: "row-list" },
    listHead(lbl(j), t("journal.kicker"), { left: [journalCreate(docs, where), journalCommands(j)], more: [deletedToggle(true)] }), // 0.31: 1C kabi - avval yaratiş
    journalFilterBar(j, jkey, jf, filterFields),
    h("section", { class: "card flush" }, rows.length ? h("div", { class: "row-cmds", role: "group" }, cmds.btns) : null, grid),
    pagerEl(jkey, slice),
    summary);
  view.syncRows = cmds.sync;
  return view;
}

// journalCreate — asboblar panelida har hujjat turi uchun "yaratish" tugmasi (1C "Поступление", "Списание");
// yozish huquqi yo'q tur chiqmaydi. Turlar 5 tadan ko'p bo'lsa - bitta ro'yxat (panel to'lib ketmasin).
// `where` (2026-12-20): jurnal sharti yangi hujjat formasiga beriladi - maydon tanlovi shu shart bilan cheklanadi.
function journalCreate(docs, where) {
  const writable = docs.filter((d) => d.can_write !== false && d.can_create !== false); // can_create: interactive_create (2026-12-17)
  if (!writable.length) return [];
  const ctx = (doc) => { state.newWhere = where && where.size ? { doc, where } : null; };
  if (writable.length <= 5) {
    return writable.map((d) => {
      const a = h("a", { class: "btn", href: `#/document/${enc(d.name)}/new`, title: t("common.new_document") }, "+ " + lbl(d));
      a.addEventListener("click", () => ctx(d.name));
      return cmdTag("create:" + d.name, a);
    });
  }
  const create = h("select", { class: "journal-new" }, h("option", { value: "" }, t("common.new_document")),
    writable.map((d) => h("option", { value: d.name }, lbl(d))));
  create.addEventListener("change", () => { if (create.value) { ctx(create.value); go(`document/${create.value}/new`); } });
  return [cmdTag("create", create)];
}

// journalCommands — jurnal YAML'idagi `commands:` (ishlov yoki hisobot oynasi, masalan bank ko'chirmasini yuklash).
// Foydalanuvchida ruxsat yo'q obyekt /metadata'da bo'lmaydi - tugmasi ham chiqmaydi.
function journalCommands(j) {
  return (j.commands || []).map((c) => {
    const [kind, name] = c.split(".");
    const grp = kind === "Processor" ? "processors" : kind === "Report" ? "reports" : null;
    if (!grp || !(state.meta[grp] || []).some((x) => x.name === name)) return null;
    return cmdTag((kind === "Processor" ? "processor:" : "report:") + name,
      h("a", { class: "btn primary", href: `#/${kind === "Processor" ? "processor" : "report"}/${enc(name)}` }, metaLbl(grp, name)));
  }).filter(Boolean);
}

// journalFilterBar — davr va filtr maydonlari (faqat jurnalda e'lon qilingan bo'lsa).
function journalFilterBar(j, jkey, jf, filterFields) {
  if (!j.period && !filterFields.length) return null;
  const from = j.period ? h("input", { type: "date", value: jf.from || "" }) : null;
  const to = j.period ? h("input", { type: "date", value: jf.to || "" }) : null;
  const inputs = filterFields.map((f) => [f, input({ ...f, optional: true }, jf.f[f.name] || undefined, { noCreate: true })]);
  // 2026-12-08: tanlov darhol qo'llanadi (1C "Банковский счет" maydoni kabi) - "Применить" tugmasisiz.
  const apply = () => {
    const nf = { from: from ? from.value : "", to: to ? to.value : "", f: {} };
    for (const [f, inp] of inputs) if (!inp.blank()) nf.f[f.name] = inp.get();
    if (nf.from === (jf.from || "") && nf.to === (jf.to || "") && inputs.every(([f]) => (nf.f[f.name] ?? "") === (jf.f[f.name] ?? ""))) return;
    state.journalF.set(jkey, nf);
    state.pages.delete(jkey);
    render();
  };
  const reset = h("button", { type: "button", class: "btn" }, t("doc.filter_reset"));
  reset.addEventListener("click", () => { state.journalF.delete(jkey); state.pages.delete(jkey); render(); });
  const bar = h("div", { class: "card doc-filter list-filter" },
    inputs.map(([f, inp]) => h("label", { class: "doc-filter-ref" }, lbl(f), inp.el)),
    from ? h("label", null, t("doc.filter_from"), from) : null,
    to ? h("label", null, t("doc.filter_to"), to) : null,
    state.journalF.has(jkey) ? h("div", { class: "actions-bar" }, reset) : null);
  wireAutoFilter(bar, apply);
  return foldFilter(bar, jf.from || jf.to || Object.values(jf.f || {}).some(Boolean)); // standart davr ham körinib turadi
}

// journalSummary — jurnal pastida registr qoldig'i davr uchun (1C "Банковские выписки": kun boshidagi qoldiq,
// kirim, chiqim, kun oxiridagi qoldiq). Manba - registr "qoldiq va aylanmalar" (o'lchov filtrlari jurnal
// filtrlaridan); bir nechta o'lchov kaliti bo'lsa aniq yig'iladi (BigInt). Registrni ko'rish huquqi bo'lmasa chiqmaydi.
// `where` (2026-12-20): filtr tanlanmagan, lekin jurnal sharti bor o'lchov - shartga mos har element alohida
// so'raladi va yig'iladi (bank jurnalida kassa qoldig'i qo'shilmasin).
async function journalSummary(j, jf, where) {
  const sm = j.summary;
  if (!sm) return null;
  const reg = (state.meta.registers || []).find((r) => r.name === sm.register);
  if (!reg) return null;
  const res = (reg.resources || []).find((r) => r.name === sm.resource);
  if (!res) return null;
  const qs = new URLSearchParams({ resources: sm.resource });
  // Registr davri - "devor soati" (Z bilan yoziladi), shuning uchun mahalliy sana o'zgarishsiz.
  if (jf.from) qs.set("from", `${jf.from}T00:00:00Z`);
  if (jf.to) qs.set("before", dayAfter(jf.to));
  let split = null;
  for (const [dim, fl] of Object.entries(sm.dimensions || {})) {
    if (jf.f[fl]) qs.set(dim, jf.f[fl]);
    else if (where && where.has(fl) && !where.get(fl).ids) return null; // şartsiz jam notögri bölardi (bankka kassa qöşiladi)
    else if (where && where.has(fl) && !split) split = { dim, ids: where.get(fl).ids };
  }
  let rows;
  try {
    if (split) {
      const parts = await Promise.all(split.ids.map((id) => { const q2 = new URLSearchParams(qs); q2.set(split.dim, id); return api("GET", `/api/v1/registers/${enc(sm.register)}/turnover?${q2}`); }));
      rows = parts.flat();
    } else rows = await api("GET", `/api/v1/registers/${enc(sm.register)}/turnover?${qs}`);
  } catch (err) {
    return h("section", { class: "card journal-summary" }, errorBox(err));
  }
  const scale = res.scale || 0;
  const sum = (k) => decSum(rows.map((r) => (r[k] || {})[sm.resource]), scale);
  const cell = (label, v, cls) => h("div", { class: "jsum-cell" + (cls ? " " + cls : "") }, h("span", { class: "muted small" }, label), h("b", { class: "num" }, fmt({ ...res, type: "decimal" }, v)));
  return h("section", { class: "card journal-summary" },
    h("div", { class: "muted small" }, lbl(reg) + (jf.from || jf.to ? `: ${jf.from || "..."} - ${jf.to || "..."}` : "")),
    h("div", { class: "jsum-row" },
      cell(t("journal.sum_opening"), sum("opening")),
      cell(t("journal.sum_receipt"), sum("receipt"), "in"),
      cell(t("journal.sum_expense"), sum("expense"), "out"),
      cell(t("journal.sum_closing"), sum("closing"))));
}

// rawValueOf / setInputValue (2026-12-01, on_change): forma elementidan xom qiymat
// (tekshiruvsiz, decimal — nuqtali matn) va server qaytargan qiymatni elementga yozish.
// Forma mantig'i (2026-12-07, metadata/fieldlogic.go bilan bir xil qoida): shart maydon qiymatiga qarab.
function decNorm(x) {
  let s = String(x).trim();
  const neg = s.startsWith("-");
  if (neg) s = s.slice(1);
  let [a, b = ""] = s.split(".");
  a = a.replace(/^0+(?=\d)/, "");
  b = b.replace(/0+$/, "");
  const out = b ? a + "." + b : a;
  return neg && out !== "0" ? "-" + out : out;
}
function condMatch(c, values, fields) {
  const f = fields.find((x) => x.name.toLowerCase() === c.field.toLowerCase()) || {};
  const raw = Object.entries(values).find(([k]) => k.toLowerCase() === c.field.toLowerCase());
  const s = raw && raw[1] != null ? String(raw[1]) : "";
  const num = NUM_RAW_RE;
  const eq = (w) => {
    if ((f.type === "decimal" || f.type === "int") && num.test(s) && num.test(w)) return decNorm(s) === decNorm(w);
    if (f.type === "ref") return s.toLowerCase() === String(w).toLowerCase();
    return s === w;
  };
  switch (c.op) {
    case "equals": return eq(c.values[0]);
    case "not_equals": return !eq(c.values[0]);
    case "in": return c.values.some(eq);
    case "empty": return (s === "" || (f.type === "bool" && s === "false")) === (c.values[0] === "true");
    case "gt": case "gte": case "lt": case "lte": {
      const v = s === "" ? "0" : s;
      if (!num.test(v) || !num.test(c.values[0])) return false;
      const r = cmpDecStr(v, c.values[0]);
      return c.op === "gt" ? r > 0 : c.op === "gte" ? r >= 0 : c.op === "lt" ? r < 0 : r <= 0;
    }
  }
  return false;
}
// cmpDecStr — ikki o'nlik matnni float'siz solishtiradi (-1, 0, 1).
function cmpDecStr(a, b) {
  const split = (x) => { const neg = x.startsWith("-"); const [i, f = ""] = x.replace(/^-/, "").split("."); return { neg, i, f }; };
  const A = split(a), B = split(b);
  const n = Math.max(A.f.length, B.f.length);
  const big = (x) => BigInt((x.neg ? "-" : "") + (x.i || "0") + x.f.padEnd(n, "0"));
  const d = big(A) - big(B);
  return d > 0n ? 1 : d < 0n ? -1 : 0;
}
const ListStylesUI = ["danger", "warn", "ok", "muted", "bold"];
function condsMet(conds, values, fields) { return (conds || []).every((c) => condMatch(c, values, fields)); }
// reqMet - şartli majburiylik (required_when). Şart maydoni formada yöq (roldan yaşirilgan) bölsa qiymatini faqat server biladi: bu yerda
// talab qilinmaydi.
const reqMet = (conds, values, fields) => conds.every((c) => fields.some((f) => f.name.toLowerCase() === c.field.toLowerCase())) && condsMet(conds, values, fields);

// wireFieldLogic — visible_when (maydon va yorlig'i yashiriladi), required_when (yorliqda "*"), readonly_when
// (boshqaruvlar o'chiriladi). Har qanday maydon o'zgarganda qayta baholanadi; server required_when'ni baribir tekshiradi.
// form.layout'da maydon örama içida turadi (.fp-field, yorliği tepada - .field-top, qatorda - .form-hfield): yaşiriladigani
// eng taşqi örama. Asl elementga tegilmaydi - `view: label|radio` va `multiline` uni özi yaşirgan (2026-12-26).
// Konfigurator jonli körinişida hamma maydon körinadi, aks holda şartli maydonni bosib tanlab bölmaydi.
function wireFieldLogic(fields, inputByName) {
  const ruled = fields.filter((f) => (f.visible_when || f.required_when || f.readonly_when) && inputByName.get(f.name));
  if (!ruled.length) return;
  const controls = (el) => (el.matches && el.matches("input,select,textarea,button") ? [el] : [...el.querySelectorAll("input,select,textarea,button")]);
  const initial = new Map(ruled.map((f) => [f.name, controls(inputByName.get(f.name).el).map((c) => c.disabled)]));
  const preview = document.body.classList.contains("form-preview");
  const groupSel = '[data-fkind="group"]';
  const apply = () => {
    const values = Object.fromEntries(fields.map((f) => [f.name, rawValueOf(f, inputByName.get(f.name))]));
    for (const f of ruled) {
      const el = inputByName.get(f.name).el;
      const box = fieldBox(el), cell = cellLabel(box), lab = fieldLabel(el);
      if (f.visible_when && !preview) {
        const vis = condsMet(f.visible_when, values, fields);
        box.hidden = !vis;
        if (cell) cell.hidden = !vis;
      }
      if (f.required_when && lab) lab.classList.toggle("req", reqMet(f.required_when, values, fields));
      if (f.readonly_when) {
        const ro = condsMet(f.readonly_when, values, fields);
        controls(el).forEach((c, k) => { c.disabled = ro || (initial.get(f.name)[k] || false); });
      }
    }
    // Hamma maydoni yaşirilgan guruhdan böş karta yoki yolg'iz sarlavha qolmasin.
    const groups = new Set();
    for (const f of ruled) if (f.visible_when && !preview) for (let g = inputByName.get(f.name).el.closest(groupSel); g; g = g.parentElement.closest(groupSel)) groups.add(g);
    for (const g of groups) g.hidden = false;
    for (const g of groups) g.hidden = [...g.querySelectorAll(`[data-fpath]:not(${groupSel})`)].every((x) => { const c = x.closest("[hidden]"); return c && c !== g && g.contains(c); });
  };
  for (const [, i] of inputByName) { i.el.addEventListener("input", apply); i.el.addEventListener("change", apply); }
  setTimeout(apply, 0); // yorliqlar DOM'ga qo'yilgach
  return apply; // skript qiymat qöygaç çaqiriladi: bayroqça va havolada formaga körinadigan hodisa bölmaydi
}

// rawValueOf - maydonning ekrandagi xom qiymati. Bir neça elementdan iborat maydon (formatlangan matn, rasm, xususiyatlar)
// uni özi beradi (raw) va özi qöyadi (put, setInputValue).
function rawValueOf(f, inp) {
  if (!inp) return "";
  if (inp.raw) return inp.raw();
  const el = inp.input || inp.el;
  if (f.type === "bool") return el.checked;
  if (f.type === "timestamp") return el.value ? fromLocalInput(el.value) : "";
  if (f.type === "decimal") return normNum(el.value);
  return el.value === undefined ? "" : el.value;
}

// sameRaw - maydonning ikki xom qiymati bir xilmi (son: "25000" va "25000.00" bir xil).
function sameRaw(f, a, b) {
  if (f.type === "bool") return !!a === !!b;
  const text = (v) => (v && typeof v === "object" ? JSON.stringify(v) : String(v ?? ""));
  const x = text(a), y = text(b);
  return x === y || (f.type === "decimal" && x !== "" && y !== "" && decNorm(x) === decNorm(y));
}

// layoutFieldNames - forma daraxtida joylangan maydon nomlari (barça darajalarda).
function layoutFieldNames(items, out = new Set()) {
  for (const it of items || []) {
    if (it.kind === "field") out.add(it.name);
    layoutFieldNames(it.items, out);
  }
  return out;
}

// fieldViewLabel (2026-12-20, `view: label` - 1C "Поле надписи"): maydon kiritiş elementi emas, oddiy matn bölib
// çiziladi va doim faqat öqiş uçun. Asl element yaşirin qoladi (saqlaşda qiymat undan olinadi); matn qiymat
// özgarganda (on_change, formula, asosida töldiriş) yangilanadi. Havola - nomi, sana va son - formatlangan, enum - sinonimi.
const FIELD_VIEW_EMPTY = "\u2014"; // bo'ş qiymat belgisi (UI'dagi boşqa bo'ş kataklar bilan bir xil)
function fieldViewLabel(f, inp, el) {
  const out = h("span", { class: "field-view-label" });
  let seq = 0;
  const show = async () => {
    const my = ++seq;
    let v;
    try { v = await fieldViewValue(f, inp); } catch (_) { v = ""; }
    if (my !== seq) return;
    if (v instanceof Node) out.replaceChildren(v);
    else out.textContent = v === "" || v === null || v === undefined ? FIELD_VIEW_EMPTY : String(v);
  };
  el.hidden = true;
  el.addEventListener("input", show);
  el.addEventListener("change", show);
  const prev = inp.onSet;
  inp.onSet = () => { if (prev) prev(); show(); };
  if (inp.ready) inp.ready.then(show);
  show();
  return h("span", { class: "field-view" }, el, out);
}

// fieldViewValue - körsatiladigan qiymat (matn yoki element): tanlov röyxatidagi variant matni, maʼlumotnoma
// elementi nomi, qolganlari ro'yxat katagi bilan bir xil formatda (fmt).
async function fieldViewValue(f, inp) {
  const el = inp.input || inp.el;
  if (f.type === "ref" && f.ref_kind === "catalog") return el.value ? refLabelOf(f.ref_name, el.value) : "";
  if (el.tagName === "SELECT" && f.type !== "enum") return el.value ? el.selectedOptions[0].textContent : "";
  let v;
  try { v = inp.get(); } catch (_) { return ""; }
  return fmt(f, v);
}

// fieldViewRadio (2026-12-20, `view: radio` - 1C "Поле переключателя"): enum va bool radio tugmalar bölib çiziladi.
// Tanlov asl elementga (select yoki checkbox) yoziladi va "input"/"change" yuboriladi - on_change, formula va saqlaş
// odatdagidek işlaydi. Ixtiyoriy enum'da bo'ş variant - FIELD_VIEW_EMPTY (enum tanlovidagi bo'ş variant bilan bir xil belgi).
let fieldRadioSeq = 0;
function fieldViewRadio(f, inp, el) {
  const name = "fv-radio-" + (++fieldRadioSeq);
  const opts = f.type === "bool" ? [["true", t("common.yes")], ["false", t("common.no")]]
    : [...(f.optional ? [["", FIELD_VIEW_EMPTY]] : []), ...(f.values || []).map((v) => [v, valLbl(f.value_synonyms, v)])];
  const radios = opts.map(([v]) => h("input", { type: "radio", name, value: v }));
  const box = h("span", { class: "field-radio", role: "radiogroup" }, ...opts.map(([, l], i) => h("label", null, radios[i], l)));
  const cur = () => (f.type === "bool" ? String(el.checked) : el.value);
  const sync = () => { const c = cur(); radios.forEach((r) => { r.checked = r.value === c; r.disabled = el.disabled; }); };
  radios.forEach((r) => r.addEventListener("change", () => {
    if (!r.checked) return;
    if (f.type === "bool") el.checked = r.value === "true";
    else el.value = r.value;
    el.dispatchEvent(new Event("input", { bubbles: true }));
    el.dispatchEvent(new Event("change", { bubbles: true }));
  }));
  el.addEventListener("input", sync);
  el.addEventListener("change", sync);
  const prev = inp.onSet;
  inp.onSet = () => { if (prev) prev(); sync(); };
  el.hidden = true;
  sync();
  return h("span", { class: "field-view" }, el, box);
}

function setInputValue(f, inp, v) {
  if (!inp || f.locked && !f.formula) return; // yozilmaydigan maydon saqlangan qiymatini körsatadi: boşqasi saqlanmas edi
  const el = inp.input || inp.el;
  if (inp.put) {
    inp.put(v);
    el.dispatchEvent(new Event("input", { bubbles: true }));
    if (inp.onSet) inp.onSet();
    return;
  }
  const flips = f.type === "bool" && el.checked !== !!v;
  if (f.type === "bool") el.checked = !!v;
  else if (f.type === "timestamp") el.value = toLocalInput(v);
  else if (inp.ready) { // havola: özi darhol qöyiladi, nomi keyin keladi - kutilsa orada tanlangan qiymatni eskisi bosib ketardi
    if (el.tagName === "SELECT") selectValue(el, v); else el.value = v ?? "";
    el.dispatchEvent(new Event("change"));
  } else if (f.type === "decimal" && typeof v === "string") {
    setNumInput(el, v);
    if (document.activeElement === el) el.select();
  } else if (f.type === "ref" && el.tagName === "SELECT") selectValue(el, v ? String(v).toLowerCase() : "");
  else el.value = v ?? "";
  // Jami qatori kabi tinglovchilar uchun (2026-12-01); "change" EMAS — on_change qayta ishga tushmasin.
  if (f.type === "bool" ? flips : !inp.ready) el.dispatchEvent(new Event("input", { bubbles: true }));
  if (inp.onSet) inp.onSet(); // view label/radio (2026-12-20)
}

// padScale — decimal matnni shkalagacha nol bilan to'ldiradi ("120" -> "120.00"); raqamlar o'zgarmaydi.
function padScale(s, scale) {
  if (!scale || !/^-?\d+(\.\d*)?$/.test(s)) return s;
  const [i, fr = ""] = s.split(".");
  return fr.length >= scale ? s : i + "." + fr + "0".repeat(scale - fr.length);
}

// Zaxira nusxalar (2026-12-01, B1; OneBase auto-backup): holat, fayllar, "hozir zaxiralash".
// exportsView (B75, 2026-12-12; OneBase "Мои выгрузки"): fonda tayyorlangan hisobot fayllari - holati va yuklab oliş.
async function exportsView() {
  const jobs = ((await api("GET", "/api/v1/background")) || []).filter((j) => j.kind === "export").reverse();
  const stateLbl = (j) => (j.state === "running" ? t("export.running") : j.state === "done" ? (j.result && j.result.expired ? t("export.expired") : t("export.done"))
    : j.state === "canceled" ? t("processor.bg_canceled") : t("export.failed_short"));
  const size = (n) => (n >= 1048576 ? (n / 1048576).toFixed(1) + " MB" : Math.max(1, Math.ceil(n / 1024)) + " KB");
  const download = (j) => downloadAuthed(`/api/v1/background/${enc(j.id)}/file`, (j.result && j.result.file) || "report.xlsx").catch((err) => toast(err, "err"));
  const whys = new Map(await Promise.all(jobs.filter((j) => j.state === "failed").map(async (j) => [j.id, await apiError(j)])));
  const rows = jobs.map((j) => h("tr", null,
    h("td", null, metaLbl("reports", j.object)),
    h("td", null, localTime(j.started)),
    h("td", null, stateLbl(j), whys.has(j.id) ? h("div", { class: "muted small" }, whys.get(j.id).message, errTech(whys.get(j.id))) : null),
    h("td", { class: "num" }, j.result && j.result.size ? size(j.result.size) : ""),
    h("td", null, j.state === "done" && j.result && !j.result.expired
      ? h("button", { type: "button", class: "btn small", onclick: () => download(j) }, t("export.download"))
      : j.state === "running" ? h("button", { type: "button", class: "btn small", onclick: async () => { try { await api("POST", `/api/v1/background/${enc(j.id)}/cancel`); render(); } catch (err) { toast(err, "err"); } } }, t("common.cancel")) : null)));
  if (jobs.some((j) => j.state === "running")) setTimeout(() => { if (location.hash === "#/exports") render(); }, 3000);
  return h("div", null, pageHead(t("nav.exports"), t("export.kicker")),
    h("section", { class: "card" }, jobs.length
      ? h("div", { class: "table-wrap" }, h("table", { class: "grid" },
        h("thead", null, h("tr", null, h("th", null, t("export.col_report")), h("th", null, t("export.col_started")), h("th", null, t("export.col_state")), h("th", { class: "num" }, t("files.size")), h("th"))),
        h("tbody", null, rows)))
      : h("p", { class: "muted" }, t("export.empty")),
      h("p", { class: "muted small" }, t("export.note"))));
}

async function backupsView() {
  const st = await api("GET", "/api/v1/backups");
  const slot = h("div");
  const head = pageHead(t("nav.backups"), t("const.kicker"));
  if (!st.configured) return h("div", null, head, h("section", { class: "card" }, h("p", { class: "muted" }, t("backup.off")),
    h("p", { class: "muted small" }, h("code", null, "app.yaml")),
    h("pre", { class: "muted small" }, "backup:\n  enabled: true\n  every: 24h\n  keep_last: 7")));
  const now = h("button", { type: "button", class: "btn primary" }, t("backup.now"));
  now.addEventListener("click", () => act(slot, [now], async () => { await api("POST", "/api/v1/backups"); toast(t("common.saved")); render(); }));
  const kb = (n) => (n >= 1073741824 ? (n / 1073741824).toFixed(1) + " GB" : n >= 1048576 ? (n / 1048576).toFixed(1) + " MB" : Math.ceil(n / 1024) + " KB");
  const info = [
    [t("backup.dir"), st.dir], [t("backup.every"), st.every], [t("backup.keep"), String(st.keep_last || "∞")],
    [t("backup.last"), st.last_at && !st.last_at.startsWith("0001") ? localTime(st.last_at) + (st.last_error ? " — " + st.last_error : "") : "—"],
    [t("backup.next"), st.next_at && !st.next_at.startsWith("0001") ? localTime(st.next_at) : "—"],
  ];
  if (st.free_bytes || st.low_space) info.push([t("backup.free"), kb(st.free_bytes || 0) + (st.low_space ? " - " + t("backup.low_space", { need: kb(st.need_bytes) }) : "")]); // O144
  if (state.meta) state.meta.backup_errors = [st.last_error, st.verify_error, st.upload_error].filter(Boolean);
  showBackupNotice();
  // B77: oxirgi tiklash tekshiruvi va S3 ga yuklash natijasi.
  const when = (at) => (at && !at.startsWith("0001") ? localTime(at) + " — " : "");
  if (st.verify_enabled) info.push([t("backup.verified"), (st.verify_error ? when(st.verified_at) + t("backup.verify_failed") + ": " + st.verify_error : (st.verified ? when(st.verified_at) + verifyText(st.verified) : "—"))]);
  if (st.uploaded || st.upload_error) info.push([t("backup.uploaded"), when(st.uploaded_at) + (st.upload_error ? t("backup.upload_failed") + ": " + st.upload_error : st.uploaded)]);
  const rowSlot = h("div");
  const fileBtn = (label, fn) => {
    const b = h("button", { type: "button", class: "btn small" }, label);
    b.addEventListener("click", () => act(rowSlot, [b], () => fn(b)));
    return b;
  };
  const verify = (f) => fileBtn(t("backup.verify"), async () => {
    const r = await api("POST", "/api/v1/backups/verify", { file: f.name });
    const text = r.ok ? (r.report ? verifyText(JSON.stringify(r.report)) : r.summary)
      : t("backup.verify_failed") + " — " + (r.report && r.report.error ? r.report.error : (r.error || r.summary));
    rowSlot.replaceChildren(h("div", { class: "alert " + (r.ok ? "ok" : "err") }, f.name + ": " + text));
  });
  const upload = (f) => fileBtn(t("backup.upload"), async () => {
    const r = await api("POST", "/api/v1/backups/upload", { file: f.name });
    toast(t("backup.uploaded_to", { target: r.uploaded }));
  });
  const s3 = await api("GET", "/api/v1/backups/s3").catch(() => ({ configured: false }));
  return h("div", null, head, slot,
    h("section", { class: "card" }, formGrid(info.map(([k, v]) => [k, h("span", null, v)])), h("div", { class: "form-actions" }, now)),
    rowSlot,
    h("section", { class: "card flush" }, table([
      { label: t("backup.file"), value: (f) => f.name },
      { label: t("backup.size"), num: true, value: (f) => kb(f.size) },
      { label: t("doc.col_created"), value: (f) => localTime(f.modified) },
      { label: "", value: (f) => h("span", { class: "row-actions" }, verify(f), s3.configured ? upload(f) : null) },
    ], st.files, { empty: t("backup.none") })),
    backupS3Card(s3));
}

// verifyText - tiklash tekshiruvi hisobotini (server JSON, ixtiyoriy "<fayl>: " bilan) foydalanuvchi tilida.
function verifyText(s) {
  let name = "", js = s;
  const i = s.indexOf(": {");
  if (i >= 0) { name = s.slice(0, i) + ": "; js = s.slice(i + 2); }
  try {
    const r = JSON.parse(js);
    if (r && typeof r.tables === "number") {
      return name + t("backup.verify_ok", { tables: r.tables, rows: r.rows, docs: r.documents, moves: r.movements }) + (r.totals_checked ? t("backup.verify_totals") : "");
    }
  } catch { /* oddiy matn (masalan PostgreSQL nusxasi) */ }
  return s;
}

// B77: S3 (yoki mos ombor) sozlamasi - maxfiy kalit serverdan qaytmaydi; bo'sh qoldirilsa eskisi saqlanadi.
function backupS3Card(s3) {
  const slot = h("div");
  const inp = (name, ph) => h("input", { type: "text", name, value: s3[name] || "", placeholder: ph || "" });
  const endpoint = inp("endpoint", "https://s3.amazonaws.com");
  const region = inp("region", "us-east-1");
  const bucket = inp("bucket");
  const prefix = inp("prefix", "savdo/");
  const access = inp("access_key", "${env:IRMOQ_S3_KEY}");
  const secret = h("input", { type: "password", name: "secret_key", autocomplete: "new-password", placeholder: s3.secret_set ? t("backup.s3_secret_keep") : "" });
  const pathStyle = h("input", { type: "checkbox", checked: !!s3.path_style });
  const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
  const test = h("button", { type: "button", class: "btn" }, t("backup.s3_test"));
  const del = h("button", { type: "button", class: "btn danger" }, t("backup.s3_delete"));
  const all = [save, test, del];
  save.addEventListener("click", () => act(slot, all, async () => {
    await api("PUT", "/api/v1/backups/s3", { endpoint: endpoint.value.trim(), region: region.value.trim(), bucket: bucket.value.trim(),
      prefix: prefix.value.trim(), access_key: access.value.trim(), secret_key: secret.value, path_style: pathStyle.checked });
    toast(t("common.saved"));
    render();
  }));
  test.addEventListener("click", () => act(slot, all, async () => {
    const r = await api("POST", "/api/v1/backups/s3/test");
    slot.replaceChildren(h("div", { class: "alert ok" }, t("backup.s3_test_ok", { object: r.object })));
  }));
  del.addEventListener("click", () => act(slot, all, async () => {
    if (!confirm(t("backup.s3_delete_confirm"))) return;
    await api("DELETE", "/api/v1/backups/s3");
    render();
  }));
  if (!s3.configured) { test.hidden = true; del.hidden = true; }
  return h("section", { class: "card" },
    h("h2", null, t("backup.s3_title")),
    h("p", { class: "muted small" }, t("backup.s3_hint")),
    slot,
    formGrid([
      ["Endpoint", endpoint], [t("backup.s3_region"), region], ["Bucket", bucket], [t("backup.s3_prefix"), prefix],
      ["Access key", access], ["Secret key", secret], [t("backup.s3_path_style"), pathStyle],
    ]),
    h("div", { class: "form-actions" }, save, test, del));
}

// B74 / B50e: dasturni o'zidan yangilash - joriy versiya, kanaldan tekshirish va o'rnatish, oflayn fayl bilan.
async function updateView() {
  const st = await api("GET", "/api/v1/update");
  const head = pageHead(t("nav.update"), t("const.kicker"));
  if (!st.available) return h("div", null, head, h("section", { class: "card" }, h("p", { class: "muted" }, t("update.unavailable"))));
  const info = st.info;
  const slot = h("div");
  const rows = [
    [t("update.product"), info.product || "—"], [t("update.version"), info.version], [t("update.platform"), info.platform],
    [t("update.file"), info.exe], [t("update.channel"), info.url || "—"], [t("update.keys"), (info.keys || []).join(", ") || "—"],
  ];
  if (info.last) rows.push([t("update.last"), info.last]);
  const restarting = (r) => {
    slot.replaceChildren(h("div", { class: "alert ok" }, t("update.restarting", { version: r.installed })));
    // Yangi nusxa ishga tushgach sahifa qayta yuklanadi.
    let n = 0;
    const tick = async () => {
      n++;
      try {
        const resp = await fetch("/healthz", { cache: "no-store" });
        if (resp.ok && n > 2) { location.reload(); return; }
      } catch { /* hali ishga tushmagan */ }
      if (n < 120) setTimeout(tick, 1500);
    };
    setTimeout(tick, 2000);
  };
  const check = h("button", { type: "button", class: "btn" }, t("update.check"));
  const install = h("button", { type: "button", class: "btn primary" }, t("update.install"));
  install.hidden = true;
  const found = h("div");
  check.disabled = !info.url || !!info.disabled;
  check.addEventListener("click", () => act(slot, [check, install], async () => {
    const r = await api("POST", "/api/v1/update/check");
    const m = r.manifest;
    found.replaceChildren(h("p", null, r.newer
      ? t("update.newer", { version: m.version, platform: m.platform, size: Math.max(1, Math.round(m.size / 1048576)) + " MB" })
      : t("update.latest", { version: m.version })));
    install.hidden = !r.newer;
  }));
  install.addEventListener("click", () => act(slot, [check, install], async () => {
    if (!confirm(t("update.confirm"))) return;
    restarting(await api("POST", "/api/v1/update/install"));
  }));
  const exeInp = h("input", { type: "file", accept: ".exe" });
  const manInp = h("input", { type: "file", accept: ".json" });
  const up = h("button", { type: "button", class: "btn primary" }, t("update.upload"));
  up.disabled = !!info.disabled;
  up.addEventListener("click", () => act(slot, [up], async () => {
    const f = exeInp.files && exeInp.files[0];
    const m = manInp.files && manInp.files[0];
    if (!f || !m) throw new Error(t("update.need_both"));
    if (!confirm(t("update.confirm"))) return;
    const fd = new FormData();
    fd.append("manifest", m, m.name);
    fd.append("file", f, f.name);
    const headers = {};
    const token = localStorage.getItem("irmoq_token");
    if (token) headers["Authorization"] = "Bearer " + token;
    const resp = await fetch("/api/v1/update/upload", { method: "POST", body: fd, headers });
    const text = await resp.text();
    let data = null;
    try { data = JSON.parse(text); } catch { data = text; }
    if (!resp.ok) throw await apiError(data, resp.status);
    restarting(data);
  }));
  return h("div", null, head, slot,
    info.disabled ? h("div", { class: "alert warn" }, info.disabled) : null,
    h("section", { class: "card" }, formGrid(rows.map(([k, v]) => [k, h("span", null, v)])), found, h("div", { class: "form-actions" }, check, install)),
    h("section", { class: "card" }, h("h2", null, t("update.offline_title")), h("p", { class: "muted small" }, t("update.offline_hint")),
      formGrid([[t("update.exe_file"), exeInp], [t("update.manifest_file"), manInp]]), h("div", { class: "form-actions" }, up)));
}

// Savat (B39, 2026-12-01; 1C "Удаление помеченных объектов"): o'chirishga belgilangan barcha
// ma'lumotnoma elementlari, hujjatlar va topshiriqlar; tanlanganlar havolalar tekshiruvi bilan
// jismoniy o'chiriladi (server: GET /api/v1/trash, POST /api/v1/trash/delete). Faqat admin.
const trashItemText = (it) => (it.kind === "document" ? [it.label ? "№ " + it.label : "", it.date ? wall(it.date) : ""].filter(Boolean).join(" ") : it.label) || it.id.slice(0, 8);

// trashWhy - yozuv nega öçmagani, foydalanuvçi tilida: qaysi obyektdagi qaysi yozuv havola qiladi (bosib oçiladi).
async function trashWhy(b) {
  if (b.reason === "not_found" || b.reason === "not_marked") return " - " + t("trash.reason_" + b.reason);
  if (b.reason !== "refs") return " - " + (await explainError(b)).text;
  const group = { Catalog: "catalogs", Document: "documents", Task: "tasks", Register: "registers", InformationRegister: "info_registers", AccountingRegister: "ledgers", CalculationRegister: "calc_registers" };
  const kinds = { catalog: "catalogs", document: "documents", task: "tasks" };
  const rows = [];
  const shown = new Set();
  for (const r of b.refs || []) {
    const [kind, ...rest] = r.object.split(".");
    const name = rest.join(".");
    if (kind === "Constant") {
      const c = (state.meta.constants || []).find((x) => x.name === name);
      rows.push(h("div", null, h("a", { href: "#/constants" }, t("trash.in_constant", { name: c ? lbl(c) : name }))));
      continue;
    }
    const isReg = /Register$/.test(kind);
    // Registr harakati yuqorida aytilgan hujjatniki bölsa, ikkinçi marta yozilmaydi.
    const fresh = (r.samples || []).filter((x) => !shown.has(x.id));
    if (isReg && !fresh.length && (r.samples || []).length) continue;
    fresh.forEach((x) => shown.add(x.id));
    const title = metaLbl(group[kind], name);
    const links = fresh.flatMap((x, i) => [i ? ", " : "", h("a", { href: `#/${x.kind}/${enc(x.name)}/${enc(x.id)}` }, (isReg ? metaLbl(kinds[x.kind], x.name) + " " : "") + trashItemText(x))]);
    rows.push(h("div", null, isReg ? t("trash.in_register", { name: title }) : title, links.length ? ": " : "", links, r.more ? " " + t("trash.more") : ""));
  }
  return h("div", { class: "trash-why" }, h("span", { class: "muted" }, t("trash.used_in")), rows);
}

async function trashView() {
  const items = await api("GET", "/api/v1/trash");
  const group = { catalog: "catalogs", document: "documents", task: "tasks" };
  const objName = (it) => lbl(metaOf(group[it.kind], it.name) || { name: it.name });
  const key = (it) => `${it.kind}/${it.name}/${it.id}`;
  const itemHref = (it) => `#/${it.kind}/${enc(it.name)}/${enc(it.id)}`;
  const itemText = trashItemText;
  const picked = new Set(items.map(key));
  const slot = h("div");
  const out = h("div");
  const count = h("span", { class: "muted" });
  const del = h("button", { type: "button", class: "btn danger" }, t("trash.delete"));
  const upd = () => { count.textContent = t("trash.selected", { n: picked.size, total: items.length }); del.disabled = picked.size === 0; };
  const boxes = [];
  const all = h("input", { type: "checkbox", checked: true, title: t("trash.all") });
  all.addEventListener("change", () => {
    for (const [b, it] of boxes) { b.checked = all.checked; all.checked ? picked.add(key(it)) : picked.delete(key(it)); }
    upd();
  });
  const box = (it) => {
    const b = h("input", { type: "checkbox", checked: true });
    b.addEventListener("change", () => { b.checked ? picked.add(key(it)) : picked.delete(key(it)); upd(); });
    boxes.push([b, it]);
    return b;
  };
  del.addEventListener("click", () => {
    const sel = items.filter((it) => picked.has(key(it)));
    if (!sel.length || !confirm(t("trash.confirm", { n: sel.length }))) return;
    act(slot, [del], async () => {
      const res = await api("POST", "/api/v1/trash/delete", { items: sel.map(({ kind, name, id, label }) => ({ kind, name, id, label })) });
      const blocked = res.blocked || [];
      if ((res.deleted || []).length) toast(t("trash.done", { n: res.deleted.length }));
      if (!blocked.length) { render(); return; }
      const why = await Promise.all(blocked.map(trashWhy));
      out.replaceChildren(h("div", { class: "alert err trash-blocked" },
        h("p", null, t("trash.blocked", { n: blocked.length })),
        h("ul", null, blocked.map((b, i) => h("li", null,
          b.reason === "not_found" ? itemText(b) : h("a", { href: itemHref(b) }, `${objName(b)}: ${itemText(b)}`),
          why[i])))));
      const left = new Set(blocked.map(key));
      for (let i = items.length - 1; i >= 0; i--) if (!left.has(key(items[i]))) items.splice(i, 1);
      for (const k of [...picked]) if (!left.has(k)) picked.delete(k);
      list.replaceChildren(grid());
      upd();
    });
  });
  const grid = () => {
    boxes.length = 0;
    return table([
      { label: all, value: (it) => box(it) },
      { label: t("trash.object"), value: (it) => objName(it) },
      { label: t("trash.item"), value: (it) => h("a", { href: itemHref(it) }, itemText(it)) },
    ], items, { empty: t("trash.empty") });
  };
  const list = h("div", null, grid());
  upd();
  return h("div", null,
    pageHead(t("nav.trash"), t("const.kicker")),
    slot,
    h("section", { class: "card" },
      h("p", { class: "muted" }, t("trash.hint")),
      items.length ? h("div", { class: "form-actions" }, count, del) : null),
    out,
    h("section", { class: "card flush" }, list),
    unusedImagesCard());
}

// Işlatilmagan rasmlar (O167): forma saqlanmay yopilgan yoki rasm almaştirilgan. Qidiruv butun bazani öqiydi - sahifa oçilganda
// emas, tugma bosilganda yuradi; öçirişni ham dastur emas, administrator boşlaydi.
function unusedImagesCard() {
  const size = (n) => (n >= 1048576 ? (n / 1048576).toFixed(1) + " MB" : Math.ceil(n / 1024) + " KB");
  const slot = h("div");
  const found = h("span", { class: "muted", role: "status" });
  const check = h("button", { type: "button", class: "btn" }, t("trash.images_check"));
  const del = h("button", { type: "button", class: "btn danger", hidden: true }, t("trash.images_delete"));
  let last = null;
  const show = (r) => {
    last = r;
    found.textContent = r.count ? t("trash.images_found", { n: r.count, size: size(r.size) }) : t("trash.images_none");
    del.hidden = !r.count;
  };
  check.addEventListener("click", () => act(slot, [check, del], async () => show(await api("GET", "/api/v1/trash/images"))));
  del.addEventListener("click", () => {
    if (!confirm(t("trash.images_confirm", { n: last.count, size: size(last.size) }))) return;
    act(slot, [check, del], async () => {
      const r = await api("POST", "/api/v1/trash/images/delete");
      toast(t("trash.images_done", { n: r.deleted, size: size(r.size) }));
      show({ count: 0 });
    });
  });
  return h("section", { class: "card trash-images" },
    h("h2", null, t("trash.images")),
    h("p", { class: "muted" }, t("trash.images_hint")),
    slot,
    h("div", { class: "form-actions" }, check, del, found));
}

// "Сообщить об ошибке" (B47, 2026-12-01; OneBase bugreport namunasi): foydalanuvchi uch savolga javob
// beradi, dastur muhit va xato tafsilotini (kod bo'yicha) qo'shib hisobot matnini tuzadi. Dastur hech
// narsani o'zi yubormaydi: matn tahrirlanadi, fayl yoki nusxa sifatida olinadi, GitHub'da esa
// foydalanuvchining o'z akkaunti bilan oldindan to'ldirilgan sahifa ochiladi.
async function bugReportView() {
  const recent = sessionIncidents();
  const area = (ph) => h("textarea", { rows: 3, placeholder: ph || "" });
  const did = area(), expected = area(), got = area();
  const code = h("input", { type: "text", list: "report-incidents", placeholder: "E-3F7A2C", value: recent.length ? recent[0].code : "", style: "max-width:14em" });
  const dl = h("datalist", { id: "report-incidents" }, recent.map((x) => h("option", { value: x.code }, `${x.code} · ${x.message}`)));
  const slot = h("div");
  const result = h("div");
  const build = h("button", { type: "button", class: "btn primary" }, t("report.build"));
  build.addEventListener("click", () => act(slot, [build], async () => {
    const c = code.value.trim().toUpperCase();
    const info = await api("GET", "/api/v1/support/info" + (c ? "?incident=" + encodeURIComponent(c) : ""));
    const local = recent.find((x) => x.code === c);
    const app = info.app || {};
    const appName = [app.title ? lbl({ synonyms: app.title }) : "", app.edition ? lbl({ synonyms: app.edition }) : ""].filter(Boolean).join(", ");
    const sec = (head, body) => `## ${head}\n\n${(body || "").trim() || "-"}\n`;
    const inc = info.incident;
    let errText = "";
    if (inc) {
      const head = [`${t("report.code")}: ${inc.code}`, `${t("report.time")}: ${localTime(inc.time)}`, `HTTP ${inc.status}${inc.error_code ? " · " + inc.error_code : ""}`,
        local ? `${local.method} ${local.path}` : ""].filter(Boolean);
      const body = [inc.message, inc.detail, inc.stack].filter(Boolean);
      errText = [...head, "", "```", ...body, "```"].join("\n");
    } else if (c) {
      errText = `${t("report.code")}: ${c}\n${t("report.code_unknown")}` + (local ? `\n\n\`\`\`\n${local.message}\n\`\`\`` : "");
    }
    const env = [
      `- ${t("about.config")}: ${appName || "-"}${app.version ? " " + app.version : ""}${app.vendor ? " (" + app.vendor + ")" : ""}`,
      `- ${t("about.platform")}: ${info.platform} ${info.platform_version}`,
      `- ${t("about.schema")}: ${String(info.schema_version || "").slice(0, 12)}`,
      `- ${t("about.mode")}: ${info.backend || "-"}`,
      `- OS: ${info.os} · ${info.go}`,
      `- ${t("about.lang")}: ${i18n.lang}`,
      `- ${t("report.browser")}: ${navigator.userAgent}`,
    ].join("\n");
    const text = [sec(t("report.did"), did.value), sec(t("report.expected"), expected.value), sec(t("report.got"), got.value),
      errText ? sec(t("report.error"), errText) : "", sec(t("report.env"), env)].filter(Boolean).join("\n");
    const firstLine = (got.value || did.value || (inc && inc.message) || "").trim().split("\n")[0].slice(0, 80);
    const title = `[${appName || "IRMOQ"}${app.version ? " " + app.version : ""}] ${firstLine}`.trim();
    const out = h("textarea", { rows: 18, class: "mono", spellcheck: "false" });
    out.value = text;
    const fileName = `xato-hisobot-${c || new Date().toISOString().slice(0, 10)}.md`;
    const save = h("button", { type: "button", class: "btn primary" }, t("report.download"));
    save.addEventListener("click", () => {
      const a = h("a", { href: URL.createObjectURL(new Blob([out.value], { type: "text/markdown;charset=utf-8" })), download: fileName });
      document.body.append(a); a.click(); setTimeout(() => { URL.revokeObjectURL(a.href); a.remove(); }, 0);
    });
    const copy = h("button", { type: "button", class: "btn" }, t("report.copy"));
    copy.addEventListener("click", async () => {
      try { await navigator.clipboard.writeText(out.value); } catch { out.select(); document.execCommand("copy"); }
      toast(t("report.copied"));
    });
    // GitHub: manzil uzunligi cheklangan - matn qisqartiriladi (to'liq matn faylda).
    const gh = h("a", { class: "btn", target: "_blank", rel: "noopener noreferrer" }, t("report.github"));
    const updGh = () => { gh.href = `${info.issues_url}?title=${encodeURIComponent(title)}&body=${encodeURIComponent(out.value.slice(0, 5000))}`; };
    out.addEventListener("input", updGh);
    updGh();
    result.replaceChildren(h("section", { class: "card" },
      h("h3", null, t("report.result")),
      h("p", { class: "muted small" }, t("report.check")),
      out,
      h("div", { class: "form-actions" }, save, copy),
      h("h3", null, t("report.where")),
      info.support ? h("p", null, h("b", null, t("about.support") + ": "), info.support) : null,
      h("p", null, gh, " ", h("span", { class: "muted small" }, t("report.github_hint")))));
  }));
  return h("div", null,
    pageHead(t("nav.report"), t("const.kicker")),
    slot,
    h("section", { class: "card" },
      h("p", { class: "muted" }, t("report.hint")),
      formGrid([[t("report.did"), did], [t("report.expected"), expected], [t("report.got"), got],
        [t("report.code"), h("div", null, code, dl, h("div", { class: "muted small" }, recent.length ? t("report.code_hint") : t("report.code_none")))]]),
      h("div", { class: "form-actions" }, build)),
    result);
}

// Reglament ishlari (B28, 2026-12-01; 1C "Регламентные задания", OneBase namunasi): ro'yxat, yoqish/o'chirish,
// "hozir bajarish" va bajarilish tarixi. Faqat admin.
async function jobsView(name) {
  if (name) return jobView(name);
  const jobs = await api("GET", "/api/v1/jobs");
  const slot = h("div");
  const runBtn = (j) => {
    const b = h("button", { type: "button", class: "btn small" }, t("jobs.run_now"));
    b.addEventListener("click", () => act(slot, [b], async () => {
      const r = await api("POST", `/api/v1/jobs/${enc(j.name)}/run`);
      toast(r.ok ? (j.action ? t("jobs.ok") : t("jobs.run_ok", { n: r.created })) : t("jobs.run_failed") + ": " + r.error);
      render();
    }));
    return b;
  };
  const toggle = (j) => {
    const c = h("input", { type: "checkbox", checked: !!j.enabled, title: t("jobs.enabled") });
    c.addEventListener("change", () => act(slot, [], async () => { await api("PUT", `/api/v1/jobs/${enc(j.name)}`, { enabled: c.checked }); render(); }));
    return c;
  };
  return h("div", null,
    pageHead(t("nav.jobs"), t("const.kicker")),
    slot,
    h("section", { class: "card" }, h("p", { class: "muted" }, t("jobs.hint"))),
    h("section", { class: "card flush" }, table([
      { label: t("jobs.enabled"), value: (j) => toggle(j) },
      { label: t("jobs.name"), value: (j) => h("a", { href: `#/jobs/${enc(j.name)}` }, lbl(j)) },
      { label: t("jobs.schedule"), value: (j) => h("code", null, j.schedule) },
      { label: t("jobs.next"), value: (j) => (j.next_run ? localTime(j.next_run) : "-") },
      { label: t("jobs.last"), value: (j) => jobRunCell(j.last_run) },
      { label: "", value: (j) => (j.running ? h("span", { class: "muted" }, t("jobs.running")) : runBtn(j)) },
    ], jobs, { empty: t("jobs.none") })));
}

function jobRunCell(r) {
  if (!r) return "-";
  return h("span", { class: r.ok ? "" : "danger", title: r.error || "" }, `${localTime(r.started_at)} · ${r.ok ? t("jobs.ok") : t("jobs.failed")}`);
}

async function jobView(name) {
  const j = await api("GET", `/api/v1/jobs/${enc(name)}`);
  const slot = h("div");
  const run = h("button", { type: "button", class: "btn primary" }, t("jobs.run_now"));
  run.addEventListener("click", () => act(slot, [run], async () => {
    const r = await api("POST", `/api/v1/jobs/${enc(name)}/run`);
    toast(r.ok ? (j.action ? t("jobs.ok") : t("jobs.run_ok", { n: r.created })) : t("jobs.run_failed"));
    render();
  }));
  const info = [
    [t("jobs.schedule"), h("code", null, j.schedule)],
    [t("jobs.processor"), h("span", null, j.action === "repost" ? t("nav.repost") : (() => { try { return lbl(metaOf("processors", j.processor)); } catch { return j.processor; } })())],
    [t("jobs.enabled"), h("span", null, j.enabled ? t("common.yes") : t("common.no"))],
    [t("jobs.next"), h("span", null, j.next_run ? localTime(j.next_run) : "-")],
  ];
  return h("div", null,
    pageHead(lbl(j), t("nav.jobs")),
    slot,
    h("section", { class: "card" }, formGrid(info), h("div", { class: "form-actions" }, h("a", { href: "#/jobs", class: "btn" }, t("jobs.back")), run)),
    h("section", { class: "card flush" }, table([
      { label: t("jobs.started"), value: (r) => localTime(r.started_at) },
      { label: t("jobs.trigger"), value: (r) => (r.trigger === "manual" ? t("jobs.manual") + (r.user ? ` (${r.user})` : "") : t("jobs.by_schedule")) },
      { label: t("jobs.duration"), num: true, value: (r) => `${r.duration_ms} ms` },
      { label: t("jobs.result"), value: (r) => h("span", { class: r.ok ? "" : "danger" }, r.ok ? t("jobs.ok") : t("jobs.failed")) },
      { label: t("jobs.created"), num: true, value: (r) => String(r.created || 0) },
      { label: t("jobs.output"), value: (r) => h("span", { class: "small" }, [r.error, ...(r.log || [])].filter(Boolean).join("; ")) },
    ], j.runs || [], { empty: t("jobs.no_runs") })));
}

// Taqiqlash sanasi (2026-12-01, B2; 1C "Дата запрета изменения"): shu kungacha bo'lgan
// hujjatlarni o'tkazish, bekor qilish va o'chirishga belgilash hamma uchun rad etiladi. Rol sanasi (0.59) uning ustiga
// qöşiladi: belgilangan kun yoki har kuni surilib boradigan qoida (N kun oldin, ötgan oy oxiri).
async function lockDateView() {
  const st = await api("GET", "/api/v1/settings/lock-date");
  state.lockRoles = st.roles || [];
  const inp = h("input", { type: "date", value: st.date || "" });
  const slot = h("div");
  const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
  const rows = state.lockRoles.map((r) => lockRoleRow(r, st.date));
  save.addEventListener("click", () => act(slot, [save], async () => {
    if (rows.some((r) => !r.valid())) return;
    const body = { date: dateVal(inp, t("lock.date")) };
    if (rows.length) body.roles = Object.fromEntries(rows.map((r) => [r.name, r.value()]).filter(([, v]) => v));
    await api("PUT", "/api/v1/settings/lock-date", body);
    toast(t("common.saved"));
    render();
  }));
  return h("div", null,
    pageHead(t("nav.lock_date"), t("const.kicker")),
    slot,
    h("section", { class: "card" },
      h("p", { class: "muted" }, t("lock.hint")),
      formGrid([[t("lock.date"), inp]])),
    rows.length ? h("section", { class: "card" },
      h("h2", null, t("lock.roles")),
      h("p", { class: "muted" }, t("lock.roles_hint")),
      h("div", { class: "table-wrap" }, h("table", { class: "grid lock-roles" },
        h("thead", null, h("tr", null, ["lock.role", "lock.rule", "lock.param", "lock.until"].map((k) => h("th", null, t(k))))),
        h("tbody", null, rows.map((r) => r.el))))) : null,
    h("div", { class: "form-actions" }, save));
}

// lockRoleRow - bitta rolning qoidasi; oxirgi ustun saqlangan qoida böyiça bugungi sanani körsatadi.
function lockRoleRow(r, common) {
  const kind = h("select", { "aria-label": t("lock.rule") }, ["", "days", "month", "date"].map((k) => h("option", { value: k }, t("lock.kind_" + (k || "none")))));
  kind.value = r.kind || "";
  const days = h("input", { type: "number", min: "1", max: "366", step: "1", required: true, value: r.kind === "days" ? r.n : 1 });
  const grace = h("input", { type: "number", min: "0", max: "28", step: "1", required: true, value: r.kind === "month" ? r.n : 0 });
  const date = h("input", { type: "date", required: true, value: r.date || "" });
  const param = h("td"), until = h("td");
  const shown = { days, month: grace, date };
  const value = () => (kind.value === "days" ? { kind: "days", n: Number(days.value) } : kind.value === "month" ? { kind: "month", n: Number(grace.value) }
    : kind.value === "date" ? { kind: "date", date: date.value } : null);
  const sync = () => {
    const input = shown[kind.value];
    param.replaceChildren(...(input ? [h("label", { class: "inline" }, input, kind.value === "date" ? "" : " " + t("lock.param_" + kind.value))] : []));
    const v = value(), same = v ? v.kind === r.kind && (v.n || 0) === (r.n || 0) && (v.date || "") === (r.date || "") : !r.kind;
    until.replaceChildren(!v ? "" : !same ? h("span", { class: "muted small" }, t("lock.after_save"))
      : r.until < (common || "") ? h("span", { class: "muted small" }, t("lock.common_later", { date: wallDate(common) })) : wallDate(r.until));
  };
  kind.addEventListener("change", sync);
  [days, grace, date].forEach((x) => x.addEventListener("input", sync));
  sync();
  return { name: r.name, value, valid: () => !shown[kind.value] || shown[kind.value].reportValidity(), el: h("tr", { "data-role": r.name }, h("td", null, lbl(r)), h("td", null, kind), param, until) };
}

// ---------------------------------------------------------------------------
// SI yordamchi (B33): admin sozlamasi va suzuvchi chat. Suhbat tarixi faqat shu sahifa xotirasida
// (serverda saqlanmaydi); javob matni xavfsiz chiziladi (innerHTML yo'q): **qalin**, ro'yxat va
// faqat `#/...` ichki havolalar.
async function aiSettingsView() {
  const st = await api("GET", "/api/v1/ai/settings");
  const enabled = h("input", { type: "checkbox", checked: !!st.enabled });
  const protocol = h("select", null,
    h("option", { value: "anthropic" }, "Anthropic (Claude)"),
    h("option", { value: "gemini" }, t("ai.proto_gemini")),
    h("option", { value: "openai" }, t("ai.proto_openai")));
  protocol.value = st.protocol || "anthropic";
  const baseUrl = h("input", { type: "text", value: st.base_url || "", placeholder: "https://api.deepseek.com/v1" });
  const model = h("input", { type: "text", value: st.model || st.default_model || "" });
  const key = h("input", { type: "password", autocomplete: "off", placeholder: st.has_key ? t("ai.key_saved") : "" });
  const slot = h("div");
  const out = h("div");
  const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
  const test = h("button", { type: "button", class: "btn" }, t("ai.test"));
  const urlHint = h("p", { class: "muted" });
  const sync = () => {
    const pr = protocol.value;
    urlHint.textContent = t(pr === "openai" ? "ai.url_hint_openai" : pr === "gemini" ? "ai.url_hint_gemini" : "ai.url_hint_anthropic");
    if (pr === "anthropic" && !model.value) model.value = st.default_model || "";
    model.placeholder = pr === "gemini" ? "gemini-..." : "";
  };
  protocol.addEventListener("change", sync);
  sync();
  const body = () => {
    const b = { enabled: enabled.checked, protocol: protocol.value, base_url: baseUrl.value.trim(), model: model.value.trim() };
    if (key.value.trim()) b.api_key = key.value.trim();
    return b;
  };
  save.addEventListener("click", () => act(slot, [save, test], async () => {
    await api("PUT", "/api/v1/ai/settings", body());
    toast(t("common.saved"));
    await reloadMeta();
    mountAIChat();
    render();
  }));
  test.addEventListener("click", () => act(slot, [save, test], async () => {
    out.replaceChildren(h("p", { class: "muted" }, t("common.loading")));
    try {
      await api("PUT", "/api/v1/ai/settings", body());
      const r = await api("POST", "/api/v1/ai/settings/test");
      out.replaceChildren(h("div", { class: "alert ok" }, t("ai.test_ok", { model: r.model })));
    } catch (err) { out.replaceChildren(); throw err; }
  }));
  return h("div", null,
    pageHead(t("nav.ai"), t("const.kicker")),
    slot,
    h("section", { class: "card" },
      h("div", { class: "alert info" }, t("ai.privacy")),
      formGrid([
        [t("ai.enabled"), enabled], [t("ai.protocol"), protocol], [t("ai.base_url"), h("div", null, baseUrl, urlHint)],
        [t("ai.model"), model], [t("ai.key"), h("div", null, key, h("p", { class: "muted" }, t("ai.key_hint"), " ", h("code", null, "${env:IRMOQ_AI_KEY}")))],
      ]),
      h("p", { class: "muted" }, t("ai.roles_hint")),
      h("div", { class: "form-actions" }, save, test), out));
}

// "Подключение к 1С" (2026-12-06, 1C bilan ulanish 2-bosqichi): app.yaml onec_sources dagi har ulanish uchun
// manzil, login, parol va "Проверить подключение". Parol serverdan qaytmaydi (faqat "saqlangan" belgisi).
async function onecView() {
  const st = await api("GET", "/api/v1/onec/sources");
  const cards = (st.sources || []).map((src) => {
    const url = h("input", { type: "text", value: src.url || "", placeholder: "http://server/Baza" });
    const user = h("input", { type: "text", value: src.user || "", autocomplete: "off" });
    const pass = h("input", { type: "password", autocomplete: "new-password", placeholder: src.has_password ? t("onec.password_saved") : "" });
    const clear = h("input", { type: "checkbox" });
    const timeout = h("input", { type: "number", min: "0", max: "600", value: src.timeout_sec || "", placeholder: "30" });
    const slot = h("div");
    const out = h("div");
    const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
    const check = h("button", { type: "button", class: "btn" }, t("onec.check"));
    const body = () => {
      const b = { url: url.value.trim(), user: user.value.trim(), timeout_sec: Number(timeout.value || 0), clear_password: clear.checked };
      if (pass.value) b.password = pass.value;
      return b;
    };
    const store = async () => {
      const r = await api("PUT", `/api/v1/onec/sources/${enc(src.name)}`, body());
      const known = (state.meta.onec_sources || []).find((s) => s.name === src.name);
      if (known) known.configured = !!r.configured;
      pass.value = "";
      clear.checked = false;
      pass.placeholder = r.has_password ? t("onec.password_saved") : "";
    };
    save.addEventListener("click", () => act(slot, [save, check], async () => { await store(); toast(t("common.saved")); }));
    check.addEventListener("click", () => act(slot, [save, check], async () => {
      out.replaceChildren(h("p", { class: "muted" }, t("common.loading")));
      try {
        await store();
        const r = await api("POST", `/api/v1/onec/sources/${enc(src.name)}/check`);
        if (r.ok) {
          const list = h("details", null, h("summary", null, t("onec.entities")),
            h("div", { class: "onec-entities" }, (r.entities || []).map((e) => h("code", null, e))));
          out.replaceChildren(h("div", { class: "alert ok" }, t("onec.check_ok", { n: r.count, url: r.url })), r.count ? list : h("div", { class: "alert warn" }, t("onec.no_entities")));
        } else {
          const hintKey = "onec.hint_" + (r.kind || "connect");
          out.replaceChildren(h("div", { class: "alert err" }, h("b", null, t(hintKey) !== hintKey ? t(hintKey) : t("onec.hint_connect")), h("div", { class: "muted small" }, r.error)));
        }
      } catch (err) { out.replaceChildren(); throw err; }
    }));
    return h("section", { class: "card" },
      h("div", { class: "card-head" }, h("h2", null, lbl(src))),
      slot,
      formGrid([
        [t("onec.url"), h("div", null, url, h("p", { class: "muted small" }, t("onec.url_hint")))],
        [t("onec.user"), user],
        [t("onec.password"), h("div", null, pass, h("label", { class: "muted small" }, clear, " ", t("onec.clear_password")),
          h("p", { class: "muted small" }, t("onec.password_hint"), " ", h("code", null, "${env:IRMOQ_1C_PASSWORD}")))],
        [t("onec.timeout"), timeout],
      ]),
      h("div", { class: "form-actions" }, save, check,
        h("button", { type: "button", class: "btn", onclick: () => onecSyncAllDialog(src) }, t("onec.all_button"))), out);
  });
  return h("div", null,
    pageHead(t("nav.onec"), t("const.kicker")),
    h("div", { class: "alert info" }, t("onec.intro")),
    cards.length ? cards : h("p", { class: "muted" }, t("onec.none")));
}

// Outbox (2026-12-07): tashqi tizimlarga xabarlar navbati - manzil sozlamasi (URL, kalit sarlavhalari) va xabarlar ro'yxati.
// Sarlavha QIYMATLARI serverdan qaytmaydi: bo'sh qoldirilgan maydon - saqlangan qiymat o'zgarmaydi (null yuboriladi).
const OUTBOX_STATUS = { pending: "warn", sending: "warn", sent: "ok", failed: "danger", canceled: "draft" };

// endpointCard — nomli tashqi manzil sozlamasi (outbox va http_endpoints uchun umumiy, 2026-12-08): manzil,
// kalit sarlavhalari (qiymati qaytarilmaydi; bo'sh maydon - saqlangani qoladi), vaqt chegarasi, [urinishlar].
function endpointCard(ep, putPath, usage, withAttempts) {
  const url = h("input", { type: "text", value: ep.url || "", placeholder: "https://api.example.uz/v1" });
  const timeout = h("input", { type: "number", min: "0", max: "300", value: ep.timeout_sec || "", placeholder: "30" });
  const attempts = h("input", { type: "number", min: "0", max: "100", value: ep.max_attempts || "", placeholder: "10" });
  const rows = h("div", { class: "outbox-headers" });
  const addRow = (name, saved) => {
    const n = h("input", { type: "text", value: name || "", placeholder: "Authorization" });
    const v = h("input", { type: "password", autocomplete: "new-password", placeholder: saved ? t("outbox.header_saved") : "Bearer ..." });
    const row = h("div", { class: "outbox-header" }, n, v, h("button", { type: "button", class: "icon-btn", onclick: () => row.remove() }, "✕"));
    row._get = () => [n.value.trim(), v.value === "" && saved && n.value.trim() === name ? null : v.value];
    rows.append(row);
  };
  (ep.headers || []).forEach((x) => addRow(x.name, true));
  const slot = h("div");
  const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
  save.addEventListener("click", () => act(slot, [save], async () => {
    const headers = {};
    for (const r of rows.children) {
      const [k, v] = r._get();
      if (k) headers[k] = v;
    }
    const body = { url: url.value.trim(), timeout_sec: Number(timeout.value || 0), headers };
    if (withAttempts) body.max_attempts = Number(attempts.value || 0);
    await api("PUT", putPath, body);
    toast(t("common.saved"));
    render();
  }));
  const fields = [
    [t("outbox.url"), h("div", null, url, h("p", { class: "muted small" }, t("outbox.url_hint")))],
    [t("outbox.headers"), h("div", null, rows,
      h("button", { type: "button", class: "btn small", onclick: () => addRow("", false) }, t("outbox.add_header")),
      h("p", { class: "muted small" }, t("outbox.headers_hint"), " ", h("code", null, "${env:SOLIQ_TOKEN}")))],
    [t("outbox.timeout"), timeout],
  ];
  if (withAttempts) fields.push([t("outbox.attempts"), attempts]);
  return h("section", { class: "card" },
    h("div", { class: "card-head" }, h("h2", null, lbl(ep)),
      ep.changes_data ? h("span", { class: "badge warn", title: t("httpep.changes_hint") }, t("httpep.changes")) : null,
      h("span", { class: "muted small" }, h("code", null, usage))),
    slot, formGrid(fields), h("div", { class: "form-actions" }, save));
}

// "Почтовые ящики" (2026-12-18): app.yaml mailboxes - protokol, server, login, parol (qaytarilmaydi); skriptda
// mail.receive(nom, ...). "Проверить" - kiriş va qutidagi xatlar soni (xatlar öqilmaydi).
function mailboxCard(mb) {
  const proto = h("select", null, ...["imap", "pop3"].map((v) => h("option", { value: v, selected: (mb.protocol || "imap") === v }, v.toUpperCase())));
  const sec = h("select", null, ...[["tls", "TLS"], ["starttls", "STARTTLS"], ["none", t("mbox.sec_none")]]
    .map(([v, l]) => h("option", { value: v, selected: (mb.security || "tls") === v }, l)));
  const host = h("input", { type: "text", value: mb.host || "", placeholder: "imap.example.uz" });
  const port = h("input", { type: "number", min: "0", max: "65535", value: mb.port || "", placeholder: "993" });
  const user = h("input", { type: "text", value: mb.user || "", autocomplete: "off", placeholder: "orders@example.uz" });
  const pass = h("input", { type: "password", autocomplete: "new-password", placeholder: mb.password_set ? t("mbox.password_saved") : "" });
  const folder = h("input", { type: "text", value: mb.folder || "", placeholder: "INBOX" });
  const timeout = h("input", { type: "number", min: "0", max: "300", value: mb.timeout_sec || "", placeholder: "30" });
  const syncProto = () => { folder.disabled = proto.value === "pop3"; port.placeholder = proto.value === "pop3" ? (sec.value === "tls" ? "995" : "110") : (sec.value === "tls" ? "993" : "143"); };
  proto.addEventListener("change", syncProto);
  sec.addEventListener("change", syncProto);
  syncProto();
  const slot = h("div");
  const body = () => ({ protocol: proto.value, security: sec.value, host: host.value.trim(), port: Number(port.value || 0), user: user.value.trim(),
    password: pass.value === "" ? null : pass.value, folder: proto.value === "pop3" ? "" : folder.value.trim(), timeout_sec: Number(timeout.value || 0) });
  const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
  const check = h("button", { type: "button", class: "btn" }, t("mbox.check"));
  save.addEventListener("click", () => act(slot, [save, check], async () => {
    await api("PUT", `/api/v1/mailboxes/${enc(mb.name)}`, body());
    toast(t("common.saved"));
    render();
  }));
  check.addEventListener("click", () => act(slot, [save, check], async () => {
    await api("PUT", `/api/v1/mailboxes/${enc(mb.name)}`, body());
    const res = await api("POST", `/api/v1/mailboxes/${enc(mb.name)}/check`);
    pass.value = "";
    pass.placeholder = t("mbox.password_saved");
    slot.replaceChildren(h("div", { class: "alert ok" }, t("mbox.check_ok", { n: res.count })));
  }));
  return h("section", { class: "card" },
    h("div", { class: "card-head" }, h("h2", null, lbl(mb)), h("span", { class: "muted small" }, h("code", null, `mail.receive("${mb.name}")`))),
    slot,
    formGrid([
      [t("mbox.protocol"), proto],
      [t("mbox.security"), sec],
      [t("mbox.host"), host],
      [t("mbox.port"), port],
      [t("mbox.user"), user],
      [t("mbox.password"), h("div", null, pass, h("p", { class: "muted small" }, t("mbox.env_hint"), " ", h("code", null, "${env:MAIL_PASSWORD}")))],
      [t("mbox.folder"), folder],
      [t("outbox.timeout"), timeout],
    ]),
    h("div", { class: "form-actions" }, save, check));
}

async function mailboxesView() {
  const st = await api("GET", "/api/v1/mailboxes");
  return h("div", null,
    pageHead(t("nav.mailboxes"), t("const.kicker")),
    h("div", { class: "alert info" }, t("mbox.intro")),
    ...(st.mailboxes || []).map(mailboxCard));
}

// "Внешние сервисы" (2026-12-08): app.yaml http_endpoints - manzil va kalit; skriptda http.call(nom, ...).
async function httpEndpointsView() {
  const st = await api("GET", "/api/v1/http-endpoints");
  return h("div", null,
    pageHead(t("nav.http_endpoints"), t("const.kicker")),
    h("div", { class: "alert info" }, t("httpep.intro")),
    ...(st.endpoints || []).map((ep) => endpointCard(ep, `/api/v1/http-endpoints/${enc(ep.name)}`, `http.call("${ep.name}", "GET", "/...")`, false)));
}

async function outboxView() {
  const st = await api("GET", "/api/v1/outbox/endpoints");
  const cards = (st.endpoints || []).map((ep) => endpointCard(ep, `/api/v1/outbox/endpoints/${enc(ep.name)}`, `outbox.send("${ep.name}", ...)`, true));

  const status = h("select", null, h("option", { value: "" }, t("outbox.all")),
    ...Object.keys(OUTBOX_STATUS).map((s) => h("option", { value: s }, t("outbox.st_" + s))));
  status.value = state.outboxStatus || "";
  const listSlot = h("div");
  const tableBox = h("div");
  const docLbl = (n) => { const d = (state.meta.documents || []).find((x) => x.name === n); return d ? lbl(d) : n; };
  const load = async () => {
    state.outboxStatus = status.value;
    const q = status.value ? "&status=" + enc(status.value) : "";
    const list = await api("GET", "/api/v1/outbox?limit=200" + q);
    if (!list.length) { tableBox.replaceChildren(h("p", { class: "muted" }, t("outbox.empty"))); return; }
    const btn = (m, action) => h("button", { type: "button", class: "btn small", onclick: () => act(listSlot, [], async () => {
      await api("POST", `/api/v1/outbox/${enc(m.id)}/${action}`); await load();
    }) }, t("outbox." + action));
    tableBox.replaceChildren(h("div", { class: "table-wrap" }, h("table", { class: "grid" },
      h("thead", null, h("tr", null, ...["created", "endpoint", "document", "status", "attempts", "next", "error", ""].map((k) => h("th", null, k ? t("outbox.col_" + k) : "")))),
      h("tbody", null, ...list.map((m) => h("tr", null,
        h("td", null, localTime(m.created_at)),
        h("td", null, h("code", null, m.endpoint), " ", h("span", { class: "muted small" }, m.method + " " + (m.path || "/"))),
        h("td", null, m.recorder_id ? h("a", { href: `#/document/${enc(m.recorder_type)}/${enc(m.recorder_id)}` }, docLbl(m.recorder_type) + " " + shortId(m.recorder_id)) : ""),
        h("td", null, h("span", { class: "badge " + (OUTBOX_STATUS[m.status] || "") }, t("outbox.st_" + m.status))),
        h("td", { class: "num" }, String(m.attempts)),
        h("td", null, m.status === "pending" ? localTime(m.next_at) : m.sent_at ? localTime(m.sent_at) : ""),
        h("td", { class: "muted small", title: m.response_body || "" }, [m.response_status ? "HTTP " + m.response_status : "", m.last_error || ""].filter(Boolean).join(" - ")),
        h("td", null, ["failed", "canceled"].includes(m.status) ? btn(m, "retry") : null, ["pending", "failed"].includes(m.status) ? btn(m, "cancel") : null)))))));
  };
  status.addEventListener("change", () => act(listSlot, [], load));
  const deliver = h("button", { type: "button", class: "btn" }, t("outbox.deliver"));
  deliver.addEventListener("click", () => act(listSlot, [deliver], async () => {
    const r = await api("POST", "/api/v1/outbox/deliver");
    toast(t("outbox.delivered", { n: r.attempts }));
    await load();
  }));
  await load();
  return h("div", null,
    pageHead(t("nav.outbox"), t("const.kicker")),
    h("div", { class: "alert info" }, t("outbox.intro")),
    ...cards,
    h("section", { class: "card" },
      h("div", { class: "card-head" }, h("h2", null, t("outbox.messages")), h("div", { class: "inline" }, status, deliver)),
      listSlot, tableBox));
}

// "Синхронизировать всё" (2026-12-07): ulanish bo'yicha ma'lumotnomalar, keyin hujjatlar - serverdagi fon ishi
// (POST .../sync-all -> {job}, holati GET /onec/sync-all/{job}); oyna yopilsa ham ish davom etadi.
async function onecSyncAllDialog(src) {
  let alive = true;
  let changed = false;
  const close = () => { alive = false; overlay.remove(); document.removeEventListener("keydown", onKey); if (changed) { state.refs.clear(); render(); } };
  const onKey = (e) => { if (e.key === "Escape") close(); };
  const slot = h("div");
  const planBox = h("div", null, h("p", { class: "muted" }, t("common.loading")));
  const prog = h("div", { class: "onec-all-progress" });
  const out = h("div");
  const p2 = (n) => String(n).padStart(2, "0");
  const iso = (d) => `${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())}`;
  const today = new Date();
  const from = h("input", { type: "date", value: iso(new Date(today.getFullYear(), 0, 1)) });
  const to = h("input", { type: "date", value: iso(today) });
  const post = h("input", { type: "checkbox", checked: true });
  const checkBtn = h("button", { type: "button", class: "btn" }, t("onec.sync_check"));
  const runBtn = h("button", { type: "button", class: "btn primary", disabled: true }, t("onec.all_button"));
  const docMeta = (n) => (state.meta.documents || []).find((d) => d.name === n);
  const catLbl = (c) => { const m = (state.meta.catalogs || []).find((x) => x.name === c); return m ? lbl(m) : c; };
  const docLbl = (n) => { const d = docMeta(n); return d ? lbl(d) : n; };
  const defInputs = {}; // "Doc/Object" -> [[f, inp]]
  const defBoxes = {};  // "Doc/Object" -> element
  let plan = { catalogs: [], documents: [] };
  const defaults = () => {
    const out = {};
    for (const [k, list] of Object.entries(defInputs)) {
      const d = {};
      needWhole(list.map(([, i]) => i));
      for (const [f, inp] of list) {
        const v = rawValueOf(f, inp);
        if (v !== "" && v != null) d[f.name] = f.type === "int" ? Number(v) : v;
      }
      if (Object.keys(d).length) out[k] = d;
    }
    return out;
  };
  const showDefaults = (rep) => {
    const k = `${rep.document}/${rep.object}`;
    const box = defBoxes[k];
    const doc = docMeta(rep.document);
    if (!box || !doc) return;
    const keep = {}, half = new Map((defInputs[k] || []).filter(([, i]) => halfIn(i.el)).map((x) => [x[0].name, x]));
    for (const [f, inp] of defInputs[k] || []) { const v = rawValueOf(f, inp); if (v !== "" && v != null) keep[f.name] = v; }
    const names = Object.keys(rep.missing_fields || {});
    for (const n of [...Object.keys(keep), ...half.keys()]) if (!names.includes(n)) names.push(n);
    defInputs[k] = names.map((n) => doc.header.find((f) => f.name === n)).filter(Boolean)
      .map((f) => half.get(f.name) || [f, input(f, keep[f.name] ?? (rep.constant_defaults || {})[f.name] ?? "", { label: lbl(f) })]);
    box.replaceChildren(...(defInputs[k].length ? [h("p", { class: "small muted" }, t("onec.all_defaults")),
      h("div", { class: "form-grid" }, defInputs[k].flatMap(([f, inp]) => [h("label", null, lbl(f)), inp.el]))] : []));
  };
  const drawPlan = () => {
    if (!plan.catalogs.length && !plan.documents.length) { planBox.replaceChildren(h("div", { class: "alert warn" }, t("onec.all_empty"))); return; }
    planBox.replaceChildren(
      plan.catalogs.length ? h("p", { class: "small" }, h("b", null, t("onec.all_catalogs") + ": "), plan.catalogs.map(catLbl).join(", ")) : null,
      plan.documents.length ? h("div", null, h("p", { class: "small" }, h("b", null, t("onec.all_documents") + ":")),
        h("ul", { class: "onec-all-docs" }, plan.documents.map((d) => {
          const k = `${d.document}/${d.object}`;
          defBoxes[k] = h("div", { class: "onec-dsync-defaults" });
          return h("li", null, h("span", null, docLbl(d.document), " ", h("span", { class: "muted" }, "← " + onecObjectLabel(d.object))), defBoxes[k]);
        }))) : null);
  };
  const report = (job) => {
    const catRows = (job.catalogs || []).map((r) => h("tr", null, [catLbl(r.catalog), r.read, r.created, r.updated, r.unchanged, r.skipped_count].map((v, i) => h("td", { class: i ? "num" : null }, String(v)))));
    const docRows = (job.documents || []).map((r) => h("tr", null,
      h("td", null, docLbl(r.document), h("div", { class: "muted small" }, onecObjectLabel(r.object))),
      ...[r.read, r.existing, r.new, job.dry_run ? r.ready : r.created, job.dry_run ? "" : r.posted, r.errors_count + (r.not_posted || 0)].map((v) => h("td", { class: "num" }, String(v))),
      h("td", { class: "small" }, r.error ? h("span", { class: "onec-dsync-err" }, r.error) : "",
        !r.error && (r.errors || []).length ? h("details", null, h("summary", null, t("onec.dsync_errors_list", { n: r.errors_count })),
          h("ul", { class: "small" }, r.errors.map((e) => h("li", null, `${e.number} ${wall(e.date)}: ${e.error}`)))) : "",
        (r.post_errors || []).length ? h("details", null, h("summary", null, t("onec.all_not_posted", { n: r.not_posted })),
          h("ul", { class: "small" }, r.post_errors.map((d) => h("li", null, h("a", { href: `#/document/${enc(r.document)}/${enc(d.id)}` }, `${d.number} ${wall(d.date)}`), ": " + d.post_error)))) : "")));
    return [
      catRows.length ? h("div", { class: "table-wrap" }, h("table", { class: "grid" },
        h("thead", null, h("tr", null, [t("onec.sync_catalog"), t("onec.sync_read"), t("onec.sync_created"), t("onec.sync_updated"), t("onec.sync_unchanged"), t("onec.sync_skipped")].map((c) => h("th", null, c)))),
        h("tbody", null, catRows))) : null,
      docRows.length ? h("div", { class: "table-wrap" }, h("table", { class: "grid" },
        h("thead", null, h("tr", null, [t("onec.all_col_doc"), t("onec.all_col_in1c"), t("onec.all_col_existing"), t("onec.all_col_new"),
          job.dry_run ? t("onec.all_col_ready") : t("onec.sync_created"), job.dry_run ? "" : t("onec.all_col_posted"), t("onec.all_col_errors"), ""].map((c) => h("th", null, c)))),
        h("tbody", null, docRows))) : null,
    ].filter(Boolean);
  };
  const progress = (job) => {
    const frac = job.steps ? Math.min(1, (job.step + (job.current_total ? job.current_done / job.current_total : 0)) / job.steps) : 0;
    prog.replaceChildren(
      h("div", { class: "onec-all-bar" }, h("div", { style: `width:${Math.round(frac * 100)}%` })),
      h("p", { class: "small muted" }, job.state === "running"
        ? t("onec.all_running", { step: Math.min(job.step + 1, job.steps), steps: job.steps, cur: job.current || "" }) + (job.current_total ? ` (${job.current_done}/${job.current_total})` : "")
        : ""));
  };
  const runJob = (dry) => act(slot, [checkBtn, runBtn], async () => {
    out.replaceChildren();
    const { job: id } = await api("POST", `/api/v1/onec/sources/${enc(src.name)}/sync-all`,
      { from: dateVal(from, t("doc.filter_from")), to: dateVal(to, t("doc.filter_to")), defaults: defaults(), post: post.checked, dry_run: dry });
    if (!dry) changed = true;
    let job;
    for (;;) {
      job = await api("GET", `/api/v1/onec/sync-all/${enc(id)}`);
      if (!alive) return;
      progress(job);
      out.replaceChildren(...report(job));
      if (job.state !== "running") break;
      await new Promise((res) => setTimeout(res, 700));
    }
    prog.replaceChildren();
    out.prepend(job.state === "failed" ? h("div", { class: "alert err" }, t("onec.all_failed", { err: job.error }))
      : h("div", { class: "alert " + (dry ? "info" : "ok") }, dry ? t("onec.sync_checked") : t("onec.all_done")));
    for (const r of job.documents || []) showDefaults(r);
    canRun = job.state === "done";
  });
  let canRun = false;
  checkBtn.addEventListener("click", async () => { canRun = false; await runJob(true); runBtn.disabled = !canRun; });
  runBtn.addEventListener("click", async () => { await runJob(false); runBtn.disabled = true; });
  for (const el of [from, to]) el.addEventListener("change", () => { canRun = false; runBtn.disabled = true; });
  const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
    h("div", { class: "card choose-list onec-sync-dialog" },
      h("div", { class: "card-head" }, h("h2", null, t("onec.all_title", { name: lbl(src) })), h("button", { type: "button", class: "icon-btn", onclick: close }, "✕")),
      h("p", { class: "muted small" }, t("onec.all_hint")),
      h("div", { class: "onec-fill-filter" }, from, h("span", null, "—"), to),
      planBox,
      h("label", { class: "inline onec-dsync-post" }, post, " " + t("onec.dsync_post")),
      h("div", { class: "form-actions" }, checkBtn, runBtn),
      h("p", { class: "muted small" }, t("onec.all_bg")),
      slot, prog, out));
  document.addEventListener("keydown", onKey);
  document.body.append(overlay);
  try {
    plan = await api("GET", `/api/v1/onec/sources/${enc(src.name)}/sync-plan`);
    drawPlan();
  } catch (err) { setError(slot, err); }
}

const aiChat = { messages: [], busy: false, open: false };

// aiRichText - model javobini xavfsiz tugunlarga aylantiradi: qatorlar, **qalin**, [matn](#/yo'l) havolalari.
function aiRichText(text) {
  const frag = document.createDocumentFragment();
  const inline = (line, into) => {
    const re = /\*\*([^*]+)\*\*|\[([^\]]+)\]\((#\/[^)\s]*)\)/g;
    let last = 0, m;
    while ((m = re.exec(line))) {
      if (m.index > last) into.append(line.slice(last, m.index));
      if (m[1] !== undefined) into.append(h("b", null, m[1]));
      else into.append(h("a", { href: m[3] }, m[2]));
      last = re.lastIndex;
    }
    if (last < line.length) into.append(line.slice(last));
  };
  for (const line of String(text || "").split("\n")) {
    const li = /^\s*(?:[-*•]|\d+[.)])\s+(.*)$/.exec(line);
    const el = h("div", { class: li ? "ai-li" : "ai-line" });
    inline(li ? "• " + li[1] : line, el);
    if (!line.trim()) el.className = "ai-gap";
    frag.append(el);
  }
  return frag;
}

// aiActionCard — SI tayyorlagan amal (2026-12-08): nima qilinadi, "Tasdiqlash" / "Bekor qilish". Tasdiqlangach
// odatdagi API orqali bajariladi; natija (havola yoki xato) shu kartochkada qoladi.
function aiActionCard(it, redraw) {
  const what = it.kind === "processor" ? t("ai.act_processor", { name: it.title || it.object })
    : t("ai.act_create", { name: it.title || it.object });
  const box = h("div", { class: "ai-action " + it.status });
  box.append(h("div", { class: "ai-action-head" }, h("b", null, what), it.summary ? h("span", { class: "muted small" }, " " + it.summary) : null));
  if (it.status === "pending") {
    const slot = h("div");
    const yes = h("button", { type: "button", class: "btn primary small" }, t("ai.act_confirm"));
    const no = h("button", { type: "button", class: "btn small" }, t("ai.act_cancel"));
    const decide = (d) => act(slot, [yes, no], async () => {
      const r = await api("POST", `/api/v1/ai/actions/${enc(it.id)}/${d}`);
      Object.assign(it, r);
      if (r.status === "done") state.refs.clear();
      redraw();
    });
    yes.addEventListener("click", () => decide("confirm"));
    no.addEventListener("click", () => decide("cancel"));
    box.append(slot, h("div", { class: "inline" }, yes, no));
  } else {
    const p = h("p", { class: "small" }, t("ai.act_st_" + it.status));
    if (it.link) p.append(" ", h("a", { href: it.link }, t("ai.act_open")));
    if (it.error) p.append(h("span", { class: "muted" }, " - " + it.error));
    box.append(p);
  }
  return box;
}

function mountAIChat() {
  const on = !!(state.meta.me && state.meta.me.ai);
  let btn = document.getElementById("ai-fab");
  let panel = document.getElementById("ai-panel");
  if (!on) { if (btn) btn.remove(); if (panel) panel.remove(); return; }
  if (btn) return;
  const log = h("div", { class: "ai-log" });
  const input = h("textarea", { rows: "2", placeholder: t("ai.placeholder") });
  const send = h("button", { type: "button", class: "btn primary" }, t("ai.send"));
  const clear = h("button", { type: "button", class: "btn", title: t("ai.new_chat") }, "↺");
  const close = h("button", { type: "button", class: "btn", "aria-label": t("common.close") }, "✕");
  panel = h("div", { id: "ai-panel", class: "ai-panel", hidden: true },
    h("div", { class: "ai-head" }, h("b", null, t("nav.ai_chat")), h("span", { class: "ai-head-btns" }, clear, close)),
    log,
    h("div", { class: "ai-input" }, input, send));
  btn = h("button", { id: "ai-fab", type: "button", class: "ai-fab", title: t("nav.ai_chat"), "aria-label": t("nav.ai_chat") }, "AI");
  const draw = () => {
    log.replaceChildren();
    if (!aiChat.messages.length) log.append(h("p", { class: "muted" }, t("ai.empty")));
    for (const m of aiChat.messages) {
      const bubble = h("div", { class: "ai-msg " + (m.role === "user" ? "ai-user" : m.error ? "ai-err" : "ai-bot") });
      if (m.role === "user") bubble.textContent = m.text;
      else bubble.append(...[aiRichText(m.text), errTech(m.err)].filter(Boolean));
      for (const st of m.steps || []) {
        let q = "", head;
        if (st.tool === "run_query") {
          q = (st.input && st.input.query) || "";
          head = st.error ? t("ai.step_query_err") : t("ai.step_query", { n: st.summary || "0" });
        } else if (st.tool === "describe_data") {
          q = st.input && st.input.sources ? st.input.sources.join(", ") : "";
          head = t("ai.step_describe");
        } else {
          // 2026-12-08: ishlov asbobi (proc_<Nom>) yoki create_draft - nomi va argumentlari.
          const pname = st.tool.startsWith("proc_") ? st.tool.slice(5) : "";
          const pm = pname && (state.meta.processors || []).find((x) => x.name === pname);
          const tname = pm ? lbl(pm) : st.tool === "create_draft" ? t("ai.draft") : st.tool;
          head = t(st.error ? "ai.step_tool_err" : "ai.step_tool", { name: tname });
          try { q = JSON.stringify(st.input, null, 1); } catch { q = ""; }
        }
        bubble.append(h("details", { class: "ai-step" + (st.error ? " err" : "") }, h("summary", null, head),
          q ? h("pre", null, q) : null, st.error ? h("p", null, st.error) : null));
      }
      for (const it of m.actions || []) bubble.append(aiActionCard(it, draw));
      if (m.truncated) bubble.append(h("p", { class: "muted" }, t("ai.truncated")));
      log.append(bubble);
    }
    if (aiChat.busy) log.append(h("div", { class: "ai-msg ai-bot muted" }, t("ai.thinking")));
    log.scrollTop = log.scrollHeight;
    send.disabled = aiChat.busy;
  };
  const submit = async () => {
    const text = input.value.trim();
    if (!text || aiChat.busy) return;
    input.value = "";
    aiChat.messages.push({ role: "user", text });
    aiChat.busy = true;
    draw();
    try {
      const history = aiChat.messages.filter((m) => !m.error).map((m) => ({ role: m.role, text: m.text }));
      const r = await api("POST", "/api/v1/ai/chat", { lang: i18n.lang, messages: history });
      aiChat.messages.push({ role: "assistant", text: r.text || t("ai.no_answer"), steps: r.steps, actions: r.actions, truncated: r.truncated, error: !r.text });
    } catch (err) {
      aiChat.messages.push({ role: "assistant", text: errText(err), err, error: true });
    }
    aiChat.busy = false;
    draw();
    input.focus();
  };
  send.addEventListener("click", submit);
  input.addEventListener("keydown", (e) => { if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); submit(); } });
  clear.addEventListener("click", () => { aiChat.messages = []; draw(); });
  const toggle = (open) => { aiChat.open = open; panel.hidden = !open; btn.hidden = open; if (open) { draw(); input.focus(); } };
  btn.addEventListener("click", () => toggle(true));
  close.addEventListener("click", () => toggle(false));
  document.body.append(btn, panel);
}

// Ketma-ketlikni tiklash (2026-12-01; 1C "Восстановление последовательности"): orqa sana bilan
// o'tkazilgan hujjatdan keyingi hujjatlarni qayta o'tkazish (FIFO tannarx). Faqat admin.
// docReasons - ötmagan (yoki keçikkan) hujjatlar: havola va oddiy tildagi sababi (explainError); 50 tadan ortiği çizilmaydi.
function docReasons(list) {
  const link = (f) => h("a", { href: `#/document/${enc(f.doc)}/${enc(f.id)}` },
    [lbl(metaOf("documents", f.doc)), f.number, wall(f.period)].filter(Boolean).join(" · "));
  return Promise.all(list.slice(0, 50).map(async (f) => {
    const why = await apiError(f);
    return h("div", { class: "repost-item" }, h("p", null, link(f), ": ", h("span", { class: "group-reason" }, errText(why))), errTech(why));
  }));
}

// bulkPostView - qoralamalarni davr va tur böyiça ötkaziş (0.59; 1C «Проведение документов»). Avval sanaladi, keyin
// belgilangan turlar serverda, umumiy sana tartibida ötadi; sahifa yopilsa ham iş davom etadi va natijasi keyin körinadi.
async function bulkPostView() {
  const today = nowLocalInput().slice(0, 10);
  const from = h("input", { type: "date", value: today.slice(0, 8) + "01" });
  const to = h("input", { type: "date", value: today });
  const find = h("button", { type: "button", class: "btn" }, t("bulkpost.find"));
  const slot = h("div"), pick = h("div"), out = h("div");
  const range = () => { const a = dateVal(from, t("doc.filter_from")), b = dateVal(to, t("doc.filter_to")); return { ...(a ? { from: a } : {}), ...(b ? { to: b } : {}) }; };
  const showResult = async (job) => {
    const r = job.result || {};
    const say = (key, n) => (n ? t(key, { n }) : null);
    const why = job.state === "failed" ? await apiError(job) : null;
    const sum = [say("doc.group_ok_post", r.posted), say("doc.group_skip_post", r.skipped), say("doc.group_failed_post", r.failed)].filter(Boolean).join(", ") || t("bulkpost.none");
    out.replaceChildren(h("div", { id: "bulkpost-result", class: "alert " + (why || r.failed ? "err" : job.state === "canceled" ? "warn" : "info") },
      h("p", { class: "muted" }, t("repost.last", { date: localTime(job.finished) })),
      h("p", null, h("strong", null, sum), job.state === "canceled" ? " · " + t("bulkpost.canceled") : ""),
      why ? [h("p", null, errText(why)), errTech(why)] : null, await docReasons(r.failed_list || [])));
  };
  const watch = async (id) => {
    const bar = h("div", { class: "onec-all-progress" });
    const cancel = h("button", { type: "button", class: "btn" }, t("processor.cancel"));
    cancel.addEventListener("click", () => act(slot, [cancel], () => api("POST", `/api/v1/background/${enc(id)}/cancel`, {})));
    pick.replaceChildren();
    find.disabled = true;
    out.replaceChildren(h("section", { class: "card", id: "bulkpost-running" }, h("p", null, t("bulkpost.running")), bar, h("div", { class: "form-actions" }, cancel)));
    for (;;) {
      let job;
      try { job = await api("GET", `/api/v1/background/${enc(id)}`); } catch (err) { setError(slot, err); break; }
      if (job.state !== "running") { await showResult(job); break; }
      const frac = job.total ? Math.min(1, job.done / job.total) : 0;
      bar.replaceChildren(h("div", { class: "onec-all-bar" + (job.total ? "" : " indeterminate") }, h("div", { style: `width:${job.total ? Math.round(frac * 100) : 100}%` })),
        h("p", { class: "small muted" }, job.total ? t("processor.bg_progress", { done: job.done, total: job.total }) : ""));
      await new Promise((res) => setTimeout(res, 700));
      if (!bar.isConnected) return; // boşqa sahifaga ötilgan: iş serverda davom etadi
    }
    find.disabled = false;
  };
  find.addEventListener("click", () => act(slot, [find], async () => {
    const picked = range(); // sanalgan davr: keyin (sanoq ketayotganda ham) özgartirilgan sana tugmaga taʼsir qilmasin
    const list = (await api("POST", "/api/v1/bulk-post", { ...picked, dry_run: true })).documents.filter((d) => d.drafts);
    const sel = new Set();
    const run = h("button", { type: "button", class: "btn primary" });
    const pickHint = h("p", { class: "muted small" }, t("bulkpost.select"));
    const boxes = list.map((d) => h("input", { type: "checkbox", "aria-label": metaLbl("documents", d.name) }));
    const sync = () => {
      const n = list.filter((d) => sel.has(d.name)).reduce((a, d) => a + d.drafts, 0);
      run.textContent = t("bulkpost.run", { n });
      run.disabled = !n;
      pickHint.hidden = !!n;
    };
    boxes.forEach((b, i) => b.addEventListener("change", () => { if (b.checked) sel.add(list[i].name); else sel.delete(list[i].name); sync(); }));
    const all = h("input", { type: "checkbox", "aria-label": t("bulkpost.all") });
    all.addEventListener("change", () => boxes.forEach((b) => { if (b.checked !== all.checked) { b.checked = all.checked; b.dispatchEvent(new Event("change")); } }));
    run.addEventListener("click", () => act(slot, [run], async () => {
      watch((await api("POST", "/api/v1/bulk-post", { ...picked, documents: [...sel] })).job);
    }));
    sync();
    out.replaceChildren();
    pick.replaceChildren(!list.length ? h("section", { class: "card" }, h("p", { class: "muted" }, t("bulkpost.none"))) : h("section", { class: "card" },
      h("table", { class: "grid" }, h("thead", null, h("tr", null, h("th", null, all), h("th", null, t("bulkpost.type")), h("th", { class: "num" }, t("bulkpost.drafts")))),
        h("tbody", null, list.map((d, i) => h("tr", null, h("td", null, boxes[i]), h("td", null, metaLbl("documents", d.name)), h("td", { class: "num" }, String(d.drafts)))))),
      h("div", { class: "form-actions" }, run), pickHint));
  }));
  const last = (await api("GET", "/api/v1/background")).find((j) => j.kind === "bulk_post");
  const root = h("div", null, pageHead(t("nav.bulkpost"), t("const.kicker")), slot,
    h("section", { class: "card" }, h("p", { class: "muted" }, t("bulkpost.hint")),
      formGrid([[t("bulkpost.from"), from], [t("bulkpost.to"), to]]), h("div", { class: "form-actions" }, find)),
    pick, out);
  if (last && last.state === "running") watch(last.id);
  else if (last) await showResult(last);
  return root;
}

// repostGroups - buzilgan guruhlar (`sequence_by`, masalan "Ombor: Asosiy"): faqat şularga boğliq hujjatlar qayta ötkaziladi.
function repostGroups(s) {
  const keys = s.sequence_keys || [];
  if (!keys.length) return null;
  const names = new Set(keys.map((k) => {
    const reg = (state.meta.registers || []).find((r) => r.name === k.register) || { name: k.register, dimensions: [] };
    return k.dims.map((d) => `${lbl((reg.dimensions || []).find((f) => f.name === d.name) || { name: d.name })}: ${d.title ?? t("cfg.empty_group")}`).join(", ") || lbl(reg);
  }));
  const rest = s.sequence_keys_total - keys.length;
  return h("div", { id: "repost-groups" }, h("div", null, t("repost.groups")),
    h("ul", null, [...names].map((n) => h("li", null, n)), rest > 0 ? h("li", null, t("repost.groups_more", { n: rest })) : null),
    h("div", { class: "small" }, t("repost.groups_hint")));
}

async function repostView() {
  const st = await api("GET", "/api/v1/repost");
  const inp = h("input", { type: "datetime-local", step: "1" });
  inp.value = toLocalInput(st.sequence_from || "");
  const slot = h("div");
  const out = h("div");
  const to = h("input", { type: "date", id: "repost-to", value: routeQuery().get("to") || "" }); // oy yopiş xatosidan havola
  const all = h("input", { type: "checkbox", id: "repost-all" });
  // Belgini qayta ötkazmasdan olib taşlaş: sabab majburiy, izi (kim, qaçon, nega) şu yerda qoladi.
  const why = h("textarea", { rows: 2, maxlength: 500, id: "repost-clear-why" });
  const clear = h("button", { type: "button", class: "btn" }, t("repost.clear"));
  const cleared = h("p", { class: "muted small", id: "repost-cleared" });
  const clearBox = h("details", { id: "repost-clear" }, h("summary", null, t("repost.clear_title")),
    h("p", { class: "muted small" }, t("repost.clear_hint")), formGrid([[t("repost.clear_why"), why]]), h("div", { class: "form-actions" }, clear));
  const run = h("button", { type: "button", class: "btn primary" }, t("repost.run"));
  const cont = h("button", { type: "button", class: "btn" }, t("repost.continue"));
  const status = h("div", { id: "repost-status" });
  const drawStatus = (s) => {
    status.replaceChildren(...[
      s.sequence_from ? h("div", { class: "alert warn" }, t("repost.broken", { date: wall(s.sequence_from) }), repostGroups(s)) : h("p", null, t("repost.ok")),
      s.pending ? h("div", { class: "alert warn" }, t("repost.pending", { n: s.pending })) : null,
    ].filter(Boolean));
    clearBox.hidden = !s.sequence_from || !!s.pending;
    const c = s.cleared;
    cleared.hidden = !c;
    if (c) cleared.textContent = t("repost.cleared", { at: localTime(c.at), user: c.user || "-", date: wall(c.from), reason: c.reason });
  };
  drawStatus(st);
  const buttons = (pending, running) => { cont.hidden = running || !pending; run.hidden = running || !!pending; };
  buttons(st.pending, st.running);
  // Töxtagan sanagaça navbat: çegarasi maydonda turadi, «Davom etiş» uni uzaytira oladi (böş - oxirigaça).
  let bound = null;
  const setBound = (s) => {
    bound = (s.pending && s.to) || null;
    if (bound) to.value = String(bound).slice(0, 10);
  };
  setBound(st);
  const show = async (res) => {
    const late = res.late || [];
    const failed = res.failed_list || [];
    const [failedEls, lateEls] = await Promise.all([docReasons(failed), docReasons(late)]);
    const stuck = failed.some((f) => f.posted); // bekor bölmagan hujjat: ötkazilgan holda qolgan
    out.replaceChildren(...[
      res.at ? h("p", { class: "muted" }, t("repost.last", { date: localTime(res.at) })) : null,
      res.done ? h("div", { class: "alert info" }, t(res.to ? "repost.done_to" : "repost.done", { n: res.reposted, date: res.to ? wallDate(res.to) : "" })) : !failed.length ? null : h("div", { class: "alert err", id: "repost-failed" },
        h("p", null, stuck ? t("repost.unpost_failed") : t("repost.stopped", { n: res.pending })),
        failedEls),
      // Öz sanasida qoldiq yetmagani uçun oxirida ötkazilganlar: ötkazilgan, lekin vaqtini tekşiriş kerak.
      late.length ? h("div", { class: "alert warn", id: "repost-late" },
        h("p", null, t("repost.late", { n: late.length })),
        lateEls) : null,
    ].filter(Boolean));
  };
  const go2 = (make) => act(slot, [run, cont], async () => {
    const body = make();
    // Sana böş bölsa boşlanişi - buzilgan joy; u ham yöq bölsa qayerdan boşlaş nomaʼlum (holat sahifa oçilgaç özgargan bölişi mumkin).
    if (!body.continue && !body.from && !(await api("GET", "/api/v1/repost")).sequence_from) throw Object.assign(new Error(t("repost.need_from")), { el: inp });
    const res = await api("POST", "/api/v1/repost", body);
    await show(res);
    showRepostNotice();
    buttons(res.pending, false);
    const now = await api("GET", "/api/v1/repost");
    drawStatus(now); // eski holat natijaga zid bölib qolmasin
    setBound(now);
    if (res.done && res.to && now.sequence_from) { // sanagaça tugadi: keyingi bosiş qolganini hisoblaydi, şu davrni emas
      inp.value = toLocalInput(now.sequence_from);
      to.value = "";
    }
  });
  const till = () => dateVal(to, t("repost.to"));
  run.addEventListener("click", () => go2(() => {
    const from = dateVal(inp, t("repost.from"));
    return { ...(from ? { from: fromLocalInput(from) } : {}), ...(till() ? { to: to.value } : {}), ...(all.checked ? { all: true } : {}) };
  }));
  cont.addEventListener("click", () => go2(() => { const v = till(); return { continue: true, ...(bound ? { to: v } : {}) }; }));
  clear.addEventListener("click", () => act(slot, [clear], async () => {
    if (!why.value.trim()) { why.focus(); throw emptyField(t("repost.clear_why")); }
    drawStatus(await api("POST", "/api/v1/repost/clear", { reason: why.value }));
    why.value = "";
    clearBox.open = false;
    showRepostNotice();
  }));
  // Oxirgi natija bazada qoladi: sahifa yopilgan yoki hujjatga ötib qaytilgan bölsa ham röyxat yöqolmaydi.
  const last = st.last;
  if (!st.running && last && ((last.late || []).length || (last.failed_list || []).length)) await show(Object.assign({}, last, { pending: st.pending }));
  const root = h("div", null,
    pageHead(t("nav.repost"), t("const.kicker")),
    slot,
    st.running ? h("section", { class: "card", id: "repost-running" }, h("div", { class: "alert info" }, t("repost.running"))) : h("section", { class: "card" },
      h("p", { class: "muted" }, t("repost.hint")),
      status,
      formGrid([[t("repost.from"), inp], [t("repost.to"), to], [t("repost.all"), h("div", null, all)]]),
      h("p", { class: "muted small" }, t("repost.to_hint")),
      h("p", { class: "muted small" }, t("repost.all_hint")),
      h("div", { class: "form-actions" }, run, cont),
      clearBox, cleared),
    out);
  if (st.running) { // boşqa sahifada boşlangan: tugagaç natija körsatiladi
    const poll = setInterval(async () => {
      if (!root.isConnected) { clearInterval(poll); return; }
      try {
        if ((await api("GET", "/api/v1/repost")).running) return;
        clearInterval(poll);
        root.replaceWith(await repostView());
        showRepostNotice();
      } catch (_) { /* keyingi urinişda */ }
    }, 1500);
  }
  return root;
}

// showRepostNotice — ketma-ketlik buzilgan bo'lsa admin uchun eslatma; qayta ötkaziş ketayotganda esa hammaga: şu payt ötkaziş
// va bekor qiliş rad etiladi (0.59). Navbat töxtab turganda ham hammaga: qoldiqlar töliq emas (0.62, state.repostStopped). Boşlanişi va tugaşi jonli hodisa (`repost`) bilan keladi, uzilgan bölsa - qayta söraş.
let repostNoticeTimer = 0;
async function showRepostNotice() {
  clearTimeout(repostNoticeTimer);
  let box = document.getElementById("repost-notice");
  if (!box) {
    box = h("div", { id: "repost-notice", class: "storage-notice notice" });
    box.hidden = true;
    document.getElementById("storage-notice").after(box);
  }
  try {
    const st = await api("GET", "/api/v1/repost");
    state.repostStopped = !st.running && st.pending > 0;
    if (st.running) {
      box.replaceChildren(h("span", null, t("repost.paused")));
      box.hidden = false;
      repostNoticeTimer = setTimeout(showRepostNotice, 5000);
      return;
    }
    if (!(state.meta.me || {}).admin) {
      box.replaceChildren(h("span", null, st.pending ? t("repost.stopped_user", { n: st.pending }) : ""));
      box.hidden = !st.pending;
      return;
    }
    if (!st.sequence_from && !st.pending) { box.hidden = true; return; }
    box.replaceChildren(h("span", null, st.pending ? t("repost.pending", { n: st.pending }) : t("repost.broken", { date: wall(st.sequence_from) })),
      h("a", { class: "btn", href: "#/repost" }, t("nav.repost")));
    box.hidden = false;
  } catch (e) {
    box.hidden = true; // ixtiyoriy eslatma
  }
}

// Konstantalar sahifasi (2026-12-01): har konstanta — bitta maydon; bo'sh qoldirilgani tozalanadi (null).
async function constantsView() {
  const st = await api("GET", "/api/v1/constants");
  // Havola qilgan obyekti körinmaydigan konstanta (öçiq opsiya yoki ruxsat yöq) sahifani yiqitmaydi - faqat özi çiqmaydi.
  const groups = { catalog: "catalogs", document: "documents", chart: "charts" };
  const fields = (state.meta.constants || []).filter((f) => !groups[f.ref_kind] || (state.meta[groups[f.ref_kind]] || []).some((x) => x.name === f.ref_name));
  await preloadRefs(fields);
  const readonly = (state.meta.me || {}).admin === false; // saqlaş faqat administratorga (PUT /constants)
  const inputs = fields.map((f) => [f, input(f, st.values[f.name] ?? undefined, { disabled: readonly })]);
  const slot = h("div");
  slot.locate = locateIn("constants", "constants", inputs);
  const buttons = [];
  const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
  save.addEventListener("click", () => act(slot, buttons, async () => {
    const values = Object.fromEntries(inputs.map(([f, i]) => [f.name, i.blank() ? null : i.get()]));
    await api("PUT", "/api/v1/constants", { values, version: st.version });
    toast(t("common.saved"));
    render();
  }));
  buttons.push(save);
  return h("div", null,
    pageHead(t("nav.constants"), t("const.kicker")),
    readonly ? h("div", { class: "alert info" }, t("const.readonly")) : null,
    slot,
    h("section", { class: "card" }, formGrid(inputs.map(([f, i]) => [lbl(f), i.el])), readonly ? null : h("div", { class: "form-actions" }, save)));
}

// hooks (2026-12-01): {defaults: {maydon: qiymat} — yangi qator uchun konstantalardan,
// onChange(maydon, qatorInputlari) — `on_change` e'lon qilingan ustun o'zgarganda}.
// colResizer - ustun sarlavhasining öng çetidagi tutqiç: sichqonça bilan sudrab kenglik.
function colResizer(th, onMove, onDone) {
  const grip = h("span", { class: "col-grip", title: "↔" });
  grip.addEventListener("mousedown", (e) => {
    e.preventDefault();
    e.stopPropagation();
    const x0 = e.clientX, w0 = th.getBoundingClientRect().width;
    const move = (ev) => onMove(Math.max(50, Math.round(w0 + ev.clientX - x0)));
    const up = () => { document.removeEventListener("mousemove", move); document.removeEventListener("mouseup", up); document.body.classList.remove("col-resizing"); onDone(); };
    document.body.classList.add("col-resizing");
    document.addEventListener("mousemove", move);
    document.addEventListener("mouseup", up);
  });
  grip.addEventListener("dblclick", (e) => { e.stopPropagation(); onMove(0); onDone(); }); // 0 - standart kenglik
  return grip;
}

// autoPick (2026-12-12): `pick:` e'lon qilinmagan tabel qismi uçun Подбор - birinçi ma'lumotnoma ustuni va miqdor
// ustuni (quantity/qty/miqdor/soni...) bo'lsa. Narx - ma'lumotnomada şu nomli son rekviziti bo'lsa; qoldiq - shu
// ma'lumotnomaga o'lçovi va şu nomli resursi bor qoldiq registridan. Topilmasa null (tugma çiqmaydi).
function autoPick(sec) {
  const fields = sec.fields || [];
  const item = fields.find((f) => f.type === "ref" && f.ref_kind === "catalog" && !f.formula);
  const qty = fields.find((f) => (f.type === "decimal" || f.type === "int") && !f.formula && /^(quantity|qty|count|amount_qty|miqdor|miqdori|soni|kol(ichestvo)?)$/i.test(f.name));
  if (!item || !qty) return null;
  const cat = (state.meta.catalogs || []).find((c) => c.name === item.ref_name);
  if (!cat) return null;
  const pick = { section: sec.name, item: item.name, quantity: qty.name, catalog: cat.name };
  const price = fields.find((f) => f.type === "decimal" && !f.formula && /^(price|narx|tsena)$/i.test(f.name));
  if (price && (cat.fields || []).some((c) => c.name === price.name && c.type === "decimal")) { pick.price = price.name; pick.price_from = price.name; }
  for (const r of state.meta.registers || []) {
    if (r.kind !== "balance") continue;
    const dim = (r.dimensions || []).find((d) => d.type === "ref" && d.ref_name === cat.name);
    const res = (r.resources || []).find((x) => x.name === qty.name);
    if (dim && res) { pick.balance = { register: r.name, dimension: dim.name, resource: res.name }; break; }
  }
  return pick;
}

// Ustun kengligi (2026-12-12): foydalanuvçi sudrab özgartiradi, brauzerda saqlanadi (hujjat va tabel qismi bo'yiça).
function colWidths(key) {
  try { return JSON.parse(localStorage.getItem("irmoq_colw:" + key) || "{}") || {}; } catch { return {}; }
}
function saveColWidths(key, m) {
  try { localStorage.setItem("irmoq_colw:" + key, JSON.stringify(m)); } catch { /* private rejim */ }
}
function setCellWidth(el, w) {
  for (const x of [el, ...el.querySelectorAll("input:not([type=hidden]):not([type=checkbox]), select, textarea")]) {
    if (!(x.matches && x.matches("input, select, textarea"))) continue;
    if (w) { x.style.minWidth = "0"; x.style.width = Math.max(40, w - 14) + "px"; } else { x.style.minWidth = ""; x.style.width = ""; }
  }
}

function sectionEditor(sec, rows, disabled, form, hooks = {}) {
  // Ustunlar tartibi — schema.form.sections[sec.name].columns bo'lsa shunga
  // ko'ra (2026-09-18, "Forma dizayneri"), hech qachon YASHIRMAYDI (tabel
  // qismi maydonlari saqlashda majburiy — qarang formSectionOrder izohi).
  const fields = formSectionOrder(sec.fields, form, sec.name);
  // auto_single (2026-12-06): yagona element bo'lgan ustun yashiriladi, agar barcha qatorlarda qiymat shu element
  // (yangi hujjatda bo'sh qatorlar ham); yangi qatorlarga o'zi qo'yiladi, saqlashda yuboriladi.
  const single = hooks.single || new Map();
  const hideK = new Set(fields.map((f, k) => {
    const id = single.get(f.name);
    const ok = id && rows.every((r) => r[f.name] === id || (hooks.isNew && (r[f.name] == null || r[f.name] === "")));
    return ok ? k : -1;
  }).filter((k) => k >= 0));
  // Qisqa matn (0.67; length 4 gaça: tabel kunlari "8", "ОТ") - tor ustun. Şundaylar köp bölsa jadval eniga suriladi, raqam va
  // birinçi ustun (xodim) joyida qoladi.
  const slim = fields.map((f) => f.type === "string" && f.length > 0 && f.length <= 4 && !f.multiline);
  const pinned = slim.filter(Boolean).length >= 8;
  const pinK = pinned ? fields.findIndex((f, k) => !hideK.has(k)) : -1; // qotiriladigan birinçi körinadigan ustun
  const entries = [];
  const tbody = h("tbody");
  const wKey = (hooks.docName || "") + "." + sec.name;
  const widths = colWidths(wKey);
  // Jami qatori (2026-12-01, 1C kabi): son ustunlari yig'indisi — aniq (BigInt), kiritilgan matndan;
  // noto'g'ri yozilgan katak hisobga olinmaydi (saqlashda baribir xato beradi).
  // Narx, kurs va foiz ustunlari yig'ilmaydi (1C'dagidek — ularning yig'indisi ma'nosiz).
  const noTotal = /price|rate|percent|pct|narx|kurs/i;
  const numIdx = fields.map((f, k) => ((f.type === "decimal" || f.type === "int") && !noTotal.test(f.name) ? k : -1)).filter((k) => k >= 0);
  const footCells = new Map(numIdx.map((k) => [k, h("td", { class: "num" + (k === pinK ? " pin" : "") })]));
  const recalc = () => {
    for (const k of numIdx) {
      const f = fields[k];
      const scale = f.type === "decimal" ? f.scale || 0 : 0;
      const vals = entries.map((e) => normNum(e.inputs[k].el.value))
        .filter((v) => /^-?\d+(\.\d+)?$/.test(v) && (v.split(".")[1] || "").length <= Math.max(scale, 0));
      footCells.get(k).textContent = vals.length ? fmtDec(decSum(vals, scale)) : "";
    }
  };
  // Şartli rang (2026-12-07, list_format: section): qator yoki ustun uslubi joriy qiymatlardan.
  const fmtRules = hooks.format || [];
  const paint = () => {
    if (!fmtRules.length) return;
    for (const e of entries) {
      const vals = Object.fromEntries(fields.map((f, i) => [f.name, rawValueOf(f, e.inputs[i])]));
      const hit = fmtRules.filter((x) => condsMet(x.when, vals, fields));
      for (const st of ListStylesUI) e.tr.classList.toggle("lf-" + st, hit.some((x) => !x.field && x.style === st));
      fields.forEach((f, i) => {
        const td = e.inputs[i].el.closest("td");
        if (td) for (const st of ListStylesUI) td.classList.toggle("lf-" + st, hit.some((x) => x.field === f.name && x.style === st));
      });
    }
  };
  tbody.addEventListener("input", recalc);
  tbody.addEventListener("change", recalc);
  tbody.addEventListener("input", paint);
  tbody.addEventListener("change", paint);
  const renumber = () => { entries.forEach((e, i) => { e.no.textContent = String(i + 1); }); recalc(); paint(); if (hooks.onEdit) hooks.onEdit(); };
  // Qator bo'shmi: yashirin (avtomatik) va hisoblanadigan ustunlar hisobga olinmaydi.
  const isBlank = (e) => e.inputs.every((x, j) => hideK.has(j) || fields[j].formula || x.blank());
  const add = (row) => {
    const no = h("td", { class: "num muted" });
    const defaults = (!row && hooks.defaults) || {};
    const inputs = fields.map((f, k) => {
      let v = row ? row[f.name] : defaults[f.name];
      if (hideK.has(k) && !disabled && (v == null || v === "")) v = single.get(f.name);
      // Hisoblanadigan ustun (2026-12-07, formula) - faqat o'qish, qiymatni server hisoblaydi.
      const inp = input(f, v, { disabled: disabled || !!f.formula, label: lbl(f) });
      if (f.formula) { inp.el.dataset.formula = "1"; inp.el.title = "= " + f.formula; }
      return inp;
    });
    const rowMap = new Map(fields.map((f, k) => [f.name, inputs[k]]));
    wireChoiceFilters(fields, rowMap);
    if (!disabled && hooks.onChange) {
      fields.forEach((f, k) => {
        if (hooks.watch && hooks.watch.has(f.name)) inputs[k].el.addEventListener("change", () => hooks.onChange(f.name, fields, rowMap));
      });
    }
    const tr = h("tr", null, no, inputs.map((i, k) => h("td", { hidden: hideK.has(k), class: [slim[k] ? "slim" : "", k === pinK ? "pin" : ""].join(" ").trim() || null }, i.el)));
    fields.forEach((f, k) => { if (widths[f.name]) setCellWidth(inputs[k].el, widths[f.name]); });
    const entry = { no, inputs, tr, rowMap };
    if (!disabled) {
      tr.append(h("td", null, h("button", {
        type: "button", class: "icon-btn", title: t("common.delete_row") + " (Ctrl+Delete)",
        onclick: () => removeEntry(entry),
      }, "✕")));
    }
    entries.push(entry);
    tbody.append(tr);
    renumber();
    return entry;
  };
  const removeEntry = (entry) => { entries.splice(entries.indexOf(entry), 1); entry.tr.remove(); renumber(); };
  // Klaviatura (B22, 2026-12-01, 1C kabi): Insert — yangi qator (oxiriga, birinchi katakka fokus),
  // Ctrl+Delete — joriy qatorni o'chirish (fokus keyingi, bo'lmasa oldingi qatorning shu ustuniga).
  const focusCell = (entry, k) => {
    if (!entry) return;
    const el = entry.inputs[Math.min(Math.max(k, 0), entry.inputs.length - 1)].el;
    (el.matches("input,select,textarea") ? el : el.querySelector("input,select,textarea") || el).focus();
  };
  if (!disabled) {
    tbody.addEventListener("keydown", (e) => {
      if (e.key === "Insert" && !e.ctrlKey && !e.shiftKey && !e.altKey) {
        e.preventDefault();
        focusCell(add(), 0);
        return;
      }
      // Enter - keyingi katak (oxirgi qatorning oxirida - yangi qator); ↑/↓ - qo'şni qatorning şu ustuni
      // (ma'lumotnoma tanlovi va röyxatlar özi işlatadi - ular hodisani to'xtatadi).
      if ((e.key === "Enter" || e.key === "ArrowDown" || e.key === "ArrowUp") && !e.ctrlKey && !e.altKey && !e.defaultPrevented &&
        e.target.matches("input:not([type=checkbox]):not([type=file]), select") && !(e.key !== "Enter" && e.target.tagName === "SELECT")) {
        const i = entries.findIndex((en) => en.tr.contains(e.target));
        if (i < 0) return;
        const k = entries[i].inputs.findIndex((inp) => inp.el.contains(e.target));
        const vis = fields.map((f, j) => j).filter((j) => !hideK.has(j) && !fields[j].formula);
        e.preventDefault();
        e.target.dispatchEvent(new Event("change", { bubbles: true }));
        if (e.key === "ArrowDown") { focusCell(entries[i + 1], k); return; }
        if (e.key === "ArrowUp") { focusCell(entries[i - 1], k); return; }
        const pos = vis.indexOf(k);
        if (e.shiftKey) {
          if (pos > 0) focusCell(entries[i], vis[pos - 1]);
          else if (i > 0) focusCell(entries[i - 1], vis[vis.length - 1]);
          return;
        }
        if (pos >= 0 && pos < vis.length - 1) focusCell(entries[i], vis[pos + 1]);
        else focusCell(entries[i + 1] || add(), vis[0]);
        return;
      }
      if (e.key === "Delete" && e.ctrlKey && !e.shiftKey && !e.altKey) {
        const i = entries.findIndex((en) => en.tr.contains(e.target));
        if (i < 0) return;
        e.preventDefault();
        const k = entries[i].inputs.findIndex((inp) => inp.el.contains(e.target));
        removeEntry(entries[i]);
        focusCell(entries[i] || entries[i - 1], k);
      }
    });
  }
  rows.forEach((r) => add(r));
  if (!rows.length && !disabled) add();

  const addBtn = disabled ? null : h("button", { type: "button", class: "btn", title: "Insert", onclick: () => focusCell(add(), 0) }, t("common.add_row"));
  // Jadvalni tozalaş (2026-12-12): barça qatorlar o'çiriladi, bitta bo'ş qator qoladi.
  const clearBtn = disabled ? null : h("button", {
    type: "button", class: "btn",
    onclick: () => {
      if (entries.every(isBlank)) return;
      if (!confirm(t("sec.confirm_clear", { name: secLbl(sec) }))) return;
      for (const en of entries.splice(0)) en.tr.remove();
      add();
      renumber();
    },
  }, t("sec.clear"));
  // Qatorlar keçikib qöşiladigan amallar (buferdan qöyiş, Excel, Подбор): saqlaş ularni kutadi, yiqilsa - saqlanmaydi.
  const jobs = new Set();
  const job = (p) => { const off = () => jobs.delete(p); jobs.add(p); p.then(off, off); return p; };
  const settled = async () => { while (jobs.size) await Promise.all(jobs); };
  // Подбор (2026-12-07, `pick:`): tanlangan elementlar qator sifatida oxiriga qo'shiladi.
  const pickBtn = disabled || !hooks.pick ? null : h("button", {
    type: "button", class: "btn",
    onclick: async () => {
      const picked = await pickDialog(hooks.pick);
      if (picked && picked.length) { await job(warmRefLabels(fields, picked).then(() => fireFilled(applyChange({ replace: false, rows: picked })))); toast(t("pick.added", { n: picked.length })); }
    },
  }, t("pick.button"));
  // Excel'dan to'ldirish (2026-12-01): qatorlar serverda tayyorlanadi (havolalar nom/kod bo'yicha), formaga qo'shiladi.
  const xlsBtn = disabled || !hooks.docName ? null : h("button", {
    type: "button", class: "btn",
    onclick: () => importDialog(fields, {
      title: t("import.fill_title", { name: secLbl(sec) }), submitLabel: t("import.fill"),
      onSubmit: (rows, dry, src) => job((async () => {
        try {
          const res = await postRows(`/api/v1/documents/${enc(hooks.docName)}/import-rows`, { section: sec.name, rows }, src);
          if (!res) return null;
          await warmRefLabels(fields, res.rows);
          for (let k = entries.length - 1; k >= 0; k--) {
            if (isBlank(entries[k])) { entries[k].tr.remove(); entries.splice(k, 1); }
          }
          const added = res.rows.map((r) => add(r));
          renumber();
          fireFilled(added);
          toast(t("import.filled", { n: res.rows.length }));
          return true;
        } catch (err) {
          return importErrors(err, fields, rows);
        }
      })()),
    }),
  }, t("import.from_excel"));
  // Buferdan qo'yish (2026-12-06, 1C 1-bosqich): 1C/Excel jadvalidan nusxa (TSV) - Ctrl+V jadval ichida yoki tugma.
  // Ustunlar birinchi qatordagi sarlavha (nom yoki sinonim) bo'yicha, bo'lmasa tartib bo'yicha; havolalar va sonlar
  // serverda (import-rows, partial): topilmagan qiymat qatorni rad etmaydi - katak belgilanadi, foydalanuvchi tuzatadi.
  const pasteSlot = h("div");
  const pasteText = async (text) => {
    const table = parseTSV(text);
    if (!table.length) return;
    const vis = fields.filter((_, k) => !hideK.has(k));
    const norm = (x) => String(x ?? "").trim().toLowerCase().replace(/\s+/g, " ");
    const namesOf = (f) => [f.name, lbl(f), ...Object.values(f.synonyms || {})].map(norm);
    const hits = table[0].map((c) => vis.find((f) => namesOf(f).includes(norm(c))) || null);
    let cols, data;
    if (hits.some(Boolean)) {
      cols = hits;
      data = table.slice(1);
    } else {
      data = table;
      // 1C jadvalidan nusxada birinchi ustun ko'pincha qator raqami (N): 1, 2, 3...
      const numbered = data.every((r, i) => norm(r[0]) === String(i + 1)) && (data[0] || []).length === vis.length + 1;
      cols = numbered ? [null, ...vis] : vis;
    }
    if (!cols.some(Boolean) || !data.length) throw new Error(t("paste.no_columns"));
    const rows = data.map((r) => Object.fromEntries(cols.map((f, i) => (f ? [f.name, r[i] ?? ""] : null)).filter(Boolean)));
    const res = await postRows(`/api/v1/documents/${enc(hooks.docName)}/import-rows`, { section: sec.name, rows, partial: true }, { formatted: true });
    if (!res) return; // savolga javob berilmadi - jadval özgarmaydi
    await warmRefLabels(fields, res.rows);
    for (let k = entries.length - 1; k >= 0; k--) {
      if (isBlank(entries[k])) { entries[k].tr.remove(); entries.splice(k, 1); }
    }
    const added = res.rows.map((r) => add(r));
    for (const e of res.errors || []) {
      const en = added[e.row - 1];
      const k = fields.findIndex((f) => f.name === e.field);
      if (!en || k < 0) continue;
      const td = en.inputs[k].el.closest("td");
      if (!td) continue;
      const f = fields[k];
      const src = String(rows[e.row - 1][e.field] ?? "").trim();
      td.classList.add("paste-err");
      if (f.type === "ref" && f.ref_kind === "catalog" && (e.code === "not_found" || e.code === "ambiguous")) {
        // Qo'yilgan matn ko'rinib tursin (tanlangan qiymat emas - placeholder): foydalanuvchi uni qidiradi yoki "+" bilan yaratadi.
        td.title = t(e.code === "ambiguous" ? "paste.ref_ambiguous" : "paste.ref_not_found", { value: src, name: metaLbl("catalogs", f.ref_name) });
        const txt = td.querySelector("input:not([type=hidden])");
        if (txt) txt.placeholder = src;
      } else {
        td.title = (src ? src + ": " : "") + (await importRowErr(e, f, rows)).message;
      }
    }
    renumber();
    fireFilled(added);
    const nErr = (res.errors || []).length;
    pasteSlot.replaceChildren(nErr
      ? h("div", { class: "alert err" }, t("paste.done", { n: added.length }), " ", t("paste.not_found", { n: nErr }))
      : "");
    toast(t("paste.done", { n: added.length }), nErr ? "err" : "ok");
  };
  const pasteRun = (text) => job(pasteText(text)).catch((err) => pasteSlot.replaceChildren(errorBox(err)));
  if (!disabled && hooks.docName) {
    tbody.addEventListener("paste", (e) => {
      const text = (e.clipboardData && e.clipboardData.getData("text/plain")) || "";
      if (!/[\t\n]/.test(text.replace(/[\r\n]+$/, ""))) return; // bitta katak - oddiy qo'yish
      e.preventDefault();
      pasteRun(text);
    });
  }
  const pasteBtn = disabled || !hooks.docName || !(navigator.clipboard && navigator.clipboard.readText) ? null : h("button", {
    type: "button", class: "btn", title: t("paste.hint"),
    onclick: async () => {
      let text = "";
      try { text = await navigator.clipboard.readText(); } catch (err) { pasteSlot.replaceChildren(errorBox(new Error(t("paste.denied")))); return; }
      pasteRun(text);
    },
  }, t("paste.button"));
  const el = h("section", { class: "card" },
    h("div", { class: "card-head" }, h("h2", null, secLbl(sec)), h("div", { class: "actions-bar" }, pickBtn, pasteBtn, xlsBtn, clearBtn, addBtn)),
    pasteSlot,
    h("div", { class: "table-wrap" },
      h("table", { class: "grid edit" + (pinned ? " pinned" : "") },
        h("thead", null, h("tr", null,
          h("th", { class: "num" }, "№"),
          fields.map((f, k) => {
            const th = h("th", { class: (isNum(f) ? "num " : slim[k] ? "slim " : "") + (k === pinK ? "pin " : "") + "col-rs", hidden: hideK.has(k) }, lbl(f));
            if (widths[f.name]) th.style.width = widths[f.name] + "px";
            if (!disabled) th.append(colResizer(th, (w) => {
              if (w) widths[f.name] = w; else delete widths[f.name];
              th.style.width = w ? w + "px" : "";
              for (const en of entries) setCellWidth(en.inputs[k].el, w);
            }, () => saveColWidths(wKey, widths)));
            return th;
          }),
          disabled ? null : h("th"))),
        tbody,
        numIdx.length ? h("tfoot", null, h("tr", { class: "sec-total" },
          h("td", { class: "muted" }, t("common.total")),
          fields.map((f, k) => footCells.get(k) || h("td", { hidden: hideK.has(k), class: k === pinK ? "pin" : null })),
          disabled ? null : h("td"))) : null)));
  recalc();

  // Butunlay bo'sh qator (masalan yangi hujjatdagi birinchi bo'sh qator)
  // yuborilmaydi; qisman to'ldirilgani — qator raqami bilan xato. missing (massiv) berilsa böş majburiy katak xato
  // emas - şu röyxatga qöşiladi (yarimta qoralama, draftGet).
  const get = (missing) => entries
    .filter((e) => !isBlank(e)) // yashirin (avtomatik) va hisoblanadigan ustun hisobga olinmaydi
    .map((e) => {
      try {
        // Hisoblanadigan ustun yuborilmaydi - server hisoblaydi (2026-12-07).
        const miss = (f, inp) => missing.push({ el: inp.el, place: placeText(sec, e.no.textContent, lbl(f)) });
        return Object.fromEntries(fields.map((f, i) => (f.formula ? null : [f.name, missing ? draftGet(f, e.inputs[i], miss) : e.inputs[i].get()])).filter(Boolean));
      } catch (err) {
        const x = new Error(t("errmsg.at_row", { section: secLbl(sec), row: e.no.textContent, what: err.cell || err.message }));
        x.el = err.el;
        throw x;
      }
    });
  // rawRows / setFormulaRows - jonli hisoblash uchun (2026-12-07): kiritilgan xom qiymatlar va server qaytargan
  // hisoblangan ustunlar (qatorlar tartibi bir xil; bo'sh qatorlar ham yuboriladi).
  const rawRows = (blank) => entries.map((e) => Object.fromEntries(fields.map((f, i) => [f.name, blank && blank(f) ? "" : rawValueOf(f, e.inputs[i])])));
  const setFormulaRows = (list) => {
    (list || []).forEach((vals, i) => {
      const e = entries[i];
      if (!e) return;
      for (const [k, v] of Object.entries(vals)) {
        const j = fields.findIndex((f) => f.name === k);
        if (j >= 0) setInputValue(fields[j], e.inputs[j], isBlank(e) ? "" : v);
      }
    });
  };
  if (!disabled && hooks.onEdit) {
    const fire = (ev) => { if (!(ev.target.closest && ev.target.closest("[data-formula]"))) hooks.onEdit(); };
    tbody.addEventListener("input", fire);
    tbody.addEventListener("change", fire);
  }
  // fireFilled - bir yöla qöşilgan qatorlar (Подбор, qöyiş, Excel): töldirilgan ustunlar uçun qölda kiritilgandagi on_change.
  // Tayyor kelgan qiymatlar saqlanadi, skript faqat böşlarini (narx, summa) töldiradi; böşi yöq qatorga sörov ketmaydi.
  const fireFilled = (list) => {
    if (!hooks.onChange || !hooks.watch) return;
    for (const e of list || []) {
      const shown = fields.filter((f, k) => !hideK.has(k) && !f.formula);
      const keep = new Set(shown.filter((f) => !e.rowMap.get(f.name).blank()).map((f) => f.name));
      if (keep.size === shown.length) continue;
      for (const f of shown) if (keep.has(f.name) && hooks.watch.has(f.name)) hooks.onChange(f.name, fields, e.rowMap, keep);
    }
  };
  // was - {rows, entries, first}: sörov yuborilgandagi qatorlar. Qatorlar soni özgarmasa kataklar joyida yangilanadi (fokus va
  // foydalanuvçi şu orada yozgani saqlanadi). first - javobsiz qolgan birinçi sörovdagi kataklar (qator -> qiymatlar): undan keyin
  // yozilgani va qöşilgan qator ham foydalanuvçiniki. canApply - false: qatorlar örnida emas, natija eskirgan. loses - qayta
  // söralgan natija jadvalni butunlay almaştiradi va foydalanuvçi yozgani unda yöq yoki u öçirgan (tozalagan) qator qaytardi.
  const rowsKept = (was) => was.entries.length === entries.length && was.entries.every((e, i) => e === entries[i]);
  const inPlace = (ch, was) => !!was && ch.replace && rowsKept(was) && (ch.rows || []).length === entries.length;
  const half = () => !!halfIn(tbody); // çala sana xom qiymatda böş körinadi: qator almaştirilsa yozilgani yöqolardi
  const canApply = (ch, was) => !ch.replace || inPlace(ch, was) || (!half() && rowsKept(was) && rawRows().every((r, i) => fields.every((f) => (was.noCalc && f.formula) || sameRaw(f, r[f.name], was.rows[i][f.name]))));
  const noCells = (r) => fields.every((f, k) => hideK.has(k) || f.formula || sameRaw(f, r[f.name], "")); // isBlank xom qiymatlar uçun
  const loses = (ch, was) => {
    if (!ch.replace || !was.first || inPlace(ch, was)) return false;
    const now = rawRows();
    if ((ch.rows || []).length && [...was.first].some(([e, r]) => !noCells(r) && (!entries.includes(e) || isBlank(e)))) return true;
    return entries.some((e, i) => !isBlank(e) && fields.some((f) => !f.formula && !sameRaw(f, now[i][f.name], (was.first.get(e) || {})[f.name])
      && !sameRaw(f, now[i][f.name], ((ch.rows || [])[i] || {})[f.name])));
  };
  const applyInPlace = (ch, was) => {
    ch.rows.forEach((r, i) => {
      const first = was.first && (was.first.get(entries[i]) || {});
      fields.forEach((f, k) => {
        const inp = entries[i].inputs[k], old = was.rows[i][f.name], v = r[f.name];
        if (f.formula || halfIn(inp.el) || (hideK.has(k) && (v == null || v === "")) || sameRaw(f, v, old) || !sameRaw(f, rawValueOf(f, inp), old)) return;
        if (first && !sameRaw(f, old, first[f.name])) return;
        setInputValue(f, inp, v);
      });
    });
    renumber();
  };
  // applyChange (2026-12-07, P2): on_change / forma buyrug'i natijasi - {replace, rows}. replace bo'lsa barcha
  // qatorlar almashtiriladi, aks holda bo'sh qatorlar olib tashlanib, yangilari oxiriga qo'shiladi (natija - yangi qatorlar).
  const applyChange = (ch, was) => {
    if (!ch || disabled) return [];
    if (inPlace(ch, was)) { applyInPlace(ch, was); return []; }
    for (let k = entries.length - 1; k >= 0; k--) {
      if (ch.replace || isBlank(entries[k])) { entries[k].tr.remove(); entries.splice(k, 1); }
    }
    const added = (ch.rows || []).map((r) => add(r));
    if (!entries.length) add();
    renumber();
    return added;
  };
  // locate - serverdagi qator (1 dan, böş qatorlar yuborilmagan) -> formadagi raqami va katagi.
  const locate = (row, field) => {
    const e = entries.filter((x) => !isBlank(x))[row - 1];
    const k = fields.findIndex((f) => f.name === field);
    return e && k >= 0 ? { row: Number(e.no.textContent), el: e.inputs[k].el } : null;
  };
  return { name: sec.name, fields, el, get, rawRows, setFormulaRows, applyChange, canApply, loses, noCells, half, settled, entriesNow: () => entries.slice(), locate };
}

// Hujjat yozadigan registr va jurnallar (2026-12-30). /metadata faqat öqiş huquqi borlarini beradi, şuning uçun ruxsat
// etilmagani (masalan sotuvçiga tannarx) bu yerga tuşmaydi. Provodkalar birinçi - 1C Buxgalteriya kabi.
function movementTargets(doc) {
  const seen = (kind, names) => (names || []).filter((n) => (state.meta[kind] || []).some((x) => x.name === n));
  return { ledgers: seen("ledgers", doc.post_ledgers), registers: seen("registers", doc.post_registers), infos: seen("info_registers", doc.post_info_registers),
    calcs: seen("calc_registers", doc.post_calc_registers) };
}

// loadMovements - hujjat harakatlari: [{title, n, el, ledger}], böşlari tuşib qoladi. Formadagi belgilar va "Дт/Кт" oynasi uçun.
async function loadMovements(doc, id) {
  const q = `?recorder_id=${enc(id)}`;
  const to = movementTargets(doc);
  const parts = await Promise.all([
    ...to.registers.map(async (rn) => {
      const reg = metaOf("registers", rn);
      const rows = await api("GET", `/api/v1/registers/${enc(rn)}${q}`);
      if (!rows.length) return null;
      const refs = await preloadRefs([...reg.dimensions, ...reg.resources, ...reg.attributes], rows);
      return { title: lbl(reg), n: rows.length, el: table(registerColumns(reg, refs, false), rows) };
    }),
    ...to.infos.map(async (rn) => {
      const ir = metaOf("info_registers", rn);
      const rows = await api("GET", `/api/v1/info-registers/${enc(rn)}${q}`);
      if (!rows.length) return null;
      const refs = await preloadRefs([...ir.dimensions, ...ir.fields], rows);
      return { title: lbl(ir), n: rows.length, el: table(infoColumns(ir, refs, false), rows) };
    }),
    ...to.calcs.map(async (rn) => {
      const cr = metaOf("calc_registers", rn);
      const rows = await api("GET", `/api/v1/calc-registers/${enc(rn)}${q}`);
      if (!rows.length) return null;
      const refs = await preloadRefs([...cr.attributes, ...cr.resources], rows);
      const type = ((state.meta.calc_charts || []).find((c) => c.name === cr.chart) || { types: [] }).types;
      const day = (v) => wall(v).slice(0, 10);
      return { title: lbl(cr), n: rows.length, el: table([
        { label: t("calc.type"), value: (r) => { const x = type.find((y) => y.name === r.calculation_type); return x ? lbl(x) : r.calculation_type; } },
        ...cr.attributes.map((f) => fieldCol(f, refs)),
        { label: t("calc.period"), value: (r) => `${day(r.period_start)} - ${day(r.period_end)}` },
        ...cr.resources.map((f) => fieldCol(f, refs)),
      ], rows) };
    }),
    ...to.ledgers.map(async (ln) => {
      const lg = metaOf("ledgers", ln);
      const [rows, accounts, refs, subLabels] = await Promise.all([
        api("GET", `/api/v1/ledgers/${enc(ln)}${q}`),
        accountLabels(lg.chart),
        preloadRefs([...lg.resources, ...lg.attributes]),
        preloadSubcontoLabels(),
      ]);
      if (!rows.length) return null;
      return { title: lbl(lg), n: rows.length, ledger: true, el: table(ledgerColumns(lg, accounts, refs, false, subLabels), rows) };
    }),
  ]);
  return parts.filter(Boolean);
}

// showMovements (2026-12-30): "Дт/Кт" oynasi - hujjat harakatlari vkladkalarda, avval provodkalar. Faqat köriş.
// Oyna darhol oçiladi, maʼlumot keyin keladi: ikki marta bosiş ikkinçi oynani oçmaydi, yopilgan oynaga keç javob tuşmaydi.
async function showMovements(doc, id, number) {
  if (document.querySelector(".moves-dialog")) return;
  const back = document.activeElement;
  const close = () => {
    overlay.remove();
    document.removeEventListener("keydown", onKey);
    window.removeEventListener("hashchange", close);
    if (!back || !back.isConnected) return;
    const more = back.closest("details:not([open])"); // «Yana» menyusidan oçilgan: tugma yaşirin, fokus menyuning öziga
    (more ? more.querySelector("summary") : back).focus({ preventScroll: true });
  };
  let tabs = [], panes = [];
  const show = (k) => {
    panes.forEach((p, i) => { p.hidden = i !== k; });
    tabs.forEach((b, i) => { b.classList.toggle("active", i === k); b.setAttribute("aria-selected", String(i === k)); b.tabIndex = i === k ? 0 : -1; });
  };
  const onKey = (e) => {
    if (e.defaultPrevented || !isTopOverlay(overlay)) return;
    if (e.key === "Escape") { close(); return; }
    const i = tabs.indexOf(document.activeElement);
    if (i < 0 || (e.key !== "ArrowRight" && e.key !== "ArrowLeft")) return;
    e.preventDefault();
    const n = (i + (e.key === "ArrowRight" ? 1 : tabs.length - 1)) % tabs.length;
    show(n);
    tabs[n].focus();
  };
  const x = h("button", { type: "button", class: "icon-btn", "aria-label": t("common.close"), onclick: close }, "✕");
  const title = `${t("doc.effects")}: ${lbl(doc)} ${number || "…" + shortId(id)}`;
  const body = h("div", { class: "moves-body", "aria-live": "polite" }, h("p", { class: "muted" }, t("common.loading")));
  const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
    h("div", { class: "card choose-list moves-dialog", role: "dialog", "aria-modal": "true", "aria-label": title },
      h("div", { class: "card-head" }, h("h2", null, title), x), body));
  document.addEventListener("keydown", onKey);
  window.addEventListener("hashchange", close);
  document.body.append(overlay);
  x.focus();
  let list;
  try { list = await loadMovements(doc, id); } catch (err) { body.replaceChildren(errorBox(err)); return; }
  if (!overlay.isConnected) return;
  if (!list.length) { body.replaceChildren(h("p", { class: "muted" }, t("doc.no_movements"))); return; }
  list = [...list.filter((p) => p.ledger), ...list.filter((p) => !p.ledger)];
  tabs = list.map((p, i) => h("button", { type: "button", role: "tab", id: `moves-tab-${i}`, "aria-controls": `moves-pane-${i}`, class: "form-tab", onclick: () => show(i) }, `${p.title} (${p.n})`));
  panes = list.map((p, i) => h("div", { role: "tabpanel", id: `moves-pane-${i}`, "aria-labelledby": `moves-tab-${i}` }, p.el));
  body.replaceChildren(h("div", { class: "form-tabs", role: "tablist" }, tabs), ...panes);
  show(0);
  if (document.activeElement === x) tabs[0].focus();
}

// movementsButton - buxgalteriyasi bor hujjatda "Дт/Кт" belgisi, aks holda "Harakatlar" sözi. Körsatadigan registri yöq
// hujjatda (hisobga taʼsir qilmaydi yoki huquq yöq) tugma ham yöq. pick() - {id, number}: röyxatda belgilangan qator.
function hasMovements(doc) { const to = movementTargets(doc); return to.ledgers.length + to.registers.length + to.infos.length + to.calcs.length > 0; }
function movementsButton(doc, pick) {
  if (!hasMovements(doc)) return null;
  const led = movementTargets(doc).ledgers.length > 0;
  return cmdTag("moves", h("button", { type: "button", class: "btn" + (led ? " dtkt" : ""), title: t("doc.effects"), "aria-label": t("doc.effects"),
    onclick: () => { const r = pick(); if (r) showMovements(doc, r.id, r.number); } },
    led ? [h("span", { class: "dt" }, t("doc.dt")), h("span", { class: "kt" }, t("doc.kt"))] : t("reg.movements")));
}

// documentEffects (2026-12-12, OneBase kabi): hujjat harakatlari tepada ixçam belgilar bilan - "Registr (n) ▾";
// bosilganda şu registr jadvali oçiladi. Harakati yo'q registrlar körsatilmaydi.
async function documentEffects(doc, id) {
  if (!doc.post_registers.length && !doc.post_info_registers.length && !doc.post_ledgers.length && !(doc.post_calc_registers || []).length) return null;
  const list = await loadMovements(doc, id);
  const box = h("div", { class: "effects-body" });
  const chips = list.map((p) => {
    const b = h("button", { type: "button", class: "effect-chip", "aria-expanded": "false" }, `${p.title} (${p.n}) ▾`);
    const block = h("div", { class: "effect-block", hidden: true }, h("h3", null, p.title), p.el);
    box.append(block);
    b.addEventListener("click", () => {
      const open = block.hidden;
      block.hidden = !open;
      b.setAttribute("aria-expanded", String(open));
      b.classList.toggle("open", open);
    });
    return b;
  });
  return h("section", { class: "card effects-card", "data-cmd": "movements" },
    h("div", { class: "effects-chips" }, h("span", { class: "muted small" }, t("doc.effects") + ":"),
      chips.length ? chips : h("span", { class: "muted small" }, t("doc.no_movements"))),
    box);
}

// copyDocument - nusxa olish (2026-12-01, 1C "Скопировать"): yangi hujjat shu sarlavha va qatorlar bilan -
// raqamsiz, o'tkazilmagan; foydalanuvchi tekshirib saqlaydi. Tizim maydonlari ko'chirilmaydi.
function copyDocument(doc, name, data) {
  const known = new Set(doc.header.map((f) => f.name));
  for (const f of (doc.post_external || {}).result_fields || []) known.delete(f); // taşqi tasdiq (fiskal çek) nusxaga ötmaydi
  const header = Object.fromEntries(Object.entries(data.header).filter(([k]) => known.has(k)));
  const sections = {};
  for (const sec of doc.sections) {
    const cols = new Set(sec.fields.map((f) => f.name));
    sections[sec.name] = ((data.sections && data.sections[sec.name]) || []).map((r) => Object.fromEntries(Object.entries(r).filter(([k]) => cols.has(k))));
  }
  state.prefill = { doc: name, header, sections };
  go(`document/${name}/new`, true);
}

// docRowMenu - hujjatlar ro'yxatidagi qator amallari (2026-12-08): ochish, o'tkazish yoki bekor qilish, nusxa,
// bosma shakllar, tarix, o'chirish belgisi. Yozish huquqi yo'q bo'lsa - faqat ko'rish amallari; server baribir
// ruxsatni tekshiradi.
// Hujjatlar bog'lanişi (2026-12-25, 1C "Структура подчиненности"): buyurtma -> sotuv -> tölov daraxti.
// hasStructure - şu tur boşqa hujjatga havola qiladimi yoki unga havola qilinadimi (aks holda tugma yöq).
function hasStructure(name) {
  const docs = state.meta.documents || [];
  const refs = (d) => [...d.header, ...d.sections.flatMap((s) => s.fields)].filter((f) => f.ref_kind === "document").map((f) => f.ref_name).concat(d.based_on || []);
  return docs.some((d) => (d.name === name ? refs(d).length > 0 : refs(d).includes(name)));
}

async function showStructure(name, id) {
  const at = location.hash; // javob keçiksa, oyna boşqa sahifada oçilmaydi
  let res;
  try { res = await api("GET", `/api/v1/documents/${enc(name)}/${enc(id)}/structure`); } catch (err) { toast(err, "err"); return; }
  if (location.hash !== at) return;
  const close = () => { overlay.remove(); document.removeEventListener("keydown", onKey); window.removeEventListener("hashchange", close); };
  const onKey = (e) => { if (e.key === "Escape" && isTopOverlay(overlay)) close(); };
  const label = (n) => [metaLbl("documents", n.document), n.number || (n.number === null ? "…" + shortId(n.id) : ""), t("structure.from", { date: wall(n.date) })].filter(Boolean).join(" ");
  const branch = (nodes) => h("ul", { class: "doc-tree" }, nodes.map((n) => h("li", null,
    h("div", { class: "doc-tree-row" + (n.current ? " current" : "") },
      docStatus((state.meta.documents || []).find((x) => x.name === n.document), n.posted, n.deleted, statusIcon),
      n.current ? h("strong", { "aria-current": "true" }, label(n)) : h("a", { href: `#/document/${enc(n.document)}/${enc(n.id)}`, onclick: close }, label(n)),
      n.repeated ? h("span", { class: "muted" }, t("structure.repeated")) : null),
    n.children.length ? branch(n.children) : null)));
  const x = h("button", { type: "button", class: "icon-btn", "aria-label": t("common.close"), onclick: close }, "✕");
  const alone = res.roots.length === 1 && !res.roots[0].children.length;
  const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
    h("div", { class: "card choose-list", role: "dialog", "aria-label": t("structure.title") },
      h("div", { class: "card-head" }, h("h2", null, t("structure.title")), x),
      res.truncated ? h("div", { class: "alert info" }, t("structure.truncated")) : null,
      h("div", { class: "table-wrap" }, branch(res.roots)),
      alone ? h("p", { class: "muted" }, t("structure.empty")) : null));
  document.addEventListener("keydown", onKey);
  window.addEventListener("hashchange", close);
  document.body.append(overlay);
  x.focus(); // aks holda klavişlar ortdagi jadvalga ketardi
}

// rowActCol - öngda qotirilgan "⋯" ustuni: open(r, x, y, tr) menyuni oçadi.
function rowActCol(open) {
  return { cls: "row-act", label: "", value: (r) => h("button", {
    type: "button", class: "row-act-btn", title: t("doc.row_actions"), "aria-label": t("doc.row_actions"), "aria-haspopup": "menu",
    onclick: (ev) => { const b = ev.currentTarget.getBoundingClientRect(); open(r, b.right - 220, b.bottom + 4, ev.currentTarget.closest("tr")); },
  }, "⋯") };
}

function docRowMenu(doc, name, r, x, y) { rowMenu(x, y, docRowItems(doc, name, r)); }

// docRowItems - bitta hujjat amallari: qator menyusi va tanlangan qator tugmalari (rowCommands) uçun, `key` - tugma nomi.
const STALE_ROW = new Set(["already_posted", "not_posted", "marked_for_deletion", "not_found", "stale_state"]); // qator ekrandagidan boşqa holatda
let copySeq = 0; // sahifa almaşganda ham oşadi (onHashChange): qaytib kelinganda eski nusxa oçilib qolmasin
function docRowItems(doc, name, r) {
  const base = `/api/v1/documents/${enc(name)}/${enc(r.id)}`;
  const busy = busyKey(doc, r);
  const run = (fn, okText, now) => async () => { // now - amaldan keyingi holat: röyxat yangilangunça qator eski holatda qolmasin
    if (rowBusy.has(busy)) return;
    const at = routeParts().slice(0, 2).join("/");
    setRowBusy([busy], true);
    try {
      await fn();
      Object.assign(r, now);
      if (okText) toast(okText);
      if (state.repostStopped) showRepostNotice(); // manzil özgarmaydi: navbatdagi hujjat şu yerda hal bölsa, eslatma eskirib qolardi
    } catch (err) {
      if (err.cancelled) return;
      toast(err, "err");
      if (!STALE_ROW.has(err.code)) return; // boşqa xatoda holat özgarmagan
    } finally { setRowBusy([busy], false); }
    await refreshRows(at);
  };
  // run emas: nusxa özi yangi formaga ötadi, ikkinçi render töldirilgan qiymatni (state.prefill) yöqotardi.
  const copy = async () => {
    const at = location.hash, seq = ++copySeq;
    try {
      const data = await api("GET", base);
      // Javob keçiksa oçilgan boşqa sahifani, keyin bosilgan boşqa qatorning nusxasini bosib ötmaydi.
      if (location.hash === at && seq === copySeq) copyDocument(doc, name, data);
    } catch (err) { if (location.hash === at && seq === copySeq) toast(err, "err"); }
  };
  const items = [{ key: "open", label: t("view.open"), onClick: () => go(`document/${name}/${r.id}`) }];
  if (!r.deleted) {
    if (r.posted && doc.can_unpost !== false) items.push({ key: "unpost", label: t("doc.unpost"), onClick: run(async () => warnPastShort(name, r.id, await api("POST", base + "/unpost")), t("doc.unposted_toast"), { posted: false }) });
    if (!r.posted && doc.can_post !== false) items.push({ key: "post", label: t("doc.post_action"), onClick: run(async () => warnPastShort(name, r.id, await postDocument(name, r.id)), t("doc.posted_toast"), { posted: true }) });
    if (doc.can_write !== false && doc.can_create !== false) items.push({ key: "copy", label: t("doc.copy"), onClick: copy });
  }
  for (const pf of (doc.print_forms || []).filter((p) => !p.excel)) {
    items.push({ label: t("doc.print", { title: printTitle(pf) }), onClick: () => go(`print/${name}/${r.id}/${pf.name}`) });
  }
  if (r.posted && hasMovements(doc)) items.push({ key: "moves", label: t("doc.effects"), onClick: () => showMovements(doc, r.id, r.number) });
  if (hasStructure(name)) items.push({ label: t("structure.title"), onClick: () => showStructure(name, r.id) });
  items.push({ label: t("history.title"), onClick: () => historyButton("document", name, r.id).click() });
  if (doc.can_write !== false && (!r.posted || doc.can_unpost !== false)) { // ötkazilganni belgilaş uni bekor qiladi
    items.push("-", r.deleted
      ? { key: "unmark", label: t("deletion.unmark"), onClick: run(() => api("POST", base + "/deletion-mark", { deleted: false }), t("deletion.unmarked_toast"), { deleted: false }) }
      : { key: "mark", label: t("deletion.mark"), danger: true, onClick: run(async () => warnPastShort(name, r.id, await api("POST", base + "/deletion-mark", { deleted: true, posted: !!r.posted })), markedText(r.posted), { deleted: true, posted: false }) });
  }
  return items;
}

async function documentForm(name, id) {
  let doc = metaOf("documents", name);
  // Jurnal sharti (2026-12-20): "Документы по банку"dan yaratilgan hujjatda hisob tanlovi faqat bank hisoblari.
  let newWhere = null;
  if (state.newWhere) {
    if (!id && state.newWhere.doc === name) newWhere = state.newWhere.where;
    state.newWhere = null;
  }
  if (newWhere) doc = { ...doc, header: doc.header.map((f) => (newWhere.has(f.name) ? withWhereChoice(f, newWhere.get(f.name).conds) : f)) };
  const allFields = [...doc.header, ...doc.sections.flatMap((s) => s.fields)];
  // "Asosida kiritish" (2026-09-26): yangi hujjat formasi serverdan kelgan
  // to'ldirilgan ma'lumot bilan ochiladi (hali saqlanmagan — foydalanuvchi ko'rib,
  // o'zi saqlaydi). Prefill FAQAT bir marta ishlatiladi.
  let prefill = null;
  if (!id && state.prefill && state.prefill.doc === name) {
    prefill = state.prefill;
    state.prefill = null;
  }
  // `interactive_create: false` (2026-12-17): qölda yaratiş (asossiz yangi forma) - faqat `create` huquqi bilan.
  if (!id && doc.can_create === false && !(prefill && (prefill.basedOn || (prefill.onec && prefill.onec.based_on)))) {
    return h("div", null, pageHead(lbl(doc), t("doc.list_kicker")),
      h("section", { class: "card" }, h("p", null, t("err.create_from_base")),
        h("a", { class: "btn", href: `#/document/${enc(name)}` }, t("common.to_list"))));
  }
  const [data] = await Promise.all([
    id ? api("GET", `/api/v1/documents/${enc(name)}/${enc(id)}`)
      : Promise.resolve({ header: (prefill && prefill.header) || {}, sections: (prefill && prefill.sections) || {} }),
    // Ma'lumotnomalar butun holda yuklanmaydi (2026-12-01, B2a): tanlov maydoni serverdan qidiradi.
    preloadRefs(allFields.filter((f) => f.ref_kind !== "catalog")),
  ]);
  const posted = !!data.header.posted;
  const deleted = !!data.header.deleted;
  // 0.56 (1C kabi): o'tkazilgan hujjat ham tahrirlanadi - "Saqlash"/"O'tkazish" uni qayta o'tkazadi
  // (POST .../repost). Qulflangan: o'chirishga belgilangan hujjat va özgartiriş huquqi yöq ötkazilgan hujjat (0.59;
  // orqa sanali hujjatga `backdate` ham kerak - server baribir tekşiradi).
  const past = String(data.header.date || "").slice(0, 10) < nowLocalInput().slice(0, 10);
  const closedTill = data.period_lock; // {date, role} - sanasi yopilgan davrda (O195): ötkazilgani faqat köriladi, qoralama ötmaydi
  const readonlyPosted = posted && !deleted && (!!closedTill || doc.can_edit_posted === false || (past && doc.can_backdate === false));
  const locked = deleted || readonlyPosted;
  const slot = h("div"), done = formDone(slot, id);
  slot.locate = (err) => {
    const f = err.field;
    if (f.group !== "documents" || f.object !== name) return null;
    if (!f.section) {
      const i = f.field === "date" ? dateInput : inputByName.get(f.field);
      return i ? i.el : null;
    }
    const ed = editors.find((e) => e.name === f.section);
    const hit = ed && ed.locate(f.row, f.field);
    if (!hit) return null;
    if (hit.row !== f.row) err.message = err.message.replace(fieldErrorText(f), fieldErrorText({ ...f, row: hit.row })); // ekrandagi raqam
    return hit.el;
  };
  if (state.flash) {
    const err = state.flash;
    state.flash = null;
    setError(slot, err);
    whenShown(slot, () => showFormError(slot, err));
  }

  // Konstantalardan standart qiymatlar (2026-12-01, `default_constant`) — faqat yangi hujjatda.
  const constVals = !id && allFields.some((f) => f.default_constant) ? (await api("GET", "/api/v1/constants")).values : {};
  const defOf = (f) => (f.default_constant && constVals[f.default_constant] != null ? constVals[f.default_constant] : undefined);
  if (!id) for (const f of doc.header) if (data.header[f.name] === undefined && defOf(f) !== undefined) data.header[f.name] = defOf(f);
  // Standart qiymat jurnal shartiga mos kelmasa (masalan asosiy kassa - bank jurnalida): yagona mos element yoki bo'sh.
  if (newWhere) for (const [fld, w] of newWhere) {
    if (!w.ids) continue;
    if (data.header[fld] !== undefined && !w.ids.includes(data.header[fld])) delete data.header[fld];
    if (data.header[fld] === undefined && w.ids.length === 1) data.header[fld] = w.ids[0];
  }
  const hasFormulas = allFields.some((f) => f.formula);
  // computeSeq - kiritişlarning özgariş raqami, computeDone - hisoblangani, computeRun - hozir söralayotgani.
  let computeTimer = null, computeSeq = 0, computeDone = 0, computeRun = 0, computeFails = 0, computeErr = null, computeBad = false, computeByUser = false;
  // auto_single (2026-12-06): yagona tashkilot/ombor... - yangi hujjatda o'zi tanlanadi, maydon yashiriladi.
  const singleCats = await autoSingleOf(allFields);
  const hiddenHead = applyAutoSingle(singleFields(doc.header, singleCats), data.header, !id);
  // 1C hujjati GUID'i (based_on: onec key) - formada ko'rsatilmaydi, saqlashda yuboriladi.
  for (const o of doc.onec_based_on || []) if (o.key) hiddenHead.add(o.key);
  // 1C'dan to'ldirilgan qoralama: yaratiladigan elementlar nomi tanlov maydonlarida ko'rinsin.
  const onecInfo = prefill && prefill.onec;
  if (onecInfo) for (const p of onecInfo.pending || []) state.refLbl.set(`${p.catalog}/${p.id}`, "+ " + (p.title || p.guid));

  if (!id) for (const f of doc.header) if (f.locked) delete data.header[f.name]; // yuborilmaydi: nusxa va standart qiymat aldamasin
  const headerInputs = doc.header.map((f) => {
    const inp = input(f, data.header[f.name], { disabled: locked || !!f.formula });
    if (f.formula) { inp.el.dataset.formula = "1"; inp.el.title = "= " + f.formula; }
    return [f, inp];
  });
  // Hujjat sanasi (2026-12-06, 1C "Дата документа"): yangi hujjatda joriy vaqt. O'tkazishda harakatlar shu
  // sana bilan yoziladi (alohida "o'tkazish sanasi" yo'q), o'tkazilgan hujjatda o'zgartirilmaydi.
  const dateInput = input({ name: "date", type: "timestamp" }, data.header.date || fromLocalInput(nowLocalInput()), { disabled: locked, label: t("doc.col_date") });
  // 1C'dagi o'tkazish rejimi: sana bugun bo'lsa - operativ (server ham shu qoida bilan aniqlaydi,
  // api/documents.go isOperative). Qoldiqni tekshirish-tekshirmaslikni hujjat skripti hal qiladi.
  const mode = h("span", { class: "muted" });
  const showMode = () => {
    const operative = dateInput.el.value.slice(0, 10) === nowLocalInput().slice(0, 10);
    mode.textContent = operative ? t("doc.mode_operative") : t("doc.mode_not_operative");
    mode.title = operative ? t("doc.mode_tip_operative") : t("doc.mode_tip_not_operative");
  };
  dateInput.el.addEventListener("input", showMode);
  showMode();
  // Kun almaştirilganda soat (0.59, B4; 1C БП: 12:00:00) `time_of_day` dan: joriy soat qolsa orqa sanali kirim şu kunning
  // sotuvidan keyin turib qolardi. Qölda qöyilgan soatga tegilmaydi. Maydondan çiqqanda: yozib turgan paytda qiymatni
  // almaştirsak, brauzer yarim terilgan sonni yöqotadi.
  const hms = (v) => (v.length === 16 ? v + ":00" : v).slice(11, 19);
  const savedDate = id ? dateInput.el.value : "";
  let settled = dateInput.el.value, ownTime = false;
  const settleDate = () => {
    const v = dateInput.el.value;
    if (!v || v === settled) return;
    if (hms(v) !== hms(settled)) ownTime = true;
    else if (!ownTime && doc.time_of_day && v.slice(0, 10) !== settled.slice(0, 10)) {
      const day = v.slice(0, 10), now = nowLocalInput();
      dateInput.el.value = day === savedDate.slice(0, 10) ? savedDate : day === now.slice(0, 10) ? now : `${day}T${doc.time_of_day}`;
    }
    settled = dateInput.el.value;
    if (settled !== v) for (const e of ["input", "change"]) dateInput.el.dispatchEvent(new Event(e, { bubbles: true }));
  };
  dateInput.el.addEventListener("blur", settleDate);
  const inputByName = new Map(headerInputs.map(([f, i]) => [f.name, i]));
  wireChoiceFilters(doc.header, inputByName);
  // Shartli ko'rinish/majburiylik/faqat o'qish (2026-12-07, visible_when ...).
  const relogic = (!locked && wireFieldLogic(doc.header, inputByName)) || (() => {});
  // setHead - skript bergan sarlavha qiymati; hujjat sanasi ham (`set_header({date: ...})`), u sxemadagi maydon emas.
  const headFields = [...doc.header, { name: "date", type: "timestamp" }], headInputs = new Map([...inputByName, ["date", dateInput]]);
  const setHead = (f, v) => {
    if (f.name === "date" && !v) return; // sana böş qolmaydi
    setInputValue(f, headInputs.get(f.name), v);
    if (f.name === "date") settled = dateInput.el.value;
  };

  // on_change (2026-12-01, 1C ПриИзменении): maydon o'zgarganda server skripti formani to'ldiradi.
  // Sörovlar navbat bilan ketadi: har biri oldingisining natijasi qöyilgan formani öqiydi, şuning uçun keçikkan javob
  // yangirog'ini bosolmaydi. Javob kelguniça foydalanuvçi özgartirgan maydonga tegilmaydi; şu maydon (qator) uçun yangi
  // sörov kutib turgan bölsa javob taşlanadi. keep - qiymati tayyor kelgan ustunlar (Подбор, qöyiş): skript özgartirmaydi.
  const watched = new Set(doc.on_change || []);
  const formSeq = state.renderSeq;
  const onScreen = () => slot.isConnected && state.renderSeq === formSeq; // yangi sahifa çizilayotganda eskisi hali ekranda turadi
  const ocQueue = [], ocLost = []; // ocLost - server javob bermagan işlar: formada eski narx turibdi (onChangeDone)
  let ocNow = null, ocRun = null;
  const ocBody = (job) => ({
    ...(job.open ? { id: id || "" } : { field: job.key }),
    header: { date: dateInput.el.value ? dateInput.get() : "", ...Object.fromEntries(headerInputs.map(([f, i]) => [f.name, rawValueOf(f, i)])) },
    row: job.rowMap ? Object.fromEntries(job.rowFields.map((f) => [f.name, rawValueOf(f, job.rowMap.get(f.name))])) : undefined,
    sections: Object.fromEntries(editors.map((e) => [e.name, e.rawRows()])),
  });
  const rowGone = (job) => !!job.rowMap && !job.rowMap.get(job.rowFields[0].name).el.isConnected; // öçirilgan qator
  // deferred - natijasi qatorlarni almaştiradigan, lekin jadvalda sana çala yozilayotgani uçun qöyilmagan iş: navbat boşida
  // turadi, sana tugallangaç yoki tozalangaç qayta söraladi (har safar darhol qayta sörasak, sana tugaguniça sörovlar uzluksiz
  // ketardi). Undan keyingilari ham kutadi: oldinga ötsa eski natijasi yangisining ustiga tuşardi. Boşqa jadvaldagi
  // çala sana ham kutiladi: skript uni öqişi mumkin, sörovda esa u böş ketardi. Sanada fokus turgan bölsa ham kutiladi (yilning birinçi raqamidan keyin u "töliq"
  // körinadi); saqlaşda (now) esa faqat çalasi. ocReady - navbat boşidagi işni hozir yuborsa böladi.
  const ocReady = (now) => {
    const at = document.activeElement;
    while (ocQueue.length && rowGone(ocQueue[0])) ocQueue.shift(); // qatori öçirilgan iş navbatni tösmaydi
    if (ocQueue.length && ocQueue[0].deferred && !editors.some((e) => e.half() || (!now && e.el.contains(at) && /^date/.test(at.type)))) ocQueue[0].deferred = false;
    return ocQueue.length > 0 && !ocQueue[0].deferred;
  };
  const kickOnChange = (now) => { if (!ocRun && ocReady(now)) ocRun = drainOnChange().finally(() => { ocRun = null; }); };
  let kickTimer = 0;
  const kickSoon = () => { // fokus yangi katakka ötib bölgaç: Ctrl+Delete uni qator öçgandan keyin köçiradi. Köp qator qöyilganda ham bitta tekşiruv
    if (!kickTimer) kickTimer = setTimeout(() => { kickTimer = 0; if (onScreen()) kickOnChange(); }, 0);
  };
  const runOnChange = (key, rowFields, rowMap, keep, open, first) => {
    const job = { key, rowFields, rowMap, keep, open, first, user: !apiQuiet };
    const same = (j) => j.key === key && j.rowMap === rowMap;
    if (ocLost.some(same)) ocLost.splice(ocLost.findIndex(same), 1); // örnini şu yangisi bosadi
    const at = ocQueue.findIndex(same);
    if (at >= 0) { // hali yuborilmagan: yangi qiymatlarni özi öqiydi. Kutayotgani (deferred) örnida yangisiga almaşadi va darhol söraladi: uning natijasi boşqaça bölişi mumkin
      if (ocQueue[at].deferred) ocQueue[at] = job;
      kickOnChange();
      return;
    }
    if (ocNow && same(ocNow) && ocNow.text === JSON.stringify(ocBody(job))) return; // Enter "change"ni ikki marta beradi
    ocQueue.push(job);
    kickOnChange();
  };
  // on_open (1C ПриОткрытии): forma sahifaga qöyilgaç bir marta, on_change navbatida. Yangi hujjatni töldiradi, saqlanganida
  // faqat xabar beradi. Konfigurator körinişida işlamaydi. opening - navbatga qöyilgunça: saqlaş uni ham kutadi.
  const openKey = id ? `${name}/${id}` : "";
  const opening = doc.on_open && !document.body.classList.contains("form-preview") ? new Promise((done) => whenShown(slot, () => {
    if (!openKey || state.openedForm !== openKey) runOnChange("", null, null, null, true);
    done();
  })) : null;
  const replaced = (job) => ocQueue.some((j) => j.key === job.key && j.rowMap === job.rowMap); // şu maydon uçun yangisi navbatda
  // formCells - formadagi xom qiymatlar: {header, rows: jadval -> (qator -> kataklari)}. Javobsiz qolgan işning `first` i şunday.
  const formCells = (body, entries) => ({
    header: body.header,
    rows: new Map(editors.map((e) => [e.name, new Map(entries.get(e.name).map((x, i) => [x, body.sections[e.name][i]]))])),
  });
  const allEntries = () => new Map(editors.map((e) => [e.name, e.entriesNow()]));
  // Boşqa skript natijasi qöyilganda kutib turgan işlarning `first` i ham yangilanadi (from -> to): skript almaştirgan qiymat
  // foydalanuvçining tahriri emas, aks holda ikkinçi işning natijasi qöyilmay qolardi. Qatorlar butunlay almaşganda yangi
  // qatorga öz qiymati bilan ötgan tahrir tahrirligiça, skript olib taşlagan qator esa foydalanuvçi öçirgani emasligiça qoladi.
  const moveFirst = (jobs, from, to) => {
    const cells = (fields, first, a, b) => { for (const f of fields) if (sameRaw(f, first[f.name], a[f.name])) first[f.name] = b[f.name]; };
    for (const { first } of jobs) {
      cells(headFields, first.header, from.header, to.header);
      for (const e of editors) {
        const rows = first.rows.get(e.name), old = from.rows.get(e.name), fresh = to.rows.get(e.name);
        const gone = [...old].filter(([x]) => !fresh.has(x)).map(([x, was]) => ({ x, was, first: rows.get(x) || {} }));
        for (const [x, now] of fresh) {
          if (old.has(x)) { if (rows.has(x)) cells(e.fields, rows.get(x), old.get(x), now); continue; }
          rows.set(x, Object.fromEntries(e.fields.map((f) => {
            const edit = gone.find((g) => !sameRaw(f, g.was[f.name], g.first[f.name]) && sameRaw(f, g.was[f.name], now[f.name]));
            return [f.name, (edit ? edit.first : now)[f.name]];
          })));
        }
        for (const g of gone) if (!e.noCells(g.was)) rows.delete(g.x); // böş qator - foydalanuvçi tozalagani bölişi mumkin
      }
    }
  };
  let ocClash = null; // qayta söralgan natija foydalanuvçi yozganini öçirardi: qöyilmadi, saqlaş töxtaydi
  const drainOnChange = async () => {
    while (ocReady()) {
      const job = ocNow = ocQueue.shift();
      try {
        if (!rowGone(job)) await sendOnChange(job);
      } catch (err) {
        // Saqlangan hujjatda on_open faqat xabar beradi; örnini yangisi bosgani esa qaytarilmaydi (add_row ikki marta qöşardi).
        if (noAnswer(err) && !(job.open && id) && !replaced(job)) ocLost.push(Object.assign(job, { err, first: job.first || formCells(JSON.parse(job.text), job.entries) }));
        if (err.clash) ocClash = err;
        if (onScreen()) toast(err, "err");
      }
      if (job.open && onScreen()) state.openedForm = openKey; // javobgaça qayta çizilsa yangi forma özi bajaradi
      ocNow = null;
    }
  };
  // put - skript qiymatlari; sörov yuborilgandan beri foydalanuvçi özgartirgan (yoki çala yozib turgan) maydonga
  // tegilmaydi. later - qiymati element tayyor bölgaç qöyiladigan havolalar. first - javobsiz qolgan birinçi sörov qiymatlari:
  // undan keyin foydalanuvçi özi yozganini qayta sörov ham bosmaydi.
  const put = (fields, inputs, vals, old, set, later, first) => {
    for (const [k, v] of Object.entries(vals || {})) {
      const f = fields.find((x) => x.name === k), inp = inputs.get(k);
      if (!f || !inp || halfIn(inp.el) || !sameRaw(f, rawValueOf(f, inp), old[k]) || sameRaw(f, v, old[k])) continue;
      if (first && !sameRaw(f, old[k], first[k])) continue;
      set(f, v, inp);
      if (later && inp.ready) later.push(inp);
    }
  };
  const sendOnChange = async (job) => {
    const sent = ocBody(job);
    job.text = JSON.stringify(sent);
    job.entries = allEntries();
    const first = job.first;
    const res = await api("POST", `/api/v1/documents/${enc(name)}/${job.open ? "on-open" : "on-change"}`, sent, { user: job.user, limit: timerLimit });
    if (!onScreen()) return; // boşqa sahifaga ötildi
    const was = (e) => ({ rows: sent.sections[e.name], entries: job.entries.get(e.name), first: first && first.rows.get(e.name) });
    const secs = { ...res.sections };
    const clash = editors.filter((e) => secs[e.name] && !e.canApply(secs[e.name], was(e))); // qator qöşilgan yoki öçirilgan
    const lost = editors.filter((e) => secs[e.name] && !clash.includes(e) && e.loses(secs[e.name], was(e)));
    if (job.open) { // bir marta işlaydi: foydalanuvçi tekkan qism öziniki bölib qoladi, qolgani töldiriladi
      showUserMessages((res.messages || []).map((text) => ({ text, key: "form-open" })));
      for (const e of [...clash, ...lost]) delete secs[e.name];
    } else {
      if (replaced(job)) return;
      if (clash.length) { // qayta söraladi, navbatdagi örnida
        job.deferred = clash.some((e) => e.half());
        ocQueue.unshift(job);
        return;
      }
      if (lost.length) throw Object.assign(new Error(t("doc.on_change_conflict")), { clash: true });
    }
    const waiting = [...ocQueue, ...ocLost].filter((j) => j.first);
    const from = waiting.length && formCells(ocBody({}), allEntries());
    const firstRow = first && job.rowMap && [...first.rows.get(job.key.split(".")[0])].find(([x]) => x.rowMap === job.rowMap);
    const later = []; // havola: qiymat element tayyor bölgaç qöyiladi
    const g = job.open && dirtyGuard && dirtyGuard.snap ? dirtyGuard : null; // skript qöygan qiymat - foydalanuvçi özgarişi emas
    const before = g && formSnapshot(g.root);
    quietly(() => { // taymer boşlagan bölsa uning özgarişi ham fonda ketadi (havola nomi, "kim tahrirlayapti")
      put(headFields, headInputs, res.header, sent.header, setHead, later, first && first.header);
      if (job.rowMap) put(job.rowFields.filter((f) => !(job.keep && job.keep.has(f.name))), job.rowMap, res.row, sent.row, (f, v, inp) => setInputValue(f, inp, v), later, firstRow && firstRow[1]);
      applySections(secs, was);
    }, !job.user);
    if (from) moveFirst(waiting, from, formCells(ocBody({}), allEntries()));
    if (g) rebaseDirty(g, before);
    if (job.open) await Promise.all(later.map((i) => i.ready)); // röyxati yangilangaç hujjat havolasi qiymati qayta qöyiladi
    if (g) for (const i of later) keepDirty(g, i.input || i.el);
    quietly(relogic, !job.user);
  };
  // Forma taymeri (2026-12-31, form_commands: every; 1C "ПодключитьОбработчикОжидания"): forma oçiq turganda buyruq har N
  // soniyada özi yuboriladi. Keyingisi oldingisining javobidan keyin boşlanadi. Tugma bosilgan, dialog oçiq yoki maydonga
  // yozilayotgan payt kutiladi; şu orada kelgan javob taşlanadi - keyingisi yangi qiymatlar bilan ketadi. Yaşirin
  // yorliqda sörov yöq, qaytilganda muddati ötgani darhol ketadi. Forma yopilsa (slot sahifada yöq) taymer ham yöq.
  // Natija faqat u hisoblangan qiymatlarga qöyiladi: orada formada nimadir özgargan bölsa taşlanib, qaytadan söraladi -
  // aks holda eski tovarning narxi yangi tanlangan tovarga tuşardi. Bir vaqtda bitta taymer işlaydi: ikkinçisi
  // birinçisining natijasini köradi. Forma band bölgani uçun kutgan taymerlar navbatga turadi (timerLine): birinçisi boşqasi
  // tugagan zahoti ketadi, aks holda qisqa oraliqli taymer qolganlariga navbat bermasdi.
  // Javob timerLimit dan oşsa sörov uziladi va xato hisoblanadi: osilib qolgani boşqa taymerlarni töxtatib qöymaydi. Forma
  // yopilganda yoki tugmasi bosilganda ham uziladi.
  const formTimers = new Map(), timerLine = [];
  let timerBusy = false;
  const formTimer = (c) => {
    let handle = 0, due = 0, errShown = "", errHeld = null, fails = 0, run = 0, flight = null, on = false; // flight - yöldagi sörov (AbortController)
    const leaveLine = () => { const i = timerLine.indexOf(c); if (i >= 0) timerLine.splice(i, 1); };
    // Çala sana xom qiymatda böş körinadi: tugallanguniça sörov ham yöq, natija ham qöyilmaydi. Formula qayta hisoblanguniça
    // (computing) ham kutiladi: skript yangi son bilan eski yiğindini birga körardi.
    const busy = () => timerBusy || !onScreen() || buttons.some((b) => b.disabled) || !!ocRun || ocQueue.length > 0 || computing() || !!document.querySelector(".overlay, .search-overlay") || typing() || formInputs().some((i) => halfIn(i.el));
    // Uzoq oraliq 30 soniyalik bölaklarda kutiladi: yopilgan forma `every: 24h` tugagunça xotirada turmasin.
    const wait = () => {
      clearTimeout(handle);
      handle = setTimeout(() => {
        if (!slot.isConnected) stop();
        else if (Date.now() < due) wait();
        else tick();
      }, Math.min(30000, Math.max(0, due - Date.now())));
    };
    const arm = (ms) => { due = Date.now() + ms; wait(); };
    const soon = () => arm(Math.min(500, c.every));
    const stop = () => { on = false; run++; leaveLine(); clearTimeout(handle); if (flight) flight.abort(); flight = null; document.removeEventListener("visibilitychange", woke); };
    const start = () => { stop(); on = true; errShown = ""; errHeld = null; fails = 0; document.addEventListener("visibilitychange", woke); arm(c.every); };
    // Yaşirin yorliqda çiqqan xabar qaytilgunça yöqolardi: xato qaytilganda aytiladi. Bir xil xato har safar çiqmaydi.
    const sayError = () => {
      if (!errHeld || document.hidden) return;
      if (errText(errHeld) !== errShown) { errShown = errText(errHeld); toast(errHeld, "err"); }
      errHeld = null;
    };
    const woke = () => { if (document.hidden) return; if (onScreen()) sayError(); if (!flight) wait(); }; // yöldagi sörovning javobi özi davom ettiradi
    const fail = (err) => {
      fails++;
      errHeld = err;
      sayError();
      arm(Math.max(c.every, Math.min(60000, c.every * 2 ** Math.min(fails, 16)))); // xatoda siyraklaşadi, 1 daqiqagaça
    };
    const tick = async () => {
      if (document.hidden) return; // woke davom ettiradi
      if (busy() || (timerLine.length && timerLine[0] !== c)) {
        if (!timerLine.includes(c)) timerLine.push(c);
        soon();
        return;
      }
      leaveLine();
      const mine = run, ctl = flight = new AbortController(), bg = { messages: [], signal: ctl.signal }, end = Date.now() + timerLimit;
      const watch = setInterval(() => { if (!slot.isConnected || Date.now() > end) ctl.abort(); }, 300);
      let shot = null, res = null, failed = null;
      timerBusy = true;
      try {
        shot = formShot(c);
        res = await api("POST", `/api/v1/documents/${enc(name)}/command`, shot.sent, bg);
      } catch (err) {
        failed = err;
      } finally {
        clearInterval(watch);
        timerBusy = false;
        if (flight === ctl) flight = null;
      }
      if (mine !== run) return; // orada tugmasi bosildi: taymer qaytadan boşlangan
      if (!slot.isConnected) { stop(); return; }
      if (!onScreen()) { soon(); return; } // boşqa sahifa yuklanyapti: natija ham, xato ham endi kerak emas
      if (failed) { fail(failed); return; }
      errShown = ""; errHeld = null; fails = 0;
      if (document.hidden || busy() || !shot.fresh(res)) { soon(); return; }
      try {
        quietly(() => { shot.apply(res); relogic(); });
      } catch (err) {
        failed = err;
      }
      showUserMessages(bg.messages);
      if (failed) fail(failed); else if (res.stop_timer) stop(); else arm(c.every);
    };
    return { start, stop, active: () => on };
  };
  // formShot - buyruqqa yuborilgan qiymatlar surati. Natija faqat forma özgarmagan bölsa (fresh) qöyiladi (apply).
  const formShot = (c) => {
    const noCalc = computeSeq !== computeDone; // yölda hisob tiklansa ham taqqoslaş bir xil: natijani foydalanuvçining özgarişi eskirtiradi
    const sent = cmdBody(c, noCalc), text = JSON.stringify(sent), rows = allEntries();
    const was = (e) => ({ rows: sent.sections[e.name], entries: rows.get(e.name), noCalc });
    return {
      sent,
      fresh: (res) => JSON.stringify(cmdBody(c, noCalc)) === text && !editors.some((e) => (res.sections || {})[e.name] && !e.canApply(res.sections[e.name], was(e))),
      apply: (res) => { put(headFields, headInputs, res.header, sent.header, setHead); applySections(res.sections, was); },
    };
  };

  // typing - maydonga yozilmoqda, hali tasdiqlanmagan (change yöq); 10 soniya jim tursa - tugagan.
  let typedAt = 0;
  const typing = () => Date.now() - typedAt < 10000;
  const watchTyping = (root) => {
    root.addEventListener("input", (e) => { if (e.isTrusted && !/^(checkbox|radio)$/.test(e.target.type)) typedAt = Date.now(); });
    for (const type of ["change", "focusout"]) root.addEventListener(type, (e) => { if (e.isTrusted) typedAt = 0; });
  };
  const formInputs = () => [dateInput, ...headerInputs.map(([, i]) => i), ...editors.flatMap((e) => e.entriesNow().flatMap((x) => x.inputs))];
  // noCalc - formula joriy qiymatlardan hisoblanmagan (server rad etgan yoki javob bölmagan): hisoblanadigan maydonlar böş ketadi,
  // formada oldingi qiymatlarniki turibdi.
  const cmdBody = (c, noCalc) => {
    const calc = (f) => noCalc && f.formula;
    return {
      command: c.name,
      header: { date: dateInput.blank() ? "" : dateInput.get(), ...Object.fromEntries(headerInputs.map(([f, i]) => [f.name, calc(f) ? "" : rawValueOf(f, i)])) },
      sections: Object.fromEntries(editors.map((e) => [e.name, e.rawRows(calc)])),
    };
  };
  // onChangeDone - saqlaş, ötkaziş va buyruqdan oldin: qöyilayotgan qatorlar va navbatdagi hisoblar tugasin, aks holda hujjat
  // ularsiz yoki eski summa bilan ketadi. Saqlaş va ötkazişda (write) javobsiz qolgani bir marta qayta söraladi; yana javob
  // bölmasa saqlanmaydi. Buyruq uni kutmaydi: şu xatoni tuzatadigan buyruqning özi bölişi mumkin (tozalaş).
  const onChangeDone = async (write) => {
    if (opening) await opening;
    ocClash = null;
    for (let again = false; ;) {
      for (const e of editors) await e.settled();
      kickOnChange(true); // kutiş davomida çala sana tugallangan bölişi mumkin
      if (ocRun) { await ocRun; continue; }
      if (!write) return;
      if (ocClash) throw ocClash;
      const lost = ocLost.filter((j) => !rowGone(j));
      if (!lost.length) return;
      if (again) throw lost[0].err;
      again = true;
      for (const j of lost) runOnChange(j.key, j.rowFields, j.rowMap, j.keep, j.open, j.first);
    }
  };
  // Tabel qismi o'zgarishlari (2026-12-07, P2: set_rows / add_row / clear_rows).
  const applySections = (secs, was) => {
    for (const e of editors) if (secs && secs[e.name]) e.applyChange(secs[e.name], was && was(e));
    if (secs && Object.keys(secs).length) scheduleCompute();
  };
  if (!locked) for (const [f, i] of headerInputs) if (watched.has(f.name)) i.el.addEventListener("change", () => runOnChange(f.name));

  const editors = doc.sections.map((sec) => sectionEditor(sec, (data.sections && data.sections[sec.name]) || [], locked, layoutSectionsForm(doc.form), {
    defaults: Object.fromEntries(sec.fields.filter((f) => defOf(f) !== undefined).map((f) => [f.name, defOf(f)])),
    watch: new Set([...watched].filter((k) => k.startsWith(sec.name + ".")).map((k) => k.slice(sec.name.length + 1))),
    onChange: (field, rowFields, rowMap, keep) => runOnChange(`${sec.name}.${field}`, rowFields, rowMap, keep),
    docName: name,
    single: singleFields(sec.fields, singleCats),
    isNew: !id,
    onEdit: () => { scheduleCompute(); kickSoon(); }, // qator öçirilgani ham: çala sana u bilan ketgan bölişi mumkin
    pick: (doc.pick || []).find((p) => p.section === sec.name) || autoPick(sec),
    format: (doc.list_format || []).filter((r) => r.section === sec.name),
  }));
  for (const e of editors) e.el.addEventListener("focusout", kickSoon);
  // Hisoblanadigan maydonlar (2026-12-07, formula): kiritish o'zgarganda server hisoblaydi (forma qiymatiga
  // tayanmaydi - saqlashda ham qayta hisoblanadi); 300 ms kutib, oxirgi so'rov natijasi qo'yiladi. Kiritiş özgargan zahoti
  // yöldagi sörovning javobi eskiradi (computeSeq).
  function scheduleCompute() {
    if (!hasFormulas || locked) return;
    computeByUser = computeByUser || !apiQuiet;
    computeFails = 0;
    if (computeBad) { computeErr = null; computeBad = false; } // aloqa xatosi birinçi muvaffaqiyatgaça qoladi: buyruq va taymer osilgan hisobni kutmaydi
    const seq = ++computeSeq;
    clearTimeout(computeTimer);
    computeTimer = setTimeout(() => compute(seq), 300);
  }
  // compute - şu kiritişlarning (seq) hisobi. Yiqilgani hisoblangan sanalmaydi (computeErr): formada eski yiğindi turibdi. Aloqa
  // uzilgan bölsa siyraklaşib, fonda qayta urinadi va tugaguniça yiqilgan holat qoladi; server qiymatni rad etsa (computeBad,
  // masalan çala son "12,") - keyingi özgarişda.
  async function compute(seq) {
    const user = computeByUser;
    computeByUser = false;
    computeRun = seq;
    const slow = setTimeout(() => { if (seq === computeSeq) computeErr = computeErr || true; }, computeSlow);
    try {
      const res = await api("POST", `/api/v1/documents/${enc(name)}/compute`, {
        header: Object.fromEntries(headerInputs.filter(([f]) => !f.formula).map(([f, i]) => [f.name, rawValueOf(f, i)])),
        sections: Object.fromEntries(editors.map((e) => [e.name, e.rawRows()])),
      }, { user, limit: timerLimit });
      if (seq !== computeSeq) return;
      quietly(() => {
        for (const [k, v] of Object.entries(res.header || {})) { const f = doc.header.find((x) => x.name === k); if (f) setInputValue(f, inputByName.get(k), v); }
        for (const e of editors) e.setFormulaRows((res.sections || {})[e.name]);
      }, !user);
      if (seq === computeSeq) { computeDone = seq; computeErr = null; }
      computeFails = 0;
    } catch (err) {
      if (seq !== computeSeq) return;
      computeErr = err;
      computeBad = !!err.status && !noAnswer(err);
      if (noAnswer(err) && slot.isConnected) {
        computeTimer = setTimeout(() => { if (slot.isConnected) compute(seq); }, Math.min(60000, 1000 * 2 ** computeFails++));
      }
    } finally {
      clearTimeout(slow);
      if (computeRun === seq) computeRun = 0;
    }
  }
  // computing - formulalar formadagi joriy qiymatlardan hisoblanyapti. computed - buyruq oldidan: hisob tugaşi kutiladi, yiqilgani
  // bir marta qayta urinadi, lekin eng köpi 3 soniya kutiladi. Yiqilgan hisob buyruqni ham, taymerni ham töxtatmaydi (yiğindilar
  // ularga böş boradi): yiğindiga bog'liq bölmagani işlayveradi, server rad etgan qiymatni buyruqning özi tuzatadigan bölişi mumkin.
  const computing = () => computeSeq !== computeDone && !computeErr;
  const computed = async () => {
    if (computeErr && !computeBad) {
      if (computeRun !== computeSeq) { clearTimeout(computeTimer); computeByUser = true; compute(computeSeq); }
      for (const end = Date.now() + 3000; computeErr && computeRun === computeSeq && Date.now() < end && slot.isConnected;) await sleep(50);
    }
    while (computing() && slot.isConnected) await sleep(50);
  };
  if (hasFormulas && !locked) {
    for (const [f, i] of headerInputs) if (!f.formula) { i.el.addEventListener("input", scheduleCompute); i.el.addEventListener("change", scheduleCompute); }
    if (!id) scheduleCompute();
  }

  // capture - formadagi qiymatlar; missing (massiv) berilsa böş majburiy maydon xato emas, şu röyxatga qöşiladi.
  const capture = (missing) => {
    settleDate(); // tugma maydondan çiqmasdan bosilgan bölişi mumkin (klaviatura)
    const inputs = sendable(headerInputs).filter(([f]) => !f.formula);
    return {
      header: { ...(missing ? collect(inputs, missing, headerInputs) : Object.fromEntries(inputs.map(([f, i]) => [f.name, i.get()]))), date: dateInput.get() },
      sections: Object.fromEntries(editors.map((e) => [e.name, e.get(missing)])),
    };
  };
  // captureFull - ötkaziş va (incomplete_drafts bölmagan hujjatda) saqlaş uçun: hamma majburiy maydon töldirilgan bölişi
  // şart, böşlarining hammasi birdan aytiladi va belgilanadi.
  const captureFull = () => {
    const missing = [];
    const body = capture(missing);
    needFilled(missing);
    return body;
  };
  // save(body) - ötkazişdan oldin captureFull() natijasi bilan; body berilmasa - qoralama. savedText - natija xabari.
  let savedText = "";
  const save = async (body) => {
    savedText = t("common.saved");
    if (!body && doc.incomplete_drafts) {
      const missing = [];
      body = capture(missing);
      if (missing.length) {
        body.incomplete = true;
        savedText += ". " + incompleteText(missing.map((x) => x.place));
      }
    }
    body = body || captureFull();
    if (!id && onecInfo) body.onec_create = onecCreateList(onecInfo, body);
    if (!id) { // asos belgisi (2026-12-17): `interactive_create: false` hujjat faqat asosida yaratiladi
      const ref = (prefill && prefill.basedOn) || (onecInfo && onecInfo.based_on);
      if (ref) body.based_on = ref;
    }
    if (id) {
      if (data.header.version != null) body.version = data.header.version; // orada boşqa odam saqlagan bölsa - rad etiladi
      const res = await api("PUT", `/api/v1/documents/${enc(name)}/${enc(id)}`, body);
      if (res && res.version) data.header.version = res.version; // ötkaziş rad etilsa forma oçiq qoladi
      return id;
    }
    const newId = (await api("POST", `/api/v1/documents/${enc(name)}`, body)).id;
    state.openedForm = `${name}/${newId}`; // şu formaning özi: on_open qayta bajarilmaydi
    if (onecInfo) { // yaratilgan elementlar endi bazada - "+ nom" belgisi va eski ro'yxat keshi tozalanadi
      for (const p of onecInfo.pending || []) { state.refLbl.delete(`${p.catalog}/${p.id}`); state.refs.delete(p.catalog); }
    }
    return newId;
  };
  const reopen = (docId) => {
    if (docId === id) render();
    else go(`document/${name}/${docId}`, true);
  };

  const buttons = [];
  const button = (label, cls, fn) => {
    const b = h("button", { type: "button", class: "btn " + cls }, label);
    b.addEventListener("click", () => act(slot, buttons, fn));
    buttons.push(b);
    return b;
  };

  // O'chirish belgisi (2026-09-18). O'tkazilgan hujjatni belgilash 1C'dagidek
  // avval o'tkazishdan chiqaradi (serverda, bitta tranzaksiyada).
  const markBtn = id && doc.can_write !== false && !(posted && (doc.can_unpost === false || closedTill))
    ? deletionMarkButton(`/api/v1/documents/${enc(name)}/${enc(id)}`, deleted, slot,
      "", (res) => { warnPastShort(name, id, res); done(render); }, posted)
    : null;

  // Shu hujjat ASOSIDA kiritilishi mumkin bo'lgan hujjat turlari (metadata'dagi
  // `based_on` ro'yxatining teskarisi). Faqat saqlangan va belgilanmagan hujjatda.
  const basedOnTargets = id && !deleted
    ? (state.meta.documents || []).filter((d) => (d.based_on || []).includes(name))
    : [];
  const basedOnButtons = basedOnTargets.map((tgt) => {
    const b = cmdTag("based_on:" + tgt.name, h("button", { type: "button", class: "btn" }, t("doc.based_on", { doc: lbl(tgt) })));
    b.addEventListener("click", () => discardOk() && act(slot, [b], async () => {
      const res = await api("POST", `/api/v1/documents/${enc(tgt.name)}/based-on`, { source: name, source_id: id });
      done(() => {
        state.prefill = { doc: tgt.name, header: res.header, sections: res.sections, basedOn: res.based_on };
        if (res.source_blanks) toast(t("doc.source_incomplete", { fields: blanksText(res.source_blanks) }), "info");
        go(`document/${tgt.name}/new`, true);
      });
    }));
    return b;
  });

  // Nusxa olish (2026-12-01, 1C "Скопировать"): yangi hujjat shu sarlavha va qatorlar bilan — raqamsiz,
  // o'tkazilmagan; foydalanuvchi tekshirib saqlaydi. Tizim maydonlari ko'chirilmaydi.
  const copyBtn = id && doc.can_create !== false ? h("button", { type: "button", class: "btn", onclick: () => copyDocument(doc, name, data) }, t("doc.copy")) : null;

  const write = (fn) => () => writing([dateInput.el, ...headerInputs.map(([, i]) => i.el), ...editors.map((e) => e.el)], fn);

  // O'tkazish (saqlab): closeAfter - muvaffaqiyatli bo'lsa ro'yxatga qaytiladi ("Провести и закрыть", 2026-12-12).
  const postFlow = async (closeAfter) => {
    if (dateInput.blank()) throw new Error(t("doc.enter_posting_date"));
    dateInput.get(); // çala bölsa xato
    await onChangeDone(true);
    const full = captureFull();
    const docId = await save(full);
    let res;
    try {
      res = await postDocument(name, docId, full.header.date);
    } catch (err) {
      if (err.cancelled) { // B67: foydalanuvchi savolga "yo'q" dedi - hujjat saqlangan, o'tkazilmagan
        toast(t("doc.post_cancelled"));
        done(() => reopen(docId));
        return;
      }
      // Hujjat saqlandi, lekin o'tkazilmadi: yangi hujjat sahifasida
      // qolsak, qayta bosish IKKINCHI nusxa yaratardi.
      if (docId !== id) {
        err.message = t("doc.saved_not_posted") + errText(err);
        let shown = false;
        done(() => { shown = true; state.flash = err; go(`document/${name}/${docId}`, true); });
        if (!shown) toast(err, "err");
        return;
      }
      throw err;
    }
    toast(t("doc.posted_toast"));
    warnPastShort(name, docId, res);
    done(() => { if (closeAfter) go(`document/${name}`, true); else reopen(docId); });
  };

  // Qayta o'tkazish (0.56, 1C kabi): o'tkazilgan hujjat yangi mazmun bilan bitta amalda qayta o'tkaziladi.
  // Muvaffaqiyatsiz bo'lsa server hujjatni avvalgi mazmuni bilan o'tkazilgan holda qoldiradi.
  const repostFlow = async (closeAfter) => {
    if (dateInput.blank()) throw new Error(t("doc.enter_posting_date"));
    await onChangeDone(true);
    const url = `/api/v1/documents/${enc(name)}/${enc(id)}/repost`;
    const body = { ...captureFull(), interactive: true };
    if (data.header.version != null) body.version = data.header.version;
    let res;
    try {
      res = await api("POST", url, body);
    } catch (err) {
      if (err.code !== "confirm_required" || !err.body || !err.body.question) throw err;
      if (!window.confirm(err.body.question)) { toast(t("doc.post_cancelled")); return; }
      res = await api("POST", url, { ...body, confirmed: true });
    }
    toast(t("doc.reposted_toast"));
    warnPastShort(name, id, res);
    done(() => { if (closeAfter) go(`document/${name}`, true); else reopen(id); });
  };

  let actions;
  if (deleted) {
    actions = [h("span", { class: "spacer" }), cmdTag("mark", markBtn)];
  } else if (posted) {
    const edit = !readonlyPosted;
    actions = [ // tartib (0.60.1): ötkaziş, saqlaş, ötkazib yopiş; öng tomonda bekor qiliş va belgi
      edit ? cmdTag("post", hotkey("post", button(t("doc.post_action"), "primary", write(() => repostFlow(false))))) : null,
      edit ? cmdTag("save", hotkey("save", button(t("common.save"), "", write(() => repostFlow(false))))) : null,
      edit ? cmdTag("post_close", button(t("doc.post_and_close"), "", write(() => repostFlow(true)))) : null,
      h("span", { class: "spacer" }),
      doc.can_unpost !== false && !closedTill ? cmdTag("unpost", button(t("doc.unpost"), "danger", async () => {
        if (!discardOk()) return;
        const res = await api("POST", `/api/v1/documents/${enc(name)}/${enc(id)}/unpost`);
        toast(t("doc.unposted_toast"));
        warnPastShort(name, id, res);
        done(render);
      })) : null,
      cmdTag("mark", markBtn),
    ].filter(Boolean);
  } else {
    const end = h("span", { class: "spacer" });
    actions = [
      doc.can_post !== false ? cmdTag("post", hotkey("post", button(t("doc.save_and_post"), "primary", write(() => postFlow(false))))) : null,
      cmdTag("save", hotkey("save", button(t("common.save"), doc.postable === false ? "primary" : "", write(async () => {
        await onChangeDone(true);
        const docId = await save();
        toast(savedText, savedText === t("common.saved") ? undefined : "info");
        done(() => reopen(docId));
      })))),
      doc.can_post !== false ? cmdTag("post_close", button(t("doc.post_and_close"), "", write(() => postFlow(true)))) : null,
      end,
      cmdTag("mark", markBtn),
    ].filter(Boolean);
    // Forma buyruqlari (2026-12-07, form_commands:): server skripti joriy qiymatlar bilan bajariladi, natija
    // formaga qo'llanadi (saqlanmaydi - foydalanuvchi tekshirib saqlaydi).
    const commands = doc.form_commands || [];
    const cmdButtons = commands.filter((c) => c.button !== false).map((c) => cmdTag("cmd:" + c.name, button(lbl(c), "", async () => {
      const timer = formTimers.get(c.name), ran = timer && timer.active();
      needWhole(formInputs());
      if (ran) timer.start(); // vaqt qayta sanaladi, yöldagi sörovi uziladi
      do { // hisob kutilayotganda foydalanuvçi yana özgartirgan bölişi mumkin
        await onChangeDone();
        await computed();
      } while (slot.isConnected && (ocRun || computing()));
      needWhole(formInputs());
      const shot = formShot(c);
      const res = await api("POST", `/api/v1/documents/${enc(name)}/command`, shot.sent, { user: true, limit: timerLimit * 5 });
      if (!onScreen()) return;
      needWhole(formInputs()); // javob kelguniça sana çala yozilgan bölsa natija qöyilmaydi: u yozilganini öçirib yuborardi
      if (!shot.fresh(res)) throw new Error(t("doc.command_stale")); // natija eski qiymatlarniki (masalan boşqa tovarning narxi)
      shot.apply(res);
      relogic();
      if (!timer) return;
      if (res.stop_timer) timer.stop();
      else if (!ran) timer.start(); // stop_timer() bilan töxtagani buyruq bajarilgandan keyin davom etadi
    })));
    for (const c of commands) if (c.every) formTimers.set(c.name, formTimer(c));
    if (cmdButtons.length) actions.splice(actions.indexOf(end), 0, ...cmdButtons);
  }

  // Bosqich (Document.States, 2026-09-19; marshrut B71): saqlangan, belgilanmagan hujjatda tanlash. Marshrut
  // (state_route) bo'lsa - faqat joriy bosqichdan ruxsat etilgan va rolga mos o'tishlar; warn rejimida qolganlari
  // "marshrutdan tashqari" guruhida. Yuqorida marshrut sxemasi (joriy bosqich ajratilgan).
  let stageEl = null;
  if (id && doc.states.length && !deleted) {
    let current = data.header.state || doc.states[0];
    const box = h("div", { class: "actions-bar card stage-bar" });
    const draw = () => {
      box.replaceChildren(...[h("b", null, t("doc.col_stage") + ": "), stageSelect(), doc.state_route ? routeDiagram(doc, current) : null].filter(Boolean));
    };
    const stageSelect = () => {
      const route = doc.state_route;
      const opt = (st, label) => h("option", { value: st }, label || valLbl(doc.state_synonyms, st));
      let children;
      if (!route) {
        children = doc.states.map((st) => opt(st));
      } else {
        const next = routeNext(route, current);
        const others = doc.states.filter((st) => st !== current && !next.includes(st));
        children = [opt(current), ...next.map((st) => opt(st, "→ " + valLbl(doc.state_synonyms, st)))];
        if (route.enforce !== "strict" && others.length) {
          children.push(h("optgroup", { label: t("stages.off_route_group") }, others.map((st) => opt(st))));
        }
      }
      const sel = h("select", null, children);
      sel.value = current;
      sel.disabled = sel.options.length < 2;
      sel.addEventListener("change", async () => {
        sel.disabled = true;
        try {
          const res = await api("POST", `/api/v1/documents/${enc(name)}/${enc(id)}/state`, { state: sel.value });
          current = sel.value;
          if (res && res.version) data.header.version = res.version;
          toast(res && res.off_route ? t("stages.off_route_toast") : t("doc.stage_changed_toast"), res && res.off_route ? "err" : undefined);
        } catch (err) {
          toast(err, "err");
        }
        draw();
      });
      return sel;
    };
    draw();
    stageEl = box;
  }
  const approvalEl = id && doc.approval ? approvalBox(doc, name, id, posted || deleted, () => data.header.version) : null;

  const effects = posted ? await documentEffects(doc, id) : null;
  const attachEl = id ? attachmentsSection("documents", name, id, false, posted) : null;
  // Tugmalar paneli joyi (2026-12-06, app.yaml `ui.form_actions`): panel - o'ngdagi qotirilgan panel (2026-12-08,
  // standart: holat, bosqich, kelişuv, amallar, so'nggi tarix), bottom - pastda, top - tepada, both - ikkalasida.
  const fa = uiPrefs.form_actions;
  const panel = fa === "panel";
  const head = pageHead(id ? (data.header.number ? `${lbl(doc)} ${data.header.number}` : `${lbl(doc)} …${shortId(id)}`) : t("doc.new_title", { name: lbl(doc) }), t("common.document"),
    id && !panel ? [docStatus(doc, posted, deleted), incompleteMark(data.blanks)] : null,
    // Bosma shakllar va "asosida kiritish" (2026-12-12, OneBase kabi): bittadan köp bo'lsa - oçiladigan röyxat.
    id ? printMenu("documents", doc, id, data.blanks) : null,
    dropMenu(t("doc.based_on_menu"), basedOnButtons),
    id ? dropMenu(t("related.menu"), relatedLinks(doc.related, id, data.header)) : null,
    id && hasStructure(name) ? cmdTag("structure", h("button", { type: "button", class: "btn", onclick: () => showStructure(name, id) }, t("structure.title"))) : null,
    posted ? movementsButton(doc, () => ({ id, number: data.header.number })) : null,
    cmdTag("copy", copyBtn),
    id && !panel ? cmdTag("history", historyButton("document", name, id)) : null,
    cmdTag("list", h("a", { class: "btn", href: `#/document/${enc(name)}` }, t("common.to_list"))));
  const notice = deleted
    ? h("div", { class: "alert info" }, t("doc.marked_notice"))
    : closedTill ? h("div", { class: "alert warn period-locked" }, t(closedTill.role ? "errmsg.period_locked_role" : "errmsg.period_locked", { lock: wallDate(closedTill.date) }) + ". " + t(posted ? "doc.period_locked_posted" : "doc.period_locked_draft"))
    : posted ? h("div", { class: "alert info" + (readonlyPosted ? " posted-readonly" : "") }, t(readonlyPosted ? "doc.posted_readonly" : "doc.posted_notice")) : null;
  const noActions = !actions.some((x) => x && x.tagName === "BUTTON"); // hamma amalga huquq yöq: böş panel çizilmaydi
  const hasLayout = doc.form && (doc.form.layout || []).length; // 0.31: elementlar daraxti
  // Дата va Номер formada (2026-12-20): layout'da joylangan bölsa - şu joyda (guruhda, yonma-yon), aks holda avvalgidek
  // tepadagi qatorda. Raqam doim faqat öqiş; yangi hujjatda bo'ş (dastur beradi).
  const placedSys = hasLayout ? layoutFieldNames(doc.form.layout) : new Set();
  const numberEl = h("input", { class: "doc-number", value: data.header.number || "", disabled: true, size: 16, placeholder: t("doc.number_auto") });
  const sysFields = [{ name: "date", type: "timestamp", title: t("doc.col_date") }];
  if (doc.numbered) sysFields.push({ name: "number", type: "string", title: t("doc.col_number") });
  const sysInputs = new Map([
    ["date", { el: h("span", { class: "doc-date-field" }, dateInput.el, locked ? null : mode), input: dateInput.el, get: dateInput.get, blank: dateInput.blank }],
    ["number", { el: numberEl, get: () => numberEl.value, blank: () => !numberEl.value }],
  ]);
  const dateBarItems = [
    data.header.number && !placedSys.has("number") ? h("label", { class: "period" }, t("doc.col_number"), numberEl) : null,
    placedSys.has("date") ? null : h("label", { class: "period" }, t("doc.col_date"), dateInput.el),
    locked || placedSys.has("date") ? null : mode,
  ].filter(Boolean);
  const dateBar = dateBarItems.length ? h("div", { class: "card doc-date-bar" }, ...dateBarItems) : null;
  const body = [
    hasLayout ? formTreeEl(doc.form, doc.header.filter((f) => !hiddenHead.has(f.name)), (f) => sysInputs.get(f.name) && placedSys.has(f.name) ? sysInputs.get(f.name) : inputByName.get(f.name),
      new Map(doc.sections.map((sec, i) => [sec.name, editors[i].el])), true, sysFields)
      : [formGroupsEl(doc.header.filter((f) => !hiddenHead.has(f.name)), doc.form, (f) => inputByName.get(f.name)), editors.map((e) => e.el)],
    formHTMLBlocks("documents", name, id, doc.form),
  ];
  if (!locked) markRequired(headerInputs);
  const editable = (...children) => { // formaning ildizi; editable - "kim tahrirlayapti" uçun (editingForm)
    const el = h("div", { class: "doc-form" + (locked ? " doc-locked" : "") }, ...children);
    // Bloklar orasi (2026-12-28): şu forma (`form.gap`), bölmasa dastur (`ui.form_gap`); ikkalasi yöq - 6 px (style.css).
    const gap = doc.form && doc.form.gap != null ? doc.form.gap : (state.meta.ui || {}).form_gap;
    if (gap != null && gap !== "") el.style.setProperty("--form-gap", `${Number(gap)}px`);
    el.editable = !!id && !locked && doc.can_write !== false;
    if (formTimers.size && doc.can_write !== false) whenShown(el, () => { watchTyping(el); for (const x of formTimers.values()) x.start(); });
    // Qayta oçilgan yarimta qoralama: töldirilmagan maydonlar darhol belgilanadi (D-L2).
    if (el.editable && data.blanks && slot.locate) whenShown(el, () => {
      for (const field of data.blanks.fields) { const x = slot.locate({ field, message: "" }); if (x) flagField(x); }
    });
    return el;
  };
  if (panel) {
    // Tor ekranda (1100 px gaça) panel hujjat tepasida bitta qator: holat, ötkaziş va saqlaş. Qolgan amallar va tarix "Yana"
    // bosilgaç oçiladi, aks holda hujjatning özi ekrandan pastda boşlanardi (O179).
    const fold = h("button", { type: "button", class: "btn doc-aside-fold", "aria-expanded": "false", onclick: () => fold.setAttribute("aria-expanded", String(aside.classList.toggle("open"))) }, t("form.more"));
    const aside = h("aside", { class: "card doc-aside", "aria-label": t("doc.panel_title") },
      id && docStatus(doc, posted, deleted) ? h("div", null, h("h4", null, t("doc.panel_state")), statusBadge(posted, deleted), incompleteMark(data.blanks)) : null,
      stageEl,
      approvalEl,
      noActions ? null : h("div", null, h("h4", null, t("doc.row_actions")), h("div", { class: "doc-aside-actions" }, actions)),
      noActions && !id ? null : fold,
      id ? docAsideHistory(name, id) : null);
    return editable(
      head, slot, notice,
      onecInfo ? onecFillPanel(name, onecInfo, capture) : null,
      h("div", { class: "doc-layout" }, h("div", { class: "doc-main" }, effects, dateBar, body, attachEl), aside));
  }
  const actionsBar = h("div", { class: "actions-bar card", hidden: noActions }, actions);
  if (fa === "top") actionsBar.classList.add("top-actions");
  const topBar = fa === "top" ? actionsBar : fa === "both" ? mirrorBar(actionsBar) : null;
  const form = editable(
    head, slot, notice,
    onecInfo ? onecFillPanel(name, onecInfo, capture) : null,
    topBar,
    stageEl,
    approvalEl,
    effects,
    dateBar,
    body,
    fa === "top" ? null : actionsBar,
    attachEl);
  if (fa === "both" && !noActions) showWhenLong(actionsBar, form);
  return form;
}

// docAsideHistory - hujjat panelidagi so'nggi 3 ta voqea (2026-12-08); to'liq tarix - "История" oynasida.
function docAsideHistory(name, id) {
  const list = h("div", { class: "doc-aside-hist" }, h("span", { class: "muted" }, t("common.loading")));
  api("GET", `/api/v1/history/document/${enc(name)}/${enc(id)}`).then((evs) => {
    const last = (evs || []).slice().sort((a, b) => String(b.at).localeCompare(String(a.at))).slice(0, 3);
    list.replaceChildren(...(last.length
      ? last.map((e) => h("div", null, t("history." + e.action), h("span", { class: "muted" }, localTime(e.at) + " · " + (e.user || "—"))))
      : [h("span", { class: "muted" }, t("history.empty"))]));
  }, () => list.replaceChildren(h("span", { class: "muted" }, "—")));
  return h("div", { class: "doc-aside-hist-box" }, h("h4", null, t("history.title")), list,
    h("button", { type: "button", class: "btn", style: "margin-top:6px", onclick: () => historyButton("document", name, id).click() }, t("doc.history_all")));
}

async function registerView(name) {
  const reg = metaOf("registers", name);
  const mkey = `register/${name}`; // harakatlar sahifasi
  const bkey = `balance/${name}`; // qoldiqlar sahifasi (mustaqil)
  const showBalance = keepsBalance(reg);
  const asOfIso = state.regAsOf.get(name) || ""; // qoldiq sanasi (bo'sh — hozirgacha)
  const fx = routeFilter();
  const fxDims = Object.fromEntries(Object.entries(fx).filter(([k]) => reg.dimensions.some((d) => d.name === k))); // qoldiq - faqat o'lçovlar böyiça
  const [allMoves, allBal] = await Promise.all([
    api("GET", `/api/v1/registers/${enc(name)}${pagedQuery(mkey, true, { extra: fx })}`),
    showBalance
      ? api("GET", `/api/v1/registers/${enc(name)}/balances${pagedQuery(bkey, false, { extra: { hide_zero: "true", ...(asOfIso ? { as_of: asOfIso } : {}), ...fxDims } })}`)
      : Promise.resolve([]),
  ]);
  const refs = await preloadRefs([...reg.dimensions, ...reg.resources, ...reg.attributes], [...pageRows(allMoves), ...pageRows(allBal)]);
  if (!allMoves.length && pageOf(mkey) > 0) { state.pages.delete(mkey); return registerView(name); }
  if (!allBal.length && pageOf(bkey) > 0) { state.pages.delete(bkey); return registerView(name); }
  const moves = pageRows(allMoves);
  const balRows = pageRows(allBal).map((b) => ({ ...b.key, ...b.resources }));
  await preloadRecorderNumbers(moves);
  const parts = [pageHead(lbl(reg), reg.kind === "balance" ? t("reg.kicker_balance") : t("reg.kicker_turnover"),
    showBalance ? h("a", { class: "btn", href: `#/regturnover/${enc(name)}` }, t("regturn.link")) : null), await fixedFilterBar([...reg.dimensions, ...reg.resources, ...reg.attributes], fx)];

  if (showBalance) {
    // Joriy qoldiq (2026-09-19): registrning o'zidan, o'lchov kalitlari bo'yicha
    // sahifalangan (GET .../balances, nol qoldiqlar yashirin) — harakatlar
    // ro'yxatiga bog'liq EMAS, shuning uchun harakatlarni sahifalash uni buzmaydi.
    const asOfInp = input({ name: "as_of", type: "timestamp" }, asOfIso || undefined, { label: t("common.date") });
    const asOfBtn = h("button", { type: "button", class: "btn" }, t("common.show"));
    const asOfErr = h("div");
    asOfBtn.addEventListener("click", () => {
      try { state.regAsOf.set(name, asOfInp.blank() ? "" : asOfInp.get()); } catch (err) { showFormError(asOfErr, err); return; }
      state.pages.delete(bkey);
      render();
    });
    parts.push(h("section", { class: "card" }, h("h2", null, asOfIso ? t("reg.balance_at", { date: wall(asOfIso) }) : t("reg.current_balance")),
      h("div", { class: "inline" }, h("label", { class: "period" }, t("common.date"), asOfInp.el), asOfBtn), asOfErr,
      table([...reg.dimensions, ...reg.resources].map((f) => fieldCol(f, refs)), balRows, { empty: t("reg.balance_empty") }),
      pagerEl(bkey, allBal)));
  }

  parts.push(h("section", { class: "card" }, h("h2", null, t("reg.movements")),
    table(registerColumns(reg, refs, true), moves, {
      empty: t("reg.no_movements_hint"),
    }),
    pagerEl(mkey, allMoves)));
  return h("div", null, parts);
}

// Registr "qoldiq va aylanmalar" (2026-09-19, 1C: ОстаткиИОбороты / Обороты): davr tanlanmasa —
// har o'lchov kaliti uchun davr boshidagi qoldiq, kirim, chiqim va oxirgi qoldiq; davr darajasi
// (kun/hafta/oy/chorak/yil/hujjat) tanlansa — har davr uchun kirim, chiqim va aylanma (GET
// .../period-turnover). Hisob serverda (decimal aniq) — brauzer faqat chizadi.
const PERIOD_LEVELS = ["day", "week", "month", "quarter", "year", "recorder"];

// keepsBalance - registrda qoldiq bormi: faqat aylanma yuritadiganida qoldiq va aylanmalar sörovi rad etiladi.
const keepsBalance = (reg) => reg.kind === "balance" && reg.resources.length > 0;

async function regTurnoverView(name) {
  const reg = metaOf("registers", name);
  if (!keepsBalance(reg)) { // sahifaga saqlangan havola bilan kirilgan: tugmasi bunday registrda yöq
    return h("div", null, pageHead(lbl(reg), t("reg.kicker_turnover")),
      h("div", { class: "alert info" }, t("regturn.no_balance"), " ", h("a", { href: `#/register/${enc(name)}` }, t("reg.movements"))));
  }
  const pkey = `regturn/${name}`;
  const st = state.regTurnover.get(name) || { from: "", to: "", hideZero: true, period: "", balances: true, fill: false, by: reg.dimensions.map((d) => d.name) };
  const tsField = { name: "period", type: "timestamp" };
  const fromInp = input(tsField, st.from || undefined, { label: t("turnover.from") });
  const toInp = input(tsField, st.to || undefined, { label: t("turnover.to") });
  const hideCb = h("input", { type: "checkbox", checked: st.hideZero });
  const balCb = h("input", { type: "checkbox", checked: st.balances });
  const fillCb = h("input", { type: "checkbox", checked: st.fill });
  const periodSel = h("select", null, h("option", { value: "" }, t("regturn.period_none")),
    PERIOD_LEVELS.map((l) => h("option", { value: l }, t("regturn.period_" + l))));
  periodSel.value = st.period;
  const byBoxes = reg.dimensions.map((d) => ({ n: d.name, f: d, cb: h("input", { type: "checkbox", checked: st.by.includes(d.name) }) }));
  const slot = h("div");
  const show = h("button", { type: "button", class: "btn primary" }, t("common.show"));
  show.addEventListener("click", () => {
    try {
      state.regTurnover.set(name, {
        from: fromInp.blank() ? "" : fromInp.get(),
        to: toInp.blank() ? "" : toInp.get(),
        hideZero: hideCb.checked,
        balances: balCb.checked,
        fill: fillCb.checked,
        period: periodSel.value,
        by: byBoxes.filter((x) => x.cb.checked).map((x) => x.n),
      });
    } catch (err) {
      showFormError(slot, err);
      return;
    }
    state.pages.delete(pkey);
    render();
  });

  const params = new URLSearchParams({ limit: String(PAGE_SIZE + 1), offset: String(pageOf(pkey) * PAGE_SIZE), hide_zero: String(st.hideZero) });
  if (st.from) params.set("from", st.from);
  if (st.to) params.set("to", st.to);
  let path = `/api/v1/registers/${enc(name)}/turnover`;
  if (st.period) {
    path = `/api/v1/registers/${enc(name)}/period-turnover`;
    params.set("period", st.period);
    if (st.balances && st.period !== "recorder") params.set("balances", "true");
    if (st.fill && st.period !== "recorder") params.set("fill", "true");
    if (st.by.length) params.set("by", st.by.join(","));
  }
  const all = await api("GET", `${path}?${params}`);
  const refs = await preloadRefs(reg.dimensions, pageRows(all));
  if (!all.length && pageOf(pkey) > 0) { state.pages.delete(pkey); return regTurnoverView(name); } // sahifa bo'shab qoldi
  const pageData = pageRows(all);

  const nz = (v) => (v == null || /^-?0*(\.0*)?$/.test(String(v)) ? "" : fmtDec(v));
  let cols;
  let rows;
  if (!st.period) {
    rows = pageData.map((r) => ({ ...r.key, _o: r.opening, _p: r.receipt, _e: r.expense, _c: r.closing }));
    cols = reg.dimensions.map((f) => fieldCol(f, refs));
    for (const f of reg.resources) {
      const sfx = reg.resources.length > 1 ? ` (${lbl(f)})` : "";
      cols.push(
        { label: t("regturn.opening") + sfx, num: true, value: (r) => nz(r._o[f.name]) },
        { label: t("movement.receipt") + sfx, num: true, value: (r) => nz(r._p[f.name]) },
        { label: t("movement.expense") + sfx, num: true, value: (r) => nz(r._e[f.name]) },
        { label: t("regturn.closing") + sfx, num: true, value: (r) => nz(r._c[f.name]) },
      );
    }
  } else {
    const withBal = st.balances && st.period !== "recorder";
    rows = pageData.map((r) => ({ ...r.key, _period: r.period, _rt: r.recorder_type, recorder_id: r.period, recorder_type: r.recorder_type, _o: r.opening, _p: r.receipt, _e: r.expense, _t: r.turnover, _c: r.closing }));
    if (st.period === "recorder") await preloadRecorderNumbers(rows);
    cols = [{ label: t("regturn.period_col"), value: (r) => (st.period === "recorder" ? recorderLink(r) : r._period) }];
    cols.push(...byBoxes.filter((x) => st.by.includes(x.n)).map((x) => fieldCol(x.f, refs)));
    for (const f of reg.resources) {
      const sfx = reg.resources.length > 1 ? ` (${lbl(f)})` : "";
      if (withBal) cols.push({ label: t("regturn.opening") + sfx, num: true, value: (r) => nz(r._o[f.name]) });
      cols.push(
        { label: t("movement.receipt") + sfx, num: true, value: (r) => nz(r._p[f.name]) },
        { label: t("movement.expense") + sfx, num: true, value: (r) => nz(r._e[f.name]) },
      );
      cols.push(withBal
        ? { label: t("regturn.closing") + sfx, num: true, value: (r) => nz(r._c[f.name]) }
        : { label: t("regturn.turnover") + sfx, num: true, value: (r) => nz(r._t[f.name]) });
    }
  }

  return h("div", null,
    pageHead(lbl(reg), t("regturn.kicker"), h("a", { class: "btn", href: `#/register/${enc(name)}` }, t("common.to_list"))),
    h("section", { class: "card" },
      formGrid([
        [t("turnover.from"), fromInp.el],
        [t("turnover.to"), toInp.el],
        [t("regturn.period"), periodSel],
        [t("regturn.group_by"), h("div", { class: "checks" }, byBoxes.map(({ f, cb }) => h("label", { class: "toggle" }, cb, " " + lbl(f) + " ")))],
        ["", h("label", { class: "toggle" }, hideCb, " " + t("turnover.hide_zero"))],
        ["", h("label", { class: "toggle" }, balCb, " " + t("regturn.with_balances"))],
        ["", h("label", { class: "toggle" }, fillCb, " " + t("regturn.fill_gaps"))],
      ]),
      slot, h("div", { class: "form-actions" }, show)),
    h("section", { class: "card flush" }, table(cols, rows, { empty: t("turnover.empty") })),
    pagerEl(pkey, all));
}

async function infoView(name) {
  const ir = metaOf("info_registers", name);
  const fields = [...ir.dimensions, ...ir.fields];
  const ikey = `info/${name}`;
  const fx = routeFilter();
  const allRows = await api("GET", `/api/v1/info-registers/${enc(name)}${pagedQuery(ikey, false, { extra: fx })}`);
  const refs = await preloadRefs(fields, pageRows(allRows));
  if (!allRows.length && pageOf(ikey) > 0) { state.pages.delete(ikey); return infoView(name); } // sahifa bo'shab qoldi
  const rows = pageRows(allRows);
  if (ir.recorder) await preloadRecorderNumbers(rows);
  const kicker = t("info.kicker") + (ir.periodic ? t("info.periodic") : "") + (ir.recorder ? t("info.by_document") : "");
  // Excel'dan import (2026-12-01; masalan prays-list): faqat hujjatga bo'ysunmaydigan registr.
  const impBtn = ir.recorder ? null : h("button", {
    type: "button", class: "btn",
    onclick: () => {
      const impFields = [...(ir.periodic ? [{ name: "period", type: "timestamp", synonyms: { en: "Period", ru: "Период", "uz-Cyrl": "Давр", "uz-Latn": "Davr" } }] : []), ...fields];
      importDialog(impFields, {
        title: t("import.catalog_title", { name: lbl(ir) }), submitLabel: t("import.run"), dryRunLabel: t("import.check"),
        onSubmit: async (rows, dry, src) => {
          try {
            const res = await postRows(`/api/v1/info-registers/${enc(name)}/import`, { rows, dry_run: dry }, src);
            if (!res) return null;
            if (dry) return h("div", { class: "alert info" }, t("import.check_ok", { n: res.created, skipped: res.skipped }));
            toast(t("import.done", { n: res.created, skipped: res.skipped }));
            render();
            return true;
          } catch (err) {
            return importErrors(err, impFields, rows);
          }
        },
      });
    },
  }, t("import.from_excel"));
  const parts = [pageHead(lbl(ir), kicker, impBtn), await fixedFilterBar(fields, fx)];

  if (ir.periodic) {
    const asOf = h("input", { type: "datetime-local", step: "1", value: nowLocalInput() });
    const out = h("div");
    const slot = h("div");
    const show = h("button", { type: "button", class: "btn" }, t("common.show"));
    const load = () => act(slot, [show], async () => {
      const res = await api("POST", `/api/v1/info-registers/${enc(name)}/slice-last`, dateVal(asOf, t("common.date")) ? { as_of: fromLocalInput(asOf.value) } : {});
      out.replaceChildren(table(infoColumns(ir, refs, true), res, { empty: t("info.no_value_at_date") }));
    });
    show.addEventListener("click", load);
    parts.push(h("section", { class: "card" },
      h("h2", null, t("info.latest_at_date")),
      h("div", { class: "inline" }, h("label", { class: "period" }, t("common.date"), asOf), show),
      slot, out));
    load();
  }

  if (!ir.recorder) parts.push(infoWriteForm(ir));

  // Audit izi (audit_trail: true, faqat admin): kim, qachon, nimani o'zgartirgani.
  if (ir.audit && (!state.meta.me || state.meta.me.admin !== false)) {
    try {
      const log = await api("GET", `/api/v1/info-registers/${enc(name)}/audit?limit=50`);
      parts.push(h("section", { class: "card" }, h("h2", null, t("audit.title")),
        table([
          { label: t("audit.when"), value: (e) => localTime(e.at) },
          { label: t("audit.user"), value: (e) => e.user || "—" },
          { label: t("audit.action"), value: (e) => t("audit." + e.action.toLowerCase()) },
          { label: t("audit.key"), value: (e) => Object.entries(e.pk).map(([k, v]) => `${k}=${v}`).join(", ") },
          { label: t("audit.diff"), value: (e) => Object.entries(e.diff).map(([k, d]) => ("old" in d ? `${k}: ${d.old} → ${d.new}` : `${k}: ${d.new}`)).join("; ") },
        ], log, { empty: t("audit.empty") })));
    } catch (x) { /* audit ruxsati yo'q yoki backend o'qiy olmaydi — bo'lim ko'rsatilmaydi */ }
  }

  parts.push(h("section", { class: "card" }, h("h2", null, ir.periodic ? t("info.all_records_history") : t("info.records")),
    table(infoColumns(ir, refs, true), rows, { empty: t("common.no_records_yet") }),
    pagerEl(ikey, allRows)));
  return h("div", null, parts);
}

function infoWriteForm(ir) {
  const period = ir.periodic ? input({ name: "period", type: "timestamp" }, null, { label: t("common.date") }) : null;
  if (period) period.el.value = nowLocalInput();
  const inputs = [...ir.dimensions, ...ir.fields].map((f) => [f, input(f, undefined)]);
  const slot = h("div");
  const submit = h("button", { type: "submit", class: "btn primary" }, ir.periodic ? t("common.add") : t("common.save"));
  const form = h("form", { class: "card" },
    h("h2", null, ir.periodic ? t("info.new_value") : t("info.write_value")),
    slot,
    formGrid([...(period ? [[t("common.date"), period.el]] : []), ...inputs.map(([f, i]) => [lbl(f), i.el])]),
    h("div", { class: "form-actions" }, submit));
  markRequired(inputs);
  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    act(slot, [submit], async () => {
      const missing = [], body = collect(sendable(inputs), missing, inputs);
      needFilled(missing);
      if (period) body.period = period.get();
      await api("POST", `/api/v1/info-registers/${enc(ir.name)}`, body);
      toast(t("common.written"));
      render();
    });
  });
  return form;
}

async function chartView(name) {
  state.charts.delete(name); // ro'yxat har ochilganda yangidan
  const accounts = await chartAccounts(name);
  // Hisoblar rejasi - faqat hisoblar röyxati (1C kabi). Summalar alohida sahifada: har buxgalteriya registriga bitta
  // tugma (2026-12-29; avval jadval röyxatning ustida turardi va hisobni topiş uçun uni aylantirib ötiş kerak edi).
  const ledgers = state.meta.ledgers.filter((l) => l.chart === name && l.resources.length);
  const parts = [pageHead(metaLbl("charts", name), t("chart.title"),
    accounts.length ? ledgers.map((l) => h("a", { class: "btn", href: `#/ledgerbalance/${enc(l.name)}` },
      ledgers.length > 1 ? t("ledger.turnover_balance", { name: lbl(l) }) : t("ledger.balance_page"))) : null,
    h("a", { class: "btn primary", href: `#/chart/${enc(name)}/new` }, t("common.new_account")))];

  parts.push(h("section", { class: "card flush" }, table([
    { label: t("common.code"), value: (a) => a.code },
    { label: t("common.name"), value: (a) => (a.off_balance ? h("span", null, a.title, " ", offBadge(a)) : a.title) },
    { label: t("common.parent_account"), value: (a) => a.parent_code || "" },
    { label: t("common.group"), value: (a) => (a.is_group ? t("common.yes") : "") },
    { label: t("common.subconto"), value: (a) => subList(a.required_subconto) },
    { label: t("common.active"), value: (a) => (a.is_active ? t("common.yes") : t("common.no")) },
    { label: t("common.type"), value: (a) => (a.predefined
      ? h("span", { class: "badge draft", title: t("chart.predefined_tip") }, t("chart.predefined"))
      : h("span", { class: "badge ok" }, t("chart.added"))) },
  ], accounts, { empty: t("chart.no_accounts"), onClick: (a) => go(`chart/${name}/${a.id}`) })));
  return h("div", null, parts);
}

// ledgerBalanceView - buxgalteriya registrining aylanma-saldosi hisoblar böyiça, guruh hisoblar jami bilan (2026-09-18;
// 1C: "оборотно-сальдовая ведомость"). Summalar serverdan MATN bölib keladi, brauzerda arifmetika yöq: guruh jamini server
// ANIQ decimalda hisoblaydi (rollup), saldo işorasi böyiça Dt yoki Kt ustuniga qöyiladi. as_of böş - hozirgaça.
// Davr boşi va subkonto kesimi - turnoverView da.
async function ledgerBalanceView(name) {
  const lg = metaOf("ledgers", name);
  state.charts.delete(lg.chart);
  const accounts = await chartAccounts(lg.chart);
  const asOfIso = state.ledgerAsOf.get(name) || "";
  const asOfInp = input({ name: "as_of", type: "timestamp" }, asOfIso || undefined, { label: t("common.date") });
  const asOfBtn = h("button", { type: "button", class: "btn" }, t("common.show"));
  const asOfErr = h("div");
  asOfBtn.addEventListener("click", () => {
    try { state.ledgerAsOf.set(name, asOfInp.blank() ? "" : asOfInp.get()); } catch (err) { showFormError(asOfErr, err); return; }
    render();
  });
  const res = accounts.length && lg.resources.length ? await api("POST", `/api/v1/ledgers/${enc(name)}/balances`, {
    resources: lg.resources.map((f) => f.name),
    accounts: accounts.map((a) => a.id), // ID: dasturda qo'shilgan hisobning nomi yo'q
    rollup: true,
    ...(asOfIso ? { as_of: asOfIso } : {}),
  }) : [];
  const byAcc = new Map(res.map((b) => [b.account, b]));
  const rows = accounts.map((a) => ({ a, b: byAcc.get(a.id) })).filter((x) => x.b && x.b.found);
  const cols = [
    { label: t("common.code"), value: (x) => (x.a.is_group ? h("strong", null, x.a.code) : x.a.code) },
    { label: t("common.name"), value: (x) => {
      const title = x.a.is_group ? h("strong", null, x.a.title) : x.a.title;
      return x.a.off_balance ? h("span", null, title, " ", offBadge(x.a)) : title;
    } },
  ];
  // Nol summa — bo'sh katak (1C'dagidek); tekshiruv matn bo'yicha.
  const nz = (v) => (v == null || /^-?0*(\.0*)?$/.test(String(v)) ? "" : String(v));
  const shown = (v) => (v ? fmtDec(v) : "");
  for (const f of lg.resources) {
    const sfx = lg.resources.length > 1 ? ` (${lbl(f)})` : "";
    const net = (x) => nz(x.b.net[f.name]);
    cols.push(
      { label: t("ledger.debit_turnover") + sfx, num: true, value: (x) => shown(nz(x.b.debit[f.name])) },
      { label: t("ledger.credit_turnover") + sfx, num: true, value: (x) => shown(nz(x.b.credit[f.name])) },
      { label: t("ledger.balance_dt") + sfx, num: true, value: (x) => (net(x) && !net(x).startsWith("-") ? fmtDec(net(x)) : "") },
      { label: t("ledger.balance_ct") + sfx, num: true, value: (x) => (net(x).startsWith("-") ? fmtDec(net(x).slice(1)) : "") },
    );
  }
  return h("div", null,
    pageHead(t("ledger.turnover_balance", { name: lbl(lg) }), t("ledger.balance_page"),
      h("a", { class: "btn", href: `#/turnover/${enc(name)}` }, t("turnover.link")),
      h("a", { class: "btn", href: `#/chart/${enc(lg.chart)}` }, t("chart.title"))),
    h("section", { class: "card" }, h("div", { class: "inline" }, h("label", { class: "period" }, t("chart.balance_date"), asOfInp.el), asOfBtn), asOfErr),
    h("section", { class: "card flush" }, table(cols, rows, { empty: t("ledger.no_entries") })));
}

// chartAccountForm — hisob qo'shish (id yo'q) yoki ko'rish/tahrirlash
// (2026-09-18, 1C modeli). Oldindan belgilangan hisob faqat ko'riladi —
// u sxemada o'zgartiriladi. Subschyot faqat GURUH hisob ostiga.
async function chartAccountForm(name, id) {
  state.charts.delete(name);
  const accounts = await chartAccounts(name);
  const acc = id ? accounts.find((a) => a.id === String(id).toLowerCase()) : null;
  if (id && !acc) throw new Error(t("chart.account_not_found"));
  const back = h("a", { class: "btn", href: `#/chart/${enc(name)}` }, t("chart.back"));
  const slot = h("div");

  if (acc && acc.predefined) {
    return h("div", null, pageHead(`${acc.code} ${acc.title}`, t("chart.kicker", { name: metaLbl("charts", name) }), back),
      h("div", { class: "alert info" }, t(acc.is_group ? "chart.predefined_notice_group" : "chart.predefined_notice_leaf", { name: acc.name })),
      h("section", { class: "card" }, formGrid([
        [t("common.code"), acc.code], [t("common.name"), acc.title], [t("common.parent_account"), acc.parent_code || "—"],
        [t("common.group"), acc.is_group ? t("common.yes") : t("common.no")], [t("common.subconto"), subList(acc.required_subconto) || "—"],
        [t("common.active"), acc.is_active ? t("common.yes") : t("common.no")],
        ...(acc.off_balance ? [[t("chart.off_balance"), t("common.yes")]] : []),
      ])));
  }

  const code = h("input", { type: "text", value: acc ? acc.code : "" });
  const title = h("input", { type: "text", value: acc ? acc.title : "" });
  const active = h("input", { type: "checkbox", checked: acc ? acc.is_active : true });
  const rows = [[t("common.code"), code], [t("common.name"), title]];
  let parent = null, isGroup = null, off = null, subChecks = [];
  if (!acc) {
    parent = h("select", null, h("option", { value: "" }, t("chart.root")),
      accounts.filter((a) => a.is_group).map((a) => h("option", { value: a.id }, `${a.code} ${a.title}`)));
    isGroup = h("input", { type: "checkbox" });
    subChecks = (state.meta.subconto_types || []).map((st) => {
      const cb = h("input", { type: "checkbox", value: st.name });
      return { cb, el: h("label", { class: "toggle", title: st.name }, cb, " " + subLbl(st.name)) };
    });
    rows.push([t("chart.parent_group"), parent], [t("chart.group_account"), isGroup],
      [t("common.subconto"), subChecks.length ? h("div", null, subChecks.map((s) => s.el)) : h("span", { class: "muted" }, t("chart.no_subconto_types"))]);
    const meta = metaOf("charts", name) || {};
    if (meta.off_balance) {
      // Ota tanlansa belgi uniki: butun guruhda bir xil. Ildizda - faqat sxemada belgi bölsa (server ham şularni tekşiradi).
      let own = false; // ildizda foydalanuvçi özi qöygan belgi: guruhdan olingani ildizga qaytganda qolmaydi
      off = h("input", { type: "checkbox", title: t("chart.off_balance_tip"), onchange: () => { own = off.checked; } });
      const follow = () => {
        const p = accounts.find((a) => a.id === parent.value);
        off.disabled = !!p || !meta.off_balance_root;
        off.checked = p ? !!p.off_balance : own;
      };
      parent.addEventListener("change", follow);
      follow();
      rows.push([t("chart.off_balance"), off]);
    }
  } else {
    rows.push([t("common.parent_account"), acc.parent_code || "—"], [t("common.subconto"), subList(acc.required_subconto) || "—"]);
    if (acc.off_balance) rows.push([t("chart.off_balance"), t("common.yes")]);
  }
  rows.push([t("common.active"), active]);

  const save = h("button", { class: "btn primary", type: "submit" }, t("common.save"));
  const form = h("form", { class: "card" }, slot, formGrid(rows), h("div", { class: "form-actions" }, save, back));
  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    act(slot, [save], async () => {
      if (acc) {
        await api("PUT", `/api/v1/charts/${enc(name)}/${enc(acc.id)}`, {
          code: code.value, title: title.value, is_active: active.checked, version: acc.version,
        });
      } else {
        await api("POST", `/api/v1/charts/${enc(name)}`, {
          code: code.value, title: title.value, parent: parent.value, is_group: isGroup.checked,
          is_active: active.checked, required_subconto: subChecks.filter((s) => s.cb.checked).map((s) => s.cb.value),
          ...(off ? { off_balance: off.checked } : {}),
        });
      }
      state.charts.delete(name);
      toast(t("common.saved"));
      go(`chart/${name}`);
    });
  });
  return h("div", null, pageHead(acc ? `${acc.code} ${acc.title}` : t("chart.new_account"), t("chart.kicker", { name: metaLbl("charts", name) })), form);
}

async function ledgerView(name) {
  const lg = metaOf("ledgers", name);
  const pkey = `ledger/${name}`;
  const [all, accounts, refs, subLabels] = await Promise.all([
    api("GET", `/api/v1/ledgers/${enc(name)}${pagedQuery(pkey, true)}`),
    accountLabels(lg.chart),
    preloadRefs([...lg.resources, ...lg.attributes]),
    preloadSubcontoLabels(),
  ]);
  if (!all.length && pageOf(pkey) > 0) { state.pages.delete(pkey); return ledgerView(name); } // sahifa bo'shab qoldi
  const rows = pageRows(all);
  await preloadRecorderNumbers(rows);
  return h("div", null,
    pageHead(lbl(lg), t("ledger.register_title", { chart: metaLbl("charts", lg.chart) }),
      h("a", { class: "btn", href: `#/turnover/${enc(name)}` }, t("turnover.link"))),
    h("section", { class: "card flush" },
      table(ledgerColumns(lg, accounts, refs, true, subLabels), rows, {
        empty: t("ledger.no_entries_hint"),
      })),
    pagerEl(pkey, all));
}


// ---------------------------------------------------------------------------
// Aylanma-saldo, subkonto kesimida (2026-09-19; 1C: "оборотно-сальдовая
// ведомость"): davr, hisob, subkonto turlari bo'yicha guruhlash. Summalar
// serverdan aniq decimal MATN bo'lib keladi (brauzerda arifmetika yo'q); net
// (Dt−Kt) ishorasi bo'yicha Dt yoki Kt ustuniga qo'yiladi. 50 tadan sahifalanadi.
// ---------------------------------------------------------------------------

async function turnoverView(name) {
  const lg = metaOf("ledgers", name);
  const pkey = `turnover/${name}`;
  const st = state.turnover.get(name) || { from: "", to: "", account: "", by: [], hideZero: true };
  const [accounts, subLabels] = await Promise.all([canRead("charts", lg.chart) ? chartAccounts(lg.chart) : [], preloadSubcontoLabels()]); // huquq yöq - qisqa ID
  const accountMap = new Map(accounts.map((a) => [String(a.id).toLowerCase(), a]));
  const leaves = accounts.filter((a) => !a.is_group);

  const tsField = { name: "period", type: "timestamp" };
  const fromInp = input(tsField, st.from || undefined, { label: t("turnover.from") });
  const toInp = input(tsField, st.to || undefined, { label: t("turnover.to") });
  const acctSel = h("select", null, h("option", { value: "" }, t("turnover.all_accounts")),
    leaves.map((a) => h("option", { value: a.id }, `${a.code} ${a.title}`)));
  acctSel.value = st.account;
  const byBoxes = (state.meta.subconto_types || []).map((s) => ({ n: s.name, cb: h("input", { type: "checkbox", checked: st.by.includes(s.name) }) }));
  const hideCb = h("input", { type: "checkbox", checked: st.hideZero });
  const slot = h("div");
  const show = h("button", { type: "button", class: "btn primary" }, t("common.show"));
  show.addEventListener("click", () => {
    try {
      state.turnover.set(name, {
        from: fromInp.blank() ? "" : fromInp.get(),
        to: toInp.blank() ? "" : toInp.get(),
        account: acctSel.value,
        by: byBoxes.filter((x) => x.cb.checked).map((x) => x.n),
        hideZero: hideCb.checked,
      });
    } catch (err) {
      showFormError(slot, err);
      return;
    }
    state.pages.delete(pkey);
    render();
  });

  const body = { by: st.by, hide_zero: st.hideZero, limit: PAGE_SIZE + 1, offset: pageOf(pkey) * PAGE_SIZE };
  if (st.account) body.accounts = [st.account];
  if (st.from) body.from = st.from;
  if (st.to) body.to = st.to;
  const all = await api("POST", `/api/v1/ledgers/${enc(name)}/turnover`, body);
  if (!all.length && pageOf(pkey) > 0) { state.pages.delete(pkey); return turnoverView(name); } // sahifa bo'shab qoldi
  const rows = pageRows(all);

  const subText = (type, id) => {
    if (!id) return "—";
    const maps = subLabels.get(type) || [];
    return maps.map((m) => m.get(id)).find(Boolean) || "…" + shortId(id);
  };
  const nz = (v) => (v == null || /^-?0*(\.0*)?$/.test(String(v)) ? "" : String(v));
  const dtOf = (v) => (nz(v) && !String(v).startsWith("-") ? fmtDec(v) : "");
  const ctOf = (v) => (String(v).startsWith("-") && nz(v) ? fmtDec(String(v).slice(1)) : "");
  const cols = [{ label: t("turnover.account"), value: (r) => accountCell(accountMap, String(r.account).toLowerCase()) }];
  for (const type of st.by) cols.push({ label: subLbl(type), value: (r) => subText(type, (r.subconto || {})[type]) });
  for (const f of lg.resources) {
    const sfx = lg.resources.length > 1 ? ` (${lbl(f)})` : "";
    cols.push(
      { label: t("turnover.opening_dt") + sfx, num: true, value: (r) => dtOf(r.opening[f.name]) },
      { label: t("turnover.opening_ct") + sfx, num: true, value: (r) => ctOf(r.opening[f.name]) },
      { label: t("ledger.debit_turnover") + sfx, num: true, value: (r) => (nz(r.debit[f.name]) ? fmtDec(r.debit[f.name]) : "") },
      { label: t("ledger.credit_turnover") + sfx, num: true, value: (r) => (nz(r.credit[f.name]) ? fmtDec(r.credit[f.name]) : "") },
      { label: t("ledger.balance_dt") + sfx, num: true, value: (r) => dtOf(r.closing[f.name]) },
      { label: t("ledger.balance_ct") + sfx, num: true, value: (r) => ctOf(r.closing[f.name]) },
    );
  }

  return h("div", null,
    pageHead(lbl(lg), t("turnover.kicker"), h("a", { class: "btn", href: `#/ledger/${enc(name)}` }, t("common.to_list"))),
    h("section", { class: "card" },
      formGrid([
        [t("turnover.from"), fromInp.el],
        [t("turnover.to"), toInp.el],
        [t("turnover.account"), acctSel],
        [t("turnover.by"), h("div", { class: "checks" }, byBoxes.map(({ n, cb }) => h("label", { class: "toggle" }, cb, " " + subLbl(n) + " ")))],
        ["", h("label", { class: "toggle" }, hideCb, " " + t("turnover.hide_zero"))],
      ]),
      slot, h("div", { class: "form-actions" }, show)),
    h("section", { class: "card flush" }, table(cols, rows, { empty: t("turnover.empty") })),
    pagerEl(pkey, all));
}

// ---------------------------------------------------------------------------
// Hisobotlar (2026-09-18, qarang metadata/report.go). Guruhlash, yig'ish va
// shartli formatlash SERVERDA hisoblanadi (decimal aniq) — brauzer faqat
// chizadi: qiymatlar matn, uslub — `cell-<ok|warn|danger|muted>` klassi.
// ---------------------------------------------------------------------------

// svgEl - SVG element yaratish (diagramma yordamchisi).
function svgEl(tag, attrs, text) {
  const n = document.createElementNS("http://www.w3.org/2000/svg", tag);
  for (const [k, v] of Object.entries(attrs)) n.setAttribute(k, v);
  if (text !== undefined) n.textContent = text;
  return n;
}

// chartRows - hisobot qatorlaridan diagramma nuqtalari: belgi matni, ko'rsatiladigan
// qiymat (aniq matndan, fmtDec) va FAQAT geometriya uchun parseFloat (B31).
function chartRows(res, lf, vf, refs, limit) {
  return res.rows.slice(0, limit).map((r) => {
    const raw = fmt(lf, r.cells[lf.name], refs);
    const src = r.cells[vf.name] ?? "";
    // Matn jadvaldagi bilan bir xil format va aniqlikda.
    const shown = fmt(vf, r.cells[vf.name], refs);
    return { label: raw instanceof Node ? raw.textContent : String(raw), src: String(src), text: shown instanceof Node ? shown.textContent : String(shown), v: parseFloat(src) || 0 };
  });
}

// reportChart - hisobot diagrammasi: bar (gorizontal ustunlar), line (chiziq), pie (halqa)
// (inline SVG, kutubxonasiz). Qiymat matni serverdan kelgan aniq decimal; geometriya
// uchun FAQAT ko'rinish maqsadida parseFloat ishlatiladi (pul hisobi emas).
function reportChart(res, refs) {
  const ch = res.chart;
  if (ch.series && ch.series.length) return seriesChart(res, refs, ch); // 0.30
  if (ch.type === "area") return seriesChart(res, refs, { ...ch, series: [{ value: ch.value, type: "area", axis: "left" }] });
  const lf = res.columns.find((c) => c.name === ch.label);
  const vf = res.columns.find((c) => c.name === ch.value);
  if (!lf || !vf || !res.rows.length) return null;
  const aria = t("report.chart_aria", { label: lbl(lf), value: lbl(vf) });
  if (ch.type === "line") return lineChart(chartRows(res, lf, vf, refs, 30), aria);
  if (ch.type === "pie") return pieChart(chartRows(res, lf, vf, refs, res.rows.length), aria);
  const rows = chartRows(res, lf, vf, refs, 30);
  const maxAbs = Math.max(...rows.map((r) => Math.abs(r.v)), 1e-9);
  const hasNeg = rows.some((r) => r.v < 0);
  const rowH = 26, labelW = 150, plotW = 360, valW = 110;
  const zeroX = labelW + (hasNeg ? plotW / 2 : 0);
  const scale = (hasNeg ? plotW / 2 : plotW) / maxAbs;
  const svg = svgEl("svg", { class: "chart", viewBox: `0 0 ${labelW + plotW + valW} ${rows.length * rowH + 8}`, role: "img", "aria-label": aria });
  rows.forEach((r, i) => {
    const y = i * rowH + 4;
    const w = Math.abs(r.v) * scale;
    svg.append(svgEl("text", { x: labelW - 8, y: y + 16, class: "chart-label", "text-anchor": "end" }, r.label.length > 22 ? r.label.slice(0, 21) + "…" : r.label));
    svg.append(svgEl("rect", { x: r.v < 0 ? zeroX - w : zeroX, y: y + 3, width: Math.max(w, 1), height: rowH - 8, rx: 3, class: r.v < 0 ? "chart-bar neg" : "chart-bar" }));
    svg.append(svgEl("text", { x: labelW + plotW + 8, y: y + 16, class: "chart-value" }, r.text));
  });
  svg.append(svgEl("line", { x1: zeroX, x2: zeroX, y1: 0, y2: rows.length * rowH + 8, class: "chart-axis" }));
  return h("div", { class: "chart-wrap" }, svg);
}

// lineChart - chiziqli diagramma: polyline + nuqtalar, gorizontal setka, X belgilari
// ko'p bo'lsa siyraklashtiriladi va qiyshaytiriladi. Y o'qi yozuvlari - ma'lumotdagi
// eng katta/eng kichik qiymatning ASL matni (fmtDec) va nol chizig'i.
function lineChart(rows, aria) {
  const W = 680, H = 280, L = 84, R = 36, T = 22, B = rows.length > 6 ? 64 : 40;
  const plotW = W - L - R, plotH = H - T - B;
  const vals = rows.map((r) => r.v);
  const hi = Math.max(0, ...vals), lo = Math.min(0, ...vals);
  const span = hi - lo || 1;
  const yOf = (v) => T + plotH * (1 - (v - lo) / span);
  const xOf = (i) => L + (rows.length === 1 ? plotW / 2 : (plotW * i) / (rows.length - 1));
  const svg = svgEl("svg", { class: "chart chart-line-svg", viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": aria });
  for (let g = 0; g <= 4; g++) {
    const y = T + (plotH * g) / 4;
    svg.append(svgEl("line", { x1: L, x2: W - R, y1: y, y2: y, class: "chart-grid" }));
  }
  // Y yozuvlari: eng katta nuqta, nol va (manfiy bo'lsa) eng kichik nuqta.
  const maxRow = rows.reduce((a, r) => (r.v > a.v ? r : a), rows[0]);
  const minRow = rows.reduce((a, r) => (r.v < a.v ? r : a), rows[0]);
  const yLabel = (y, text) => svg.append(svgEl("text", { x: L - 8, y: y + 4, class: "chart-value", "text-anchor": "end" }, text));
  if (hi > 0) yLabel(yOf(hi), maxRow.text);
  yLabel(yOf(0), "0");
  if (lo < 0) yLabel(yOf(lo), minRow.text);
  svg.append(svgEl("line", { x1: L, x2: W - R, y1: yOf(0), y2: yOf(0), class: "chart-axis" }));
  svg.append(svgEl("polyline", { class: "chart-line", points: rows.map((r, i) => `${xOf(i).toFixed(1)},${yOf(r.v).toFixed(1)}`).join(" ") }));
  const step = Math.max(1, Math.ceil(rows.length / 10)), rotate = rows.length > 6;
  const showVals = rows.length <= 8;
  rows.forEach((r, i) => {
    const x = xOf(i), y = yOf(r.v);
    const dot = svgEl("circle", { cx: x, cy: y, r: 4, class: "chart-dot" });
    dot.append(svgEl("title", {}, `${r.label}: ${r.text}`));
    svg.append(dot);
    if (showVals) svg.append(svgEl("text", { x, y: y - 9, class: "chart-value", "text-anchor": "middle" }, r.text));
    if (i % step === 0) {
      const lab = r.label.length > 14 ? r.label.slice(0, 13) + "…" : r.label;
      const ly = H - B + 16;
      const tx = svgEl("text", rotate ? { x, y: ly, class: "chart-label", "text-anchor": "end", transform: `rotate(-35 ${x} ${ly})` } : { x, y: ly, class: "chart-label", "text-anchor": "middle" }, lab);
      svg.append(tx);
    }
  });
  return h("div", { class: "chart-wrap" }, svg);
}

// pieChart - halqa (donut) diagramma + legenda (belgi, qiymat, foiz). Ko'pi bilan 30 bo'lak:
// 29 tasi alohida, qolganlari "Boshqalar"ga aniq (decSum) yig'iladi. Qiymati musbat
// bo'lmagan bo'laklar chizilmaydi, legendada xira belgi bilan qoladi.
function pieChart(all, aria, opts = {}) {
  let rows = all;
  if (all.length > 30) {
    const rest = all.slice(29);
    const scale = Math.max(0, ...rest.map((r) => (r.src.split(".")[1] || "").length));
    const sum = decSum(rest.map((r) => r.src), scale);
    rows = all.slice(0, 29).concat([{ label: t("report.chart_other"), src: sum, text: fmtDec(sum), v: parseFloat(sum) || 0 }]);
  }
  const pos = rows.filter((r) => r.v > 0);
  const totalF = pos.reduce((a, r) => a + r.v, 0);
  const tScale = Math.max(0, ...pos.map((r) => (r.src.split(".")[1] || "").length));
  const totalText = pos.length ? fmtDec(decSum(pos.map((r) => r.src), tScale)) : ""; // jadvaldagi jami bilan bir xil aniqlikda
  const size = 220, cx = size / 2, cy = size / 2, Ro = 100, Ri = opts.full ? 0 : 58; // BI-2: full - to'liq doira (pie)
  const svg = svgEl("svg", { class: "chart chart-pie-svg", viewBox: `0 0 ${size} ${size}`, role: "img", "aria-label": aria });
  const pt = (rad, a) => `${(cx + rad * Math.sin(a)).toFixed(2)} ${(cy - rad * Math.cos(a)).toFixed(2)}`;
  let acc = 0;
  const idx = new Map();
  rows.forEach((r, i) => {
    if (!(r.v > 0)) return;
    const frac = r.v / totalF, k = i % 8;
    idx.set(r, k);
    let d;
    if (frac >= 0.9999) {
      d = `M ${cx + Ro} ${cy} A ${Ro} ${Ro} 0 1 1 ${cx - Ro} ${cy} A ${Ro} ${Ro} 0 1 1 ${cx + Ro} ${cy} Z M ${cx + Ri} ${cy} A ${Ri} ${Ri} 0 1 0 ${cx - Ri} ${cy} A ${Ri} ${Ri} 0 1 0 ${cx + Ri} ${cy} Z`;
    } else {
      const a0 = acc * 2 * Math.PI, a1 = (acc + frac) * 2 * Math.PI, big = frac > 0.5 ? 1 : 0;
      d = `M ${pt(Ro, a0)} A ${Ro} ${Ro} 0 ${big} 1 ${pt(Ro, a1)} L ${pt(Ri, a1)} A ${Ri} ${Ri} 0 ${big} 0 ${pt(Ri, a0)} Z`;
    }
    acc += frac;
    const pick = opts.onPick && (all.length <= 30 || i < 29); // "Boshqalar" bo'lagi drill qilinmaydi
    const path = svgEl("path", { d, class: `chart-slice chart-c${k}` + (pick ? " pick" : ""), "fill-rule": "evenodd" });
    path.append(svgEl("title", {}, `${r.label}: ${r.text}`));
    if (pick) path.addEventListener("click", () => opts.onPick(i));
    svg.append(path);
  });
  if (totalText && !opts.full) svg.append(svgEl("text", { x: cx, y: cy + 5, class: "chart-pie-total", "text-anchor": "middle" }, totalText));
  const pctText = (v) => (v / totalF * 100).toFixed(1).replace(".", t("fmt.decimal")) + "%";
  const legend = h("ul", { class: "chart-legend" }, rows.map((r) => {
    const k = idx.get(r);
    return h("li", { class: k === undefined ? "muted" : null },
      h("span", { class: k === undefined ? "chart-swatch off" : `chart-swatch chart-c${k}` }),
      h("span", { class: "chart-leg-label", title: r.label }, r.label),
      h("span", { class: "chart-leg-value" }, r.text),
      h("span", { class: "chart-leg-pct" }, k === undefined ? t("report.chart_skipped") : pctText(r.v)));
  }));
  return h("div", { class: "chart-wrap chart-pie" }, svg, legend);
}

// reportHead - ustun sarlavhalari. Yonma-yon ustunlar nomi "Guruh, qism" ko'rinişida va guruhi bir xil bo'lsa
// (masalan "Сальдо на начало, Дт" va "..., Кт"), 1C OSV kabi ikki qavatli sarlavha bo'ladi (2026-12-16).
function reportHead(cols) {
  const parts = cols.map((f) => { const s = String(lbl(f)); const i = s.lastIndexOf(", "); return i > 0 ? [s.slice(0, i), s.slice(i + 2)] : [null, s]; });
  const runs = [];
  parts.forEach(([g], i) => { const last = runs[runs.length - 1]; if (g && last && last.g === g) last.n++; else runs.push({ g, n: 1, i }); });
  const cls = (f) => (isNum(f) ? "num" : null);
  if (!runs.some((r) => r.g && r.n > 1)) return h("tr", null, cols.map((f) => h("th", { class: cls(f) }, lbl(f))));
  const top = [], sub = [];
  for (const r of runs) {
    if (r.g && r.n > 1) {
      top.push(h("th", { colspan: r.n, class: "th-group" }, r.g));
      for (let k = r.i; k < r.i + r.n; k++) sub.push(h("th", { class: cls(cols[k]) }, parts[k][1]));
    } else top.push(h("th", { rowspan: 2, class: cls(cols[r.i]) }, lbl(cols[r.i])));
  }
  return [h("tr", null, top), h("tr", null, sub)];
}

function renderReport(res, refs, opts = {}) {
  if (!res.rows.length) return h("p", { class: "muted empty" }, t("common.no_data"));
  const showChart = opts.chart !== false, showTable = opts.table !== false;
  const shown = opts.columns || res.columns; // foydalanuvchi sozlamasi (2026-12-01, B4)
  // BI-2: ustun içida gistogramma (data bars) - uzunlik FAQAT ko'rinish uçun parseFloat, matn - aniq qiymat.
  const barMax = {};
  for (const b of opts.bars || []) barMax[b] = Math.max(1e-9, ...res.rows.map((r) => Math.abs(parseFloat(r.cells[b]) || 0)));
  const first = (list) => (opts.limit ? list.slice(0, opts.limit) : list);
  const cut = (list) => (opts.limit && list.length > opts.limit ? h("p", { class: "muted small", "data-cut": list.length }, t("report.first_rows", { n: opts.limit, total: list.length })) : null);
  const body = opts.tree && opts.tree.root ? [] : first(res.rows).map((r) => h("tr", opts.onRow ? { class: "clickable", title: t("report.drill_hint"), onclick: () => opts.onRow(r) } : null, shown.map((f) => {
    const style = r.styles && r.styles[f.name];
    const cls = [isNum(f) ? "num" : "", style ? "cell-" + style : ""].join(" ").trim();
    const cell = fmt(f, r.cells[f.name], refs);
    if (barMax[f.name]) {
      const v = parseFloat(r.cells[f.name]) || 0;
      return h("td", { class: cls || null }, h("div", { class: "cell-bar" },
        h("span", { class: "cell-bar-fill" + (v < 0 ? " neg" : ""), style: `width: ${(Math.abs(v) / barMax[f.name] * 100).toFixed(1)}%` }), h("span", { class: "cell-bar-text" }, cell)));
    }
    return h("td", { class: cls || null }, cell);
  })));
  // So'rov hisobotining TOTALS daraxti (2026-12-16; 1C OSV kabi): guruh qatorlari (BY darajasi, HIERARCHY - hisob guruhlari)
  // jadval içida qalin, batafsil qatorlar ular ostida çekinib turadi; OVERALL - pastda "Итого" qatori.
  const tr = opts.tree;
  if (tr && tr.root) {
    const isZero = (v) => typeof v === "string" && /^-?0+(\.0+)?$/.test(v);
    const cellOf = (f, v) => (v === undefined || v === null || (res.source === "query" && isNum(f) && isZero(v)) ? "" : fmt(f, v, refs)); // 1C OSV (sörovli hisobot): nol - bo'ş katak
    const pad = (d) => `padding-left:${d * 18 + 6}px`;
    const { cols, name, list, overall, total } = totalsRows(res, shown, tr);
    const totalCell = (f, v) => h("td", { class: isNum(total(f)) ? "num" : null }, cellOf(total(f), v));
    const drawn = first(list), fold = treeFold(drawn);
    const levelCols = new Set(); // yuqorida uçragan guruhlar ustunlari: batafsil qator öşalarning tagida çekinadi
    const rows = drawn.map(({ level, label, key, hier, depth, cells, at }, i) => {
      if (level) {
        levelCols.add(level.name);
        return h("tr", { class: "group-row" + (hier ? " hier" : ""), onclick: () => fold.toggle(i) },
          cols.map((f) => (f === label ? h("td", { style: pad(depth) }, fold.button(i), key === null ? "" : fmt(level, key, refs)) : totalCell(f, cells[f.name]))));
      }
      const styles = (res.rows[at] || {}).styles || {};
      return h("tr", opts.onRow ? { class: "clickable", title: t("report.drill_hint"), onclick: () => opts.onRow({ cells }) } : null, cols.map((f, i) => {
        const indent = (levelCols.has(f.name) || (i === 0 && !cols.some((x) => levelCols.has(x.name)))) && depth ? { style: pad(depth) } : {};
        const style = styles[f.name];
        return h("td", { class: [isNum(f) ? "num" : "", style ? "cell-" + style : ""].join(" ").trim() || null, ...indent }, cellOf(f, cells[f.name]));
      }));
    });
    fold.rows(rows);
    const tfoot = overall ? h("tfoot", null, h("tr", null, cols.map((f) => (f === name ? h("td", null, t("common.total")) : totalCell(f, overall[f.name]))))) : null;
    return h("div", null,
      res.chart && showChart ? reportChart(res, refs) : null,
      showTable ? cut(list) : null,
      showTable ? fold.bar : null,
      showTable ? h("div", { class: "table-wrap" }, h("table", { class: "grid report tree" }, h("thead", null, reportHead(cols)), h("tbody", null, rows), tfoot)) : null,
      showTable && res.source !== "query" && res.source_rows != null ? h("p", { class: "muted" }, t("report.source_rows", { n: res.source_rows })) : null);
  }
  const foot = res.totals
    ? h("tfoot", null, h("tr", null, shown.map((f, i) => {
      const v = res.totals[f.name];
      return h("td", { class: isNum(f) ? "num" : null }, v !== undefined ? fmtDec(v) : (i === 0 ? t("common.total") : ""));
    })))
    : null;
  return h("div", null,
    res.chart && showChart ? reportChart(res, refs) : null,
    showTable ? cut(res.rows) : null,
    showTable ? h("div", { class: "table-wrap" }, h("table", { class: "grid report" }, h("thead", null, reportHead(shown)), h("tbody", null, body), foot)) : null,
    showTable ? h("p", { class: "muted" }, t("report.source_rows", { n: res.source_rows })) : null);
}

// treeFold - jamlanma daraxtini yiğiş va yoyiş: guruh qatori bosilsa ostidagilar yaşirinadi. Faqat körinişga tegadi (çopga ham),
// CSV va Excel'da hamma qator turadi. list - totalsRows qatorlari; ostidagilar - şu qatordan keyingi çuqurroq qatorlar.
function treeFold(list) {
  const closed = new Set(), buttons = new Map();
  let trs = [];
  const draw = () => {
    let under = Infinity;
    list.forEach((x, i) => {
      if (x.depth <= under) under = Infinity;
      trs[i].hidden = x.depth > under;
      if (under === Infinity && closed.has(i)) under = x.depth;
    });
    for (const [i, b] of buttons) b.setAttribute("aria-expanded", String(!closed.has(i)));
  };
  const all = (close) => { closed.clear(); if (close) for (const i of buttons.keys()) closed.add(i); draw(); };
  return {
    button: (i) => { const b = h("button", { type: "button", class: "tree-toggle", "aria-expanded": "true", title: t("report.tree_toggle") }); buttons.set(i, b); return b; },
    toggle: (i) => { if (closed.has(i)) closed.delete(i); else closed.add(i); draw(); },
    rows: (els) => { trs = els; },
    bar: list.some((x) => x.level) ? h("div", { class: "tree-bar print-hide" },
      h("button", { type: "button", class: "btn small", "data-tree": "close", onclick: () => all(true) }, t("report.tree_close")),
      h("button", { type: "button", class: "btn small", "data-tree": "open", onclick: () => all(false) }, t("report.tree_open"))) : null,
  };
}

// allColumns - natija ustunlari va jamlanmalarning öz ustunlari: COUNT(*) yoki bir ustunning ikkinçi jamlanmasi natijada yöq
// ustunda turadi (api/report_query.go, placeTotals).
function allColumns(res) {
  const tr = res.query_totals;
  return tr && tr.root ? [...res.columns, ...tr.totals_fields.filter((f) => !tr.columns.some((c) => c.name === f.name))] : res.columns;
}

// totalsRows - TOTALS daraxti qatorlari ekran, CSV va çop uçun bir xil (Excel fayli - api/report_xlsx.go, walkQueryTotals):
// guruh qatori - {level, key, label, hier, cells: jami}, ostida guruhlar va batafsil qatorlar ({cells, at: res.rows dagi örni}). overall - umumiy jami,
// total(ustun) - uning jami katagidagi turi. name - nom ustuni ("Jami" sözi va ustuni yaşirilgan guruh nomi): jamlanmasi yöq
// birinçi ustun; hammasida jamlanma bölsa oldiga qöşiladi (cols), aks holda nom jamini bosib ketardi. label - guruhning öz ustuni.
// Foydalanuvçi jamlanma turgan natija ustunini yaşirgan, u hisoblangan boşqa ustun esa körinib turgan bölsa, jamlanma öşanga
// ötadi, u ham band bölsa öz ustuni oçiladi (xlsxTotals.show bilan bir xil).
function totalsRows(res, shown, tr) {
  const at = tr.totals_fields.slice(), has = (arr, n) => arr.some((f) => f.name === n);
  at.forEach((f, i) => {
    const src = (tr.columns[tr.totals_source[i]] || {}).name;
    if (has(shown, f.name) || !has(tr.columns, f.name) || !has(shown, src)) return;
    if (!has(at, src) && !has(tr.totals_groups, src)) { at[i] = { ...f, name: src }; return; }
    let own = f.name;
    while (has(tr.columns, own) || has(at, own)) own += "_total";
    at[i] = { ...f, name: own };
    shown = [...shown, at[i]];
  });
  const list = [], fields = new Map(at.map((f) => [f.name, f]));
  let cols = shown, name = shown.find((f) => !fields.has(f.name));
  if (!name) {
    name = { name: "", type: "string", title: tr.totals_groups.map((f) => lbl(f)).join(" / ") };
    cols = [name, ...shown];
  }
  const totalAt = (n) => Object.fromEntries(at.map((f, i) => [f.name, (n.totals || [])[i]]));
  const walk = (n, depth) => {
    const items = [...(n.children || []).map((c) => [c.first, c, null]), ...(n.rows || []).map((r, i) => [(n.row_idx || [])[i] ?? 0, null, r])]
      .sort((a, b) => a[0] - b[0]);
    for (const [at, c, r] of items) {
      if (c) {
        const cells = totalAt(c);
        list.push({
          level: tr.totals_groups.find((f) => f.name === c.level), key: c.key, hier: c.group, depth, cells,
          label: cols.find((f) => f.name === c.level) || name,
        });
        walk(c, depth + 1);
      } else {
        list.push({ depth, at, cells: Object.fromEntries(tr.columns.map((cc, i) => [cc.name, r[i]])) });
      }
    }
  };
  walk(tr.root, 0);
  return { cols, name, list, overall: tr.root.level === "OVERALL" ? totalAt(tr.root) : null, total: (f) => fields.get(f.name) || f };
}

// csvCell - CSV katagi matni. Excel "=", "+", "-", "@" bilan boşlangan matnni (oldida böş joy bölsa ham) FORMULA deb
// işlatadi: begona kiritgan tovar nomi buyruqqa aylanmasin - oldiga apostrof qöyiladi. Son özgarmaydi. Telefon
// faqat Excel uni hisoblay olmaydigan yozuvda (raqamlar orasida böş joy yoki qavs) özgarmaydi: "+998-90-123" u yerda
// 785 bölib qolardi.
function csvCell(v) {
  let s = v instanceof Node ? v.textContent : String(v ?? "");
  const plain = /^[+-]\s*[\d.,]*$/.test(s) || (/^[+-][\d\s.,()-]*$/.test(s) && /\d\s+\d|\d\s*\(/.test(s));
  if (/^\s*[=+\-@＝＋－＠]/.test(s) && !plain) s = "'" + s;
  return /[;"\r\n]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s;
}

// downloadCsv - qatorlar (kataklar massivi) CSV fayl bölib yuklanadi. Ajratgiç ";" va UTF-8 BOM - MDH'dagi Excel
// (röyxat ajratgiçi ";") töğri oçişi uçun.
function downloadCsv(name, rows) {
  const blob = new Blob(["\ufeff" + rows.map((r) => r.map(csvCell).join(";")).join("\r\n")], { type: "text/csv;charset=utf-8" });
  const a = h("a", { href: URL.createObjectURL(blob), download: name + ".csv" });
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}

// downloadReportCsv — natijani CSV qilib yuklab beradi (brauzer tomonida, server
// ishtirokisiz): ref/hujjat qiymatlari ekrandagidek YORLIQ bilan, decimal —
// serverdan kelgan aniq matn.
function downloadReportCsv(name, res, refs, cols = allColumns(res)) {
  const line = (cells, as = (f) => f) => cols.map((f) => fmt(as(f), cells[f.name], refs, true));
  const rows = [];
  if (res.query_totals && res.query_totals.root) {
    const tree = totalsRows(res, cols, res.query_totals);
    cols = tree.cols;
    const named = (cells, at, text) => { const out = line(cells, tree.total); out[cols.indexOf(at)] = text; return out; };
    for (const x of tree.list) rows.push(x.level ? named(x.cells, x.label, x.key === null ? "" : fmt(x.level, x.key, refs, true)) : line(x.cells));
    if (tree.overall) rows.push(named(tree.overall, tree.name, t("common.total")));
  } else {
    rows.push(...res.rows.map((r) => line(r.cells)));
    if (res.totals) rows.push(cols.map((f, i) => res.totals[f.name] ?? (i === 0 ? t("common.total") : "")));
  }
  downloadCsv(name, [cols.map((f) => lbl(f)), ...rows]);
}

// reportColumns — foydalanuvchi sozlamasi bo'yicha ko'rinadigan ustunlar (tartib bilan; hammasi
// yashirilgan bo'lsa — asl ro'yxat).
function reportColumns(columns, st) {
  const hidden = new Set(st.hidden || []);
  const order = st.order || [];
  const pos = (c) => { const i = order.indexOf(c.name); return i < 0 ? 1e6 + columns.indexOf(c) : i; };
  const cols = columns.filter((c) => !hidden.has(c.name)).sort((a, b) => pos(a) - pos(b));
  return cols.length ? cols : columns;
}

// drillFor — drill-down (2026-12-01, B5; OneBase report drill-down): registr manbali guruhlangan
// hisobotda qator bosilsa — shu guruh qiymatlari (ref/matn/enum ustunlar) bo'yicha registr
// harakatlari oynada. Boshqa hisobotlarda null.
function drillFor(res) {
  const m = /^Register\.(.+)$/.exec(res.source || "");
  if (!m || !res.grouped || !state.meta.registers.some((x) => x.name === m[1])) return null;
  const reg = metaOf("registers", m[1]);
  const dims = new Set(reg.dimensions.map((d) => d.name));
  const keys = res.columns.filter((c) => dims.has(c.name) && !(res.totals && c.name in res.totals));
  if (!keys.length) return null;
  return (row) => drillDown(reg, Object.fromEntries(keys.map((c) => [c.name, row.cells[c.name]]).filter(([, v]) => v != null && v !== "")));
}

async function drillDown(reg, filter) {
  const qs = Object.entries(filter).map(([k, v]) => `${enc(k)}=${enc(v)}`).join("&");
  const rows = await api("GET", `/api/v1/registers/${enc(reg.name)}?order=desc&limit=${DRILL_LIMIT + 1}${qs ? "&" + qs : ""}`);
  const refs = await preloadRefs([...reg.dimensions, ...reg.resources, ...reg.attributes], rows);
  await preloadRecorderNumbers(rows);
  const shown = rows.slice(0, DRILL_LIMIT);
  const close = () => { overlay.remove(); document.removeEventListener("keydown", onKey); window.removeEventListener("hashchange", close); };
  const onKey = (e) => { if (e.key === "Escape") close(); };
  window.addEventListener("hashchange", close); // hujjat havolasi bosilsa — oyna yopiladi
  const crumbs = reg.dimensions.filter((d) => d.name in filter).map((d) => `${lbl(d)}: ${plainText(fmt(d, filter[d.name], refs))}`).join(" · ");
  const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
    h("div", { class: "card choose-list drill" },
      h("h2", null, t("report.drill_title", { name: lbl(reg) })),
      crumbs ? h("p", { class: "muted" }, crumbs) : null,
      h("div", { class: "table-wrap" }, table(registerColumns(reg, refs, true), shown, { empty: t("doc.no_movements") })),
      rows.length > DRILL_LIMIT ? h("p", { class: "muted small" }, t("ref.first_n", { n: DRILL_LIMIT })) : null,
      h("div", { class: "form-actions" }, h("button", { type: "button", class: "btn", onclick: close }, t("common.close")))));
  document.addEventListener("keydown", onKey);
  document.body.append(overlay);
}
const DRILL_LIMIT = 200;
const plainText = (x) => (x instanceof Node ? x.textContent : String(x ?? ""));

// So'rov hisobotidagi davr parametrlari: From - oy boşi, To - keyingi oy boşi (kirmaydi; formada - oxirgi kun, lastDayInput).
const DATE_FROM_PARAMS = ["PeriodStart", "From", "DateFrom", "Begin", "MonthStart"];
const DATE_TO_PARAMS = ["PeriodEnd", "To", "DateTo", "End", "NextMonthStart"]; // serverda - query.PeriodEndParams

// lastDayOf - sörov hisobotidagi davr oxiri oddiy kun bölib kiritiladi.
const lastDayOf = (rep, f) => (rep.query && f.type === "timestamp" && DATE_TO_PARAMS.includes(f.name) ? { ...f, last_day: true } : f);

// lastDayInput - davrning oxirgi kuni, u davrga töliq kiradi (loyiha qarori, 2027-01-02). Hisobotlarda şart `< &To`, şuning
// uçun sörovga keyingi kun boşi ketadi. Avval öşa çegaraning özi yozilar edi: "31.12" tanlagan odam 31-dekabr hujjatlarini
// körmasdi. Saqlangan eski qiymat ham haqiqiy oxirgi kuni bilan körinadi (01.01 00:00 -> 31.12).
function lastDayInput(value, label, disabled) {
  const el = h("input", { type: "date", disabled, title: t("report.last_day_hint") });
  const put = (v) => {
    const at = Date.parse(toLocalInput(v) + "Z");
    el.value = Number.isNaN(at) ? "" : new Date(at - 1000).toISOString().slice(0, 10);
  };
  put(value);
  return { el, put, blank: () => el.value === "" && !halfDate(el), get: () => {
    const v = dateVal(el, label);
    if (!v) throw emptyField(label);
    return new Date(Date.parse(v + "T00:00:00Z") + 86400000).toISOString().replace(/\.\d+Z$/, "Z");
  } };
}

// dayStart - taqvim kunining boşi (oy 0 dan). Mahalliy `new Date(y, m, d)` emas: yozgi vaqtga yarim tunda ötadigan joyda 00:00 bölmaydi,
// u 01:00 berardi va davrga ortiqça kun qöşilardi.
const dayStart = (y, m, d) => new Date(Date.UTC(y, m, d)).toISOString().replace(/\.\d+Z$/, "Z");

// builtinDate - örnatilgan sana parametrining HOZIRGI standarti (röyxat serverdagi builtinDateParam bilan bir xil).
// Serverniki sahifa yuklangan paytda olinadi: dastur yarim tundan ötib oçiq qolsa "bugun" va "oy boşi" eskirardi.
// Hujjat sanasi ham brauzer soatidan qöyiladi (nowLocalInput), şuning uçun hisobot ham öşa soatga tayanadi.
function builtinDate(name) {
  const d = new Date(), y = d.getFullYear(), m = d.getMonth();
  return name === "Now" ? fromLocalInput(nowLocalInput(d))
    : name === "Today" ? dayStart(y, m, d.getDate())
      : name === "QuarterStart" ? dayStart(y, m - m % 3, 1)
        : name === "YearStart" ? dayStart(y, 0, 1)
          : DATE_FROM_PARAMS.includes(name) ? dayStart(y, m, 1)
            : DATE_TO_PARAMS.includes(name) ? dayStart(y, m + 1, 1) : null;
}

// savedReportFilters - saqlangan sozlamadagi filtr qiymatlari. 0.60.1 gaça "Hozir" (&Now) ham saqlangan paytda qotib
// yozilgan: `dates` belgisi yöq sozlamada soniyali "Hozir" - şu qotgan qiymat, u olinmaydi (soniyasi qölda yozilganini
// ajratib bölmaydi, u ham olinmaydi).
function savedReportFilters(rep, st) {
  const out = { ...(st.filters || {}) };
  if (st.dates) return out;
  for (const f of rep.filters || []) if (f.default_now && !/T\d\d:\d\d:00/.test(out[f.name] || "T00:00:00")) delete out[f.name];
  return out;
}

// Maydon şarti (O127, api/report_filter.go): [şart][qiymat], parametr - maydon__şart. Eski `maydon=qiymat` (saqlangan variant,
// drill, havola) qiymati özgartirilmaguniça şu körinişda ketadi: natijasi avvalgidek qoladi.
const CONDS = { string: ["eq", "ne", "in", "has", "empty", "filled"], enum: ["eq", "ne", "in", "empty", "filled"],
  int: ["eq", "ne", "gt", "lt", "in", "empty", "filled"] };
CONDS.ref = CONDS.enum;
CONDS.decimal = CONDS.int;
CONDS.bool = ["eq", "ne", "empty", "filled"]; // faqat havolada yoki drill'da kelgan bölsa
CONDS.timestamp = ["eq", "ne", "gt", "lt", "empty", "filled"]; // oraliqqa siğmaydigan şart, u ham faqat havoladan
const condOps = (f) => (f.format || f.ref_kind === "chart_of_characteristics" ? null : CONDS[f.type]);

// condKey - otbor parametri: [maydon, şart] ("" - eski tenglik). names - hisobot maydonlari: nomi `__ne` bilan tugaydigan maydon
// ham bölişi mumkin, unda şart `maydon:ne` bilan yoziladi (condParam; metadata.SplitReportCond bilan bir xil).
function condKey(k, names) {
  if (names.has(k)) return [k, ""];
  const m = /^(.+)(?:__|:)(eq|ne|in|has|gt|lt|empty|filled)$/.exec(k) || /^(.+)__(from|to)$/.exec(k);
  return m ? [m[1], m[2]] : [k, ""];
}
const condParam = (name, op, names) => name + (names.has(name + "__" + op) ? ":" : "__") + op;
const condNames = (rep) => new Set([...(rep.filters || []), ...(rep.numbers || [])].map((f) => f.name));
// yesNo - "ha/yöq" maydoni otborda: belgi katakçasida "yöq" bilan "tanlanmagan" farq qilmasdi.
const yesNo = (f) => ({ ...f, type: "enum", optional: true, values: ["true", "false"], value_synonyms: { true: { [i18n.lang]: t("common.yes") }, false: { [i18n.lang]: t("common.no") } } });

// mergeConds - over (drill, havola) qaysi maydonga şart qöysa, saqlangan sozlamaning şu maydondagi şarti olinmaydi (oraliqning
// bir tomoni kelsa, ikkinçisi saqlangani qoladi).
function mergeConds(saved, over, names) {
  const range = (op) => op === "from" || op === "to", got = new Map(); // maydon -> over'da faqat oraliqmi
  for (const k of Object.keys(over)) { const [f, op] = condKey(k, names); got.set(f, got.get(f) !== false && range(op)); }
  return { ...Object.fromEntries(Object.entries(saved).filter(([k]) => { const [f, op] = condKey(k, names); return !got.has(f) || (got.get(f) && range(op)); })), ...over };
}

const condSelect = (ops, op) => {
  const sel = h("select", { class: "cond-op", title: t("report.cond") }, ops.map((o) => h("option", { value: o }, t("report.op_" + (o || "range")))));
  sel.value = op;
  return sel;
};

// condEntry - op: "" - eski körinişdagi tenglik, undefined - şart yöq. names - condNames.
function condEntry(f, op, value, names) {
  const label = lbl(f);
  let tree = f.ref_kind === "chart";
  if (f.ref_kind === "catalog") try { tree = !!refMeta("catalogs", f.ref_name).hierarchical; } catch { /* öqib bölmaydi */ }
  const strict = tree || f.type === "int" || f.type === "decimal";
  const g = tree ? { ...f, any_group: true } : f;
  const ops = condOps(f), sel = condSelect(ops, op || "eq"), text = f.type === "string";
  const one = input(g, op === "in" || op === "has" || op === "empty" || op === "filled" ? undefined : value, { label, noCreate: true });
  // «Içida bor» - qiymatning bir qismi: maydonning töliq yoziliş qolipi (pattern) unga tegişli emas.
  const part = ops.includes("has") ? input({ ...g, pattern: "", pattern_message: null, multiline: false }, op === "has" ? value : undefined, { label }) : null;
  const list = condList(g, op === "in" ? String(value).split(text ? "\n" : ",") : []);
  const first = rawValue(one), old = op === "" ? first : null;
  const box = (o) => (o === "in" ? list : o === "has" ? part : one);
  const cur = () => box(sel.value);
  const bare = () => sel.value === "empty" || sel.value === "filled";
  const draw = () => { for (const b of [one, part, list]) if (b) b.el.hidden = bare() || b !== cur(); };
  let from = cur();
  sel.addEventListener("change", () => {
    const to = cur();
    if (!bare()) {
      try { // yozilgan qiymat yangi şartga ötadi
        const v = from === list ? list.first() : from.blank() ? undefined : text ? rawValue(from) : from.get();
        if (from !== to && v !== undefined) {
          if (to === list) { if (list.empty()) list.add(v); } else if (to.blank()) setInputValue(g, to, v);
        }
      } catch { /* çala yozilgan qiymat: «Körsatiş» da aytiladi */ }
      from = to;
    }
    draw();
  });
  draw();
  const el = h("div", { class: "filter-cond", "data-cond": f.name }, sel, h("div", { class: "cond-value" }, one.el, part && part.el, list.el));
  return {
    get param() {
      if (sel.value !== "eq") return condParam(f.name, sel.value, names);
      return strict && rawValue(one) !== old ? condParam(f.name, "eq", names) : f.name;
    },
    label, row: [label, el],
    inp: {
      el,
      blank: () => !bare() && cur().blank(),
      // Havoladagi sana özgartirilmagan bölsa aynan öşa: maydonda sekund ulişi va soat mintaqasi yöq.
      get: () => (bare() ? "true" : f.type === "timestamp" && first !== "" && rawValue(one) === first ? value : cur().get()),
      raw: () => (bare() ? "true" : cur() === one && one.raw ? one.raw() : cur() === list ? list.raw() : rawValue(cur())),
    },
  };
}

// condList - «röyxatda»: qiymatlar belgilar bilan, yangisi tanlansa yoki Enter bosilsa qöşiladi.
function condList(f, init) {
  const typed = f.type !== "ref" && f.type !== "enum", sep = f.type === "string" ? "\n" : ",";
  const vals = new Set();
  const chips = h("div", { class: "cond-chips" });
  const inp = input({ ...f, multiline: false }, undefined, { label: lbl(f), noCreate: true });
  const add = (v) => {
    v = String(v).trim();
    if (v === "" || vals.has(v)) return;
    if (sep === "\n" && v.includes("\n")) { toast(new Error(t("report.cond_one_line")), "err"); return; } // qator - qiymatlar ajratgiçi
    vals.add(v);
    const name = h("span", null, f.type === "ref" ? "…" + shortId(v) : plainText(fmt(f, v)));
    if (f.type === "ref") preloadRefs([f], [{ [f.name]: v }]).then((refs) => { name.textContent = plainText(fmt(f, v, refs)); }).catch(() => {});
    const chip = h("span", { class: "cond-chip" }, name, h("button", { type: "button", class: "icon-btn", title: t("common.delete"), onclick: () => { vals.delete(v); chip.remove(); } }, "✕"));
    chips.append(chip);
  };
  const take = () => {
    if (inp.blank()) return;
    let v;
    try { v = inp.get(); } catch (err) { toast(err, "err"); return; }
    add(v);
    setInputValue(f, inp, "");
    const txt = inp.el.querySelector && inp.el.querySelector(".ref-text");
    if (txt) txt.value = ""; // fokusdagi maydonni refCombo özi tozalamaydi
  };
  if (typed) inp.el.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); take(); } });
  else inp.el.addEventListener("change", take);
  init.forEach(add);
  const all = (last) => [...new Set([...vals, ...last])].join(sep);
  return {
    el: h("div", { class: "cond-list" }, chips, h("div", { class: "cond-add" }, inp.el, typed ? h("button", { type: "button", class: "btn", title: t("report.cond_add"), onclick: take }, "+") : null)),
    add, empty: () => !vals.size, first: () => [...vals][0],
    blank: () => !vals.size && inp.blank(),
    get: () => all(inp.blank() ? [] : [String(inp.get()).trim()]), // qöşiş bosilmagan oxirgi qiymat ham
    raw: () => all([]),
  };
}

// draft - Konfigurator «Köriş» (O120): {def, report, saved, wait}. Taʼrif sxemadan emas, şundan; foydalanuvçi sozlamasi
// öqilmaydi va yozilmaydi. wait - sörov özgargan: u faqat «Körsatiş» bosilganda ketadi.
const PREVIEW_ROWS = 100;
async function reportView(name, draft = null) {
  const rep = draft ? draft.def : metaOf("reports", name);
  // Foydalanuvchining saqlangan sozlamasi (2026-12-01, B4): ustunlar va filtr qiymatlari.
  let st = {};
  if (draft) st = { filters: draft.saved, dates: 1 };
  else try { st = (await api("GET", `/api/v1/settings/user/report/${enc(name)}`)) || {}; } catch { st = {}; }
  // Nomlangan variantlar (2026-12-01; OneBase "варианты компоновки"): [{name, st}], foydalanuvchiniki.
  let variants = [];
  if (!draft) try { variants = ((await api("GET", `/api/v1/settings/user/report_variants/${enc(name)}`)) || {}).list || []; } catch { variants = []; }
  // Umumiy variantlar (admin saqlaydi, hamma ko'radi): tanlovda "★" bilan, qiymati "*nom".
  let shared = [];
  if (!draft) try { shared = ((await api("GET", `/api/v1/settings/shared/report_variants/${enc(name)}`)) || {}).list || []; } catch { shared = []; }
  const isAdmin = !!(state.meta.me || {}).admin;
  const over = { ...takeReportPrefill(name), ...routeFilter() }; // drill (0.30) va havoladagi отбор ustun
  const names = condNames(rep);
  const savedF = rep.query ? { ...savedReportFilters(rep, st), ...over } : mergeConds(savedReportFilters(rep, st), over, names);
  const overOn = new Set(Object.keys(over).map((k) => condKey(k, names)[0]));
  const conds = {}; // manbali hisobotda: maydon -> {şart: qiymat}
  if (!rep.query) for (const [k, v] of Object.entries(savedF)) if (v != null) { const [f, op] = condKey(k, names); (conds[f] ||= {})[op] = v; }
  // `query:` hisobotida (2026-09-23) filtr — so'rovning &Parametrlari: oraliqqa
  // bo'linmaydi (oraliq kerak bo'lsa so'rovda ikkita parametr yoziladi) va
  // HAMMASI majburiy — biri bo'sh bo'lsa so'rov ishga tushirilmaydi.
  // "Отбор" formasi (0.35, rep.filter_form): yaşirinlar formada yo'q (so'rov hisobotining standartsiz parametri
  // yaşirilmaydi - u majburiy), tartib - order bo'yicha, sana oralig'i ("dan" va "gaça") bitta qatorda.
  const ff = rep.filter_form || {};
  const ffHidden = new Set(ff.hidden || []);
  const ffRank = (n) => { const i = (ff.order || []).indexOf(n); return i < 0 ? 1e6 : i; };
  // Formada yöq maydon böyiça tanlov havolada kelsa u körinadi: aks holda jimgina taşlanib, hisobot kengroq çiqardi.
  const filters = [...(rep.filters || []), ...(rep.numbers || [])].map(anyAccount).filter((f) => rep.query || (!f.computed && (f.type !== "bool" || conds[f.name])))
    .filter((f) => !ffHidden.has(f.name) || (rep.query && !f.default) || overOn.has(f.name))
    .map((f, i) => [f, i]).sort((x, y) => ffRank(x[0].name) - ffRank(y[0].name) || x[1] - y[1]).map((x) => x[0]);
  const entries = [];
  const filterRows = [];
  // Körişda taʼrif yangilanganda çala yozilgan sana öz maydoni bilan ötadi: qiymati yöq, böş deb olinsa boşqa davr hisoblanardi.
  const kept = (param) => (draft && draft.half && draft.half[param]) || null;
  const addCond = (f, op, value) => { const e = condEntry(f, op, value, names); entries.push(e); filterRows.push(e.row); };
  for (const f of filters.map((x) => lastDayOf(rep, x))) {
    if (f.type === "timestamp" && !rep.query) {
      const edge = (op, label) => ({ param: `${f.name}__${op}`, label, inp: kept(`${f.name}__${op}`) || input(f, (conds[f.name] || {})[op], { label }) });
      const fromE = edge("from", t("common.from", { field: lbl(f) })), toE = edge("to", t("common.to", { field: lbl(f) }));
      const has = conds[f.name] || {}, ranged = has.from != null || has.to != null;
      const mode = f.optional && !ranged ? ["empty", "filled"].find((o) => has[o] != null) || "" : ""; // oraliq bilan birga kelsa - alohida qatorda
      entries.push(fromE, toE);
      const rangeEl = h("div", { class: "filter-range" }, fromE.inp.el, h("span", { class: "muted" }, t("doc.filter_to")), toE.inp.el);
      if (f.optional) { // sana böş yoki töldirilgan: oraliq yozilmaydi
        const sel = fromE.mode = condSelect(["", "empty", "filled"], mode);
        const parts = [...rangeEl.children];
        for (const e of [fromE, toE]) { const own = e.own = e.inp; e.inp = { ...own, blank: () => sel.value !== "" || own.blank() }; }
        const draw = () => { for (const x of parts) x.hidden = sel.value !== ""; };
        sel.addEventListener("change", draw);
        draw();
        rangeEl.prepend(sel);
        entries.push({ get param() { return condParam(f.name, sel.value, names); }, label: lbl(f), inp: { el: sel, blank: () => sel.value === "", get: () => "true" } });
      }
      fromE.range = rangeEl;
      filterRows.push([h("span", { class: "filter-range-label" }, lbl(f)), rangeEl]);
      for (const op of ["", ...CONDS.timestamp]) if (has[op] != null && op !== (mode || null)) addCond(f, op, has[op]);
    } else if (!rep.query && condOps(f)) {
      // Havolada bitta maydonga bir neçta şart bölişi mumkin: har biri öz qatorida, heç biri jimgina taşlanmaydi.
      const g = f.type === "bool" ? yesNo(f) : f, has = conds[f.name] || {};
      const ops = ["", ...condOps(f)].filter((o) => has[o] != null);
      for (const op of ops.length ? ops : [undefined]) addCond(g, op, op === undefined ? undefined : has[op]);
    } else {
      const auto = f.default && savedF[f.name] == null && !kept(f.name) ? builtinDate(f.name) : null;
      // Köriş hech narsa yozmaydi: rasm parametriga fayl yuklanmaydi.
      const e = { param: f.name, label: lbl(f), inp: kept(f.name) || input(f, auto || (savedF[f.name] ?? (f.default || undefined)), { label: lbl(f), noCreate: true, disabled: !!draft && f.format === "image" }) };
      if (auto) {
        e.auto = e.inp.el.value;
        // Qölda yoki davr tugmasi bilan qöyilgan sana standartga teng bölsa ham - foydalanuvçi tanlovi.
        for (const ev of ["input", "change"]) e.inp.el.addEventListener(ev, () => { e.chosen = true; });
      }
      e.row = [e.label, e.inp.el];
      entries.push(e);
      filterRows.push(e.row);
    }
  }
  // Davr (2026-12-16; 1C "Период: [dan] - [gaça]"): so'rov hisobotidagi From/To juftligi bitta qatorga
  // birlaşadi, davr tugmalari (Сегодня / Этот месяц / Этот год) şu qatorning oxirida.
  const fromE = entries.find((e) => (rep.query ? DATE_FROM_PARAMS.includes(e.param) : e.param.endsWith("__from")));
  const toE = fromE && entries.find((e) => (rep.query ? DATE_TO_PARAMS.includes(e.param) : e.param === fromE.param.replace(/__from$/, "__to")));
  let rangeEl = fromE && fromE.range;
  if (rep.query && fromE && toE) {
    rangeEl = h("div", { class: "filter-range" }, fromE.inp.el, h("span", { class: "muted" }, "–"), toE.inp.el);
    const at = Math.min(filterRows.indexOf(fromE.row), filterRows.indexOf(toE.row));
    for (const r of [fromE.row, toE.row]) filterRows.splice(filterRows.indexOf(r), 1);
    filterRows.splice(at, 0, [h("span", { class: "filter-range-label" }, t("report.period")), rangeEl]);
  }
  const filterCols = ff.columns || (filterRows.length >= 4 ? 2 : 1);
  const out = h("div");
  const slot = h("div");
  const run = h("button", { type: "button", class: "btn primary" }, t("common.show"));
  let last = null; // oxirgi natija — CSV eksport uchun
  const csv = h("button", { type: "button", class: "btn", disabled: true }, t("report.csv"));
  // Excel (2026-12-01, B3): server .xlsx yasaydi; token bilan fetch, so'ng yuklab beriladi.
  const xlsxBtn = h("button", { type: "button", class: "btn", disabled: true }, t("report.xlsx"));
  let lastQs = "";
  const printBtn = h("button", { type: "button", class: "btn", onclick: () => window.print() }, t("report.print"));
  // Fonda Excel (B75, 2026-12-12): hisobotni kutmasdan - tayyor bo'lgaç "Мои выгрузки" sahifasidan yuklab olinadi.
  const bgBtn = h("button", { type: "button", class: "btn", title: t("export.background_hint") }, t("export.background"));
  // Ish vaqtidagi guruhlash (2026-12-01, O8): foydalanuvchi varianti `_group` / `_totals` bilan yuboriladi.
  const groupQs = () => (rep.query ? [] : [
    ...(st.group || st.totals ? [`_group=${enc((st.group || rep.group_by || []).join(","))}`, `_totals=${enc((st.totals || rep.totals || []).join(","))}`] : []),
    ...(st.pivot !== undefined ? [`_pivot=${enc(st.pivot)}`] : []),
  ]);
  // syncDates - har işga tuşişda standart sanalar ("Hozir", "bugun", "oy boşi") yangilanadi; foydalanuvçi özi qöygan
  // sanaga tegilmaydi. Davrning bir tomoni qölda qöyilgan bölsa, ikkinçisi ham joyida qoladi (davr teskari bölmasin).
  const untouched = (e) => e.auto !== undefined && !e.chosen && e.inp.el.value === e.auto;
  const isAuto = (e) => untouched(e) && (!toE || (e !== fromE && e !== toE) || (untouched(fromE) && untouched(toE)));
  const syncDates = () => { for (const e of entries.filter(isAuto)) { if (e.inp.put) e.inp.put(builtinDate(e.param)); else e.inp.el.value = toLocalInput(builtinDate(e.param)); e.auto = e.inp.el.value; } };
  // Sozlamaga yoziladigan holat: avtomatik sana yozilmaydi, aks holda u şu yerda muzlab qolardi.
  const snapshot = () => {
    const snap = { hidden: st.hidden || [], order: st.order || [], dates: 1,
      filters: Object.fromEntries(entries.filter((e) => !e.inp.blank() && !isAuto(e)).map((e) => [e.param, e.inp.get()])) };
    for (const k of ["group", "totals", "pivot"]) if (st[k] !== undefined) snap[k] = st[k];
    return snap;
  };
  // given - filtr qiymatlari {parametr: qiymat}; çala sana va teskari davr - xato («Körsatiş» da ham, fonda eksportda ham).
  const given = () => {
    if (fromE && toE && /^date/.test(fromE.inp.el.type) && !fromE.inp.blank() && !toE.inp.blank() && (rep.query ? fromE.inp.get() >= toE.inp.get() : fromE.inp.get() > toE.inp.get())) {
      const err = new Error(t("report.period_reversed"));
      err.el = fromE.inp.el;
      throw err;
    }
    return Object.fromEntries(entries.filter((e) => !e.inp.blank()).map((e) => [e.param, e.inp.get()]));
  };
  const queryOf = (vals) => [...Object.entries(vals).map(([k, v]) => `${enc(k)}=${enc(v)}`), ...groupQs()];
  const load = () => act(slot, [run], async () => {
    syncDates();
    const vals = given(); // natijadagi havolalar ham şu qiymatlar bilan: javob kelguniça maydon özgarişi mumkin
    const qs = queryOf(vals).join("&");
    if (draft) draft.wait = false;
    const res = draft
      ? await api("POST", `/api/v1/configurator/reports/${enc(name)}/preview`, { report: draft.report, run: true, params: Object.fromEntries(Object.entries(vals).map(([k, v]) => [k, String(v)])) })
      : await api("GET", `/api/v1/reports/${enc(name)}${qs ? "?" + qs : ""}`);
    // TOTALS guruh kalitlari (HIERARCHY - ota hisob/guruh) ham nomi bilan körinsin: yorliqlar shular uçun ham olinadi.
    const extra = [];
    const keysOf = (n) => { for (const c of n.children || []) { if (c.key !== null) extra.push({ cells: { [c.level]: c.key } }); keysOf(c); } };
    if (res.query_totals) keysOf(res.query_totals.root);
    const refs = await preloadRefs([...res.columns, ...(res.query_totals ? res.query_totals.totals_groups : [])], [...res.rows, ...extra]);
    last = { res, refs };
    const root = res.query_totals && res.query_totals.root; // qator bölmasa ham umumiy jami bor (COUNT(*) = 0)
    csv.disabled = xlsxBtn.disabled = !res.rows.length && !(root && root.level === "OVERALL");
    lastQs = qs;
    const drillNote = draft && h("p", { class: "muted small", "data-drill-note": "1" });
    out.replaceChildren(...(draft ? [drillNote] : []), renderReport(res, refs, { tree: res.query_totals, columns: reportColumns(allColumns(res), st), limit: draft ? PREVIEW_ROWS : 0, onRow: draft ? drillPreview(res, refs, drillNote, vals, rep) : reportDrillFor(res, vals) || drillFor(res) }));
  });
  const missing = () => rep.query && !entries.some((e) => halfIn(e.inp.el)) && entries.some((e) => e.inp.blank());
  run.addEventListener("click", () => {
    if (missing()) { out.replaceChildren(h("p", { class: "muted empty" }, t("report.params_required"))); return; }
    load();
  });
  csv.addEventListener("click", () => { if (last) downloadReportCsv(name, last.res, last.refs, reportColumns(allColumns(last.res), st)); });
  bgBtn.addEventListener("click", () => {
    if (missing()) { out.replaceChildren(h("p", { class: "muted empty" }, t("report.params_required"))); return; }
    act(slot, [bgBtn], async () => {
      syncDates();
      const qs = queryOf(given());
      if (last) qs.push("columns=" + enc(reportColumns(allColumns(last.res), st).map((c) => c.name).join(",")));
      qs.push("lang=" + enc(i18n.lang));
      await api("POST", `/api/v1/reports/${enc(name)}/export?${qs.join("&")}`);
      toast(t("export.queued"), "info");
    });
  });
  xlsxBtn.addEventListener("click", () => act(slot, [xlsxBtn], async () => {
    const token = localStorage.getItem("irmoq_token");
    const colsQs = last ? "&columns=" + enc(reportColumns(allColumns(last.res), st).map((c) => c.name).join(",")) : "";
    const resp = await fetch(`/api/v1/reports/${enc(name)}?format=xlsx&lang=${enc(i18n.lang)}${colsQs}${lastQs ? "&" + lastQs : ""}`,
      { headers: token ? { Authorization: "Bearer " + token } : {} });
    if (!resp.ok) { let d = null; try { d = await resp.json(); } catch { /* */ } throw await apiError(d, resp.status); }
    const url = URL.createObjectURL(await resp.blob());
    const a = h("a", { href: url, download: `${lbl(rep)}.xlsx` });
    document.body.append(a); a.click(); a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 5000);
  }));
  // Sozlash paneli (2026-12-01, B4): ustunlarni yashirish/tartiblash, filtr qiymatlarini saqlash.
  const setupBox = h("section", { class: "card print-hide" });
  setupBox.hidden = true;
  const setupBtn = h("button", { type: "button", class: "btn" }, "⚙ " + t("report.setup"));
  // groupingSetup — guruhlash maydonlari (timestamp uchun davr) va yig'iladigan ko'rsatkichlar (so'rov hisobotida yo'q).
  const groupingSetup = () => {
    if (rep.query) return [];
    const cur = new Map((st.group || rep.group_by || []).map((g) => { const [n, b] = g.split(":"); return [n, b || ""]; }));
    const tot = new Set(st.totals || rep.totals || []);
    const apply = () => {
      st = { ...st, group: [...cur].map(([n, b]) => (b ? `${n}:${b}` : n)), totals: [...tot] };
      if (st.pivot && !cur.has(st.pivot)) st.pivot = ""; // pivot maydoni guruhdan olib tashlandi
      drawSetup(); load();
    };
    const groupable = (rep.filters || []).filter((f) => f.name !== "moment" && f.type !== "bool");
    // Belgilanganlari yuqorida, tartibi - darajalar tartibi. Öçiq opsiya yaşirgan maydon röyxatda yöq, sozlamada esa öz örnida qoladi.
    const picked = [...cur.keys()].filter((n) => groupable.some((f) => f.name === n));
    const rank = (f) => { const i = picked.indexOf(f.name); return i < 0 ? picked.length : i; };
    const move = (i, d) => () => {
      const list = [...cur], at = (n) => list.findIndex((x) => x[0] === n), a = at(picked[i]), b = at(picked[i + d]);
      [list[a], list[b]] = [list[b], list[a]];
      cur.clear();
      for (const [n, b] of list) cur.set(n, b);
      apply();
    };
    const gRows = [...groupable].sort((a, b) => rank(a) - rank(b)).map((f) => {
      const cb = h("input", { type: "checkbox", checked: cur.has(f.name) });
      let bucket = null;
      if (f.type === "timestamp") {
        bucket = h("select", null, h("option", { value: "" }, "—"), ["day", "month", "year"].map((b) => h("option", { value: b }, t("regturn.period_" + b))));
        bucket.value = cur.get(f.name) || "";
        bucket.addEventListener("change", () => { if (cur.has(f.name)) { cur.set(f.name, bucket.value); apply(); } });
      }
      cb.addEventListener("change", () => { if (cb.checked) cur.set(f.name, bucket ? bucket.value : ""); else cur.delete(f.name); apply(); });
      const i = picked.indexOf(f.name);
      const moves = i < 0 || picked.length < 2 ? [] : [[-1, "↑"], [1, "↓"]].map(([d, sign]) => h("button", { type: "button", class: "icon-btn", "data-group-move": `${f.name}:${d}`, disabled: !picked[i + d], onclick: move(i, d) }, sign));
      return h("div", { class: "setup-row" }, cb, h("span", null, lbl(f)), bucket, moves);
    });
    const mRows = (rep.measures || []).map((f) => {
      const cb = h("input", { type: "checkbox", checked: tot.has(f.name) });
      cb.addEventListener("change", () => { if (cb.checked) tot.add(f.name); else tot.delete(f.name); apply(); });
      return h("div", { class: "setup-row" }, cb, h("span", null, lbl(f)));
    });
    // Pivot (2026-12-01): guruhlash maydonlaridan biri ustunlarga yoyiladi (kataklarda birinchi ko'rsatkich).
    const pivotSel = h("select", null, h("option", { value: "" }, "—"),
      [...cur.keys()].map((n) => h("option", { value: n }, lbl(groupable.find((f) => f.name === n) || { name: n }))));
    pivotSel.value = st.pivot !== undefined ? st.pivot : (rep.pivot || "");
    pivotSel.addEventListener("change", () => { st = { ...st, pivot: pivotSel.value }; load(); });
    return [h("h2", null, t("report.setup_grouping")), h("p", { class: "muted small" }, t("report.setup_grouping_hint")), ...gRows,
      mRows.length ? h("h2", null, t("report.setup_measures")) : null, ...mRows,
      cur.size ? formGrid([[t("report.setup_pivot"), pivotSel]]) : null];
  };
  const drawSetup = () => {
    if (!last) { setupBox.replaceChildren(h("p", { class: "muted" }, t("report.setup_run_first"))); return; }
    const all = allColumns(last.res);
    const ordered = reportColumns(all, { order: st.order || [] });
    const hidden = new Set(st.hidden || []);
    const rows = ordered.map((c, i) => {
      const cb = h("input", { type: "checkbox", checked: !hidden.has(c.name) });
      cb.addEventListener("change", () => { if (cb.checked) hidden.delete(c.name); else hidden.add(c.name); st = { ...st, hidden: [...hidden] }; load(); });
      const move = (d) => () => {
        const names = ordered.map((x) => x.name);
        const j = i + d;
        if (j < 0 || j >= names.length) return;
        [names[i], names[j]] = [names[j], names[i]];
        st = { ...st, order: names };
        drawSetup(); load();
      };
      return h("div", { class: "setup-row" }, cb, h("span", null, lbl(c)),
        h("button", { type: "button", class: "icon-btn", onclick: move(-1) }, "↑"), h("button", { type: "button", class: "icon-btn", onclick: move(1) }, "↓"));
    });
    const save = h("button", { type: "button", class: "btn primary" }, t("report.setup_save"));
    save.addEventListener("click", () => act(slot, [save], async () => {
      st = snapshot();
      await api("PUT", `/api/v1/settings/user/report/${enc(name)}`, st);
      toast(t("common.saved"));
    }));
    const reset = h("button", { type: "button", class: "btn" }, t("report.setup_reset"));
    reset.addEventListener("click", () => act(slot, [reset], async () => {
      st = {};
      await api("PUT", `/api/v1/settings/user/report/${enc(name)}`, {});
      drawSetup(); load();
    }));
    const saveAs = h("button", { type: "button", class: "btn" }, t("report.variant_save"));
    saveAs.addEventListener("click", () => act(slot, [saveAs], async () => {
      const vn = (window.prompt(t("report.variant_name"), st.variant || "") || "").trim();
      if (!vn) return;
      const snap = snapshot();
      variants = [...variants.filter((v) => v.name !== vn), { name: vn, st: snap }].sort((a, b) => a.name.localeCompare(b.name));
      await api("PUT", `/api/v1/settings/user/report_variants/${enc(name)}`, { list: variants });
      st = { ...snap, variant: vn };
      await api("PUT", `/api/v1/settings/user/report/${enc(name)}`, st);
      fillVariants();
      toast(t("common.saved"));
    }));
    const saveShared = isAdmin ? h("button", { type: "button", class: "btn" }, t("report.variant_save_shared")) : null;
    if (saveShared) saveShared.addEventListener("click", () => act(slot, [saveShared], async () => {
      const vn = (window.prompt(t("report.variant_name"), (st.variant || "").replace(/^\*/, "")) || "").trim();
      if (!vn) return;
      const snap = snapshot();
      shared = [...shared.filter((v) => v.name !== vn), { name: vn, st: snap }].sort((a, b) => a.name.localeCompare(b.name));
      await api("PUT", `/api/v1/settings/shared/report_variants/${enc(name)}`, { list: shared });
      st = { ...snap, variant: "*" + vn };
      await api("PUT", `/api/v1/settings/user/report/${enc(name)}`, st);
      fillVariants();
      toast(t("common.saved"));
    }));
    const ownShared = (st.variant || "").startsWith("*");
    const delVar = st.variant && (!ownShared || isAdmin) ? h("button", { type: "button", class: "btn" }, t("report.variant_delete")) : null;
    if (delVar) delVar.addEventListener("click", () => act(slot, [delVar], async () => {
      if (ownShared) {
        shared = shared.filter((v) => "*" + v.name !== st.variant);
        await api("PUT", `/api/v1/settings/shared/report_variants/${enc(name)}`, { list: shared });
      } else {
        variants = variants.filter((v) => v.name !== st.variant);
        await api("PUT", `/api/v1/settings/user/report_variants/${enc(name)}`, { list: variants });
      }
      st = {};
      await api("PUT", `/api/v1/settings/user/report/${enc(name)}`, {});
      render();
    }));
    setupBox.replaceChildren(...[h("h2", null, t("report.setup_columns")), ...rows, ...groupingSetup(), h("div", { class: "form-actions" }, save, saveAs, saveShared, delVar, reset)].filter(Boolean));
  };
  setupBtn.addEventListener("click", () => { setupBox.hidden = !setupBox.hidden; if (!setupBox.hidden) drawSetup(); });
  const variantSel = h("select", { class: "variant-select", title: t("report.variant") });
  const fillVariants = () => {
    variantSel.replaceChildren(h("option", { value: "" }, t("report.variant_default")),
      ...shared.map((v) => h("option", { value: "*" + v.name }, "★ " + v.name)),
      ...variants.map((v) => h("option", { value: v.name }, v.name)));
    variantSel.value = st.variant || "";
    variantSel.hidden = !variants.length && !shared.length;
  };
  fillVariants();
  variantSel.addEventListener("change", () => act(slot, [], async () => {
    const sv = variantSel.value.startsWith("*") ? shared.find((x) => "*" + x.name === variantSel.value) : null;
    const v = sv || variants.find((x) => x.name === variantSel.value);
    st = v ? { ...v.st, variant: variantSel.value } : {};
    await api("PUT", `/api/v1/settings/user/report/${enc(name)}`, st);
    render(); // filtr qiymatlari ham variantdan
  }));
  // Davr tugmalari (2026-12-01): "Сегодня / Этот месяц / Этот год" — sana oralig'ini bir bosishda to'ldiradi.
  // Manbali hisobotda `<maydon>__from` / `__to` (to — kun oxiri, ichiga oladi); so'rov hisobotida From/MonthStart va
  // To/NextMonthStart (to — keyingi davr boshi, kirmaydi).
  const preset = (kind) => () => {
    const now = new Date(), y = now.getFullYear(), m = now.getMonth(), d = now.getDate();
    const [start, next] = kind === "day" ? [dayStart(y, m, d), dayStart(y, m, d + 1)]
      : kind === "month" ? [dayStart(y, m, 1), dayStart(y, m + 1, 1)] : [dayStart(y, 0, 1), dayStart(y + 1, 0, 1)];
    if (fromE.mode && fromE.mode.value) { fromE.mode.value = ""; fromE.mode.dispatchEvent(new Event("change")); }
    setInputValue({ type: "timestamp" }, fromE.inp, start);
    if (toE) setInputValue({ type: "timestamp" }, toE.inp, rep.query ? next : lastSecond(next));
    if (!missing() && !(draft && draft.wait)) load(); // köriş kutayotgan bölsa sörov faqat «Körsatiş» bilan ketadi
  };
  const presets = fromE ? h("div", { class: "presets" },
    ["day", "month", "year"].map((k) => h("button", { type: "button", class: "btn small", onclick: preset(k) }, t("report.preset_" + k)))) : null;
  if (presets && rangeEl) { presets.classList.add("presets-inline"); rangeEl.append(presets); }
  const buttons = draft ? [run] : [run, csv, xlsxBtn, bgBtn, printBtn, setupBtn, variantSel];
  if (draft) draft.halves = () => Object.fromEntries(entries.filter((e) => halfDate(e.inp.el) && !e.inp.blank()).map((e) => [e.param, e.own || e.inp]));
  // Köriş taʼrifi yangilanganda yozilgani ötadi: çala yoki xato yozilgani ham matnicha, yangi taʼrifni töxtatmaydi.
  if (draft) draft.values = () => Object.fromEntries(entries.filter((e) => !e.inp.blank() && !isAuto(e)).map((e) => {
    try { return [e.param, e.inp.get()]; } catch { return [e.param, e.inp.raw ? e.inp.raw() : e.inp.el.value || undefined]; }
  }).filter(([, v]) => v !== undefined));
  const filterCard = filters.length
    ? h("section", { class: "card report-filter" },
      formGrid(filterRows, filterCols), rangeEl ? null : presets, h("div", { class: "form-actions" }, buttons))
    : h("div", { class: "actions-bar" }, buttons);
  if (draft && draft.wait) out.replaceChildren(h("p", { class: "muted empty" }, t("report.preview_run")));
  else if (missing()) out.replaceChildren(h("p", { class: "muted empty" }, t("report.params_required")));
  else load();
  return h("div", null,
    pageHead(lbl(rep), sourceLabel(rep.source) ? t("report.kicker", { source: sourceLabel(rep.source) }) : ""),
    slot, h("div", { class: "print-hide" }, filterCard), setupBox, h("section", { class: "card flush" }, out));
}

// ---------------------------------------------------------------------------
// Dashbord (2026-09-18, qarang metadata/dashboard.go): har vidjet mavjud
// hisobotni chaqiradi va jadval / diagramma / bitta jami qiymat sifatida
// ko'rsatadi. Hisoblash mantig'i YO'Q — hammasi hisobotda.
// ---------------------------------------------------------------------------

// Tez amallar vidjeti (2026-12-01, `view: actions`; OneBase "страницы"): tugmalar — yangi hujjat,
// hisobot, ro'yxat, ishlov. Foydalanuvchiga ruxsat etilmagan obyekt tugmasi ko'rsatilmaydi.
const ACTION_ROUTES = {
  document: ["documents", (n) => `#/document/${enc(n)}/new`], report: ["reports", (n) => `#/report/${enc(n)}`],
  catalog: ["catalogs", (n) => `#/catalog/${enc(n)}`], journal: ["journals", (n) => `#/journal/${enc(n)}`],
  register: ["registers", (n) => `#/register/${enc(n)}`], info_register: ["info_registers", (n) => `#/info/${enc(n)}`],
  processor: ["processors", (n) => `#/processor/${enc(n)}`], task: ["tasks", (n) => `#/task/${enc(n)}`],
};
function actionsWidget(w) {
  const btns = (w.actions || []).map((a) => {
    const [group, href] = ACTION_ROUTES[a.kind] || [];
    const obj = group && (state.meta[group] || []).find((x) => x.name === a.name);
    if (!obj || (a.kind === "document" && obj.can_create === false)) return null;
    const label = lbl({ name: a.name, synonyms: a.synonyms }) !== a.name ? lbl({ name: a.name, synonyms: a.synonyms })
      : (a.kind === "document" ? t("dashboard.new_doc", { name: lbl(obj) }) : lbl(obj));
    return h("a", { class: a.kind === "document" ? "btn primary" : "btn", href: href(a.name) }, label);
  }).filter(Boolean);
  if (!btns.length) return null;
  return h("section", { class: "card dash-widget dash-actions" }, w.title ? h("h2", null, w.title) : null, h("div", { class: "actions-bar" }, btns));
}

// setupWidget - `view: setup` (O175): boş bazada nima qiliş kerakligi, tartib bilan. Qadam bajarilgani yozuv borligidan bilinadi;
// hammasi bajarilsa yoki administrator yaşirsa vidjet çizilmaydi.
async function setupWidget(w, d) {
  const me = state.meta.me || {};
  if (!me.admin) return null;
  const key = `/api/v1/settings/user/ui/setup.${enc(d.name)}`;
  const first = async (path) => (await api("GET", path)).length > 0;
  const steps = (await Promise.all((w.actions || []).map(async (a) => {
    const own = lbl({ name: a.name || "", synonyms: a.synonyms });
    if (a.kind === "users") return { text: own || t("nav.users"), href: "#/users", done: !!me.auth_enabled };
    const [group, href] = ACTION_ROUTES[a.kind] || [];
    const obj = group && (state.meta[group] || []).find((x) => x.name === a.name);
    if (!obj) return null;
    const path = { document: `documents/${enc(a.name)}?posted=true&limit=1`, catalog: `catalogs/${enc(a.name)}?limit=1`, info_register: `info-registers/${enc(a.name)}?limit=1` }[a.kind];
    return { text: own !== a.name ? own : lbl(obj), href: href(a.name), done: await first("/api/v1/" + path) };
  }))).filter(Boolean);
  const done = steps.filter((s) => s.done).length;
  if (done === steps.length || ((await api("GET", key)) || {}).hidden) return null;
  const next = steps.find((s) => !s.done);
  const box = h("section", { class: "card dash-widget dash-actions dash-setup" },
    h("div", { class: "card-head" }, h("h2", null, w.title || t("setup.title"), " ", h("span", { class: "muted small" }, t("setup.progress", { done, all: steps.length }))),
      h("button", { type: "button", class: "btn small", onclick: async () => {
        try { await api("PUT", key, { hidden: true }); box.remove(); } catch (err) { toast(err, "err"); }
      } }, t("setup.hide"))),
    h("ol", null, steps.map((s) => h("li", { class: s.done ? "done" : s === next ? "next" : "" },
      s.done ? h("span", null, h("span", { role: "img", "aria-label": t("setup.done") }, "✓"), " ", s.text) : h("a", { href: s.href }, s.text)))));
  return box;
}

// ---------------------------------------------------------------------------
// Analiz ekranlari (0.30): dashbord davri, KPI plitkasi, trend grafigi, drill, ko'p qatorli diagramma.
// Qiymatlar serverdan aniq decimal matn; parseFloat FAQAT geometriya uçun (pul hisobi emas).
// ---------------------------------------------------------------------------

const DASH_PRESETS = ["today", "this_week", "this_month", "last_month", "this_quarter", "last_quarter", "this_year", "last_year", "custom"];

// wallISO — sana "devor soati" bilan (YYYY-MM-DDT00:00:00Z), brauzer vaqt zonasi siljitmaydi.
function wallISO(y, m, d) {
  const dt = new Date(Date.UTC(y, m, d));
  return dt.toISOString().replace(/\.\d+Z$/, "Z");
}

// dashRange — tanlov -> {start, end (kirmaydi), unit}.
function dashRange(sel) {
  const now = new Date();
  const y = now.getFullYear(), m = now.getMonth(), d = now.getDate();
  const q = Math.floor(m / 3) * 3;
  switch (sel.preset) {
    case "today": return { start: wallISO(y, m, d), end: wallISO(y, m, d + 1), unit: "day" };
    case "this_week": { const wd = (now.getDay() + 6) % 7; return { start: wallISO(y, m, d - wd), end: wallISO(y, m, d - wd + 7), unit: "week" }; }
    case "last_month": return { start: wallISO(y, m - 1, 1), end: wallISO(y, m, 1), unit: "month" };
    case "this_quarter": return { start: wallISO(y, q, 1), end: wallISO(y, q + 3, 1), unit: "quarter" };
    case "last_quarter": return { start: wallISO(y, q - 3, 1), end: wallISO(y, q, 1), unit: "quarter" };
    case "this_year": return { start: wallISO(y, 0, 1), end: wallISO(y + 1, 0, 1), unit: "year" };
    case "last_year": return { start: wallISO(y - 1, 0, 1), end: wallISO(y, 0, 1), unit: "year" };
    case "custom": {
      if (!sel.from || !sel.to) return dashRange({ preset: "this_month" });
      const [fy, fm, fd] = sel.from.split("-").map(Number), [ty, tm, td] = sel.to.split("-").map(Number);
      return { start: wallISO(fy, fm - 1, fd), end: wallISO(ty, tm - 1, td + 1), unit: "custom" };
    }
    default: return { start: wallISO(y, m, 1), end: wallISO(y, m + 1, 1), unit: "month" };
  }
}

// rangeLabel — davr matni (kun.oy.yil, oxirgi kun kiradi).
function rangeLabel(r) {
  const day = (iso) => iso.slice(0, 10).split("-").reverse().join(".");
  const last = new Date(Date.parse(r.end) - 86400000).toISOString();
  return r.start.slice(0, 10) === last.slice(0, 10) ? day(r.start) : day(r.start) + " - " + day(last);
}

// lastSecond - manbali hisobot davrining oxiri: 23:59:59, server şu soniyani töliq oladi (reportRangeFilters).
const lastSecond = (end) => new Date(Date.parse(end) - 1000).toISOString().replace(/\.\d+Z$/, "Z");

// reportPeriodFilters — davrni hisobot filtrlariga: so'rov parametrlari yoki manbadagi period/date/moment oralig'i.
function reportPeriodFilters(rep, range) {
  const out = {};
  if (!rep || !range) return out;
  const names = new Set((rep.filters || []).map((f) => f.name));
  if (rep.query) {
    for (const n of DATE_FROM_PARAMS) if (names.has(n)) out[n] = range.start;
    for (const n of DATE_TO_PARAMS) if (names.has(n)) out[n] = range.end;
    return out;
  }
  for (const n of ["period", "date", "moment"]) {
    const f = (rep.filters || []).find((x) => x.name === n && x.type === "timestamp");
    if (f) {
      out[n + "__from"] = range.start;
      out[n + "__to"] = lastSecond(range.end);
      break;
    }
  }
  return out;
}

// openDrill — Report.X (filtrlar oldindan qo'yiladi) yoki Journal.X (davr va filtr).
function openDrill(kind, name, filters, range) {
  if (kind === "journal") {
    if (!state.journalF) state.journalF = new Map();
    const ymd = (iso) => iso.slice(0, 10);
    state.journalF.set(`journal/${name}`, {
      from: range ? ymd(range.start) : "", to: range ? ymd(new Date(Date.parse(range.end) - 86400000).toISOString()) : "", f: { ...(filters || {}) },
    });
    location.hash = `#/journal/${enc(name)}`;
    return;
  }
  const rep = state.meta.reports.find((r) => r.name === name);
  state.reportPrefill = { name, filters: { ...reportPeriodFilters(rep, range), ...(filters || {}) } };
  const to = `#/report/${enc(name)}`;
  if (location.hash === to) render(); else location.hash = to; // özini oçsa manzil özgarmaydi, sahifa özi yangilanmasdi
}

// takeReportPrefill — drill qo'ygan filtrlar (bir martalik).
function takeReportPrefill(name) {
  const p = state.reportPrefill;
  if (!p || p.name !== name) return {};
  state.reportPrefill = null;
  return p.filters;
}

// drillRule - qatorga mos qoida: ustuni böş bölmagan birinçisi.
const drillRule = (res, row) => res.drill.find((x) => row.cells[x.column] != null && row.cells[x.column] !== "") || res.drill[0];

// drillPreview - «Köriş» da qator bosilsa ötilmaydi: nima oçilişi va qaysi qiymatlar bilan ekani yoziladi, joriy tanlov va
// davrdan ötadigani ham (haqiqiy ötişdagi drillCall).
function drillPreview(res, refs, note, current, rep) {
  if (!(res.drill || []).length) return null;
  const own = new Map([...(rep.filters || []), ...(rep.numbers || [])].map((f) => [f.name, f])), names = new Set(own.keys());
  let last = 0;
  return (row) => {
    const d = drillRule(res, row), { filters, range } = drillCall(d, row, current);
    const target = d.kind === "report" && state.meta.reports.find((r) => r.name === d.name);
    const list = Object.entries({ ...(target ? reportPeriodFilters(target, range) : {}), ...filters }).map(([k, v]) => {
      const col = (d.filter || {})[k], [base, op] = condKey(k, names);
      const f = col ? res.columns.find((c) => c.name === col) : op === "empty" || op === "filled" ? null : own.get(base);
      return { k, f, col, vals: op === "in" && f && f.type !== "string" ? String(v).split(",") : [v] };
    });
    const draw = (got) => {
      const values = list.map(({ k, f, col, vals }) => `${k} = ${vals.map((v) => (f ? plainText(fmt(f, v, col ? refs : got)) : /^\d{4}-\d\d-\d\dT/.test(v) ? wall(v) : v ?? "")).join("; ")}`);
      if (range && !target) values.push(rangeLabel(range));
      note.textContent = t("report.drill_preview", { target: `${d.kind === "report" ? "Report" : "Journal"}.${d.name}`, values: values.join(", ") || "-" });
    };
    draw(refs);
    // Joriy tanlovdagi havolaning nomi natijada bölmasligi mumkin.
    const at = ++last, more = list.filter((x) => !x.col && x.f && x.f.type === "ref");
    if (more.length) preloadRefs(more.map((x) => x.f), more.flatMap((x) => x.vals.map((v) => ({ [x.f.name]: v })))).then((got) => { if (at === last) draw(got); }).catch(() => {});
  };
}

// drillCall - qoida böyiça nişonga boradigan tanlov: qatorning özidan va joriy filtrlardan (current), range - davr.
function drillCall(d, row, current) {
  const filters = {};
  for (const [k, col] of Object.entries(d.filter || {})) filters[k] = row.cells[col];
  const target = d.kind === "report" && state.meta.reports.find((r) => r.name === d.name);
  if (target) {
    const names = condNames(target), mapped = new Set(Object.keys(filters));
    const fields = new Map([...(target.filters || []), ...(target.numbers || [])].map((f) => [f.name, f]));
    if (!target.query) for (const k of mapped) { // böş qiymat ham tanlov: aks holda nişon hammasini körsatardi
      const f = fields.get(k);
      if ((filters[k] === null || filters[k] === "") && f && condOps(f)) { delete filters[k]; filters[condParam(k, "empty", names)] = "true"; }
    }
    for (const [k, v] of Object.entries(current || {})) {
      const [base, op] = condKey(k, names);
      if (!names.has(base) || mapped.has(base) || fields.get(base).computed) continue;
      if (!target.query) filters[k] = v;
      else if (op === "" || op === "eq") filters[base] = v; // sörov parametrida faqat tenglik bor
    }
  }
  const edge = (names) => names.map((n) => (current || {})[n]).find((v) => /^\d{4}-\d\d-\d\dT/.test(v)); // nomi şunday, lekin sana bölmagan parametr ham bor
  const from = edge(DATE_FROM_PARAMS), to = edge(DATE_TO_PARAMS);
  return { filters, range: from && to ? { start: from, end: to } : null };
}

// reportDrillFor — hisobotdagi `drill:` (qator bosilganda); current - joriy filtrlar (davr uzatiladi).
function reportDrillFor(res, current) {
  if (!(res.drill || []).length) return null;
  return (row) => {
    const d = drillRule(res, row), { filters, range } = drillCall(d, row, current);
    openDrill(d.kind, d.name, filters, range);
  };
}

// kpiTile — KPI plitkasi: qiymat, ötgan davr/yil bilan farq (good böyiça rang), kiçik trend.
function kpiTile(w, res, unitLabel) {
  const pct = (c) => (c.percent == null ? "" : (Number(c.percent) > 0 ? "+" : "") + fmtDec(c.percent) + "%");
  const tone = (delta) => {
    if (delta == null || Number(delta) === 0) return "flat";
    const up = Number(delta) > 0;
    return (up === (w.good !== "down")) ? "good" : "bad";
  };
  const rows = Object.entries(res.compare || {}).map(([k, c]) => h("div", { class: "kpi-cmp " + tone(c.delta) },
    h("span", { class: "kpi-arrow" }, c.delta == null ? "" : Number(c.delta) > 0 ? "▲" : Number(c.delta) < 0 ? "▼" : "="),
    h("span", null, pct(c) || (c.delta == null ? "—" : fmtDec(c.delta))),
    h("span", { class: "muted" }, " " + t("dash.cmp_" + k) + (c.value != null ? ": " + fmtDec(c.value) : ""))));
  const spark = res.trend && res.trend.points ? trendChart(res.trend.points, "line", w.good, true) : null;
  return h("div", { class: "kpi" + (res.warn ? " kpi-warn" : "") },
    h("div", { class: "dash-total" }, res.value == null ? "—" : fmtDec(res.value)),
    unitLabel ? h("div", { class: "muted small" }, unitLabel) : null,
    ...rows, spark);
}

// trendChart — oxirgi N davr: chiziq (segment rangi yönalişga qarab), ustun (manfiy - qizil) yoki maydon.
function trendChart(points, type, good, mini) {
  const W = mini ? 240 : 320, H = mini ? 46 : 150, L = mini ? 2 : 64, R = mini ? 4 : 14, T = 6, B = mini ? 4 : 22;
  const vals = points.map((p) => (p.value == null ? null : parseFloat(p.value)));
  const nums = vals.filter((v) => v != null);
  if (!nums.length) return mini ? null : h("p", { class: "muted" }, "—");
  const hi = Math.max(0, ...nums), lo = Math.min(0, ...nums), span = hi - lo || 1;
  const pw = W - L - R, ph = H - T - B;
  const yOf = (v) => T + ph * (1 - (v - lo) / span);
  const n = points.length;
  const xOf = (i) => (type === "bar" ? L + (pw * (i + 0.5)) / n : L + (n === 1 ? pw / 2 : (pw * i) / (n - 1)));
  const svg = svgEl("svg", { class: "chart trend" + (mini ? " trend-mini" : ""), viewBox: `0 0 ${W} ${H}`, role: "img" });
  const goodUp = good !== "down";
  if (!mini) {
    svg.append(svgEl("line", { x1: L, x2: W - R, y1: yOf(0), y2: yOf(0), class: "chart-axis" }));
    svg.append(svgEl("text", { x: L - 4, y: yOf(hi) + 4, class: "chart-value", "text-anchor": "end" }, shortNum(hi)));
    if (lo < 0) svg.append(svgEl("text", { x: L - 4, y: yOf(lo) + 4, class: "chart-value", "text-anchor": "end" }, shortNum(lo)));
  }
  if (type === "bar") {
    const bw = Math.max(2, (pw / n) * 0.6);
    vals.forEach((v, i) => {
      if (v == null) return;
      const y0 = yOf(0), y1 = yOf(v);
      const r = svgEl("rect", { x: xOf(i) - bw / 2, y: Math.min(y0, y1), width: bw, height: Math.max(1, Math.abs(y1 - y0)), class: v < 0 ? "chart-bar neg" : "chart-bar" });
      r.append(svgEl("title", {}, `${rangeLabel(points[i])}: ${fmtDec(points[i].value)}`));
      svg.append(r);
    });
  } else {
    if (type === "area") {
      const pts = vals.map((v, i) => (v == null ? null : `${xOf(i).toFixed(1)},${yOf(v).toFixed(1)}`)).filter(Boolean);
      const first = vals.findIndex((v) => v != null), last = vals.length - 1 - [...vals].reverse().findIndex((v) => v != null);
      svg.append(svgEl("polygon", { class: "trend-area", points: `${xOf(first).toFixed(1)},${yOf(0).toFixed(1)} ${pts.join(" ")} ${xOf(last).toFixed(1)},${yOf(0).toFixed(1)}` }));
    }
    for (let i = 1; i < n; i++) {
      if (vals[i] == null || vals[i - 1] == null) continue;
      const up = vals[i] >= vals[i - 1];
      svg.append(svgEl("line", { x1: xOf(i - 1), y1: yOf(vals[i - 1]), x2: xOf(i), y2: yOf(vals[i]), class: "trend-seg " + (up === goodUp ? "good" : "bad") }));
    }
    vals.forEach((v, i) => {
      if (v == null) return;
      const c = svgEl("circle", { cx: xOf(i), cy: yOf(v), r: mini ? 2 : 3, class: "chart-dot" });
      c.append(svgEl("title", {}, `${rangeLabel(points[i])}: ${fmtDec(points[i].value)}`));
      svg.append(c);
    });
  }
  if (!mini) {
    const lab = (i) => svg.append(svgEl("text", { x: xOf(i), y: H - 6, class: "chart-label", "text-anchor": i === 0 ? "start" : "end" }, rangeLabel(points[i]).split(" - ")[0].slice(0, 5)));
    lab(0);
    lab(n - 1);
  }
  return h("div", { class: "chart-wrap" }, svg);
}

// shortNum — o'q yozuvi: 1,2 mln / 15 ming (FAQAT ko'rinish).
function shortNum(v) {
  const a = Math.abs(v);
  const unit = a >= 1e9 ? [1e9, t("dash.bn")] : a >= 1e6 ? [1e6, t("dash.mln")] : a >= 1e3 ? [1e3, t("dash.k")] : null;
  if (!unit) return fmtDec(String(Math.round(v * 100) / 100));
  return fmtDec(String(Math.round((v / unit[0]) * 10) / 10)) + " " + unit[1];
}

// seriesChart — ko'p qatorli diagramma (vertikal): bar (yonma-yon yoki ustma-ust), line, area; chap va öng o'q.
function seriesChart(res, refs, ch) {
  const lf = res.columns.find((c) => c.name === ch.label);
  const series = (ch.series || []).map((s, i) => ({ ...s, f: res.columns.find((c) => c.name === s.value), cls: "chart-c" + (i % 8) })).filter((s) => s.f);
  if (!lf || !series.length || !res.rows.length) return null;
  const rows = res.rows.slice(0, 40);
  const labels = rows.map((r) => { const x = fmt(lf, r.cells[lf.name], refs); return x instanceof Node ? x.textContent : String(x); });
  const val = (r, s) => { const v = r.cells[s.value]; return v == null || v === "" ? null : parseFloat(v); };
  const W = 680, H = 300, L = 70, R = series.some((s) => s.axis === "right") ? 70 : 20, T = 30, B = rows.length > 6 ? 64 : 40;
  const pw = W - L - R, ph = H - T - B;
  const range = (axis) => {
    const ss = series.filter((s) => s.axis === axis);
    let hi = 0, lo = 0;
    rows.forEach((r) => {
      let pos = 0, neg = 0;
      ss.forEach((s) => {
        const v = val(r, s);
        if (v == null) return;
        if (ch.stacked && s.type === "bar") { if (v >= 0) pos += v; else neg += v; } else { hi = Math.max(hi, v); lo = Math.min(lo, v); }
      });
      hi = Math.max(hi, pos); lo = Math.min(lo, neg);
    });
    return { hi, lo, span: hi - lo || 1 };
  };
  const ax = { left: range("left"), right: range("right") };
  const yOf = (axis, v) => T + ph * (1 - (v - ax[axis].lo) / ax[axis].span);
  const n = rows.length, slot = pw / n;
  const xOf = (i) => L + slot * (i + 0.5);
  const colLbl = (n) => { const c = res.columns.find((x) => x.name === n); return c ? lbl(c) : n; };
  const svg = svgEl("svg", { class: "chart", viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": t("report.chart_aria", { label: colLbl(ch.label), value: series.map((s) => colLbl(s.value)).join(", ") }) });
  for (let g = 0; g <= 4; g++) svg.append(svgEl("line", { x1: L, x2: W - R, y1: T + (ph * g) / 4, y2: T + (ph * g) / 4, class: "chart-grid" }));
  svg.append(svgEl("line", { x1: L, x2: W - R, y1: yOf("left", 0), y2: yOf("left", 0), class: "chart-axis" }));
  for (const axis of ["left", "right"]) {
    if (!series.some((s) => s.axis === axis)) continue;
    const x = axis === "left" ? L - 6 : W - R + 6, anchor = axis === "left" ? "end" : "start";
    svg.append(svgEl("text", { x, y: yOf(axis, ax[axis].hi) + 4, class: "chart-value", "text-anchor": anchor }, shortNum(ax[axis].hi)));
    if (ax[axis].lo < 0) svg.append(svgEl("text", { x, y: yOf(axis, ax[axis].lo) + 4, class: "chart-value", "text-anchor": anchor }, shortNum(ax[axis].lo)));
  }
  if (ch.y_label) svg.append(svgEl("text", { x: 4, y: 14, class: "chart-label" }, ch.y_label));
  const bars = series.filter((s) => s.type === "bar");
  const stacks = [...new Set(bars.map((s) => s.axis))]; // ustma-ust: har öqning öz ustuni, masştabi boşqa qiymat ustiga qöyilmaydi
  const bw = ch.stacked ? (slot * 0.6) / Math.max(1, stacks.length) : (slot * 0.7) / Math.max(1, bars.length);
  rows.forEach((r, i) => {
    const top = { left: [0, 0], right: [0, 0] }; // [musbat, manfiy]
    bars.forEach((s, j) => {
      const v = val(r, s);
      if (v == null) return;
      let y0, y1, x;
      if (ch.stacked) {
        const sum = top[s.axis], side = v >= 0 ? 0 : 1, base = sum[side];
        y0 = yOf(s.axis, base); y1 = yOf(s.axis, base + v);
        sum[side] += v;
        x = xOf(i) - (bw * stacks.length) / 2 + stacks.indexOf(s.axis) * bw;
      } else {
        y0 = yOf(s.axis, 0); y1 = yOf(s.axis, v);
        x = xOf(i) - (bw * bars.length) / 2 + j * bw;
      }
      const rect = svgEl("rect", { x, y: Math.min(y0, y1), width: Math.max(1, bw - 1), height: Math.max(1, Math.abs(y1 - y0)), class: s.cls + (v < 0 ? " chart-neg" : "") + (ch.onPick ? " pick" : "") });
      rect.append(svgEl("title", {}, `${labels[i]} · ${lbl(s.f)}: ${fmtDec(r.cells[s.value])}`));
      if (ch.onPick) rect.addEventListener("click", () => ch.onPick(i));
      svg.append(rect);
      if (s.labels) svg.append(svgEl("text", { x: x + bw / 2, y: Math.min(y0, y1) - 3, class: "chart-value", "text-anchor": "middle" }, shortNum(v)));
    });
  });
  series.filter((s) => s.type !== "bar").forEach((s) => {
    const pts = rows.map((r, i) => { const v = val(r, s); return v == null ? null : [xOf(i), yOf(s.axis, v)]; });
    const ok = pts.filter(Boolean);
    if (!ok.length) return;
    if (s.type === "area") {
      const z = yOf(s.axis, 0);
      svg.append(svgEl("polygon", { class: "series-area " + s.cls, points: `${ok[0][0]},${z} ${ok.map((p) => p.join(",")).join(" ")} ${ok[ok.length - 1][0]},${z}` }));
    }
    svg.append(svgEl("polyline", { class: "series-line " + s.cls, points: ok.map((p) => p.map((x) => x.toFixed(1)).join(",")).join(" ") }));
    pts.forEach((p, i) => {
      if (!p) return;
      const c = svgEl("circle", { cx: p[0], cy: p[1], r: 3, class: "series-dot " + s.cls + (ch.onPick ? " pick" : "") });
      c.append(svgEl("title", {}, `${labels[i]} · ${lbl(s.f)}: ${fmtDec(rows[i].cells[s.value])}`));
      if (ch.onPick) c.addEventListener("click", () => ch.onPick(i));
      svg.append(c);
      if (s.labels) svg.append(svgEl("text", { x: p[0], y: p[1] - 8, class: "chart-value", "text-anchor": "middle" }, shortNum(val(rows[i], s))));
    });
  });
  const step = Math.max(1, Math.ceil(n / 12)), rotate = n > 6;
  labels.forEach((lab, i) => {
    if (i % step) return;
    const x = xOf(i), y = H - B + 16, text = lab.length > 14 ? lab.slice(0, 13) + "…" : lab;
    svg.append(svgEl("text", rotate ? { x, y, class: "chart-label", "text-anchor": "end", transform: `rotate(-35 ${x} ${y})` } : { x, y, class: "chart-label", "text-anchor": "middle" }, text));
  });
  const legend = h("div", { class: "series-legend" }, ...series.map((s) => h("span", { class: "legend-item" }, h("span", { class: "legend-swatch " + s.cls }), lbl(s.f) + (s.axis === "right" ? " (" + t("dash.right_axis") + ")" : ""))));
  return h("div", { class: "chart-wrap" }, svg, legend);
}

// ---------------------------------------------------------------------------
// BI-2 (0.30, docs/bi.md): kind: chart - diagramma alohida obyekt. Ma'lumot /api/v1/bi/charts/{name}/data dan,
// çizuvçi spetsifikatsiya turiga qarab. Drill-down: ierarxiyali diagrammada ustun/bo'lak/qator bosilsa keyingi
// daraja (path), sarlavha ostidagi yöl böyiça orqaga. Geometriya uçun parseFloat - FAQAT ko'rinish, matn - aniq qiymat.
// ---------------------------------------------------------------------------

async function biChartWidget(w, range, ctx = {}) {
  const c = w.chart;
  const small = ["kpi", "progress", "gauge"].includes(c.type);
  const sec = h("section", { class: "card dash-widget bi-chart" + (small ? " dash-small" : "") });
  const head = h("h2", null, w.title || lbl(c), " ", w.drill ?
    h("a", { class: "small", href: "#", onclick: (e) => { e.preventDefault(); openDrill(w.drill.kind, w.drill.name, {}, range); } }, t("report.to_report")) : null);
  const path = []; // [{key, label}]
  const draw = async () => {
    const qs = new URLSearchParams();
    if (range) { qs.set("start", range.start); qs.set("end", range.end); qs.set("unit", range.unit); }
    for (const p of path) qs.append("path", p.key);
    for (const f of ctx.params || []) qs.append("filter", f); // BI-3: slayser va cross-filter
    let body;
    try {
      const res = await api("GET", `/api/v1/bi/charts/${enc(c.name)}/data?${qs}`);
      const canDrill = (c.hierarchy || []).length > path.length + 1;
      const dim = res.dimension || (c.dimensions || [])[0];
      const pick = canDrill ? (key, label) => { path.push({ key, label }); draw(); }
        : ctx.onCross && dim ? (key, label) => ctx.onCross(dim, key, label) : null; // BI-3: ierarxiyasiz - cross-filter
      body = await biChartRender(c, res, pick);
    } catch (err) {
      body = errorBox(err);
    }
    const crumbs = path.length ? h("div", { class: "bi-crumbs small" },
      h("a", { href: "#", onclick: (e) => { e.preventDefault(); path.length = 0; draw(); } }, t("bi.top")),
      ...path.flatMap((p, k) => [" › ", k === path.length - 1 ? h("span", null, p.label)
        : h("a", { href: "#", onclick: (e) => { e.preventDefault(); path.length = k + 1; draw(); } }, p.label)])) : null;
    sec.replaceChildren(...[head, crumbs, body].filter(Boolean));
  };
  await draw();
  return sec;
}

// biChartRender — javobni turiga qarab çiziş; pick(key, label) - drill (null - drill yo'q).
async function biChartRender(c, res, pick) {
  if (c.type === "kpi") return kpiTile({ good: c.good }, res, "");
  if (c.type === "progress") return progressChart(res);
  if (c.type === "gauge") return gaugeChart(res);
  if (!res.rows.length) return h("p", { class: "muted empty" }, t("common.no_data"));
  const refs = await preloadRefs(res.columns, res.rows);
  const dim = res.dimension || (c.dimensions || [])[0];
  const lf = res.columns.find((x) => x.name === dim);
  const vf = res.columns.find((x) => x.name === c.measures[0].measure);
  const onPick = pick && lf ? (i) => {
    const r = res.rows[i], raw = fmt(lf, r.cells[dim], refs);
    pick(r.cells[dim], raw instanceof Node ? raw.textContent : String(raw));
  } : null;
  if (c.type === "table") {
    return renderReport(res, refs, { chart: false, bars: c.bars || [], onRow: onPick ? (r) => onPick(res.rows.indexOf(r)) : null });
  }
  if (!lf || !vf) return h("p", { class: "muted empty" }, t("common.no_data"));
  const aria = t("report.chart_aria", { label: lbl(lf), value: lbl(vf) });
  if (c.type === "pie" || c.type === "donut") return pieChart(chartRows(res, lf, vf, refs, res.rows.length), aria, { full: c.type === "pie", onPick });
  if (c.type === "funnel") return funnelChart(chartRows(res, lf, vf, refs, 30), aria, onPick);
  if (c.type === "treemap") return treemapChart(chartRows(res, lf, vf, refs, 60), aria, onPick);
  const series = c.measures.map((m) => ({ value: m.measure, type: m.type || (c.type === "combo" ? "bar" : c.type), axis: m.axis || "left", labels: m.labels }));
  return seriesChart(res, refs, { label: dim, series, stacked: c.stacked, y_label: c.y_label, onPick });
}

// progressChart — fakt / maqsad: gorizontal çiziq (100% dan oşsa - to'la, rang "good").
function progressChart(res) {
  const pct = res.percent == null ? null : parseFloat(res.percent);
  const fill = pct == null ? 0 : Math.max(0, Math.min(100, pct));
  return h("div", { class: "bi-progress" },
    h("div", { class: "dash-total" }, res.value == null ? "—" : fmtDec(res.value)),
    h("div", { class: "bi-progress-track" }, h("span", { class: "bi-progress-fill" + (pct != null && pct >= 100 ? " done" : ""), style: `width: ${fill}%` })),
    h("div", { class: "muted small" }, t("bi.target") + ": " + (res.target == null ? "—" : fmtDec(res.target)) + (res.percent == null ? "" : " · " + fmtDec(res.percent) + "%")));
}

// gaugeChart — yarim doira spidometr: 0 .. maqsad (oşsa - to'la yoy), markazda foiz.
function gaugeChart(res) {
  const pct = res.percent == null ? null : parseFloat(res.percent);
  const W = 220, H = 130, cx = 110, cy = 115, R = 95, sw = 18;
  const pt = (f) => { const a = Math.PI * (1 - f); return `${(cx + R * Math.cos(a)).toFixed(2)} ${(cy - R * Math.sin(a)).toFixed(2)}`; };
  const svg = svgEl("svg", { class: "chart bi-gauge", viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": t("bi.target") });
  svg.append(svgEl("path", { d: `M ${pt(0)} A ${R} ${R} 0 0 1 ${pt(1)}`, class: "bi-gauge-track", "stroke-width": sw }));
  const f = pct == null ? 0 : Math.max(0, Math.min(1, pct / 100));
  if (f > 0) svg.append(svgEl("path", { d: `M ${pt(0)} A ${R} ${R} 0 0 1 ${pt(f)}`, class: "bi-gauge-fill" + (f >= 1 ? " done" : ""), "stroke-width": sw }));
  svg.append(svgEl("text", { x: cx, y: cy - 22, class: "chart-pie-total", "text-anchor": "middle" }, pct == null ? "—" : fmtDec(res.percent) + "%"));
  return h("div", { class: "chart-wrap bi-gauge-wrap" }, svg,
    h("div", { class: "muted small" }, (res.value == null ? "—" : fmtDec(res.value)) + " / " + (res.target == null ? "—" : fmtDec(res.target))));
}

// funnelChart — voronka: markazlaşgan ustunlar, birinçi bosqiçga nisbatan foiz.
function funnelChart(rows, aria, onPick) {
  const max = Math.max(1e-9, ...rows.map((r) => Math.abs(r.v)));
  const first = rows.length ? rows[0].v : 0;
  const rowH = 34, W = 560, mid = W / 2;
  const svg = svgEl("svg", { class: "chart bi-funnel", viewBox: `0 0 ${W} ${rows.length * rowH + 4}`, role: "img", "aria-label": aria });
  rows.forEach((r, i) => {
    const w = Math.max(2, (Math.abs(r.v) / max) * (W - 20)), y = i * rowH + 2;
    const rect = svgEl("rect", { x: mid - w / 2, y, width: w, height: rowH - 4, rx: 3, class: `chart-c${i % 8}` + (onPick ? " pick" : "") });
    rect.append(svgEl("title", {}, `${r.label}: ${r.text}`));
    if (onPick) rect.addEventListener("click", () => onPick(i));
    svg.append(rect);
    const pct = first ? " · " + (r.v / first * 100).toFixed(1).replace(".", t("fmt.decimal")) + "%" : "";
    svg.append(svgEl("text", { x: mid, y: y + rowH / 2 + 2, class: "bi-funnel-text", "text-anchor": "middle" }, `${r.label}: ${r.text}${i ? pct : ""}`));
  });
  return h("div", { class: "chart-wrap" }, svg);
}

// treemapChart — to'rtburçaklar (ikkiga bölib joylaş): maydon qiymatga mutanosib; musbat bo'lmaganlar çizilmaydi.
function treemapChart(rows, aria, onPick) {
  const W = 680, H = 320;
  const items = rows.map((r, i) => ({ r, i })).filter((x) => x.r.v > 0);
  const svg = svgEl("svg", { class: "chart bi-treemap", viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": aria });
  const lay = (list, x, y, w, hh) => {
    if (!list.length) return;
    if (list.length === 1) {
      const { r, i } = list[0];
      const g = svgEl("g", { class: onPick ? "pick" : "" });
      const rect = svgEl("rect", { x: x + 1, y: y + 1, width: Math.max(0, w - 2), height: Math.max(0, hh - 2), class: `chart-c${i % 8}` });
      rect.append(svgEl("title", {}, `${r.label}: ${r.text}`));
      g.append(rect);
      if (w > 60 && hh > 28) {
        g.append(svgEl("text", { x: x + 6, y: y + 16, class: "bi-treemap-text" }, r.label.length > w / 7 ? r.label.slice(0, Math.max(1, Math.floor(w / 7) - 1)) + "…" : r.label));
        g.append(svgEl("text", { x: x + 6, y: y + 30, class: "bi-treemap-text" }, r.text));
      }
      if (onPick) g.addEventListener("click", () => onPick(i));
      svg.append(g);
      return;
    }
    const total = list.reduce((a, x) => a + x.r.v, 0);
    let acc = 0, k = 0;
    while (k < list.length - 1 && acc + list[k].r.v <= total / 2) acc += list[k++].r.v;
    if (k === 0) acc = list[k++].r.v;
    const f = acc / total;
    if (w >= hh) { lay(list.slice(0, k), x, y, w * f, hh); lay(list.slice(k), x + w * f, y, w * (1 - f), hh); }
    else { lay(list.slice(0, k), x, y, w, hh * f); lay(list.slice(k), x, y + hh * f, w, hh * (1 - f)); }
  };
  lay(items.sort((a, b) => b.r.v - a.r.v), 0, 0, W, H);
  return h("div", { class: "chart-wrap" }, svg);
}

async function dashboardWidget(w, i, d, range, ctx = {}) {
  if (w.view === "actions") return actionsWidget(w);
  if (w.view === "setup") return setupWidget(w, d);
  if (w.view === "bichart") return biChartWidget(w, range, ctx);
  const rep = w.report ? state.meta.reports.find((r) => r.name === w.report) : null;
  const dset = w.dataset ? (state.meta.datasets || []).find((x) => x.name === w.dataset) : null;
  const title = w.title || (rep ? lbl(rep) : dset ? (w.value ? lbl(dset.measures.find((m) => m.name === w.value) || { name: w.value }) : lbl(dset)) : w.report);
  const drill = w.drill || (w.report ? { kind: "report", name: w.report } : null);
  const head = h("h2", null, title, " ", drill ?
    h("a", { class: "small", href: "#", onclick: (e) => { e.preventDefault(); openDrill(drill.kind, drill.name, {}, range); } }, t("report.to_report")) : null);
  if (w.view === "kpi" || w.view === "trend") {
    const usp = new URLSearchParams();
    if (range) { usp.set("start", range.start); usp.set("end", range.end); usp.set("unit", range.unit); }
    if (w.dataset) for (const f of ctx.params || []) usp.append("filter", f); // BI-3: slayser (dataset KPI)
    const qs = usp.toString() ? "?" + usp : "";
    const res = await api("GET", `/api/v1/dashboards/${enc(d.name)}/widgets/${i}${qs}`);
    const unitF = rep && (rep.columns || []).find((c) => c.name === w.value);
    const body = w.view === "kpi" ? kpiTile(w, res, rep && !rep.query && unitF ? lbl(unitF) : "")
      : trendChart(res.trend.points, res.trend.type, w.good, false);
    return h("section", { class: "card dash-widget dash-small" + (w.view === "kpi" && res.warn ? " kpi-warn-card" : ""), style: drill ? "cursor: pointer" : null,
      onclick: (e) => { if (drill && e.target.tagName !== "A") openDrill(drill.kind, drill.name, {}, range); } }, head, body);
  }
  if (w.dataset) { // BI-0: dataset diagrammasi/jadvali - yagona so'rov eşigi orqali
    const q = { dimensions: w.dimensions || [], measures: w.measures || [], limit: 500, filters: dsFilters(dset, ctx.params) };
    if (range) q.period = { start: range.start, end: range.end, unit: range.unit };
    const res = await api("POST", `/api/v1/bi/datasets/${enc(w.dataset)}/query`, q);
    const label = (w.dimensions || [])[0];
    if (w.view === "chart" && label) {
      res.chart = w.chart_type === "pie" ? { type: "pie", label, value: w.measures[0] }
        : { label, series: w.measures.map((m) => ({ value: m, type: w.chart_type || "bar", axis: "left" })) };
    }
    const refs = await preloadRefs(res.columns, res.rows);
    return h("section", { class: "card dash-widget" }, head, renderReport(res, refs, w.view === "chart" && res.chart ? { table: false } : { chart: false }));
  }
  const qs = Object.entries(reportPeriodFilters(rep, range)).map(([k, v]) => `${enc(k)}=${enc(v)}`).join("&");
  const res = await api("GET", `/api/v1/reports/${enc(w.report)}${qs ? "?" + qs : ""}`);
  const refs = await preloadRefs(res.columns, res.rows);
  let body;
  if (w.view === "total") {
    const f = res.columns.find((c) => c.name === w.value);
    // So'rov hisobotida (2026-12-01) totals yo'q — KPI birinchi qatordan.
    const first = res.rows && res.rows[0] ? res.rows[0].cells || res.rows[0] : null;
    const v = res.totals && res.totals[w.value] !== undefined ? res.totals[w.value] : (first ? first[w.value] : undefined);
    // So'rov KPI'da ustun nomi texnik ("total") — sarlavha kartochkaning o'zida.
    const unit = f && res.source !== "query" ? " " + lbl(f) : "";
    body = h("div", { class: "dash-total" }, v === undefined || v === null ? "—" : fmtDec(v), unit ? h("span", { class: "muted small" }, unit) : null);
  } else {
    body = renderReport(res, refs, w.view === "chart" ? { table: false } : { chart: false });
  }
  return h("section", { class: "card dash-widget" + (w.view === "total" ? " dash-small" : "") }, head, body);
}

async function dashboardView(name, kicker, dobj) {
  const d = dobj || metaOf("dashboards", name);
  // Ruxsat etilmagan hisobot vidjetlari ko'rsatilmaydi (2026-12-01, rollar).
  const visible = d.widgets.map((w, i) => ({ w, i })).filter(({ w }) => w.view === "actions" || w.view === "setup" ||
    (w.view === "bichart" ? !!w.chart && (d.source === "db" || (state.meta.bi_charts || []).some((x) => x.name === w.chart.name)) : w.dataset ? (state.meta.datasets || []).some((x) => x.name === w.dataset) : state.meta.reports.some((r) => r.name === w.report)));
  // Dashbord davri (0.30): tanlov dashbord nomi böyiça eslab qolinadi (sahifa xotirasida).
  if (!state.dashPeriod) state.dashPeriod = new Map();
  let periodBar = null, range = null;
  if (d.period) {
    const sel = state.dashPeriod.get(name) || { preset: d.period.default };
    range = dashRange(sel);
    const pick = h("select", { "aria-label": t("dash.period") }, ...DASH_PRESETS.map((p) => h("option", { value: p, selected: p === sel.preset }, t("dash.p_" + p))));
    const from = h("input", { type: "date", value: sel.from || range.start.slice(0, 10) });
    const to = h("input", { type: "date", value: sel.to || new Date(Date.parse(range.end) - 86400000).toISOString().slice(0, 10) });
    const custom = h("span", { class: "dash-custom" }, from, " - ", to);
    custom.hidden = sel.preset !== "custom";
    const half = () => (pick.value === "custom" ? [from, to].filter(halfDate) : []);
    const apply = () => { if (half().length) { half().forEach(flagField); return; } state.dashPeriod.set(name, { preset: pick.value, from: from.value, to: to.value }); render(); };
    pick.addEventListener("change", () => { if (pick.value === "custom") { custom.hidden = false; return; } apply(); });
    from.addEventListener("change", apply);
    to.addEventListener("change", apply);
    for (const el of [from, to]) el.addEventListener("blur", () => { if (half().includes(el)) markHalf([el]); }); // sabab yoziş tugagaç aytiladi
    periodBar = h("div", { class: "dash-period print-hide" }, h("span", { class: "muted" }, t("dash.period")), pick, custom, h("span", { class: "muted small" }, rangeLabel(range)));
  }
  // BI-3: slayserlar va cross-filter (tanlov dashbord nomi böyiça sahifa xotirasida).
  const sel = dashSelOf(d.name);
  const slicerBar = (d.filters || []).length || sel.cross ? await dashSlicers(d, sel) : null;
  const onCross = (dim, key, label, src) => {
    sel.cross = sel.cross && sel.cross.dim === dim && sel.cross.key === key ? null : { dim, key, label, src };
    render();
  };
  const layout = d.widgets.some((w) => w.layout);
  const els = await Promise.all(visible.map(({ w, i }) => dashboardWidget(w, i, d, range,
    { params: dashFilterParams(sel, i), onCross: (dim, key, label) => onCross(dim, key, label, i) })
    .catch((err) => h("section", { class: "card" }, errorBox(err)))
    .then((el) => {
      if (el && layout && w.layout) el.style.cssText += `grid-column: ${w.layout.x + 1} / span ${w.layout.w}; grid-row: ${w.layout.y + 1} / span ${w.layout.h};`;
      return el;
    })));
  // Avtomatik yangilash (2026-12-01, `refresh:` soniya): shu sahifa ochiq va oyna ko'rinib turganda.
  if (d.refresh) {
    const here = location.hash;
    const token = (state.dashTick = {}); // faqat oxirgi ochilgan dashbordning taymeri ishlaydi
    const tick = () => {
      if (location.hash !== here || state.dashTick !== token) return;
      if (document.hidden) { setTimeout(tick, d.refresh * 1000); return; }
      render();
    };
    setTimeout(tick, d.refresh * 1000);
  }
  const editBtn = d.source === "db" && d.editable ? h("a", { class: "btn", href: `#/bi/dash-edit/${enc(d.name)}` }, t("bi.edit")) : null;
  return h("div", null, pageHead(lbl(d), kicker || t("dashboard.kicker"), editBtn), periodBar, slicerBar,
    h("div", { class: "dash-grid" + (layout ? " dash-layout" : "") }, els));
}

// ---------------------------------------------------------------------------
// Bosma shakl (2026-09-18, qarang metadata/printform.go): hujjat A4 ko'rinishida
// chiziladi, chop etish/"PDF sifatida saqlash" — brauzerning o'zi (window.print,
// @media print). Server tomonida PDF yo'q. Matn faqat textContent orqali qo'yiladi.
// ---------------------------------------------------------------------------

// decSum — decimal matnlar yig'indisi, aniq: shkalaga keltirilgan butun son (BigInt).
function decSum(values, scale) {
  let sum = 0n;
  for (const v of values) {
    if (v === null || v === undefined || v === "") continue;
    const s = String(v).trim();
    const neg = s.startsWith("-");
    const [ip, fp = ""] = (neg ? s.slice(1) : s).split(".");
    const n = BigInt(ip + (fp + "0".repeat(scale)).slice(0, scale));
    sum += neg ? -n : n;
  }
  const neg = sum < 0n;
  let digits = (neg ? -sum : sum).toString().padStart(scale + 1, "0");
  const out = scale ? digits.slice(0, -scale) + "." + digits.slice(-scale) : digits;
  return (neg ? "-" : "") + out;
}

// sheetView (2026-12-07, B76): maketli bosma şakl. Server varaqni tayyor beradi (print-sheet): sahifalar, qator balandligi,
// matn qatorlari, takrorlangan şapka. Bu yerda faqat çiziladi - PDF (internal/printdoc) bilan bir xil joyda, mm'da.
function sheetView(sheet) {
  const pg = sheet.page, [top, , , left] = pg.margins;
  const xs = [left];
  for (const w of sheet.columns) xs.push(xs[xs.length - 1] + w);
  const box = (x, y, w, h) => `left:${x.toFixed(3)}mm;top:${y.toFixed(3)}mm;width:${w.toFixed(3)}mm;height:${h.toFixed(3)}mm;`;
  const LINE = 0.2; // mm, çiziq katak çetining örtasidan ötadi
  const rows = sheet.rows || [];
  const pages = [];
  let fills, lines, texts, y = 0;
  const flush = () => { if (fills) pages.push([...fills, ...lines, ...texts]); fills = []; lines = []; texts = []; y = top; };
  flush();
  rows.forEach((r, i) => {
    if (r.page_break) flush();
    for (const c of r.cells) {
      const x = xs[c.col], w = xs[Math.min(c.col + (c.span || 1), xs.length - 1)] - x;
      const hgt = rows.slice(i, i + (c.rowspan || 1)).reduce((s, q) => s + q.height, 0);
      if (c.fill) fills.push(h("div", { style: box(x, y, w, hgt) + `background:${c.fill};` }));
      if (c.border) {
        const sides = c.border === "all" ? "TRBL" : c.border;
        lines.push(h("div", { class: "ps-line", style: box(x - LINE / 2, y - LINE / 2, w + LINE, hgt + LINE) +
          `border-width:${["T", "R", "B", "L"].map((k) => (sides.includes(k) ? LINE + "mm" : "0")).join(" ")};` }));
      }
      const img = c.image_key && (sheet.images || {})[c.image_key];
      if (img) texts.push(h("img", { class: "ps-img", alt: "", src: `data:${img.type};base64,${img.data}`, style: box(x, y, w, hgt) + (c.align ? `object-position:${c.align} top;` : "") }));
      else if ((c.lines || []).length) {
        texts.push(h("div", { class: "ps-text", style: box(x, y, w, hgt) + `font-size:${c.size || sheet.font_size}pt;` +
          (c.bold ? "font-weight:bold;" : "") + (c.italic ? "font-style:italic;" : "") + (c.align ? `text-align:${c.align};` : "") }, c.lines.join("\n")));
      }
    }
    y += r.height;
  });
  flush();
  // Hoşiya sahifaning özida: brauzer sarlavha va sana qöşmaydi, varaq 0.5 mm qisqa - yaxlitlaşdan böş sahifa çiqmasin.
  const css = `@page { size: ${pg.width}mm ${pg.height}mm; margin: 0; } @media print { .print-sheet-page { height: ${pg.height - 0.5}mm !important; } }`;
  return h("div", null, h("style", null, css), ...pages.map((els) => h("div", { class: "print-sheet-page", style: `width:${pg.width}mm;height:${pg.height}mm;` }, ...els)));
}

// Muallif HTML shabloni (2026-12-07, 4b): server tayyor HTML beradi (qiymatlar ekranlangan, qat'iy CSP);
// sahifa skriptsiz iframe ichida (sandbox: skript, forma, navigasiya yo'q; allow-same-origin - balandlikni
// o'lçash va chop etish uchun).
async function fetchHTMLText(url) {
  const headers = { "Accept-Language": i18n.lang };
  const token = localStorage.getItem("irmoq_token");
  if (token) headers["Authorization"] = "Bearer " + token;
  const resp = await fetch(url, { headers });
  const text = await resp.text();
  if (!resp.ok) {
    let data = null;
    try { data = JSON.parse(text); } catch { /* matn emas */ }
    throw await apiError(data, resp.status);
  }
  return text;
}

function htmlFrame(htmlText, cls) {
  const frame = h("iframe", { class: "html-frame " + (cls || ""), sandbox: "allow-same-origin allow-modals", referrerpolicy: "no-referrer" });
  frame.srcdoc = htmlText;
  frame.addEventListener("load", () => {
    try { frame.style.height = (frame.contentDocument.documentElement.scrollHeight + 4) + "px"; } catch { /* boshqa manba */ }
  });
  return frame;
}

// formHTMLBlocks - formadagi HTML bloklar (form.html:), faqat saqlangan yozuv uchun.
function formHTMLBlocks(kind, name, id, form) {
  if (!id || !form || !(form.html || []).length) return [];
  return form.html.map((b) => {
    const card = h("div", { class: "card html-block" }, b.title ? h("h3", null, b.title) : null);
    fetchHTMLText(`/api/v1/${kind}/${enc(name)}/${enc(id)}/form-html/${enc(b.name)}?lang=${enc(i18n.lang)}`)
      .then((text) => card.append(htmlFrame(text)))
      .catch((err) => setError(card, err));
    return card;
  });
}

// Bosma şakl nomi joriy tilda: tugmada ham `translations:` dagi title (2026-12-31).
const printTitle = (pf) => ((pf.translations || {})[i18n.lang] || {}).title || pf.title;

// printMenu - yozuv formasidagi "Çop etiş" menyusi: hujjat va maʼlumotnomada bir xil.
function printMenu(group, meta, id, blanks) {
  const forms = meta.print_forms || [], name = enc(meta.name);
  const view = group === "catalogs" ? "print-catalog" : "print";
  return dropMenu(t("doc.print_menu"), [
    ...forms.filter((pf) => !pf.excel).map((pf) => cmdTag("print:" + pf.name, h("a", { class: "btn", href: `#/${view}/${name}/${enc(id)}/${enc(pf.name)}` }, t("doc.print", { title: printTitle(pf) })))),
    // Excel blank (B30): to'ldirilgan .xlsx server tomonda tayyorlanadi.
    ...forms.filter((pf) => pf.excel).map((pf) => cmdTag("print:" + pf.name, h("button", { type: "button", class: "btn", onclick: () =>
      downloadAuthed(`/api/v1/${group}/${name}/${enc(id)}/print/${enc(pf.name)}.xlsx?lang=${enc(i18n.lang)}`)
        .then(() => { if (blanks) toast(t("doc.print_incomplete", { fields: blanksText(blanks) }), "info"); }, (err) => toast(err, "err")) },
      t("doc.print_excel", { title: printTitle(pf) })))),
  ]);
}

// printMeta - simplePrintPage kutgan tuzilma. Maʼlumotnomada jadval qismlari yöq.
function printMeta(group, name) {
  const o = metaOf(group, name);
  return group === "catalogs" ? { name: o.name, header: o.fields, sections: [], print_forms: o.print_forms, hierarchical: o.hierarchical } : o;
}

async function printView(group, docName, id, formName) {
  const doc = printMeta(group, docName);
  const base = `/api/v1/${group}/${enc(docName)}/${enc(id)}`;
  const back = () => h("a", { class: "btn", href: `#/${group === "catalogs" ? "catalog" : "document"}/${enc(docName)}/${enc(id)}` }, t("print.back"));
  const pf = (doc.print_forms || []).find((p) => p.name === formName);
  if (!pf) throw new Error(t("print.not_found", { name: formName }));
  // Yarimta qoralama: ogohlantiriş faqat ekranda, qog'ozga çiqmaydi.
  let loaded = !(pf.html || pf.layout) || doc.incomplete_drafts ? await api("GET", base) : null;
  if (loaded && group === "catalogs") loaded = { header: loaded };
  const warn = loaded && loaded.blanks ? h("div", { class: "alert warn print-hide" }, t("doc.print_incomplete", { fields: blanksText(loaded.blanks) })) : null;
  if (pf.html) {
    const text = await fetchHTMLText(`${base}/print.html?form=${enc(formName)}&lang=${enc(i18n.lang)}`);
    const frame = htmlFrame(text, "print-html");
    return h("div", null,
      h("div", { class: "print-toolbar actions-bar" },
        h("button", { type: "button", class: "btn primary", onclick: () => frame.contentWindow.print() }, t("report.print")),
        back()),
      warn, frame);
  }
  if (pf.layout) {
    const q = `form=${enc(formName)}&lang=${enc(i18n.lang)}`;
    const sheet = await api("GET", `${base}/print-sheet?${q}`);
    const slot = h("div");
    const pdf = h("button", { type: "button", class: "btn" }, t("print.pdf"));
    pdf.addEventListener("click", () => act(slot, [pdf], () => downloadAuthed(`${base}/print.pdf?${q}`)));
    return h("div", null,
      h("div", { class: "print-toolbar actions-bar" },
        h("button", { type: "button", class: "btn primary", onclick: () => document.fonts.ready.then(() => window.print()) }, t("report.print")), pdf,
        back()),
      slot, warn, sheetView(sheet));
  }
  // Kengaytirilgan o'rinbosarlar (2026-12-07): {customer.tin}, {const.x}, {words:total} - qiymatini server beradi.
  const tplTexts = [pf.heading, pf.footer, ...Object.values(pf.translations || {}).flatMap((x) => [x.heading, x.footer])].filter(Boolean).join(" ");
  const values = /\{[^{}]*[.:][^{}]*\}/.test(tplTexts)
    ? (await api("GET", `${base}/print-values?form=${enc(formName)}&lang=${enc(i18n.lang)}`)).values || {}
    : {};
  return h("div", null,
    h("div", { class: "print-toolbar actions-bar" },
      h("button", { type: "button", class: "btn primary", onclick: () => window.print() }, t("report.print")),
      back()),
    warn, await simplePrintPage(doc, pf, loaded, values));
}

// simplePrintPage - maketsiz bosma şakl: sarlavha, maydonlar, jadval qismlari, quyi matn. extra - serverdan kelgan
// kengaytirilgan örinbosarlar. Konfiguratordagi «Köriş» ham şu yerdan çizadi: u havola nomlarini (refs) özi beradi.
async function simplePrintPage(doc, pf, data, extra, given) {
  const headerFields = pf.fields.length ? doc.header.filter((f) => pf.fields.includes(f.name)) : doc.header.filter((f) => !(doc.hierarchical && f.name === "is_group")); // guruh belgisi söralmasa kerak emas
  const order = pf.fields.length ? pf.fields : headerFields.map((f) => f.name);
  const ordered = order.map((n) => headerFields.find((f) => f.name === n)).filter(Boolean);
  const sections = pf.sections.length ? doc.sections.filter((s) => pf.sections.includes(s.name)) : doc.sections;
  const refs = given || await preloadRefs([...doc.header, ...sections.flatMap((s) => s.fields)]);
  const plain = (x) => (x instanceof Node ? x.textContent : String(x ?? ""));
  const fill = (text) => text.replace(/\{([^{}]*)\}/g, (_, n) => {
    if (n in extra) return extra[n];
    const f = doc.header.find((x) => x.name === n); // maʼlumotnomaning öz maydoni `number` yoki `date` bölişi mumkin
    if (f) return plain(fmt(f, data.header[n], refs));
    if (n === "number") return String(data.header.number ?? "");
    return n === "date" ? wall(data.header.date).split(" ")[0] : ""; // hujjat sanasi (2026-12-06), faqat kun
  });
  // Tillar bo'yicha matn (2026-12-01): joriy til tarjimasi, bo'lmasa asosiy matn (u sxema muallifi tanlagan til).
  const tr = (pf.translations && pf.translations[i18n.lang]) || {};
  const heading = fill(tr.heading || pf.heading || tr.title || pf.title);
  const footer = tr.footer || pf.footer;
  const secEls = sections.map((sec) => {
    const rows = (data.sections && data.sections[sec.name]) || [];
    return h("div", { class: "print-section" },
      h("h3", null, secLbl(sec)),
      h("table", { class: "grid print-table" },
        h("thead", null, h("tr", null, h("th", { class: "num" }, "№"), sec.fields.map((f) => h("th", { class: isNum(f) ? "num" : null }, lbl(f))))),
        h("tbody", null, rows.map((r, i) => h("tr", null, h("td", { class: "num" }, String(i + 1)),
          sec.fields.map((f) => h("td", { class: isNum(f) ? "num" : null }, fmt(f, r[f.name], refs)))))),
        // "Jami" qatori (2026-12-01, `totals: true`): decimal ustunlar aniq yig'iladi (BigInt, float yo'q).
        (pf.totals || []).length && rows.length ? h("tfoot", null, h("tr", null, h("td", null, ""),
          sec.fields.map((f, k) => h("td", { class: isNum(f) ? "num" : null },
            k === 0 ? t("common.total") : pf.totals.includes(f.name) && rows.some((r) => r[f.name] != null && r[f.name] !== "") ? fmtDec(decSum(rows.map((r) => r[f.name]), f.type === "decimal" ? f.scale || 0 : 0)) : ""))))
          : null));
  });
  return h("div", { class: "print-page" },
      h("h1", { class: "print-heading" }, heading),
      ordered.length ? h("table", { class: "print-fields" }, h("tbody", null, ordered.map((f) =>
        h("tr", null, h("th", null, lbl(f)), h("td", null, fmt(f, data.header[f.name], refs)))))) : null,
      secEls,
      footer ? h("p", { class: "print-footer" }, fill(footer)) : null);
}

// ---------------------------------------------------------------------------
// Menyu va marshrutlash (#/<tur>/<nom>[/<id>|/new])
// ---------------------------------------------------------------------------

const GROUPS = [
  ["catalogs", "catalog", "nav.catalogs"],
  ["tasks", "task", "nav.tasks"],
  ["processors", "processor", "nav.processors"],
  ["documents", "document", "nav.documents"],
  ["registers", "register", "nav.registers"],
  ["calc_registers", "calcreg", "nav.calc_registers"],
  ["info_registers", "info", "nav.info_registers"],
  ["charts", "chart", "nav.charts"],
  ["ledgers", "ledger", "nav.ledgers"],
  ["chart_mappings", "mapping", "nav.mappings"],
  ["reports", "report", "nav.reports"],
  ["dashboards", "dashboard", "nav.dashboards"],
  ["journals", "journal", "nav.journals"],
];

// ---------------------------------------------------------------------------
// Kirish, foydalanuvchilar va rollar (2026-10-01, RBAC)
// ---------------------------------------------------------------------------

// loginDialog — 401 (auth_required) olinganda kirish oynasi. Bir vaqtda bitta oyna; muvaffaqiyatli
// kirishda token saqlanadi va true qaytadi (chaqiruvchi so'rovni qaytadan yuboradi).
let loginPromise = null;
function loginDialog() {
  if (loginPromise) return loginPromise;
  loginPromise = new Promise((resolve) => {
    const err = h("div", { class: "alert err", hidden: true });
    const user = h("input", { type: "text", autocomplete: "username", required: true });
    const pass = h("input", { type: "password", autocomplete: "current-password", required: true });
    const code = h("input", { type: "text", inputmode: "numeric", autocomplete: "one-time-code", maxlength: "6", pattern: "[0-9]{6}" });
    const codeLabel = h("label", { class: "small muted", hidden: true }, t("auth.totp_code"));
    code.hidden = true;
    const submit = h("button", { class: "btn primary", type: "submit" }, t("auth.submit"));
    const appTitle = h("h1", { class: "login-app" }, "IRMOQ");
    fetch("/api/v1/app/info").then((r) => r.json()).then((a) => {
      appTitle.textContent = a.app_name || (a.title && lbl({ synonyms: a.title })) || "IRMOQ";
    }).catch(() => { /* nom noma'lum - platforma nomi qoladi */ });
    const lang = h("select", { "aria-label": t("app.language") }, i18n.languages.map((l) => h("option", { value: l.tag }, l.name)));
    lang.value = i18n.lang;
    lang.addEventListener("change", () => {
      try { localStorage.setItem("irmoq_lang", lang.value); } catch (err) { /* private rejim */ }
      location.reload();
    });
    const form = h("form", { class: "card login-card" },
      appTitle, h("h2", null, t("auth.title")), err,
      h("label", { class: "small muted" }, t("auth.username")), user,
      h("label", { class: "small muted" }, t("auth.password")), pass,
      codeLabel, code,
      h("div", { class: "form-actions" }, submit),
      i18n.languages.length > 1 ? h("label", { class: "small muted" }, t("app.language"), " ", lang) : null);
    // SSO (OIDC) sozlangan bo'lsa — "SSO bilan kirish" havolasi.
    fetch("/api/v1/auth/oidc/status").then((r) => r.json()).then((st) => {
      if (st && st.enabled) form.append(h("div", { class: "form-actions" }, h("a", { class: "btn", href: "/api/v1/auth/oidc/login" }, t("auth.sso", { name: st.name || "SSO" }))));
    }).catch(() => { /* SSO holati noma'lum — faqat parol bilan */ });
    const overlay = h("div", { class: "overlay" }, form);
    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      submit.disabled = true;
      err.hidden = true;
      try {
        const resp = await fetch("/api/v1/auth/login", {
          method: "POST", headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ username: user.value.trim(), password: pass.value, code: code.value.trim() }),
        });
        let data = null;
        try { data = await resp.json(); } catch (x) { /* bo'sh javob */ }
        if (!resp.ok) {
          if (data && data.code === "totp_required") { // parol to'g'ri — ikkinchi bosqich: kod
            codeLabel.hidden = false;
            code.hidden = false;
            code.required = true;
            code.focus();
          }
          throw await apiError(data, resp.status);
        }
        localStorage.setItem("irmoq_token", data.token);
        overlay.remove();
        loginPromise = null;
        liveStart();
        resolve(true);
      } catch (x) {
        err.textContent = x.message;
        err.hidden = false;
      } finally {
        submit.disabled = false;
      }
    });
    document.body.append(overlay);
    user.focus();
  });
  return loginPromise;
}

// setupUserChip — sarlavhada foydalanuvchi nomi va "Chiqish" (faqat kirish yoqilgan bo'lsa).
function setupUserChip() {
  const me = state.meta && state.meta.me;
  if (!me || !me.auth_enabled) return;
  const out = h("button", { class: "btn", type: "button", title: me.name }, t("auth.logout"));
  out.addEventListener("click", async () => {
    try { await api("POST", "/api/v1/auth/logout"); } catch (e) { /* baribir chiqamiz */ }
    localStorage.removeItem("irmoq_token");
    location.hash = "#/"; // boshqa foydalanuvchi ruxsatsiz sahifada qolib ketmasin
    location.reload();
  });
  const anchor = document.getElementById("sys-wrap"); // "Система" yonida (2026-12-01)
  document.querySelector(".topbar").insertBefore(h("span", { class: "muted small user-chip" }, me.name), anchor);
  document.querySelector(".topbar").insertBefore(out, anchor);
}

async function usersView() {
  const me = (state.meta && state.meta.me) || {};
  const [users, roles] = await Promise.all([api("GET", "/api/v1/users"), api("GET", "/api/v1/roles")]);
  const slot = h("div");
  const editor = h("section", { class: "card" });
  const roleLabel = (n) => { const d = roles.find((x) => x.name === n); return d ? lbl(d) : n; };

  // editing — null: yangi foydalanuvchi; aks holda tahrirlanayotgan foydalanuvchi obyekti.
  const openEditor = (editing) => {
    setError(slot, null);
    const name = h("input", { type: "text", value: editing ? editing.name : "", disabled: !!editing, autocomplete: "off" });
    const pass = h("input", { type: "password", autocomplete: "new-password" });
    const checks = roles.map((r) => {
      const cb = h("input", { type: "checkbox", checked: editing ? (editing.roles || []).includes(r.name) : false });
      return { r, cb, el: h("label", { class: "inline" }, cb, " " + lbl(r)) };
    });
    const disabled = h("input", { type: "checkbox", checked: editing ? !!editing.disabled : false });
    // RLS atributlari (`user_attr` qoidalari): har qatorda nom=qiymat.
    const attrs = h("textarea", { rows: 3, placeholder: "warehouse=...", value: editing ? Object.entries(editing.attrs || {}).map(([k, v]) => `${k}=${v}`).join("\n") : "" });
    const parseAttrs = () => Object.fromEntries(attrs.value.split("\n").map((l) => l.trim()).filter(Boolean).map((l) => { const i = l.indexOf("="); return i < 0 ? [l, ""] : [l.slice(0, i).trim(), l.slice(i + 1).trim()]; }).filter(([k, v]) => k && v));
    const save = h("button", { class: "btn primary", type: "button" }, t("common.save"));
    const cancel = h("button", { class: "btn", type: "button" }, t("common.cancel"));
    const del = editing ? h("button", { class: "btn danger", type: "button" }, t("users.delete")) : null;
    const resetTotp = editing && editing.totp ? h("button", { class: "btn", type: "button" }, t("users.reset_totp")) : null;
    if (resetTotp) {
      resetTotp.addEventListener("click", () => act(slot, [resetTotp], async () => {
        if (!confirm(t("users.confirm_reset_totp", { name: editing.name }))) return;
        await api("PUT", `/api/v1/users/${enc(editing.name)}`, { reset_totp: true });
        toast(t("users.saved"));
        render();
      }));
    }
    const chosen = () => checks.filter((c) => c.cb.checked).map((c) => c.r.name);

    save.addEventListener("click", () => act(slot, [save], async () => {
      if (editing) {
        const body = { roles: chosen(), disabled: disabled.checked, attrs: parseAttrs() };
        if (pass.value) body.password = pass.value;
        await api("PUT", `/api/v1/users/${enc(editing.name)}`, body);
      } else {
        await api("POST", "/api/v1/users", { name: name.value.trim(), password: pass.value, roles: chosen(), attrs: parseAttrs() });
        if (!me.auth_enabled) { // birinchi foydalanuvchi kirishni yoqdi — endi kirish kerak
          localStorage.removeItem("irmoq_token");
          location.reload();
          return;
        }
      }
      toast(t("users.saved"));
      render();
    }));
    cancel.addEventListener("click", () => editor.replaceChildren());
    if (del) {
      del.addEventListener("click", () => act(slot, [del], async () => {
        if (!confirm(t("users.confirm_delete", { name: editing.name }))) return;
        await api("DELETE", `/api/v1/users/${enc(editing.name)}`);
        render();
      }));
    }
    editor.replaceChildren(
      h("div", { class: "form-grid" },
        h("label", null, t("auth.username")), name,
        h("label", null, editing ? t("users.new_password") : t("auth.password")), pass,
        me.auth_enabled ? h("label", null, t("users.roles")) : null,
        me.auth_enabled ? h("div", null, ...checks.map((c) => c.el)) : null,
        me.auth_enabled ? h("label", null, t("users.attrs")) : null,
        me.auth_enabled ? attrs : null,
        editing ? h("label", null, t("users.disabled")) : null,
        editing ? disabled : null),
      h("div", { class: "form-actions" }, save, cancel, resetTotp, del ? h("span", { class: "spacer" }) : null, del));
    name.focus();
  };

  const rows = users.map((u) => {
    const edit = h("button", { class: "btn", type: "button" }, t("users.edit"));
    edit.addEventListener("click", () => openEditor(u));
    return h("tr", null,
      h("td", null, u.name),
      h("td", null, (u.roles || []).length ? u.roles.map(roleLabel).join(", ") : h("span", { class: "muted" }, t("users.no_roles"))),
      h("td", null, u.disabled ? t("users.disabled") : t("users.active")),
      h("td", null, edit));
  });
  const add = h("button", { class: "btn primary", type: "button" }, t("users.add"));
  add.addEventListener("click", () => openEditor(null));

  return h("div", null,
    pageHead(t("users.title"), "IRMOQ", add),
    me.auth_enabled ? null : h("div", { class: "alert info" }, t("users.first_hint")),
    slot,
    users.length ? h("div", { class: "table-wrap" }, h("table", { class: "grid" },
      h("thead", null, h("tr", null, h("th", null, t("auth.username")), h("th", null, t("users.roles")), h("th", null, t("users.status")), h("th"))),
      h("tbody", null, ...rows))) : null,
    editor,
    me.auth_enabled ? await tokensSection(users) : null);
}

// tokensSection — integratsiya API tokenlari (2026-12-01, B6): token foydalanuvchiga bog'lanadi
// (uning rollari bilan ishlaydi); matni faqat yaratilganda bir marta ko'rsatiladi.
async function tokensSection(users) {
  const list = await api("GET", "/api/v1/tokens");
  const slot = h("div");
  const name = h("input", { type: "text", placeholder: t("tokens.name") });
  const user = h("select", null, users.filter((u) => !u.disabled).map((u) => h("option", { value: u.name }, u.name)));
  const shown = h("div");
  const create = h("button", { type: "button", class: "btn primary" }, t("tokens.create"));
  create.addEventListener("click", () => act(slot, [create], async () => {
    const res = await api("POST", "/api/v1/tokens", { name: name.value, user: user.value });
    const box = h("input", { type: "text", readonly: true, value: res.token, class: "token-box" });
    shown.replaceChildren(h("div", { class: "alert info" }, t("tokens.copy_now"), box));
    box.select();
    list.push(res);
    tbody.replaceChildren(...list.map(rowOf));
  }));
  const rowOf = (tk) => {
    const del = h("button", { type: "button", class: "btn danger" }, t("common.delete"));
    del.addEventListener("click", () => act(slot, [del], async () => {
      if (!confirm(t("tokens.confirm_delete", { name: tk.name }))) return;
      await api("DELETE", `/api/v1/tokens/${enc(tk.id)}`);
      list.splice(list.indexOf(tk), 1);
      tbody.replaceChildren(...list.map(rowOf));
    }));
    return h("tr", null, h("td", null, tk.name), h("td", null, tk.user), h("td", null, localTime(tk.created)), h("td", null, del));
  };
  const tbody = h("tbody", null, list.map(rowOf));
  return h("section", { class: "card" },
    h("h2", null, t("tokens.title")),
    h("p", { class: "muted" }, t("tokens.hint")),
    slot,
    h("div", { class: "inline" }, name, user, create),
    shown,
    list.length || true ? h("div", { class: "table-wrap" }, h("table", { class: "grid" },
      h("thead", null, h("tr", null, h("th", null, t("tokens.name")), h("th", null, t("auth.username")), h("th", null, t("doc.col_created")), h("th"))),
      tbody)) : null,
    h("p", { class: "muted small" }, t("tokens.openapi"), " ", h("a", { href: "/api/v1/openapi.json", target: "_blank" }, "/api/v1/openapi.json")));
}

function accountView() {
  const slot = h("div");
  const old = h("input", { type: "password", autocomplete: "current-password" });
  const neu = h("input", { type: "password", autocomplete: "new-password" });
  const save = h("button", { class: "btn primary", type: "button" }, t("common.save"));
  save.addEventListener("click", () => act(slot, [save], async () => {
    await api("POST", "/api/v1/auth/password", { old_password: old.value, new_password: neu.value });
    old.value = "";
    neu.value = "";
    toast(t("account.saved"));
  }));

  // Ikki bosqichli kirish (TOTP): yoqish — kalit ko'rsatiladi, ilovadagi kod bilan tasdiqlanadi; o'chirish — parol va kod.
  const totpBox = h("section", { class: "card" });
  const me = state.meta.me || {};
  const renderTotp = () => {
    totpBox.replaceChildren(h("h3", null, t("account.totp_title")));
    const code = h("input", { type: "text", inputmode: "numeric", maxlength: "6", autocomplete: "one-time-code" });
    if (me.totp) {
      const pw = h("input", { type: "password", autocomplete: "current-password" });
      const off = h("button", { class: "btn danger", type: "button" }, t("account.totp_disable"));
      off.addEventListener("click", () => act(slot, [off], async () => {
        await api("POST", "/api/v1/auth/totp/disable", { password: pw.value, code: code.value.trim() });
        me.totp = false;
        toast(t("account.saved"));
        renderTotp();
      }));
      totpBox.append(h("p", { class: "muted" }, t("account.totp_on")),
        h("div", { class: "form-grid" }, h("label", null, t("auth.password")), pw, h("label", null, t("auth.totp_code")), code),
        h("div", { class: "form-actions" }, off));
      return;
    }
    const start = h("button", { class: "btn", type: "button" }, t("account.totp_enable"));
    start.addEventListener("click", () => act(slot, [start], async () => {
      const setup = await api("POST", "/api/v1/auth/totp/setup");
      const ok = h("button", { class: "btn primary", type: "button" }, t("account.totp_confirm"));
      ok.addEventListener("click", () => act(slot, [ok], async () => {
        await api("POST", "/api/v1/auth/totp/enable", { code: code.value.trim() });
        me.totp = true;
        toast(t("account.saved"));
        renderTotp();
      }));
      totpBox.replaceChildren(h("h3", null, t("account.totp_title")),
        h("p", null, t("account.totp_scan")),
        h("p", null, h("code", null, setup.secret)),
        h("p", { class: "small muted" }, setup.otpauth_url),
        h("div", { class: "form-grid" }, h("label", null, t("auth.totp_code")), code),
        h("div", { class: "form-actions" }, ok));
    }));
    totpBox.append(h("p", { class: "muted" }, t("account.totp_off")), h("div", { class: "form-actions" }, start));
  };
  if (me.auth_enabled) renderTotp();
  return h("div", null,
    pageHead(t("nav.account"), (state.meta.me && state.meta.me.name) || "IRMOQ"),
    slot,
    h("section", { class: "card" },
      h("div", { class: "form-grid" },
        h("label", null, t("account.old_password")), old,
        h("label", null, t("account.new_password")), neu),
      h("div", { class: "form-actions" }, save)),
    me.auth_enabled ? totpBox : null,
    (state.meta.telegram_bots || []).some((b) => b.link === "users") ? myTelegramCard() : null);
}

// "Мой Telegram" (2026-12-08): link: users botlariga o'z chatini bog'lash - bir martalik havola.
function myTelegramCard() {
  const box = h("section", { class: "card" }, h("h2", null, t("tg.my_title")), h("p", { class: "muted" }, t("common.loading")));
  api("GET", "/api/v1/telegram/me").then((st) => {
    box.replaceChildren(h("h2", null, t("tg.my_title")), h("p", { class: "muted" }, t("tg.my_hint")));
    for (const b of st.bots || []) {
      const slot = h("div");
      const out = h("div");
      const btn = h("button", { type: "button", class: "btn" }, t("tg.my_link"));
      btn.disabled = !b.ready;
      btn.addEventListener("click", () => act(slot, [btn], async () => {
        const r = await api("POST", "/api/v1/telegram/me/link-code", { bot: b.name });
        out.replaceChildren(r.url ? h("p", null, h("a", { href: r.url, target: "_blank", rel: "noopener" }, r.url)) : null,
          h("p", { class: "muted small" }, t("tg.code_hint", { code: r.code })));
      }));
      const linked = (b.links || []).map((l) => h("li", null, (l.name || "") + (l.username ? " @" + l.username : "") + " - " + localTime(l.linked_at)));
      box.append(h("div", { class: "tg-bot" }, h("b", null, lbl(b)), b.username ? h("span", { class: "muted" }, " @" + b.username) : null,
        b.ready ? null : h("p", { class: "muted small" }, t("tg.not_ready")),
        linked.length ? h("ul", null, ...linked) : h("p", { class: "muted small" }, t("tg.no_links")),
        slot, h("div", { class: "form-actions" }, btn), out));
    }
  }).catch((e) => setError(box, e));
  return box;
}

// "Telegram" (2026-12-08, admin): botlar tokeni, holati, bog'lanishlar.
async function telegramView() {
  const st = await api("GET", "/api/v1/telegram/bots");
  const links = await api("GET", "/api/v1/telegram/links");
  const cards = (st.bots || []).map((b) => {
    const token = h("input", { type: "password", autocomplete: "new-password", placeholder: b.configured ? t("tg.token_saved") : "123456:ABC..." });
    const disabled = h("input", { type: "checkbox", checked: !!b.disabled });
    // O124: bot tillari. Yopilgan til asosiy til röyxatidan ham çiqadi.
    const langs = b.languages || [];
    const langBoxes = langs.map((l) => ({ tag: l.tag, name: l.name, box: h("input", { type: "checkbox", name: "tg-lang-" + l.tag, checked: !!l.open }) }));
    const mainLang = h("select", { name: "tg-main-lang" });
    const fillMain = (want) => {
      const open = langBoxes.filter((x) => x.box.checked);
      mainLang.replaceChildren(...open.map((x) => h("option", { value: x.tag }, x.name)));
      if (open.some((x) => x.tag === want)) mainLang.value = want;
    };
    fillMain(b.main_lang);
    langBoxes.forEach((x) => x.box.addEventListener("change", () => fillMain(mainLang.value)));
    const langRows = langs.length < 2 ? [] : [
      [t("tg.langs"), h("div", null, ...langBoxes.map((x) => h("label", { class: "tg-lang" }, x.box, " " + x.name)), h("p", { class: "muted small" }, t("tg.langs_hint")))],
      [t("tg.main_lang"), h("div", null, mainLang, h("p", { class: "muted small" }, t("tg.main_lang_hint")))]];
    const slot = h("div");
    const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
    save.addEventListener("click", () => act(slot, [save], async () => {
      const body = { disabled: disabled.checked };
      if (token.value.trim()) body.token = token.value.trim();
      if (langs.length > 1) {
        body.languages = langBoxes.filter((x) => x.box.checked).map((x) => x.tag);
        if (!body.languages.length) throw new Error(t("tg.langs_one"));
        body.main_lang = mainLang.value;
      }
      await api("PUT", `/api/v1/telegram/bots/${enc(b.name)}`, body);
      toast(t("common.saved"));
      render();
    }));
    const mine = links.filter((l) => l.bot.toLowerCase() === b.name.toLowerCase());
    const rows = mine.map((l) => h("tr", null,
      h("td", null, (l.name || "") + (l.username ? " @" + l.username : "")),
      h("td", null, l.target_title || l.target),
      h("td", null, localTime(l.linked_at)),
      h("td", null, l.blocked ? h("span", { class: "badge err" }, t("tg.blocked")) : null, l.opt_out ? h("span", { class: "badge" }, t("tg.opt_out")) : null),
      h("td", null, h("button", { type: "button", class: "btn small", onclick: () => act(slot, [], async () => {
        if (!confirm(t("tg.unlink_q"))) return;
        await api("DELETE", `/api/v1/telegram/links/${enc(l.bot)}/${enc(l.chat)}`);
        render();
      }) }, t("tg.unlink")))));
    // "Catalog.X" örniga obyekt nomi. Bot işlovçisi bölgan işlov metadata röyxatida yöq, şuning uçun körsatilmaydi.
    const target = state.meta.catalogs.find((x) => x.name === String(b.link).split(".")[1]);
    const kind = b.link === "users" ? t("tg.link_users") : t("tg.link_catalog", { name: lbl(target) || b.link });
    const handler = b.handler === "assistant" ? t("tg.handler_assistant") : "";
    const status = !b.configured ? h("span", { class: "badge" }, t("tg.st_no_token"))
      : b.disabled ? h("span", { class: "badge" }, t("tg.st_disabled"))
      : b.polling ? h("span", { class: "badge ok" }, t("tg.st_polling")) : h("span", { class: "badge warn" }, t("tg.st_stopped"));
    return h("section", { class: "card" },
      h("div", { class: "card-head" }, h("h2", null, lbl(b), b.username ? h("span", { class: "muted" }, " @" + b.username) : null), status),
      h("p", { class: "muted small" }, [kind, handler, b.notify ? t("tg.notify") : ""].filter(Boolean).join(" · ")),
      slot,
      formGrid([[t("tg.token"), h("div", null, token, h("p", { class: "muted small" }, t("tg.token_hint")))], ...langRows, [t("tg.disabled"), disabled]]),
      h("div", { class: "form-actions" }, save),
      h("h3", null, t("tg.links") + " (" + mine.length + ")"),
      mine.length ? h("div", { class: "table-wrap" }, h("table", { class: "grid" },
        h("thead", null, h("tr", null, ...["col_chat", "col_target", "col_linked", "col_state", ""].map((k) => h("th", null, k ? t("tg." + k) : "")))),
        h("tbody", null, ...rows))) : h("p", { class: "muted" }, t("tg.no_links")));
  });
  // 0.34: BotFather orqali bot oçiş va tokenni şu yerga qöyiş - qadamlar (bot sozlanmagan bo'lsa oçiq).
  const uname = ((st.bots || []).find((b) => b.username) || {}).username;
  const steps = t("tg.howto", { bf: "@BotFather", cmd: "/newbot", botsfx: "bot", ex: "my_shop_bot", tok: "123456789:AAE...",
    link: uname ? "t.me/" + uname : "t.me/<username>" }).split(" | ");
  const howto = h("details", { class: "card tg-howto", open: (st.bots || []).some((b) => !b.configured) || undefined },
    h("summary", null, h("b", null, t("tg.howto_title"))), h("ol", null, ...steps.map((x) => h("li", null, x))));
  return h("div", null,
    pageHead(t("nav.telegram"), t("const.kicker")),
    h("div", { class: "alert info" }, t("tg.intro")),
    howto,
    ...cards,
    (st.bots || []).length ? await broadcastsCard(st.bots) : null,
    (st.bots || []).some((b) => b.link === "users") ? myTelegramCard() : null);
}

// "Telefon roboti" (O148, admin): operator va SI ulanişi, çeklovlar, mikrofon bilan sinov. Parol va kalit serverdan
// qaytmaydi, böş qoldirilsa saqlangani qoladi.
const PHONE_WORDS = { sip: "SIP", gem: "Gemini", site: "aistudio.google.com", https: "HTTPS", br: "Edge, Chrome", svc: "<Dastur>.exe service install", ex: "sip.operator.uz", win: "Windows" };
const PHONE_LIMITS = [["call_minutes", 60], ["day_minutes", 1440], ["number_minutes", 1440], ["number_calls", 1000], ["hidden_minutes", 1440], ["keep_days", 3650]];
const PHONE_PRICES = ["audio_in", "audio_out", "text_in", "text_out"];
const phoneTime = (sec) => `${Math.floor(sec / 60)}:${String(sec % 60).padStart(2, "0")}`;
const pt = (key, params) => t("phone." + key, { ...PHONE_WORDS, ...params });

// phoneState - liniya belgisi va u işlamasa sababi.
function phoneState(l) {
  const code = l.enabled ? l.state : "off";
  const kind = code === "ok" ? "on" : code === "connecting" || code === "off" ? code : "fault";
  const badges = [h("span", { class: "badge " + ({ on: "ok", connecting: "warn", fault: "danger" }[kind] || ""), "data-phone-state": code }, pt(kind)),
    l.talking ? h("span", { class: "badge warn" }, pt("talking")) : null].filter(Boolean);
  const notes = [
    kind === "fault" ? h("div", { class: "alert err" }, pt("st_" + code, { status: l.status })) : null,
    l.secrets_lost && code !== l.secrets_why ? h("div", { class: "alert warn" }, pt("st_" + l.secrets_why)) : null,
    l.refused ? h("div", { class: "alert warn" }, pt("refused_call", { to: l.refused })) : null].filter(Boolean);
  const u = l.usage;
  const usage = pt("usage", { n: u.calls, time: phoneTime(u.seconds) }) + (u.cost && u.calls ? ", $" + fmtDec(u.cost) : "");
  return { badges, notes, usage };
}

async function phoneView() {
  const [st, roles, users] = await Promise.all([api("GET", "/api/v1/phone/lines"), api("GET", "/api/v1/roles"),
    (state.meta.me || {}).auth_enabled ? api("GET", "/api/v1/users") : []]);
  const live = new Map(); // liniya -> holatni yangilaş
  const cards = st.lines.map((l) => {
    const text = (v, props) => h("input", { type: "text", value: v || "", autocomplete: "off", ...props });
    const f = {
      enabled: h("input", { type: "checkbox", checked: !!l.enabled, name: "phone-enabled" }),
      host: text(l.host, { placeholder: PHONE_WORDS.ex, name: "phone-host" }),
      user: text(l.user, { placeholder: "712000000", name: "phone-user" }),
      password: h("input", { type: "password", autocomplete: "new-password", name: "phone-password", placeholder: l.password_set ? t("ai.key_saved") : "" }),
      own: text((l.own || []).join(", "), { placeholder: "+998712000000", name: "phone-own" }),
      key: h("input", { type: "password", autocomplete: "new-password", name: "phone-key", placeholder: l.key_set ? t("ai.key_saved") : "AIza..." }),
      model: text(l.model, { placeholder: st.default_model, name: "phone-model" }),
      voice: text(l.voice, { placeholder: st.default_voice, name: "phone-voice" }),
      notify: h("select", { name: "phone-notify" }, h("option", { value: "" }, pt("notify_admin")),
        ...roles.filter((r) => !r.builtin).map((r) => h("option", { value: "role:" + r.name }, lbl(r))),
        ...users.map((u) => h("option", { value: u.name }, u.name))),
    };
    if (l.notify_to && ![...f.notify.options].some((o) => o.value === l.notify_to)) f.notify.append(h("option", { value: l.notify_to }, l.notify_to));
    f.notify.value = l.notify_to || "";
    const limits = Object.fromEntries(PHONE_LIMITS.map(([k, top]) => [k, h("input", { type: "number", min: "1", max: String(top), step: "1", value: l.limits[k], name: "phone-" + k })]));
    const cost = text(l.limits.day_cost, { name: "phone-day_cost", inputmode: "decimal" });
    const prices = Object.fromEntries(PHONE_PRICES.map((k) => [k, text(l.prices[k], { placeholder: l.schema_prices[k] || "", name: "phone-price-" + k, inputmode: "decimal" })]));
    const hint = (...x) => h("p", { class: "muted small" }, ...x);
    const badge = h("div", { class: "inline" });
    const notes = h("div");
    const usage = h("p", { class: "muted small" });
    const show = (x) => { const s = phoneState(x); badge.replaceChildren(...s.badges); notes.replaceChildren(...s.notes); usage.textContent = [x.languages.join(", "), s.usage].filter(Boolean).join(" · "); };
    show(l);
    live.set(l.name, show);
    const slot = h("div");
    const out = h("div");
    const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
    const check = h("button", { type: "button", class: "btn" }, pt("check"));
    const store = async () => {
      const body = { enabled: f.enabled.checked, host: f.host.value, user: f.user.value, own: f.own.value.split(/[,;]/), model: f.model.value, voice: f.voice.value, notify_to: f.notify.value,
        limits: { ...Object.fromEntries(PHONE_LIMITS.map(([k]) => [k, Math.trunc(Number(limits[k].value)) || 0])), day_cost: cost.value.trim().replace(",", ".") },
        prices: Object.fromEntries(PHONE_PRICES.map((k) => [k, prices[k].value.trim().replace(",", ".")])) };
      for (const k of ["password", "key"]) if (f[k].value.trim()) body[k] = f[k].value.trim();
      const path = `/api/v1/phone/lines/${enc(l.name)}`;
      let r;
      try {
        r = await api("PUT", path, body);
      } catch (err) {
        if (err.phone !== "place" || !confirm(pt("place_q"))) throw err;
        r = await api("PUT", path, { ...body, confirm_place: true });
      }
      for (const k of ["password", "key"]) { f[k].value = ""; if (r[k + "_set"]) f[k].placeholder = t("ai.key_saved"); }
      show(r);
    };
    save.addEventListener("click", () => act(slot, [save, check], async () => { await store(); toast(t("common.saved")); }));
    check.addEventListener("click", () => act(slot, [save, check], async () => {
      out.replaceChildren(h("p", { class: "muted" }, t("common.loading")));
      try {
        await store();
        const r = await api("POST", `/api/v1/phone/lines/${enc(l.name)}/test`);
        if (r.ok) { out.replaceChildren(h("div", { class: "alert ok" }, pt("check_ok"))); return; }
        const err = new Error(pt("ai_" + r.kind));
        err.tech = [r.error];
        throw err;
      } catch (err) { out.replaceChildren(); throw err; }
    }));
    return h("section", { class: "card", "data-phone-line": l.name },
      h("div", { class: "card-head" }, h("h2", null, lbl(l)), badge),
      usage, notes, slot,
      formGrid([
        [pt("enabled"), h("div", null, f.enabled)], [pt("host"), f.host], [pt("user"), f.user], [pt("password"), f.password],
        [pt("key"), h("div", null, f.key, hint(pt("secret_hint")))]]),
      h("details", { class: "phone-more", open: !!(l.limits.day_cost || l.notify_to) || undefined }, h("summary", null, pt("more")),
        formGrid([
          [pt("own"), h("div", null, f.own, hint(pt("own_hint")))],
          [pt("notify_to"), f.notify], [pt("model"), f.model], [pt("voice"), f.voice],
          ...PHONE_LIMITS.slice(0, 5).map(([k]) => [pt("l_" + k), limits[k]]),
          [pt("l_day_cost"), h("div", null, cost, hint(pt("limits_hint")))],
          [pt("l_keep_days"), limits.keep_days]]),
        h("h3", null, pt("prices")),
        formGrid(PHONE_PRICES.map((k) => [pt("p_" + k), prices[k]])), hint(pt("prices_hint"))),
      h("div", { class: "form-actions" }, save, check), out,
      phoneTalkBox(l));
  });
  const root = h("div", null,
    pageHead(t("nav.phone"), t("const.kicker"), sysLink("phone-calls", "nav.phone_calls")),
    h("div", { class: "alert info" }, pt("intro")),
    h("details", { class: "card tg-howto", open: st.lines.some((l) => !l.key_set) || undefined },
      h("summary", null, h("b", null, pt("howto_title"))), h("ol", null, ...pt("howto").split(" | ").map((x) => h("li", null, x)))),
    ...cards);
  // Holat özi yangilanadi: operatorga ulaniş bir neça soniya oladi.
  const timer = setInterval(async () => {
    if (!root.isConnected) { clearInterval(timer); return; }
    try { for (const l of (await api("GET", "/api/v1/phone/lines", undefined, {})).lines) live.get(l.name)?.(l); } catch { /* keyingi safar */ }
  }, 4000);
  return root;
}

// phoneTalkBox - robot bilan mikrofon orqali gaplaşiş (WebSocket, api/phone_mic.go): ikkilik kadr - ovoz, matn - holat.
function phoneTalkBox(line) {
  const phone = h("input", { type: "text", placeholder: "+998901234567", name: "phone-talk-number", autocomplete: "off" });
  const btn = h("button", { type: "button", class: "btn", name: "phone-talk" }, pt("talk_start"));
  const say = h("p", { class: "muted", role: "status" });
  let stop = null;
  const start = async () => {
    let mic, audio, ws;
    const end = (text) => {
      if (stop !== end) return;
      stop = null;
      window.removeEventListener("hashchange", leave);
      clearInterval(gone);
      if (mic) mic.getTracks().forEach((x) => x.stop());
      if (audio) audio.close();
      if (ws) ws.close();
      btn.textContent = pt("talk_start");
      say.textContent = text;
    };
    const leave = () => end("");
    // Sahifa manzil özgarmasdan ham qayta çiziladi (til, körinişni saqlaş): tugmasi yöq mikrofon yoqiq qolmasin.
    const gone = setInterval(() => { if (!btn.isConnected) end(""); }, 500);
    stop = end;
    window.addEventListener("hashchange", leave);
    btn.textContent = pt("talk_stop");
    say.textContent = pt("talk_wait");
    if (!navigator.mediaDevices || !window.AudioWorkletNode) { end(pt("mic_insecure")); return; }
    try {
      audio = new AudioContext({ sampleRate: 8000 });
      const got = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true } });
      mic = got;
      if (stop === end) await audio.audioWorklet.addModule("/ui/phone_mic.js");
      if (stop !== end) { got.getTracks().forEach((x) => x.stop()); return; }
      const node = new AudioWorkletNode(audio, "irmoq-phone", { outputChannelCount: [1], channelCount: 1, channelCountMode: "explicit" });
      audio.createMediaStreamSource(mic).connect(node);
      node.connect(audio.destination);
      ws = new WebSocket(`${location.protocol === "https:" ? "wss" : "ws"}://${location.host}/api/v1/phone/lines/${enc(line.name)}/talk?phone=${enc(phone.value)}`);
      ws.binaryType = "arraybuffer";
      node.port.onmessage = (e) => { if (ws.readyState === 1) ws.send(e.data); };
      ws.onmessage = (e) => {
        if (typeof e.data !== "string") node.port.postMessage(e.data, [e.data]);
        else if (e.data === "ok") say.textContent = pt("talk_on");
        else end(pt("talk_end", { why: pt("end_" + e.data.slice(4)) }));
      };
      ws.onclose = () => end(pt("talk_lost"));
    } catch (err) {
      end(pt(err.name === "NotAllowedError" ? "mic_denied" : err.name === "NotFoundError" ? "mic_none" : "mic_failed"));
    }
  };
  btn.addEventListener("click", () => { if (stop) stop(pt("talk_done")); else start(); });
  return h("details", { class: "phone-more" }, h("summary", null, pt("talk")),
    h("p", { class: "muted small" }, pt("talk_hint")),
    h("div", { class: "inline" }, h("label", null, pt("talk_phone"), " ", phone), btn), say);
}

// "Qönğiroqlar jurnali" (O148, system: [phone_calls]): qator bosilsa suhbat matni oçiladi.
async function phoneCallsView() {
  const lines = state.meta.phone_lines || [];
  const lineName = (n) => { const l = lines.find((x) => x.name.toLowerCase() === n.toLowerCase()); return l ? lbl(l) : n; };
  const line = h("select", { name: "calls-line" }, h("option", { value: "" }, pt("all_lines")), ...lines.map((l) => h("option", { value: l.name }, lbl(l))));
  const phone = h("input", { type: "text", placeholder: pt("find"), name: "calls-phone" });
  const from = h("input", { type: "date" }), to = h("input", { type: "date" });
  const slot = h("div"), box = h("div"), more = h("button", { type: "button", class: "btn" }, pt("more_calls"));
  const cols = ["time", "phone", lines.length > 1 ? "line" : "", "seconds", "result", "orders", "cost"].filter(Boolean);
  let body = null, count = 0, turn = 0;
  const row = (c) => {
    const missed = !c.seconds;
    const cells = {
      time: h("td", null, localTime(c.started_at)),
      phone: h("td", null, c.phone ? "+" + c.phone : h("span", { class: "muted" }, pt("hidden")), c.test ? [" ", h("span", { class: "badge" }, pt("test"))] : null),
      line: h("td", null, lineName(c.line)),
      seconds: h("td", { class: "num" }, missed ? "" : phoneTime(c.seconds)),
      result: h("td", null, h("span", { class: missed ? "badge danger" : "" }, pt("end_" + c.end_reason))),
      orders: h("td", { class: "num" }, c.orders ? String(c.orders) : ""),
      cost: h("td", { class: "num" }, c.cost ? "$" + fmtDec(c.cost) : ""),
    };
    const tr = h("tr", { class: "clickable", tabindex: "0", "data-call": c.id }, ...cols.map((k) => cells[k]));
    const toggle = () => act(slot, [], async () => {
      if (tr.nextSibling && tr.nextSibling.classList.contains("phone-detail")) { tr.nextSibling.remove(); return; }
      const d = await api("GET", `/api/v1/phone/calls/${enc(c.id)}`);
      if (tr.isConnected && !(tr.nextSibling && tr.nextSibling.classList.contains("phone-detail"))) tr.after(h("tr", { class: "phone-detail" }, h("td", { colspan: String(cols.length) }, phoneCallDetail(d.detail))));
    });
    tr.addEventListener("click", toggle);
    tr.addEventListener("keydown", (e) => { if (e.key === "Enter" && e.target === tr) { e.preventDefault(); toggle(); } });
    return tr;
  };
  const load = async (next) => {
    const mine = ++turn;
    const day = (el, plus) => { const d = new Date(el.value + "T00:00:00"); d.setDate(d.getDate() + plus); return enc(d.toISOString()); };
    const q = [line.value && "line=" + enc(line.value), phone.value.trim() && "phone=" + enc(phone.value), from.value && "from=" + day(from, 0), to.value && "to=" + day(to, 1), "offset=" + (next ? count : 0)].filter(Boolean).join("&");
    const r = await api("GET", "/api/v1/phone/calls?" + q);
    if (mine !== turn) return; // filtr yana özgargan
    if (!next) {
      count = 0;
      body = h("tbody");
      box.replaceChildren(r.calls.length ? h("div", { class: "table-wrap" }, h("table", { class: "grid" }, h("thead", null, h("tr", null, ...cols.map((k) => h("th", null, pt("col_" + k))))), body)) : h("p", { class: "muted" }, pt("calls_empty")));
    }
    body.append(...r.calls.map(row));
    count += r.calls.length;
    more.hidden = !r.more;
  };
  for (const el of [line, phone, from, to]) el.addEventListener("change", () => act(slot, [], () => load(false)));
  more.addEventListener("click", () => act(slot, [more], () => load(true)));
  await load(false);
  return h("div", null,
    pageHead(t("nav.phone_calls"), t("const.kicker"), (state.meta.me || {}).admin ? sysLink("phone", "nav.phone") : null),
    h("div", { class: "alert info" }, pt("calls_intro")),
    h("section", { class: "card" },
      h("div", { class: "inline phone-filter" }, lines.length > 1 ? line : null, phone, h("span", { class: "period" }, from, " - ", to)),
      slot, box, h("div", { class: "form-actions" }, more)));
}

// phoneCallDetail - bitta qönğiroq: suhbat, yozilgan hujjatlar; asbob javoblari va xatolar «Texnik tafsilot» ostida.
function phoneCallDetail(d) {
  if (!d) return h("p", { class: "muted" }, pt("no_text"));
  const texts = d.texts || [];
  const talk = texts.filter((x) => x.who === "customer" || x.who === "robot");
  const tech = [d.model, d.error, ...texts.filter((x) => x.who === "tool" || x.who === "system").map((x) => phoneTime(x.at) + "  " + x.text),
    ...(d.offers || []).map((o) => `${phoneTime(o.at)}  ${JSON.stringify(o.reply)}${o.answer ? " <- " + o.answer : ""}${o.saved ? " (+)" : ""}`)].filter(Boolean);
  const docName = (n) => { const m = (state.meta.documents || []).find((x) => x.name === n); return m ? lbl(m) : n; };
  return h("div", null,
    (d.orders || []).length ? h("p", null, ...d.orders.map((o) => [h("a", { href: `#/document/${enc(o.document)}/${enc(o.id)}` }, docName(o.document) + " " + shortId(o.id)), " "])) : null,
    talk.length ? h("div", { class: "phone-text" }, ...talk.map((x) => h("p", null, h("span", { class: "muted small" }, phoneTime(x.at)), " ", h("b", null, pt("who_" + x.who) + ":"), " ", x.text))) : h("p", { class: "muted" }, pt("no_text")),
    tech.length ? h("details", { class: "err-tech" }, h("summary", null, pt("tech")), h("div", { class: "small" }, tech.join("\n"))) : null);
}

// datasetsView — "Наборы данных" (0.30 BI-1): manba, nusxa holati, yangilaş, Excel/CSV yuklaş.
async function datasetsView() {
  const list = await api("GET", "/api/v1/bi/datasets");
  const cards = list.map((d) => {
    const slot = h("div");
    const sn = d.snapshot;
    const state = d.source === "query" ? h("span", { class: "badge ok" }, t("ds.live"))
      : !sn || !sn.loaded_at || sn.loaded_at.startsWith("0001") ? h("span", { class: "badge warn" }, t("ds.not_loaded"))
      : sn.stale ? h("span", { class: "badge warn" }, t("ds.stale"))
      : h("span", { class: "badge ok" }, t("ds.loaded", { rows: fmtDec(String(sn.rows)), at: localTime(sn.loaded_at) }));
    const info = [];
    if (sn && sn.unmatched) info.push(h("p", { class: "muted small" }, t("ds.unmatched", { n: String(sn.unmatched) })));
    if (sn && sn.error) info.push(h("div", { class: "alert err small" }, t("ds.last_error", { at: localTime(sn.error_at) }) + " " + sn.error));
    const actions = [];
    if (d.source === "onec" || d.source === "http") {
      const btn = h("button", { type: "button", class: "btn primary" }, t("ds.refresh"));
      btn.addEventListener("click", () => act(slot, [btn], async () => {
        const m = await api("POST", `/api/v1/bi/datasets/${enc(d.name)}/refresh`, {});
        toast(t("ds.refreshed", { rows: String(m.rows) }));
        render();
      }));
      actions.push(btn);
    }
    if (d.source === "excel") {
      const file = h("input", { type: "file", accept: ".xlsx,.csv" });
      const btn = h("button", { type: "button", class: "btn primary" }, t("ds.upload"));
      btn.addEventListener("click", () => act(slot, [btn], async () => {
        const f = file.files[0];
        if (!f) throw new Error(t("ds.choose_file"));
        const data = await new Promise((res, rej) => { const r = new FileReader(); r.onload = () => res(String(r.result).split(",")[1] || ""); r.onerror = rej; r.readAsDataURL(f); });
        const m = await api("POST", `/api/v1/bi/datasets/${enc(d.name)}/refresh`, { file: { name: f.name, data } });
        toast(t("ds.refreshed", { rows: String(m.rows) }));
        render();
      }));
      actions.push(file, btn);
    }
    const src = t("ds.src_" + d.source) + (d.refresh ? " · " + t("ds.schedule", { cron: d.refresh }) : "");
    return h("section", { class: "card" },
      h("div", { class: "card-head" }, h("h2", null, lbl(d)), state),
      h("p", { class: "muted small" }, src),
      slot, ...info,
      h("p", { class: "small" }, t("ds.columns") + ": " + (d.fields || []).map((f) => lbl(f)).join(", ")),
      h("p", { class: "small" }, t("ds.measures") + ": " + (d.measures || []).map((m) => lbl(m)).join(", ")),
      d.source === "script" ? h("p", { class: "muted small" }, t("ds.script_hint")) : null,
      actions.length ? h("div", { class: "form-actions" }, ...actions) : null);
  });
  return h("div", null, pageHead(t("nav.datasets"), t("const.kicker")), h("div", { class: "alert info" }, t("ds.intro")), ...cards);
}

// ---------------------------------------------------------------------------
// BI-3 (0.30, docs/bi.md): slayserlar va cross-filter, katalog, diagramma va dashbord muharrirlari.
// Dasturda yasalgan obyektlar bazada (/api/v1/bi/objects), sxemadagilar - faqat ko'riş va nusxa olish.
// ---------------------------------------------------------------------------

// dashSelOf — dashbord tanlovi (sahifa xotirasida): slicers {ustun: [qiymat]}, cross {dim, key, label, src}.
function dashSelOf(name) {
  if (!state.dashSel) state.dashSel = new Map();
  if (!state.dashSel.has(name)) state.dashSel.set(name, { slicers: {}, cross: null });
  return state.dashSel.get(name);
}

// dashFilterParams — `ölçov=qiymat` röyxati; cross-filter o'z manbasi vidjetiga qo'llanmaydi.
function dashFilterParams(sel, idx) {
  const out = [];
  for (const [f, vals] of Object.entries(sel.slicers)) for (const v of vals) out.push(`${f}=${v}`);
  if (sel.cross && sel.cross.src !== idx) out.push(`${sel.cross.dim}=${sel.cross.key}`);
  return out;
}

// dsFilters — BI-0 dataset vidjeti uçun bi filtrlari (faqat dataset'da bor oddiy ustunlar).
function dsFilters(dset, params) {
  const by = {};
  for (const p of params || []) {
    const k = p.indexOf("="), dim = p.slice(0, k);
    if (dim.includes(":") || !dset || !(dset.fields || []).some((f) => f.name === dim)) continue;
    (by[dim] = by[dim] || []).push(p.slice(k + 1));
  }
  return Object.entries(by).map(([field, values]) => ({ field, op: "in", values }));
}

// dashSlicers — slayserlar paneli (qiymatlar shu ustunli birinçi vidjet dataset'idan) va cross-filter tanlovi.
async function dashSlicers(d, sel) {
  const items = [];
  for (const f of d.filters || []) {
    const w = d.widgets.find((x) => {
      const ds = x.chart ? x.chart.dataset : x.dataset;
      const dm = (state.meta.datasets || []).find((y) => y.name === ds);
      return dm && (dm.fields || []).some((c) => c.name === f.field);
    });
    const ds = w ? (w.chart ? w.chart.dataset : w.dataset) : null;
    if (!ds) continue;
    let res;
    try { res = await api("GET", `/api/v1/bi/datasets/${enc(ds)}/values?field=${enc(f.field)}`); } catch (err) { items.push(errorBox(err)); continue; }
    const col = res.columns[0];
    const refs = await preloadRefs(res.columns, res.rows);
    const cur = new Set(sel.slicers[f.field] || []);
    const label = f.synonyms ? lbl({ name: f.field, synonyms: f.synonyms }) : lbl(col);
    const opts = res.rows.map((r) => {
      const v = r.cells[col.name];
      if (v == null || v === "") return null;
      const txt = fmt(col, v, refs);
      const cb = h("input", { type: "checkbox", checked: cur.has(String(v)) });
      cb.addEventListener("change", () => {
        const set = new Set(sel.slicers[f.field] || []);
        if (cb.checked) set.add(String(v)); else set.delete(String(v));
        if (set.size) sel.slicers[f.field] = [...set]; else delete sel.slicers[f.field];
        render();
      });
      return h("label", { class: "slicer-opt" }, cb, " ", txt instanceof Node ? txt.textContent : String(txt));
    }).filter(Boolean);
    const summary = cur.size ? t("bi.selected_n", { n: String(cur.size) }) : t("bi.top");
    items.push(h("details", { class: "slicer" }, h("summary", null, label + ": ", h("b", null, summary)),
      h("div", { class: "slicer-list" }, ...opts,
        cur.size ? h("a", { href: "#", class: "small", onclick: (e) => { e.preventDefault(); delete sel.slicers[f.field]; render(); } }, t("bi.clear")) : null)));
  }
  if (sel.cross) {
    items.push(h("span", { class: "chip slicer-cross" }, t("bi.cross") + ": " + sel.cross.label + " ",
      h("a", { href: "#", title: t("bi.clear"), onclick: (e) => { e.preventDefault(); sel.cross = null; render(); } }, "✕")));
  }
  return items.length ? h("div", { class: "dash-slicers print-hide" }, ...items) : null;
}

// biDashView — dashbord /api/v1/bi/dashboards orqali (bazadagi ham, sxemadagi ham).
async function biDashView(name) {
  const d = await api("GET", `/api/v1/bi/dashboards/${enc(name)}`);
  return dashboardView(name, t("bi.kicker"), d);
}

// biCatalogView — "Каталог аналитики": dashbordlar va diagrammalar papkalar böyiça.
async function biCatalogView() {
  const cat = await api("GET", "/api/v1/bi/catalog");
  const slot = h("div");
  const src = (x) => h("span", { class: "badge " + (x.source === "db" ? "warn" : "ok") }, t("bi.src_" + x.source));
  const del = (kind, x) => h("button", { type: "button", class: "btn small", onclick: (e) => act(slot, [e.currentTarget], async () => {
    if (!confirm(t("bi.delete_q", { name: lbl(x) }))) return;
    await api("DELETE", `/api/v1/bi/objects/${kind}/${enc(x.name)}`);
    toast(t("bi.deleted"));
    render();
  }) }, t("common.delete"));
  const pub = (kind, x) => h("button", { type: "button", class: "btn small", onclick: (e) => act(slot, [e.currentTarget], async () => {
    if (!confirm(t("bi.publish_q", { name: lbl(x) }))) return;
    await configCall("POST", `/api/v1/bi/objects/${kind}/${enc(x.name)}/publish`, {}, async () => {});
    toast(t("bi.published"));
    render();
  }) }, t("bi.publish"));
  const owner = (x) => x.source === "db" ? h("span", { class: "muted small" }, (x.owner || "—") + " · " + t(x.shared ? "bi.shared" : "bi.private")) : null;
  const byFolder = (list, row) => {
    const groups = new Map();
    for (const x of list) {
      const f = x.folder || "";
      if (!groups.has(f)) groups.set(f, []);
      groups.get(f).push(x);
    }
    return [...groups.keys()].sort().map((f) => h("div", { class: "bi-folder" }, f ? h("h3", null, "📁 " + f) : null,
      h("table", { class: "grid" }, h("tbody", null, ...groups.get(f).sort((a, b) => lbl(a).localeCompare(lbl(b))).map(row)))));
  };
  const dashRow = (x) => h("tr", null,
    h("td", null, h("a", { href: x.source === "db" ? `#/bi/dash/${enc(x.name)}` : `#/dashboard/${enc(x.name)}` }, lbl(x)), x.error ? h("div", { class: "alert err small" }, x.error) : null),
    h("td", null, src(x), " ", owner(x)),
    h("td", { class: "num" }, x.editable ? h("a", { class: "btn small", href: `#/bi/dash-edit/${enc(x.name)}` }, t("bi.edit")) : null, " ",
      x.editable ? del("dashboard", x) : null, " ", x.source === "db" && cat.can_publish ? pub("dashboard", x) : null));
  const chartRow = (x) => h("tr", null,
    h("td", null, x.editable ? h("a", { href: `#/bi/chart/${enc(x.name)}` }, lbl(x)) : lbl(x), x.error ? h("div", { class: "alert err small" }, x.error) : null),
    h("td", { class: "muted small" }, x.type ? t("bi.t_" + x.type) + " · " + x.dataset : ""),
    h("td", null, src(x), " ", owner(x)),
    h("td", { class: "num" },
      cat.can_author && !x.error ? h("button", { type: "button", class: "btn small", onclick: () => { state.biCopy = { spec: chartSpecOf(x) }; go("bi/chart/new"); } }, t("bi.copy")) : null, " ",
      x.editable ? del("chart", x) : null, " ", x.source === "db" && cat.can_publish ? pub("chart", x) : null));
  const actions = cat.can_author ? [h("a", { class: "btn primary", href: "#/bi/chart/new" }, t("bi.new_chart")), h("a", { class: "btn primary", href: "#/bi/dash-edit/new" }, t("bi.new_dash"))] : [];
  return h("div", null, pageHead(t("nav.bi_catalog"), t("bi.kicker"), ...actions), slot,
    h("section", { class: "card" }, h("h2", null, t("bi.dashboards")), cat.dashboards.length ? byFolder(cat.dashboards, dashRow) : h("p", { class: "muted" }, t("common.no_data"))),
    h("section", { class: "card" }, h("h2", null, t("bi.charts")), cat.charts.length ? byFolder(cat.charts, chartRow) : h("p", { class: "muted" }, t("common.no_data"))));
}

// chartSpecOf — chartJSON (server) -> muharrir spetsifikatsiyasi (YAML kalitlari).
function chartSpecOf(c) {
  const s = { dataset: c.dataset, type: c.type, title: c.title || "", folder: c.folder || "", dimensions: [...(c.dimensions || [])],
    measures: (c.measures || []).map((m) => ({ ...m })), hierarchy: [...(c.hierarchy || [])], bars: [...(c.bars || [])],
    stacked: !!c.stacked, y_label: c.y_label || "", compare: [...(c.compare || [])], good: c.good || "up" };
  if (c.synonyms) s.synonyms = { ...c.synonyms };
  if (c.target) s.target = { ...c.target };
  if (c.trend) s.trend = c.trend.periods;
  return s;
}

// cleanChartSpec — bo'ş qiymatlar olib taşlanadi (server sxemadagi YAML kabi tekşiradi).
function cleanChartSpec(s) {
  const o = { dataset: s.dataset, type: s.type };
  for (const k of ["title", "folder", "y_label"]) if (s[k]) o[k] = s[k];
  if (s.synonyms && Object.values(s.synonyms).some(Boolean)) o.synonyms = Object.fromEntries(Object.entries(s.synonyms).filter(([, v]) => v));
  const noDims = ["kpi", "progress", "gauge"].includes(s.type);
  if (!noDims && s.dimensions.length) o.dimensions = s.dimensions.filter(Boolean);
  o.measures = s.measures.filter((m) => m.measure).map((m) => {
    const x = { measure: m.measure };
    if (s.type === "combo" && m.type) x.type = m.type;
    if (m.axis === "right") x.axis = "right";
    if (m.labels) x.labels = true;
    return Object.keys(x).length === 1 ? m.measure : x;
  });
  if ((s.filters || []).length) o.filters = s.filters.filter((f) => f.field).map((f) => f.op === "in"
    ? { field: f.field, op: "in", values: String(f.value || "").split(",").map((v) => v.trim()).filter(Boolean) }
    : { field: f.field, op: f.op, value: f.value || "" });
  if ((s.sort || []).length) o.sort = s.sort.filter((x) => x.key);
  if (s.limit) o.limit = Number(s.limit);
  if (["progress", "gauge"].includes(s.type) && s.target) o.target = s.target.measure ? { measure: s.target.measure } : { value: String(s.target.value || "") };
  if (s.type === "table" && s.bars.length) o.bars = s.bars;
  if (!noDims && s.hierarchy.filter(Boolean).length > 1) o.hierarchy = s.hierarchy.filter(Boolean);
  if (s.stacked && ["bar", "area", "combo"].includes(s.type)) o.stacked = true;
  if (s.type === "kpi") {
    if (s.compare.length) o.compare = s.compare;
    if (Number(s.trend) > 1) o.trend = Number(s.trend);
    if (s.good === "down") o.good = "down";
  }
  return o;
}

const BI_TYPES = ["bar", "line", "area", "combo", "pie", "donut", "table", "kpi", "progress", "gauge", "funnel", "treemap"];

// biChartEditor — diagramma muharriri: chap - spetsifikatsiya, öng - jonli oldindan köriş (POST .../preview).
async function biChartEditor(name) {
  const isNew = !name || name === "new";
  let spec, version = 0, shared = false;
  if (!isNew) {
    const o = await api("GET", `/api/v1/bi/objects/chart/${enc(name)}`);
    spec = o.spec || {};
    version = o.version;
    shared = o.shared;
    spec.measures = (spec.measures || []).map((m) => (typeof m === "string" ? { measure: m } : m));
    spec.filters = (spec.filters || []).map((f) => ({ ...f, value: f.op === "in" ? (f.values || []).join(", ") : f.value }));
    if (spec.target && spec.target.value == null) spec.target.value = "";
  } else {
    spec = (state.biCopy && state.biCopy.spec) || {};
    state.biCopy = null;
  }
  const ds0 = (state.meta.datasets || [])[0];
  spec = { dataset: ds0 ? ds0.name : "", type: "bar", title: "", folder: "", dimensions: [], measures: [], filters: [], sort: [], hierarchy: [], bars: [],
    compare: [], good: "up", stacked: false, y_label: "", limit: "", ...spec };
  if (!spec.measures.length) spec.measures = [{ measure: "" }];
  const nameIn = h("input", { value: isNew ? "" : name, disabled: !isNew, placeholder: "RevenueByClient" });
  const sharedCb = h("input", { type: "checkbox", checked: shared });
  const slot = h("div"), form = h("div", { class: "bi-ed-form" }), preview = h("div", { class: "bi-ed-preview" });
  const dsOf = () => (state.meta.datasets || []).find((d) => d.name === spec.dataset) || { fields: [], measures: [] };
  const dimOpts = () => dsOf().fields.flatMap((f) => (f.type === "timestamp"
    ? ["day", "week", "month", "quarter", "year"].map((b) => ({ v: `${f.name}:${b}`, l: `${lbl(f)} · ${t("bi.b_" + b)}` }))
    : [{ v: f.name, l: lbl(f) }]));
  const sel = (value, opts, onChange, empty) => {
    const s = h("select", null, empty !== undefined ? h("option", { value: "" }, empty) : null,
      ...opts.map((o) => h("option", { value: o.v, selected: o.v === value }, o.l)));
    s.addEventListener("change", () => { onChange(s.value); redraw(); });
    return s;
  };
  const txt = (value, onInput, attrs) => {
    const i = h("input", { value: value ?? "", ...(attrs || {}) });
    i.addEventListener("input", () => { onInput(i.value); schedule(); });
    return i;
  };
  const chk = (value, onChange, label) => {
    const c = h("input", { type: "checkbox", checked: !!value });
    c.addEventListener("change", () => { onChange(c.checked); redraw(); });
    return h("label", { class: "bi-chk" }, c, " ", label);
  };
  const del = (arr, i) => h("button", { type: "button", class: "btn small", title: t("common.delete"), onclick: () => { arr.splice(i, 1); redraw(); } }, "✕");
  const add = (arr, item) => h("button", { type: "button", class: "btn small", onclick: () => { arr.push(item()); redraw(); } }, "+ " + t("common.add"));
  const row = (label, ...ctl) => h("div", { class: "bi-ed-row" }, h("label", null, label), h("div", null, ...ctl));
  const measOpts = () => dsOf().measures.map((m) => ({ v: m.name, l: lbl(m) }));
  let timer = 0;
  const schedule = () => { clearTimeout(timer); timer = setTimeout(runPreview, 600); };
  const runPreview = async () => {
    const body = cleanChartSpec(spec);
    if (!body.dataset || !body.measures.length) { preview.replaceChildren(h("p", { class: "muted" }, t("bi.no_preview"))); return; }
    try {
      const res = await api("POST", "/api/v1/bi/charts/preview", body);
      preview.replaceChildren(h("h3", null, spec.title || t("bi.preview")), await biChartRender(res.chart, res, null));
    } catch (err) {
      preview.replaceChildren(errorBox(err));
    }
  };
  const redraw = () => {
    const noDims = ["kpi", "progress", "gauge"].includes(spec.type);
    const one = ["pie", "donut", "funnel", "treemap"].includes(spec.type);
    const keys = [...spec.dimensions, ...spec.measures.map((m) => m.measure)].filter(Boolean);
    form.replaceChildren(
      row(t("bi.name"), nameIn),
      row(t("bi.title"), txt(spec.title, (v) => { spec.title = v; })),
      row(t("bi.folder"), txt(spec.folder, (v) => { spec.folder = v; })),
      row(t("bi.dataset"), sel(spec.dataset, (state.meta.datasets || []).map((d) => ({ v: d.name, l: lbl(d) })), (v) => {
        spec.dataset = v; spec.dimensions = []; spec.measures = [{ measure: "" }]; spec.filters = []; spec.sort = []; spec.hierarchy = []; spec.bars = [];
      })),
      row(t("bi.type"), sel(spec.type, BI_TYPES.map((x) => ({ v: x, l: t("bi.t_" + x) })), (v) => { spec.type = v; })),
      noDims ? null : row(t("bi.dimensions"), ...spec.dimensions.map((d, i) => h("div", { class: "bi-ed-item" },
        sel(d, dimOpts(), (v) => { spec.dimensions[i] = v; }), del(spec.dimensions, i))),
      one && spec.dimensions.length >= 1 ? null : add(spec.dimensions, () => (dimOpts()[0] || {}).v || "")),
      row(t("bi.measures"), ...spec.measures.map((m, i) => h("div", { class: "bi-ed-item" },
        sel(m.measure, measOpts(), (v) => { m.measure = v; }, "—"),
        spec.type === "combo" ? sel(m.type || "bar", ["bar", "line", "area"].map((x) => ({ v: x, l: t("bi.t_" + x) })), (v) => { m.type = v; }) : null,
        ["bar", "line", "area", "combo"].includes(spec.type) ? sel(m.axis || "left", [{ v: "left", l: t("bi.axis_left") }, { v: "right", l: t("bi.axis_right") }], (v) => { m.axis = v; }) : null,
        ["bar", "line", "area", "combo"].includes(spec.type) ? chk(m.labels, (v) => { m.labels = v; }, t("bi.labels")) : null,
        spec.measures.length > 1 ? del(spec.measures, i) : null)),
      one || noDims ? null : add(spec.measures, () => ({ measure: "" }))),
      row(t("bi.filters"), ...spec.filters.map((f, i) => h("div", { class: "bi-ed-item" },
        sel(f.field, dsOf().fields.map((c) => ({ v: c.name, l: lbl(c) })), (v) => { f.field = v; }, "—"),
        sel(f.op || "eq", ["eq", "ne", "gt", "gte", "lt", "lte", "in"].map((x) => ({ v: x, l: x })), (v) => { f.op = v; }),
        txt(f.value, (v) => { f.value = v; }, { placeholder: f.op === "in" ? "A, B" : "" }), del(spec.filters, i))),
      add(spec.filters, () => ({ field: "", op: "eq", value: "" }))),
      noDims ? null : row(t("bi.sort"), ...spec.sort.map((x, i) => h("div", { class: "bi-ed-item" },
        sel(x.key, keys.map((k) => ({ v: k, l: k })), (v) => { x.key = v; }, "—"), chk(x.desc, (v) => { x.desc = v; }, t("bi.desc")), del(spec.sort, i))),
      add(spec.sort, () => ({ key: keys[0] || "", desc: true }))),
      noDims ? null : row(t("bi.limit"), txt(spec.limit, (v) => { spec.limit = v; }, { type: "number", min: 0, max: 10000 })),
      ["progress", "gauge"].includes(spec.type) ? row(t("bi.target"),
        sel(spec.target && spec.target.measure ? spec.target.measure : "", measOpts(), (v) => { spec.target = { measure: v, value: spec.target ? spec.target.value : "" }; }, t("bi.target_value")),
        spec.target && spec.target.measure ? null : txt(spec.target ? spec.target.value : "", (v) => { spec.target = { measure: "", value: v }; }, { placeholder: "500000", inputmode: "decimal" })) : null,
      spec.type === "table" ? row(t("bi.bars"), ...spec.measures.filter((m) => m.measure).map((m) => chk(spec.bars.includes(m.measure),
        (v) => { spec.bars = v ? [...spec.bars, m.measure] : spec.bars.filter((b) => b !== m.measure); }, lbl(dsOf().measures.find((x) => x.name === m.measure) || { name: m.measure })))) : null,
      noDims ? null : row(t("bi.hierarchy"), h("p", { class: "muted small" }, t("bi.hierarchy_hint")), ...spec.hierarchy.map((d, i) => h("div", { class: "bi-ed-item" },
        sel(d, dimOpts(), (v) => { spec.hierarchy[i] = v; }), del(spec.hierarchy, i))),
      add(spec.hierarchy, () => (spec.hierarchy.length ? "" : spec.dimensions[0] || ""))),
      ["bar", "area", "combo"].includes(spec.type) ? row("", chk(spec.stacked, (v) => { spec.stacked = v; }, t("bi.stacked"))) : null,
      ["bar", "line", "area", "combo"].includes(spec.type) ? row(t("bi.y_label"), txt(spec.y_label, (v) => { spec.y_label = v; })) : null,
      spec.type === "kpi" ? row(t("bi.compare"),
        chk(spec.compare.includes("previous_period"), (v) => { spec.compare = v ? [...spec.compare, "previous_period"] : spec.compare.filter((x) => x !== "previous_period"); }, t("dash.cmp_previous_period")),
        chk(spec.compare.includes("previous_year"), (v) => { spec.compare = v ? [...spec.compare, "previous_year"] : spec.compare.filter((x) => x !== "previous_year"); }, t("dash.cmp_previous_year"))) : null,
      spec.type === "kpi" ? row(t("bi.trend"), txt(spec.trend || "", (v) => { spec.trend = v; }, { type: "number", min: 0, max: 36 }),
        sel(spec.good || "up", [{ v: "up", l: t("bi.good_up") }, { v: "down", l: t("bi.good_down") }], (v) => { spec.good = v; })) : null,
      row("", h("label", { class: "bi-chk" }, sharedCb, " ", t("bi.shared"))));
    schedule();
  };
  const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
  save.addEventListener("click", () => act(slot, [save], async () => {
    const n = nameIn.value.trim();
    if (!n) throw new Error(t("bi.name_required"));
    const o = await api("PUT", `/api/v1/bi/objects/chart/${enc(n)}`, { spec: cleanChartSpec(spec), shared: sharedCb.checked, version });
    version = o.version;
    toast(t("common.saved"));
    if (isNew) go("bi/chart/" + n, true);
  }));
  redraw();
  return h("div", null, pageHead(isNew ? t("bi.new_chart") : (spec.title || name), t("bi.kicker"), h("a", { class: "btn", href: "#/bi" }, t("nav.bi_catalog")), save),
    slot, h("div", { class: "bi-editor" }, h("section", { class: "card" }, form), h("section", { class: "card" }, preview)));
}

// biDashEditor — dashbord muharriri: diagrammalar 12 ustunli to'rda (suriş - joyi, burçak - ölçami), slayserlar, davr.
async function biDashEditor(name) {
  const isNew = !name || name === "new";
  const cat = await api("GET", "/api/v1/bi/catalog");
  const charts = cat.charts.filter((c) => !c.error);
  let spec = { title: "", folder: "", widgets: [], filters: [] }, version = 0, shared = false;
  if (!isNew) {
    const o = await api("GET", `/api/v1/bi/objects/dashboard/${enc(name)}`);
    spec = { ...spec, ...(o.spec || {}) };
    version = o.version;
    shared = o.shared;
  }
  spec.widgets = (spec.widgets || []).map((w, i) => ({ ...w, layout: w.layout || { x: (i % 2) * 6, y: Math.floor(i / 2) * 4, w: 6, h: 4 } }));
  const hasPeriod = () => (spec.params || []).some((p) => p.type === "period");
  const nameIn = h("input", { value: isNew ? "" : name, disabled: !isNew, placeholder: "SalesOverview" });
  const sharedCb = h("input", { type: "checkbox", checked: shared });
  const slot = h("div"), form = h("div"), canvas = h("div", { class: "bi-canvas" });
  const chartOf = (n) => charts.find((c) => c.name === n);
  const ROW = 44;
  const overlap = (a, b) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
  const compact = (moved) => { // to'qnaşganlar pastga suriladi (surilgan vidjet joyida qoladi)
    const order = [...(moved ? [moved] : []), ...spec.widgets.filter((w) => w !== moved).sort((a, b) => a.layout.y - b.layout.y || a.layout.x - b.layout.x)];
    const placed = [];
    for (const w of order) {
      while (placed.some((p) => overlap(p.layout, w.layout))) w.layout.y++;
      placed.push(w);
    }
    // Bo'ş qatorlar qolmasin: har blok yuqoriga, boşqasiga tegguncha.
    for (const w of [...spec.widgets].sort((a, b) => a.layout.y - b.layout.y)) {
      while (w.layout.y > 0 && !spec.widgets.some((o) => o !== w && overlap(o.layout, { ...w.layout, y: w.layout.y - 1 }))) w.layout.y--;
    }
  };
  const drawCanvas = () => {
    const rows = Math.max(8, ...spec.widgets.map((w) => w.layout.y + w.layout.h + 2));
    canvas.style.height = rows * ROW + "px";
    canvas.replaceChildren(...spec.widgets.map((w, i) => {
      const c = chartOf(w.chart);
      const L = w.layout;
      const box = h("div", { class: "bi-box", style: `left: ${(L.x / 12) * 100}%; top: ${L.y * ROW}px; width: calc(${(L.w / 12) * 100}% - 8px); height: ${L.h * ROW - 8}px;` },
        h("div", { class: "bi-box-head" }, h("b", null, w.title || (c ? lbl(c) : w.chart)),
          h("button", { type: "button", class: "btn small", title: t("common.delete"), onclick: (e) => { e.stopPropagation(); spec.widgets.splice(i, 1); compact(null); redraw(); } }, "✕")),
        h("div", { class: "muted small" }, c ? t("bi.t_" + c.type) + " · " + c.dataset : t("bi.missing_chart")),
        h("div", { class: "muted small" }, `${L.w}×${L.h}`),
        h("span", { class: "bi-resize", title: t("bi.layout_hint") }));
      const drag = (e, resize) => {
        if (e.target.closest("button")) return;
        e.preventDefault();
        const colW = canvas.clientWidth / 12, sx = e.clientX, sy = e.clientY, start = { ...L };
        const move = (ev) => {
          const dx = Math.round((ev.clientX - sx) / colW), dy = Math.round((ev.clientY - sy) / ROW);
          if (resize) { L.w = Math.max(2, Math.min(12 - L.x, start.w + dx)); L.h = Math.max(2, Math.min(24, start.h + dy)); }
          else { L.x = Math.max(0, Math.min(12 - L.w, start.x + dx)); L.y = Math.max(0, start.y + dy); }
          box.style.left = `${(L.x / 12) * 100}%`; box.style.top = `${L.y * ROW}px`;
          box.style.width = `calc(${(L.w / 12) * 100}% - 8px)`; box.style.height = `${L.h * ROW - 8}px`;
        };
        const up = () => { window.removeEventListener("pointermove", move); window.removeEventListener("pointerup", up); compact(w); drawCanvas(); };
        window.addEventListener("pointermove", move);
        window.addEventListener("pointerup", up);
      };
      box.addEventListener("pointerdown", (e) => drag(e, e.target.classList.contains("bi-resize")));
      return box;
    }));
  };
  const fieldsOfDash = () => {
    const out = new Map();
    for (const w of spec.widgets) {
      const c = chartOf(w.chart);
      const d = c && (state.meta.datasets || []).find((x) => x.name === c.dataset);
      for (const f of (d && d.fields) || []) if (["string", "ref", "enum", "int", "bool", "uuid"].includes(f.type) && !out.has(f.name)) out.set(f.name, f);
    }
    return [...out.values()];
  };
  const redraw = () => {
    const addSel = h("select", null, ...charts.map((c) => h("option", { value: c.name }, lbl(c) + " (" + t("bi.t_" + c.type) + ")")));
    const addBtn = h("button", { type: "button", class: "btn" }, "+ " + t("bi.add_chart"));
    addBtn.addEventListener("click", () => {
      if (!addSel.value) return;
      const y = Math.max(0, ...spec.widgets.map((w) => w.layout.y + w.layout.h));
      const small = ["kpi", "progress", "gauge"].includes((chartOf(addSel.value) || {}).type);
      spec.widgets.push({ chart: addSel.value, layout: { x: 0, y, w: small ? 4 : 6, h: small ? 3 : 6 } });
      redraw();
    });
    const title = h("input", { value: spec.title || "" });
    title.addEventListener("input", () => { spec.title = title.value; });
    const folder = h("input", { value: spec.folder || "" });
    folder.addEventListener("input", () => { spec.folder = folder.value; });
    const period = h("input", { type: "checkbox", checked: hasPeriod() });
    period.addEventListener("change", () => { spec.params = period.checked ? [{ name: "period", type: "period", default: "this_month" }] : []; });
    const filters = fieldsOfDash().map((f) => {
      const cb = h("input", { type: "checkbox", checked: (spec.filters || []).some((x) => x.field === f.name) });
      cb.addEventListener("change", () => { spec.filters = cb.checked ? [...(spec.filters || []), { field: f.name }] : (spec.filters || []).filter((x) => x.field !== f.name); });
      return h("label", { class: "bi-chk" }, cb, " ", lbl(f));
    });
    form.replaceChildren(h("div", { class: "bi-ed-form" },
      h("div", { class: "bi-ed-row" }, h("label", null, t("bi.name")), h("div", null, nameIn)),
      h("div", { class: "bi-ed-row" }, h("label", null, t("bi.title")), h("div", null, title)),
      h("div", { class: "bi-ed-row" }, h("label", null, t("bi.folder")), h("div", null, folder)),
      h("div", { class: "bi-ed-row" }, h("label", null, ""), h("div", null, h("label", { class: "bi-chk" }, period, " ", t("bi.period_param")), " ", h("label", { class: "bi-chk" }, sharedCb, " ", t("bi.shared")))),
      h("div", { class: "bi-ed-row" }, h("label", null, t("bi.slicers")), h("div", null, ...(filters.length ? filters : [h("span", { class: "muted small" }, t("bi.slicers_hint"))]))),
      h("div", { class: "bi-ed-row" }, h("label", null, t("bi.charts")), h("div", null, addSel, " ", addBtn, cat.can_author ? h("a", { class: "small", href: "#/bi/chart/new" }, " " + t("bi.new_chart")) : null))),
      h("p", { class: "muted small" }, t("bi.layout_hint")));
    drawCanvas();
  };
  const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
  save.addEventListener("click", () => act(slot, [save], async () => {
    const n = nameIn.value.trim();
    if (!n) throw new Error(t("bi.name_required"));
    const body = { ...spec, widgets: spec.widgets.map((w) => ({ chart: w.chart, ...(w.title ? { title: w.title } : {}), layout: w.layout })) };
    if (!body.title) delete body.title;
    if (!body.folder) delete body.folder;
    if (!(body.filters || []).length) delete body.filters;
    if (!(body.params || []).length) delete body.params;
    const o = await api("PUT", `/api/v1/bi/objects/dashboard/${enc(n)}`, { spec: body, shared: sharedCb.checked, version });
    version = o.version;
    toast(t("common.saved"));
    go("bi/dash/" + n);
  }));
  redraw();
  return h("div", null, pageHead(isNew ? t("bi.new_dash") : (spec.title || name), t("bi.kicker"), h("a", { class: "btn", href: "#/bi" }, t("nav.bi_catalog")), save),
    slot, h("section", { class: "card" }, form), h("section", { class: "card" }, canvas));
}

// broadcastsCard — "Рассылки" (0.30): skriptsiz yuboriş barcha bog'langan chatlarga va yuboriş holati.
async function broadcastsCard(bots) {
  const list = await api("GET", "/api/v1/telegram/broadcasts");
  const slot = h("div");
  const bot = h("select", null, ...bots.map((b) => h("option", { value: b.name }, lbl(b))));
  const kind = h("select", null, h("option", { value: "ad" }, t("tg.bc_ad")), h("option", { value: "service" }, t("tg.bc_service")));
  // O228: botning har oçiq tili uçun alohida matn, asosiysi birinçi. Bot almaşsa yozilgani qoladi; til umuman bölmasa - bitta maydon.
  const texts = new Map(); // til -> textarea, "" - tilsiz
  const textBox = h("div", { class: "bc-texts" });
  let shown = [];
  const fillTexts = () => {
    const b = bots.find((x) => x.name === bot.value) || {};
    const open = (b.languages || []).filter((l) => l.open).sort((x, y) => (y.tag === b.main_lang) - (x.tag === b.main_lang));
    const typed = shown.map((l) => texts.get(l.tag).value).find((v) => v.trim()) || "";
    shown = open.length > 1 ? open : [{ tag: "", name: "" }];
    for (const l of shown) if (!texts.has(l.tag)) texts.set(l.tag, h("textarea", { rows: 4, maxlength: 4000, "aria-label": l.name || t("tg.bc_text") }));
    if (!shown.some((l) => texts.get(l.tag).value.trim())) texts.get(shown[0].tag).value = typed;
    textBox.replaceChildren(...shown.map((l) => h("div", null, l.name ? h("span", { class: "muted small" }, l.name) : null, texts.get(l.tag))),
      shown.length > 1 ? h("p", { class: "muted small" }, t("tg.bc_langs_hint", { lang: shown[0].name })) : "");
  };
  bot.addEventListener("change", fillTexts);
  fillTexts();
  const at = h("input", { type: "datetime-local" });
  const send = h("button", { type: "button", class: "btn primary" }, t("tg.bc_send"));
  send.addEventListener("click", () => act(slot, [send], async () => {
    const filled = shown.map((l) => [l.tag, texts.get(l.tag).value]).filter(([, v]) => v.trim());
    if (!filled.length) throw new Error(t("tg.bc_text_empty"));
    dateVal(at, t("tg.bc_at"));
    if (!confirm(t("tg.bc_send_q", { bot: bot.selectedOptions[0].textContent }))) return;
    const body = { bot: bot.value, kind: kind.value, text: shown.length > 1 ? Object.fromEntries(filled) : filled[0][1], to: "all" };
    if (at.value) body.at = new Date(at.value).toISOString().replace(/\.\d+Z$/, "Z");
    const rec = await api("POST", "/api/v1/telegram/broadcasts", body);
    toast(t("tg.bc_queued", { n: String(rec.queued) }));
    render();
  }));
  const detail = (b, cell) => act(slot, [], async () => {
    const d = await api("GET", `/api/v1/telegram/broadcasts/${enc(b.id)}`);
    const st = d.stats;
    const badge = (k, cls) => st[k] ? h("span", { class: "badge " + (cls || "") }, t("tg.bc_" + k) + ": " + st[k]) : null;
    const actions = [];
    if (st.pending) actions.push(h("button", { type: "button", class: "btn small", onclick: () => act(slot, [], async () => {
      if (!confirm(t("tg.bc_cancel_q"))) return;
      await api("POST", `/api/v1/telegram/broadcasts/${enc(b.id)}/cancel`);
      detail(b, cell);
    }) }, t("tg.bc_cancel")));
    if (st.failed) actions.push(h("button", { type: "button", class: "btn small", onclick: () => act(slot, [], async () => {
      await api("POST", `/api/v1/telegram/broadcasts/${enc(b.id)}/retry`);
      detail(b, cell);
    }) }, t("tg.bc_retry")));
    cell.replaceChildren(
      h("div", null, badge("sent", "ok"), badge("pending"), badge("failed", "err"), badge("blocked", "warn"), badge("opted_out"), badge("canceled")),
      h("p", { class: "muted small" }, t("tg.bc_skipped", { o: String(b.skipped_opt_out || 0), b: String(b.skipped_blocked || 0), n: String(b.no_chat || 0) })),
      ...(d.errors.length ? [h("ul", { class: "small" }, ...d.errors.map((e) => h("li", null, e.chat + ": " + e.error)))] : []),
      ...(actions.length ? [h("div", { class: "form-actions" }, ...actions)] : []));
  });
  const rows = list.map((b) => {
    const cell = h("td", null, h("button", { type: "button", class: "btn small" }, t("tg.bc_details")));
    cell.firstChild.addEventListener("click", () => detail(b, cell));
    return h("tr", null,
      h("td", null, localTime(b.created_at)),
      h("td", null, b.bot),
      h("td", null, b.kind === "ad" ? t("tg.bc_kind_ad") : t("tg.bc_kind_service")),
      h("td", null, (b.text || "").slice(0, 80) + ((b.text || "").length > 80 ? "..." : "") + (b.file ? " [" + b.file + "]" : "")),
      h("td", { class: "num" }, String(b.queued)),
      cell);
  });
  return h("section", { class: "card" },
    h("div", { class: "card-head" }, h("h2", null, t("tg.bc_title"))),
    h("p", { class: "muted small" }, t("tg.bc_hint")),
    slot,
    formGrid([[t("tg.bc_bot"), bot], [t("tg.bc_kind"), kind], [t("tg.bc_text"), textBox], [t("tg.bc_at"), at]]),
    h("div", { class: "form-actions" }, send),
    list.length ? h("div", { class: "table-wrap" }, h("table", { class: "grid" },
      h("thead", null, h("tr", null, ...["col_created", "col_bot", "col_kind", "col_text", "col_queued", "col_state"].map((k) => h("th", null, t("tg.bc_" + k))))),
      h("tbody", null, ...rows))) : h("p", { class: "muted" }, t("tg.bc_empty")));
}


// ---------------------------------------------------------------------------
// Menyu: podsistemalar (2026-12-01, 1C подсистемы / OneBase subsystems/).
// Sxemada `kind: subsystem` bo'lsa: yuqorida bo'limlar tablari, chapda tanlangan
// bo'limning yig'iladigan guruhlari, o'ngda "Tizim" menyusi. Aks holda — avvalgi
// tekis menyu. Ruxsat etilmagan obyektlar metadata'da yo'q, shuning uchun yashiriladi.
// ---------------------------------------------------------------------------

const KIND_GROUP = Object.fromEntries(GROUPS.map(([group, kind]) => [kind, group]));
const ICONS = {
  search: "M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM21 21l-4.3-4.3",
  home: "M3 11l9-7 9 7v9a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z",
  cart: "M3 4h2l2.4 11h11.2L21 7H6.2M9 20a1 1 0 1 0 0-2 1 1 0 0 0 0 2zm9 0a1 1 0 1 0 0-2 1 1 0 0 0 0 2z",
  truck: "M2 6h12v10H2zM14 10h4l3 3v3h-7zM6 19a2 2 0 1 0 0-4 2 2 0 0 0 0 4zm11 0a2 2 0 1 0 0-4 2 2 0 0 0 0 4z",
  cash: "M2 7h20v10H2zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM5 10v4M19 10v4",
  warehouse: "M3 21V9l9-5 9 5v12M7 21v-8h10v8M7 17h10",
  settings: "M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-2.8 1.2V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-2.8-1.2l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1A1.7 1.7 0 0 0 3 15a1.7 1.7 0 0 0-1-.3H2a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.2-2.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1A1.7 1.7 0 0 0 9 4.6V4a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 2.8 1.2l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1A1.7 1.7 0 0 0 19.4 9H20a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-.5 2z",
  chart: "M4 20V10M10 20V4M16 20v-7M22 20H2",
  users: "M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM22 21v-2a4 4 0 0 0-3-3.9M16 3.1a4 4 0 0 1 0 7.8",
  box: "M21 8l-9-5-9 5 9 5zM3 8v8l9 5 9-5V8M12 13v8",
  document: "M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8zM14 2v6h6M8 13h8M8 17h8",
  book: "M4 19.5A2.5 2.5 0 0 1 6.5 17H20V3H6.5A2.5 2.5 0 0 0 4 5.5zM4 19.5A2.5 2.5 0 0 0 6.5 22H20v-5",
  sun: "M12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4",
  moon: "M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z",
  monitor: "M3 4h18v12H3zM8 20h8M12 16v4",
  calculator: "M5 2h14v20H5zM8 6h8v4H8zM8 14h.01M12 14h.01M16 14h.01M8 18h.01M12 18h.01M16 18h.01",
  // Menyu elementlari turlari (2026-12-06): har bandda tur belgisi.
  layers: "M12 3l9 5-9 5-9-5zM3 13l9 5 9-5M3 17l9 5 9-5",
  table: "M3 4h18v16H3zM3 10h18M3 15h18M9 4v16",
  list: "M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01",
  play: "M6 4l14 8-14 8z",
  check: "M4 4h16v16H4zM8 12l3 3 5-6",
  grid: "M3 3h8v8H3zM13 3h8v8h-8zM3 13h8v8H3zM13 13h8v8h-8z",
  plus: "M12 5v14M5 12h14",
};

// Menyu (2026-12-06, 1C tartibi): element turi -> belgi va blok. main - muallif guruhlari (ro'yxatlar),
// reports - "Отчёты", service - "Сервис", seealso - yig'ilgan "См. также" (registrlar).
const KIND_ICON = {
  catalog: "book", document: "document", journal: "list", task: "check", chart: "calculator", dashboard: "grid",
  report: "chart", processor: "play", mapping: "play", register: "layers", info: "table", ledger: "layers", calcreg: "layers",
};
const NAV_ROLE = { report: "reports", processor: "service", mapping: "service", register: "seealso", info: "seealso", ledger: "seealso", calcreg: "seealso" };

function icon(name) {
  const NS = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(NS, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("class", "ico");
  svg.setAttribute("aria-hidden", "true");
  const p = document.createElementNS(NS, "path");
  p.setAttribute("d", ICONS[name] || ICONS.document);
  svg.append(p);
  return svg;
}

const objVisible = (kind, name) => {
  const g = KIND_GROUP[kind];
  const o = g && (state.meta[g] || []).find((x) => x.name === name);
  if (o && kind === "journal") return o.documents.some((d) => state.meta.documents.some((x) => x.name === d)); // ruxsat etilgan hujjati bor jurnal
  return !!o;
};
const objLabel = (kind, name) => { try { return lbl(metaOf(KIND_GROUP[kind], name)); } catch { return name; } };
// sourceLabel - hisobot manbasi («Register.X») o'rniga obyekt nomi; "query" yoki noma'lum - "".
const SOURCE_KINDS = { Register: "register", RegisterTurnover: "register", Catalog: "catalog", Document: "document", InformationRegister: "info", AccountingRegister: "ledger" };
const sourceLabel = (src) => { const m = /^(\w+)\.(.+)$/.exec(src || ""); return m && SOURCE_KINDS[m[1]] ? objLabel(SOURCE_KINDS[m[1]], m[2]) : ""; };
const objHref = (kind, name) => `#/${kind}/${enc(name)}`;

// journalDocNames — bo'lim elementi jurnal bo'lsa, uning hujjat turlari (aks holda bo'sh).
function journalDocNames(it) {
  if (it.kind !== "journal") return [];
  const j = (state.meta.journals || []).find((x) => x.name === it.name);
  return j ? j.documents || [] : [];
}

// visibleSubsystems — ruxsat etilgan elementlari bor bo'limlar (bo'sh guruhlar tashlanadi)
// va oxirida "Boshqa": hech bir bo'limga kirmagan obyektlar.
function allSubsystems() {
  const subs = [];
  const used = new Set();
  for (const s of state.meta.subsystems || []) {
    if (isAuthorSettings(s)) { // o'rnatilgan "Настройки" ga qo'shiladi (settingsColumns)
      s.groups.forEach((g) => g.items.forEach((it) => used.add(`${it.kind}/${it.name}`)));
      continue;
    }
    const groups = s.groups
      .map((g) => ({ ...g, items: g.items.filter((it) => objVisible(it.kind, it.name)) }))
      .filter((g) => g.items.length);
    groups.forEach((g) => g.items.forEach((it) => {
      used.add(`${it.kind}/${it.name}`);
      // 2026-12-20: bo'limga faqat jurnali orqali kirgan hujjat ("Документы по банку") "Прочее"ga tushmaydi.
      for (const d of journalDocNames(it)) used.add(`document/${d}`);
    }));
    const dash = s.dashboard && objVisible("dashboard", s.dashboard) ? s.dashboard : "";
    if (dash) used.add(`dashboard/${dash}`);
    if (groups.length || dash) subs.push({ ...s, groups, dashboard: dash });
  }
  const homeDash = state.meta.app && state.meta.app.home_dashboard;
  const other = [];
  for (const [group, kind, title] of GROUPS) {
    const items = (state.meta[group] || []).filter((o) => !used.has(`${kind}/${o.name}`) && !(kind === "dashboard" && o.name === homeDash))
      .map((o) => ({ kind, name: o.name }));
    if (items.length) other.push({ name: group, title: t(title), items });
  }
  if (other.length) subs.push({ name: "__other", title: t("nav.other"), icon: "box", groups: other });
  return subs;
}

// ---------------------------------------------------------------------------
// B81 (2026-12-06; OneBase "Личная/Общая настройка навигации", 169-reja): menyu uch qatlamda - ishlab chiquvchi
// (sxema), administrator hamma uchun (`settings/shared/menu/nav`) va foydalanuvchi (`settings/user/menu/nav`).
// Har qatlam faqat farqni saqlaydi: hidden/shown (element "kind/nom"), hidden_sections/shown_sections, section_order;
// shaxsiy qatlamda yana favorites ("Избранное"). Bu faqat interfeys - ruxsatlar rollarda qoladi.
// ---------------------------------------------------------------------------
async function loadNavSettings() {
  const get = (u) => api("GET", u).then((v) => v || {}).catch(() => ({}));
  const [user, shared] = await Promise.all([get("/api/v1/settings/user/menu/nav"), get("/api/v1/settings/shared/menu/nav")]);
  state.nav = { user, shared };
}

// navLayer - qatlamlar bo'yicha natija: upto "shared" - faqat administrator qatlami (sozlash oynasida), aks holda ikkalasi.
function navLayer(upto) {
  const sh = state.nav.shared || {};
  const us = upto === "shared" ? {} : state.nav.user || {};
  const merge = (base, show, hide) => {
    const out = new Set((base || []).filter((k) => !(show || []).includes(k)));
    for (const k of hide || []) out.add(k);
    return out;
  };
  return {
    hidden: merge(sh.hidden, us.shown, us.hidden),
    hiddenSections: merge(sh.hidden_sections, us.shown_sections, us.hidden_sections),
    order: (us.section_order || []).length ? us.section_order : sh.section_order || [],
    favorites: (state.nav.user || {}).favorites || [],
  };
}

function orderSections(subs, order) {
  const pos = new Map(order.map((n, i) => [n, i]));
  return subs.map((s, i) => [s, pos.has(s.name) ? pos.get(s.name) : order.length + i]).sort((a, b) => a[1] - b[1]).map((x) => x[0]);
}

// visibleSubsystems - menyuda ko'rinadigan bo'limlar: ruxsat (allSubsystems) + menyu sozlamasi (B81).
function visibleSubsystems() {
  const nv = navLayer();
  const subs = allSubsystems()
    .filter((s) => !nv.hiddenSections.has(s.name))
    .map((s) => ({ ...s, groups: s.groups.map((g) => ({ ...g, items: g.items.filter((it) => !nv.hidden.has(`${it.kind}/${it.name}`)) })).filter((g) => g.items.length) }))
    .filter((s) => s.groups.length || s.dashboard);
  return orderSections(subs, nv.order);
}

async function toggleFavorite(it) {
  const us = { ...(state.nav.user || {}) };
  const k = `${it.kind}/${it.name}`;
  const fav = new Set(us.favorites || []);
  if (fav.has(k)) fav.delete(k); else fav.add(k);
  us.favorites = [...fav];
  try {
    await api("PUT", "/api/v1/settings/user/menu/nav", us);
    state.nav.user = us;
    buildNav();
    markActiveNav();
  } catch (err) { toast(err, "err"); }
}

// navSetupDialog - "Настройка меню": "Моё меню" (shaxsiy) va administratorga "Для всех".
function navSetupDialog() {
  const me = state.meta.me || {};
  const subs = allSubsystems();
  let layer = "user";
  const close = () => { overlay.remove(); document.removeEventListener("keydown", onKey); };
  const onKey = (e) => { if (e.key === "Escape") close(); };
  const slot = h("div");
  const list = h("div", { class: "navset-list" });
  const tabs = h("div", { class: "seg" });
  let draft;
  const load = () => {
    // Joriy qatlam ko'rinishi: user - ikkala qatlam natijasi, shared - faqat administrator qatlami.
    const nv = navLayer(layer === "shared" ? "shared" : undefined);
    draft = {
      order: orderSections(subs, nv.order).map((s) => s.name),
      hiddenSections: new Set(nv.hiddenSections),
      hidden: new Set(nv.hidden),
      favorites: new Set(nv.favorites),
      open: new Set(),
    };
  };
  const draw = () => {
    tabs.replaceChildren(...[["user", t("navset.mine")], ...(me.admin ? [["shared", t("navset.all")]] : [])].map(([k, title]) =>
      h("button", { type: "button", class: "seg-btn" + (k === layer ? " active" : ""), onclick: () => { layer = k; load(); draw(); } }, title)));
    const byName = new Map(subs.map((s) => [s.name, s]));
    list.replaceChildren(...draft.order.map((n, i) => {
      const s = byName.get(n);
      const cb = h("input", { type: "checkbox", checked: !draft.hiddenSections.has(n) });
      cb.addEventListener("change", () => { if (cb.checked) draft.hiddenSections.delete(n); else draft.hiddenSections.add(n); });
      const move = (d) => () => { const j = i + d; if (j < 0 || j >= draft.order.length) return; [draft.order[i], draft.order[j]] = [draft.order[j], draft.order[i]]; draw(); };
      const isOpen = draft.open.has(n);
      const head = h("div", { class: "setup-row navset-sec" },
        h("button", { type: "button", class: "tree-tog", onclick: () => { if (isOpen) draft.open.delete(n); else draft.open.add(n); draw(); } }, isOpen ? "▾" : "▸"),
        h("label", null, cb, h("b", null, s.title || lbl(s))),
        h("button", { type: "button", class: "cols-move", disabled: i === 0, title: "\u2191", onclick: move(-1) }, "\u2191"),
        h("button", { type: "button", class: "cols-move", disabled: i === draft.order.length - 1, title: "\u2193", onclick: move(1) }, "\u2193"));
      if (!isOpen) return head;
      const seen = new Set();
      const items = s.groups.flatMap((g) => g.items).filter((it) => { const k = `${it.kind}/${it.name}`; if (seen.has(k)) return false; seen.add(k); return true; });
      return h("div", null, head, h("div", { class: "navset-items" }, items.map((it) => {
        const k = `${it.kind}/${it.name}`;
        const ic = h("input", { type: "checkbox", checked: !draft.hidden.has(k) });
        ic.addEventListener("change", () => { if (ic.checked) draft.hidden.delete(k); else draft.hidden.add(k); });
        const star = layer === "user" ? h("button", { type: "button", class: "fav-btn" + (draft.favorites.has(k) ? " on" : ""), title: t("navset.favorite"), "aria-pressed": draft.favorites.has(k) ? "true" : "false",
          onclick: () => { if (draft.favorites.has(k)) draft.favorites.delete(k); else draft.favorites.add(k); draw(); } }, draft.favorites.has(k) ? "★" : "☆") : null;
        return h("div", { class: "setup-row" }, h("label", null, ic, icon(KIND_ICON[it.kind] || "box"), h("span", null, objLabel(it.kind, it.name))), star);
      })));
    }));
  };
  // Saqlash - faqat farq: shaxsiy qatlam administrator qatlamiga nisbatan, administrator qatlami sxemaga nisbatan.
  const delta = () => {
    const base = layer === "user" ? navLayer("shared") : { hidden: new Set(), hiddenSections: new Set(), order: [] };
    const baseOrder = orderSections(subs, base.order).map((s) => s.name);
    const diff = (want, have) => ({ add: [...want].filter((k) => !have.has(k)), rem: [...have].filter((k) => !want.has(k)) });
    const it = diff(draft.hidden, base.hidden);
    const sec = diff(draft.hiddenSections, base.hiddenSections);
    const out = {};
    if (it.add.length) out.hidden = it.add;
    if (sec.add.length) out.hidden_sections = sec.add;
    if (layer === "user") {
      if (it.rem.length) out.shown = it.rem;
      if (sec.rem.length) out.shown_sections = sec.rem;
      if (draft.favorites.size) out.favorites = [...draft.favorites];
    }
    if (draft.order.join("|") !== baseOrder.join("|")) out.section_order = draft.order.slice();
    return out;
  };
  const url = () => (layer === "user" ? "/api/v1/settings/user/menu/nav" : "/api/v1/settings/shared/menu/nav");
  const store = async (obj) => {
    await api("PUT", url(), obj);
    if (layer === "user") state.nav.user = obj; else state.nav.shared = obj;
    close();
    buildNav();
    markActiveNav();
    toast(t("common.saved"));
  };
  const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
  const reset = h("button", { type: "button", class: "btn", title: t("navset.reset_hint") }, t("navset.reset"));
  save.addEventListener("click", () => act(slot, [save, reset], () => store(delta())));
  // Tiklash: shaxsiy - administrator sozlamasiga (sevimlilar saqlanadi), administrator - sxemaga.
  reset.addEventListener("click", () => act(slot, [save, reset], () => store(layer === "user" && draft.favorites.size ? { favorites: [...draft.favorites] } : {})));
  load();
  draw();
  const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
    h("div", { class: "card cols-dialog navset-dialog" },
      h("div", { class: "card-head" }, h("h2", null, t("navset.title")), h("button", { type: "button", class: "icon-btn", onclick: close }, "\u2715")),
      tabs, h("p", { class: "muted small" }, t("navset.hint")), slot, list,
      h("div", { class: "form-actions" }, save, reset, h("span", { class: "spacer" }), h("button", { type: "button", class: "btn", onclick: close }, t("common.cancel")))));
  document.addEventListener("keydown", onKey);
  document.body.append(overlay);
}

function markActiveNav() {
  const [kind, name] = routeParts();
  const key = kind ? `${kind}/${name}` : "";
  for (const a of document.querySelectorAll("#nav a, #tabs a, #sys-menu a")) a.classList.toggle("active", a.dataset.key === key || (a.dataset.sub !== undefined && a.dataset.sub === state.sub));
}

// pickSubsystem — marshrutga qarab joriy bo'lim: joriy bo'limda bo'lsa o'zgarmaydi,
// aks holda obyektni o'z ichiga olgan birinchi bo'lim. Tizim sahifalarida o'zgarmaydi.
function pickSubsystem(kind, name) {
  if (!(state.meta.subsystems || []).length) return;
  if (!kind) { state.sub = ""; return; }
  if (SETTINGS_ROUTES.has(kind)) { state.sub = SETTINGS_SUB; return; }
  if (kind === "pos") kind = "document"; // kassir ekrani - şu hujjat bölimida (O178)
  if (!KIND_GROUP[kind]) return; // print, turnover ...
  const subs = visibleSubsystems();
  const has = (s) => s.dashboard === name && kind === "dashboard" || s.groups.some((g) => g.items.some((it) => it.kind === kind && it.name === name))
    || (kind === "document" && s.groups.some((g) => g.items.some((it) => journalDocNames(it).includes(name))));
  const cur = subs.find((s) => s.name === state.sub);
  if (cur && has(cur)) return;
  const found = subs.find(has);
  if (found) state.sub = found.name;
  else if ((state.meta.subsystems || []).some((s) => isAuthorSettings(s) && has(s))) state.sub = SETTINGS_SUB;
}

function subsystemHref(s) {
  if (s.dashboard) return objHref("dashboard", s.dashboard);
  const it = s.groups[0] && s.groups[0].items[0];
  return it ? objHref(it.kind, it.name) : "#/";
}

// B71: marshrut bo'yicha joriy bosqichdan keyingi bosqichlar (foydalanuvchi rollariga mos).
function routeNext(route, from) {
  const me = state.meta.me || {};
  const roles = (me.roles || []).map((r) => String(r).toLowerCase());
  const out = [];
  for (const tr of route.transitions || []) {
    if (tr.from !== from) continue;
    if ((tr.roles || []).length && !me.admin && !tr.roles.some((r) => roles.includes(String(r).toLowerCase()))) continue;
    for (const to of tr.to) if (!out.includes(to)) out.push(to);
  }
  return out;
}

// B71: marshrut sxemasi - bosqichlar ketma-ket, joriysi ajratilgan, muddati bor bosqichda kunlar.
function routeDiagram(doc, current) {
  const dl = (doc.state_route && doc.state_route.deadline_days) || {};
  const items = [];
  doc.states.forEach((st, i) => {
    if (i) items.push(h("span", { class: "stage-arrow" }, "→"));
    items.push(h("span", { class: "stage-chip" + (st === current ? " current" : ""), title: dl[st] ? t("stages.deadline", { days: dl[st] }) : "" },
      valLbl(doc.state_synonyms, st) + (dl[st] ? ` · ${dl[st]}${t("stages.days_short")}` : "")));
  });
  return h("div", { class: "stage-route" }, items);
}

// B71: "Bosqichlar - qayerda qotib qoldi": marshruti bor har hujjat turi bo'yicha bosqichlar soni, muddati o'tgan va
// marshrutdan tashqari hujjatlar.
async function stagesView() {
  const docs = (state.meta.documents || []).filter((d) => d.state_route);
  const parts = [pageHead(t("stages.title"), t("stages.subtitle"))];
  if (!docs.length) parts.push(h("div", { class: "card muted" }, t("stages.none")));
  for (const doc of docs) {
    let res;
    try {
      res = await api("GET", `/api/v1/documents/${enc(doc.name)}/stages`);
    } catch (err) {
      parts.push(h("div", { class: "card" }, h("h3", null, lbl(doc)), errorBox(err)));
      continue;
    }
    const rows = res.stages.map((st) => h("tr", null,
      h("td", null, valLbl(doc.state_synonyms, st.state)),
      h("td", { class: "num" }, String(st.count)),
      h("td", { class: "num" }, st.deadline_days ? String(st.deadline_days) : ""),
      h("td", { class: "num" + (st.overdue ? " cell-danger" : "") }, st.overdue ? String(st.overdue) : "")));
    const card = h("div", { class: "card" },
      h("h3", null, h("a", { href: `#/document/${enc(doc.name)}` }, lbl(doc)), " ", h("span", { class: "muted" }, doc.state_route.enforce === "strict" ? t("stages.strict") : t("stages.warn"))),
      routeDiagram(doc, null),
      h("table", { class: "grid" },
        h("thead", null, h("tr", null, h("th", null, t("doc.col_stage")), h("th", null, t("stages.count")), h("th", null, t("stages.deadline_col")), h("th", null, t("stages.overdue")))),
        h("tbody", null, rows)));
    if (res.off_route) card.append(h("p", { class: "badge warn" }, t("stages.off_route_count", { n: res.off_route })));
    if (res.items.length) {
      card.append(h("table", { class: "grid" },
        h("thead", null, h("tr", null, h("th", null, t("common.document")), h("th", null, t("doc.col_stage")), h("th", null, t("stages.since")), h("th", null, t("stages.days")), h("th", null, ""))),
        h("tbody", null, res.items.map((it) => h("tr", null,
          h("td", null, h("a", { href: `#/document/${enc(doc.name)}/${enc(it.id)}` }, it.number || "…" + shortId(it.id))),
          h("td", null, valLbl(doc.state_synonyms, it.state)),
          h("td", null, wall(it.since)),
          h("td", { class: "num" }, String(it.days)),
          h("td", null, [it.overdue ? h("span", { class: "badge danger" }, t("stages.overdue_badge")) : null, it.off_route ? h("span", { class: "badge warn" }, t("stages.off_route_badge")) : null]))))));
    }
    parts.push(card);
  }
  return h("div", null, parts);
}

// Kelishuv (2026-12-07): hujjat formasidagi karta - holat, qadamlar (kim, qachon, izoh), yuborish va qaror tugmalari.
// Jonli "approval" hodisasi kelsa karta qayta chiziladi. version - formada körinib turgan hujjat versiyasi: orada özgargan
// hujjatni server tasdiqlatmaydi (0.62).
function approvalBox(doc, name, id, closed, version) {
  const box = h("div", { class: "card approval-card", style: "min-width:0" }, h("span", { class: "muted" }, t("common.loading"))); // jadval panelni kengaytirmasin
  const stepLbl = (sp) => valLbl(Object.fromEntries((doc.approval.steps || []).map((x) => [x.name, x.synonyms])), sp.name);
  const decide = async (decision) => {
    const comment = window.prompt(decision === "reject" ? t("approval.reject_prompt") : t("approval.comment_prompt"), "");
    if (comment === null) return;
    try {
      await api("POST", `/api/v1/documents/${enc(name)}/${enc(id)}/approval/decide`, { decision, comment, version: version() });
      toast(decision === "reject" ? t("approval.rejected_toast") : t("approval.approved_toast"));
    } catch (err) { toast(err, "err"); }
    load();
  };
  const draw = (st) => {
    const status = st.status || "none";
    const badge = h("span", { class: "badge " + ({ approved: "ok", rejected: "danger", pending: "warn" }[status] || "") }, t("approval.status_" + status));
    const btns = [];
    if (st.can_submit && !closed) {
      btns.push(h("button", { type: "button", class: "btn primary", onclick: async () => {
        try {
          await api("POST", `/api/v1/documents/${enc(name)}/${enc(id)}/approval/submit`, {});
          toast(t("approval.submitted_toast"));
        } catch (err) { toast(err, "err"); }
        load();
      } }, st.status === "rejected" ? t("approval.resubmit") : t("approval.submit")));
    }
    if (st.can_decide) {
      btns.push(h("button", { type: "button", class: "btn primary", onclick: () => decide("approve") }, t("approval.approve")));
      btns.push(h("button", { type: "button", class: "btn danger", onclick: () => decide("reject") }, t("approval.reject")));
    }
    const rows = (st.steps || []).map((sp) => h("tr", { class: "approval-" + sp.state },
      h("td", null, stepLbl(sp)),
      h("td", { class: "muted" }, sp.role),
      h("td", null, t("approval.step_" + sp.state)),
      h("td", null, sp.user || ""),
      h("td", null, sp.at ? localTime(sp.at) : ""),
      h("td", null, sp.comment || "")));
    box.replaceChildren(...[
      h("div", { class: "approval-head" }, h("b", null, t("approval.title") + ": "), badge,
        st.round > 1 ? h("span", { class: "muted" }, " " + t("approval.round", { n: st.round })) : null,
        st.submitted_by ? h("span", { class: "muted" }, " " + t("approval.submitted_by", { user: st.submitted_by })) : null,
        ...btns),
      st.changed && !closed ? h("p", { class: "badge warn approval-changed" }, t("err.approval_changed")) : null,
      st.require_for_post && st.status !== "approved" ? h("p", { class: "muted" }, t("approval.required_note")) : null,
      rows.length ? h("div", { class: "table-wrap" }, h("table", { class: "grid" },
        h("thead", null, h("tr", null, h("th", null, t("approval.col_step")), h("th", null, t("approval.col_role")), h("th", null, t("approval.col_state")),
          h("th", null, t("approval.col_user")), h("th", null, t("approval.col_at")), h("th", null, t("approval.col_comment")))),
        h("tbody", null, rows))) : null].filter(Boolean));
  };
  const load = () => api("GET", `/api/v1/documents/${enc(name)}/${enc(id)}/approval`).then(draw).catch((err) => box.replaceChildren(errorBox(err)));
  const onLive = (e) => {
    if (!box.isConnected) { window.removeEventListener("irmoq-approval", onLive); return; }
    if (e.detail.document === name && e.detail.id === id) load();
  };
  window.addEventListener("irmoq-approval", onLive);
  load();
  return box;
}

async function approvalsView() {
  const items = await api("GET", "/api/v1/approvals");
  const parts = [pageHead(t("approvals.title"), t("approvals.subtitle"))];
  if (!items.length) {
    parts.push(h("div", { class: "card muted" }, t("approvals.none")));
    return h("div", null, parts);
  }
  const docOf = (n) => (state.meta.documents || []).find((d) => d.name === n) || { name: n };
  const stepOf = (it) => {
    const d = docOf(it.document);
    const sp = ((d.approval || {}).steps || []).find((x) => x.name === it.step);
    return sp ? valLbl({ [sp.name]: sp.synonyms }, sp.name) : it.step;
  };
  parts.push(h("div", { class: "card" }, h("table", { class: "grid" },
    h("thead", null, h("tr", null, h("th", null, t("common.document")), h("th", null, t("doc.col_number")), h("th", null, t("doc.col_date")),
      h("th", null, t("approval.col_step")), h("th", null, t("approvals.col_from")), h("th", null, t("approvals.col_since")))),
    h("tbody", null, items.map((it) => h("tr", null,
      h("td", null, lbl(docOf(it.document))),
      h("td", null, h("a", { href: `#/document/${enc(it.document)}/${enc(it.id)}` }, it.number || "…" + shortId(it.id))),
      h("td", null, it.date ? wall(it.date) : ""),
      h("td", null, stepOf(it)),
      h("td", null, it.submitted_by || ""),
      h("td", null, it.submitted_at ? localTime(it.submitted_at) : "")))))));
  return h("div", null, parts);
}

// metBlock - almaşuvda uçraşgan tahrirlar (api/exchange_center.go): ikki baza bitta yozuvni özgartirgan, bittasiniki qolgan. Yengilgan
// qiymat faqat şu yerda turadi: kerak bölsa xodim yozuvni oçib qölda qaytaradi.
async function metBlock(plan, pbase, reload) {
  if (!plan.met.length) return null;
  const seen = async (path) => {
    try { await api("DELETE", pbase + "/met" + path); } catch (err) { toast(err, "err"); }
    reload();
  };
  const groups = new Map();
  for (const m of plan.met) {
    const k = m.kind + "/" + m.object;
    if (!groups.has(k)) groups.set(k, []);
    groups.get(k).push(m);
  }
  const blocks = [];
  for (const list of groups.values()) {
    const { kind, object } = list[0];
    const group = kind === "document" ? "documents" : "catalogs";
    const live = (state.meta[group] || []).find((x) => x.name === object); // yöq - sxemadan olib taşlangan, yozuvning özi körinadi
    const meta = live || { name: object, fields: [], header: [], sections: [] };
    const names = kind === "catalog" && live ? await catalogLabelsFor(object, [...new Set(list.map((m) => m.object_id))]) : null;
    const title = (m) => (kind === "catalog" ? (names && names.get(m.object_id)) || "…" + shortId(m.object_id) : docRefText({ name: object, number: m.number, date: m.date }));
    blocks.push(await versionsBlock(kind, meta, list, {
      title: lbl(meta), before: t("exchange.met_lost"), after: t("exchange.met_kept"),
      summary: (m) => `${title(m)} · ${localTime(m.at)} · ${t("exchange.met_who", { kept: m.kept, lost: m.lost })}`,
      foot: (m) => h("div", { class: "actions-bar" },
        m.cut ? h("span", { class: "muted" }, t("exchange.met_cut")) : null,
        live ? h("a", { class: "btn", href: `#/${kind}/${enc(object)}/${enc(m.object_id)}` }, t("exchange.met_open")) : null,
        cmdTag("met-seen", h("button", { type: "button", class: "btn", onclick: () => seen("/" + enc(m.id)) }, t("exchange.met_seen")))),
    }));
  }
  return h("div", { class: "exchange-met" },
    h("h3", null, t("exchange.met_title"), " ", h("span", { class: "badge warn" }, String(plan.met.length))),
    h("p", { class: "muted" }, t("exchange.met_hint")),
    blocks,
    plan.met.length > 1 ? cmdTag("met-seen-all", h("button", { type: "button", class: "btn", onclick: () => seen("") }, t("exchange.met_seen_all"))) : null);
}

// Tugunning saqlangan xatolari (yuboriş va oliş) foydalanuvçi tilida, texnik matn «Batafsil» ostida.
async function exchangeNodeErrors(n) {
  const list = [n.send_error, n.receive_error].filter(Boolean);
  if (!list.length && n.last_error) list.push({ error: n.last_error }); // eski yozuvda sababi yöq
  return Promise.all(list.map(async (e) => {
    const err = await apiError(e);
    const text = e === n.receive_error ? t("exchange.receive_failed", { error: errText(err) }) : errText(err);
    return h("div", { class: "err" }, text, errTech(err));
  }));
}

// Almashuv rejalari (2026-12-07): shu bazaning kodi va raqam prefiksi, tugunlar, sinxronlash, fayl orqali
// yuborish va qabul qilish. Faqat administrator.
// renumbered - tiklangan bazada raqami almaşgan hujjatlar (almaşuv natijasi), bir qatordan.
const renumbered = (res) => (res.renumbered || []).map((x) => `${lbl(metaOf("documents", x.document) || { name: x.document })} ${t("exchange.renumbered", x)}`);

// syncAutoText - tugun qaçon özi sinxronlanadi (api/exchange_auto.go).
function syncAutoText(a) {
  if (!a) return t("exchange.auto_manual");
  const at = a.every ? (a.every % 60 ? t("exchange.auto_every_min", { n: a.every }) : t("exchange.auto_every_hour", { n: a.every / 60 }))
    : a.times ? t("exchange.auto_daily_at", { times: a.times.join(", ") }) : "";
  return [at, a.on_start ? t("exchange.auto_start") : ""].filter(Boolean).join("; ");
}

// syncAutoInput - jadval maydonlari: {el, get}. get: null - faqat tugma bilan.
function syncAutoInput(a) {
  const hours = !!(a && a.every && a.every % 60 === 0);
  const mode = h("select", { "data-auto": "mode" }, [["manual", "exchange.auto_manual"], ["every", "exchange.auto_every"], ["daily", "exchange.auto_daily"]]
    .map(([v, k]) => h("option", { value: v }, t(k))));
  mode.value = a && a.every ? "every" : a && a.times ? "daily" : "manual";
  const num = h("input", { type: "number", min: 1, step: 1, "data-auto": "n", value: a && a.every ? (hours ? a.every / 60 : a.every) : 15 });
  const unit = h("select", { "data-auto": "unit" }, h("option", { value: "1" }, t("exchange.auto_min")), h("option", { value: "60" }, t("exchange.auto_hour")));
  unit.value = hours ? "60" : "1";
  const every = h("span", { class: "auto-every" }, num, " ", unit);
  const times = h("span", { class: "auto-times" });
  const addTime = (v) => {
    const row = h("span", { class: "auto-time" }, h("input", { type: "time", value: v, "data-auto": "time" }),
      h("button", { type: "button", class: "icon-btn", title: t("common.delete"), "aria-label": t("common.delete"), onclick: () => row.remove() }, "✕"));
    times.append(row);
  };
  (a && a.times ? a.times : ["09:00"]).forEach(addTime);
  const daily = h("span", { class: "auto-daily" }, times, h("button", { type: "button", class: "btn", "data-auto": "add", onclick: () => addTime("") }, t("exchange.auto_add_time")));
  const start = h("input", { type: "checkbox", "data-auto": "start", checked: !!(a && a.on_start) });
  const show = () => { every.hidden = mode.value !== "every"; daily.hidden = mode.value !== "daily"; };
  mode.addEventListener("change", show);
  show();
  return {
    el: h("div", { class: "sync-auto" }, h("label", { class: "period" }, t("exchange.auto"), mode), every, daily, h("label", { class: "period" }, start, " ", t("exchange.auto_on_start"))),
    get: () => {
      const out = { on_start: start.checked };
      if (mode.value === "every") {
        const n = Number(num.value) * Number(unit.value);
        if (!Number.isInteger(n) || n < 1 || n > 10080) throw new Error(t("exchange.auto_bad_every"));
        out.every = n;
      }
      if (mode.value === "daily") {
        out.times = [...times.querySelectorAll("input")].map((i) => i.value).filter(Boolean);
        if (!out.times.length) throw new Error(t("exchange.auto_bad_times"));
      }
      return out.every || out.times || out.on_start ? out : null;
    },
  };
}

// openHTTP - sir oçiq tarmoqdan şifrsiz ötadigan manzil: http va uy/ofis tarmoğidagi emas.
function openHTTP(addr) {
  let u;
  try { u = new URL(addr); } catch { return false; }
  return u.protocol === "http:" && !(/^(localhost|127\.|10\.|192\.168\.|169\.254\.|172\.(1[6-9]|2\d|3[01])\.|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.|\[)/.test(u.hostname)
    || !u.hostname.includes(".") || /\.(local|lan|home|internal)$/.test(u.hostname));
}

// linkBox - tugma ostidagi oyna; bittasi oçiladi.
function linkBox(btn, ...kids) {
  const bar = btn.closest(".exchange-link");
  for (const old of bar.querySelectorAll(".link-box")) old.remove();
  const box = h("div", { class: "card link-box" }, ...kids);
  bar.append(box);
  const first = box.querySelector("input, textarea");
  if (first) first.focus();
  return box;
}

// inviteDialog - serverda: ulaniş kodi (api/exchange_link.go). Kod faqat şu yerda, bir marta körinadi.
function inviteDialog(btn, pbase) {
  const local = /^(localhost|127\.|\[::1\])/.test(location.hostname);
  const title = h("input", { name: "title", maxlength: 100, placeholder: t("exchange.invite_title_ph") });
  const url = h("input", { name: "url", size: 32, value: local ? "" : location.origin, placeholder: "http://192.168.1.20:8080" });
  const warn = h("p", { class: "badge warn", hidden: true }, t("exchange.link_http"));
  const check = () => { warn.hidden = !openHTTP(url.value.trim()); };
  url.addEventListener("input", check);
  check();
  linkBox(btn,
    h("h3", null, t("exchange.invite")),
    h("label", { class: "period" }, t("exchange.invite_title"), title),
    h("label", { class: "period" }, t("exchange.invite_url"), url),
    h("p", { class: "muted" }, t("exchange.invite_url_hint")), warn,
    h("button", { type: "button", class: "btn primary", onclick: async () => {
      try {
        const res = await api("POST", pbase + "/invites", { title: title.value, url: url.value });
        const out = h("textarea", { rows: 4, class: "mono", readonly: true, spellcheck: "false", name: "code" });
        out.value = res.code;
        linkBox(btn,
          h("h3", null, res.title),
          res.open ? h("p", null, h("a", { class: "badge warn", href: "#/users" }, t("exchange.invite_no_users"))) : null,
          h("p", null, t("exchange.invite_done", { at: localTime(res.expires) })), out,
          h("div", { class: "form-actions" },
            h("button", { type: "button", class: "btn primary", onclick: async () => {
              try { await navigator.clipboard.writeText(out.value); } catch { out.select(); document.execCommand("copy"); }
              toast(t("report.copied"));
            } }, t("report.copy")),
            h("button", { type: "button", class: "btn", onclick: () => render() }, t("common.close"))));
      } catch (err) { toast(err, "err"); }
    } }, t("exchange.invite_get")));
}

// joinDialog - ikkinçi kompyuterda: kod va bitta savol - bu yerda kerakli maʼlumot bormi.
function joinDialog(btn, reload) {
  const code = h("textarea", { rows: 4, class: "mono", spellcheck: "false", name: "code", placeholder: "IRMOQ1-..." });
  const way = (v, key, on) => h("label", { class: "period" }, h("input", { type: "radio", name: "link-way", value: v, checked: on }), " ", t(key));
  const go = h("button", { type: "button", class: "btn primary" }, t("exchange.join_go"));
  const box = linkBox(btn,
    h("h3", null, t("exchange.join")),
    h("label", { class: "period" }, t("exchange.join_code"), code),
    way("fresh", "exchange.join_fresh", true), way("merge", "exchange.join_merge", false),
    h("p", { class: "muted" }, t("exchange.join_hint")), go);
  go.addEventListener("click", async () => {
    go.disabled = true;
    try {
      const res = await api("POST", "/api/v1/exchange/join", { code: code.value, fresh: box.querySelector("[name=link-way]:checked").value === "fresh" });
      if (res.synced) toast(t("exchange.join_done"));
      else toast(t("exchange.join_later", { error: (await explainError(res.sync_error)).text }), "err");
      reload();
    } catch (err) { toast(err, "err"); go.disabled = false; }
  });
}

async function exchangeView() {
  const data = await api("GET", "/api/v1/exchange");
  const parts = [pageHead(t("exchange.title"), t("exchange.subtitle"))];
  const reload = () => render();
  const pfx = h("input", { value: data.base_prefix || "", size: 4, maxlength: 3, placeholder: "B1" });
  parts.push(h("div", { class: "card" },
    h("label", { class: "period" }, t("exchange.base_prefix"), pfx),
    h("button", { type: "button", class: "btn", onclick: async () => {
      try { await api("PUT", "/api/v1/exchange/base-prefix", { prefix: pfx.value }); toast(t("common.saved")); reload(); } catch (err) { toast(err, "err"); }
    } }, t("common.save")),
    h("p", { class: "muted" }, t("exchange.base_prefix_hint"))));
  for (const plan of data.plans) {
    const errors = new Map(await Promise.all(plan.nodes.map(async (n) => [n, await exchangeNodeErrors(n)])));
    const enc2 = (s) => encodeURIComponent(s);
    const pbase = `/api/v1/exchange/${enc2(plan.name)}`;
    const code = h("input", { value: plan.self.code || "", size: 10, maxlength: 32 });
    const title = h("input", { value: plan.self.title || "", size: 24 });
    const center = h("input", { type: "checkbox", name: "center", checked: !!plan.self.center });
    const metText = (n) => (n ? " " + t("exchange.met_found", { n }) : "");
    const nodeRows = plan.nodes.map((n) => {
      const nbase = `${pbase}/nodes/${enc2(n.code)}`;
      const file = h("input", { type: "file", accept: ".json,application/json", hidden: true });
      file.addEventListener("change", async () => {
        if (!file.files.length) return;
        try {
          const res = await api("POST", nbase + "/import", JSON.parse(await file.files[0].text()));
          toast(t("exchange.imported", { n: res.applied, posted: res.posted }) + (res.skipped ? " " + t("exchange.skipped") : "") + metText(res.met), res.post_errors.length || res.errors.length ? "err" : undefined);
          const lines = [...[...res.errors, ...res.post_errors].map((e) => `${e.document || ""} ${e.number || e.id}: ${e.error}`), ...renumbered(res)];
          if (lines.length) window.alert(lines.join("\n"));
        } catch (err) { toast(err, "err"); }
        reload();
      });
      const dl = (full) => downloadAuthed(nbase + "/export" + (full ? "?full=true" : "")).then(reload).catch((err) => toast(err, "err"));
      return h("tr", null,
        h("td", null, h("b", null, n.code), n.center ? h("span", { class: "badge ok" }, t("exchange.center_badge")) : null, n.title ? h("div", { class: "muted" }, n.title) : null),
        h("td", null, n.url || h("span", { class: "muted" }, t("exchange.file_only"))),
        h("td", { class: "num" }, String(n.pending), n.full_pending ? h("div", { class: "badge warn" }, t("exchange.full_pending")) : null,
          n.restored ? h("div", { class: "badge warn", title: t("exchange.restored_hint", { code: n.code }) }, t("exchange.restored")) : null),
        h("td", null, n.last_sync ? localTime(n.last_sync) : n.last_import ? localTime(n.last_import) : "", errors.get(n),
          n.url ? h("div", { class: "muted sync-when" }, syncAutoText(n.auto), n.next_sync ? h("div", null, t("exchange.next", { at: localTime(n.next_sync) })) : null) : null),
        h("td", { class: "exchange-actions" },
          n.url ? h("button", { type: "button", class: "btn primary", onclick: async (e) => {
            e.target.disabled = true;
            try {
              const res = await api("POST", nbase + "/sync", {});
              const cnt = (list) => list.reduce((a, r) => a + r.applied, 0);
              const perr = [...res.sent, ...res.received].flatMap((r) => [...r.errors, ...r.post_errors]);
              const lines = [...perr.map((x) => `${x.document || ""} ${x.number || x.id}: ${x.error}`), ...[...res.sent, ...res.received].flatMap(renumbered)];
              if (res.busy) lines.unshift((await explainError(res.busy)).text); // hujjat band yoki xabar qabul qilinmadi: özgarişlar navbatda
              if (res.receive_error) lines.splice(res.busy ? 1 : 0, 0, t("exchange.receive_failed", { error: (await explainError(res.receive_error)).text }));
              toast(t("exchange.synced", { sent: cnt(res.sent), received: cnt(res.received) }) + metText(res.received.reduce((a, r) => a + (r.met || 0), 0)), lines.length ? "err" : undefined);
              if (lines.length) window.alert(lines.join("\n"));
            } catch (err) { toast(err, "err"); }
            reload();
          } }, t("exchange.sync")) : null,
          h("button", { type: "button", class: "btn", onclick: () => dl(false) }, t("exchange.export")),
          h("button", { type: "button", class: "btn", onclick: () => file.click() }, t("exchange.import")), file,
          h("button", { type: "button", class: "btn", onclick: () => dl(true) }, t("exchange.export_full")),
          h("button", { type: "button", class: "btn", onclick: () => nodeDialog(n) }, t("users.edit")),
          h("button", { type: "button", class: "btn danger", onclick: async () => {
            if (!window.confirm(t("exchange.delete_confirm", { code: n.code }))) return;
            try { await api("DELETE", nbase); } catch (err) { toast(err, "err"); }
            reload();
          } }, t("common.delete"))));
    });
    const nodeDialog = (n) => {
      const f = { code: h("input", { value: n ? n.code : "", disabled: !!n, maxlength: 32 }), title: h("input", { value: n ? n.title : "" }),
        url: h("input", { value: n ? n.url : "", placeholder: "http://192.168.1.20:8080" }), user: h("input", { value: n ? n.user : "" }),
        password: h("input", { type: "password", autocomplete: "new-password", placeholder: n && n.has_password ? t("exchange.password_keep") : "" }) };
      const auto = syncAutoInput(n ? n.auto : null);
      const box = h("div", { class: "card" },
        h("h3", null, n ? n.code : t("exchange.add_node")),
        ...[["code", "exchange.col_code"], ["title", "exchange.node_title"], ["url", "exchange.col_url"], ["user", "exchange.user"], ["password", "exchange.password"]]
          .filter(([k]) => !(n && n.linked) || k === "title" || k === "url" && n.url) // kod bilan ulangan: kirişi öz kaliti bilan
          .map(([k, lab]) => h("label", { class: "period" }, t(lab), f[k])),
        n && n.linked ? null : h("p", { class: "muted" }, t("exchange.url_hint")),
        n && n.linked && !n.url ? null : auto.el,
        h("button", { type: "button", class: "btn primary", onclick: async () => {
          const c = n ? n.code : f.code.value.trim();
          try {
            await api("PUT", `${pbase}/nodes/${enc2(c)}`, { title: f.title.value, url: f.url.value, user: f.user.value, password: f.password.value, auto: f.url.value.trim() ? auto.get() : null });
            reload();
          } catch (err) { toast(err, "err"); }
        } }, t("common.save")));
      card.append(box);
      f[n ? "title" : "code"].focus();
    };
    const client = plan.nodes.some((n) => n.center); // markazga ulangan baza özi kod bermaydi
    const card = h("div", { class: "card" },
      h("h3", null, lbl(plan), " ", h("span", { class: "muted" }, plan.content.join(", "))),
      h("div", { class: "actions-bar" },
        h("label", { class: "period" }, t("exchange.self_code"), code),
        h("label", { class: "period" }, t("exchange.node_title"), title),
        h("label", { class: "period" }, center, " ", t("exchange.center")),
        h("button", { type: "button", class: "btn", onclick: async () => {
          try { await api("PUT", pbase + "/self", { code: code.value.trim(), title: title.value, center: center.checked }); toast(t("common.saved")); reload(); } catch (err) { toast(err, "err"); }
        } }, t("common.save"))),
      h("p", { class: "muted" }, t("exchange.center_hint")),
      plan.nodes.length && !plan.self.center && (plan.nodes.length > 1 || !plan.nodes[0].center)
        ? h("p", { class: "exchange-nocenter" }, h("span", { class: "badge warn" }, t(plan.nodes.length > 1 ? "err.exchange_no_center" : "exchange.no_center"))) : null,
      nodeRows.length ? h("table", { class: "grid" },
        h("thead", null, h("tr", null, h("th", null, t("exchange.col_code")), h("th", null, t("exchange.col_url")), h("th", null, t("exchange.col_pending")),
          h("th", null, t("exchange.col_last")), h("th", null, ""))),
        h("tbody", null, nodeRows)) : h("p", { class: "muted" }, t("exchange.no_nodes")),
      h("button", { type: "button", class: "btn", onclick: () => nodeDialog(null) }, t("exchange.add_node")),
      await metBlock(plan, pbase, reload));
    card.querySelector("h3").after(h("div", { class: "exchange-link" },
      client ? null : cmdTag("link-invite", h("button", { type: "button", class: "btn primary", onclick: (e) => inviteDialog(e.target, pbase) }, t("exchange.invite"))),
      plan.nodes.length ? null : cmdTag("link-join", h("button", { type: "button", class: "btn", onclick: (e) => joinDialog(e.target, reload) }, t("exchange.join"))),
      plan.invites.map((i) => h("div", { class: "muted", "data-invite": i.id }, t("exchange.invite_open", { title: i.title, at: localTime(i.expires) }), " ",
        h("button", { type: "button", class: "btn", onclick: async () => {
          try { await api("DELETE", `${pbase}/invites/${enc2(i.id)}`); } catch (err) { toast(err, "err"); }
          reload();
        } }, t("common.cancel"))))));
    parts.push(card);
  }
  return h("div", null, parts);
}

// ---------------------------------------------------------------------------
// Platformaning o'rnatilgan "Настройки" bo'limi (2026-12-12; 1C УК "Настройки" andozasi). Har konfiguratsiyada
// o'zi bo'ladi, bo'limlar ro'yxatida eng oxirida. Tizim sahifalari ustunlarga ajratilgan: Настройки, Персональные,
// Администрирование, Интеграции, Аналитика, Сервис. Konfiguratsiya muallifining `Settings` nomli bo'limi alohida
// chiqmaydi - uning guruhlari shu bo'limga ustun bo'lib qo'shiladi. Yuqoridagi "Система" menyusida faqat shaxsiy
// sozlamalar, yordam va til qoladi.
// ---------------------------------------------------------------------------
const SETTINGS_SUB = "__settings";
const isAuthorSettings = (s) => String(s.name || "").toLowerCase() === "settings";
// Shu bo'limga tegishli tizim sahifalari (chap menyuda "Настройки" belgilanadi).
const SETTINGS_ROUTES = new Set(["settings", "allcatalogs", "features", "query", "constants", "stages", "approvals", "users", "lockdate", "ai", "onec",
  "outbox", "telegram", "phone", "phone-calls", "datasets", "bi", "http-endpoints", "mailboxes", "exchange", "repost", "backups", "exports", "update", "help", "trash", "jobs", "account"]);

const sysLink = (path, key) => h("a", { href: "#/" + path, "data-key": `${path}/undefined` }, t(key));

// settingsColumns - ustunlar: {key, title, links}. Bo'sh ustun tashlanadi.
function settingsColumns() {
  const me = state.meta.me || {};
  const m = state.meta;
  const cols = [];
  const col = (key, title, links) => { links = links.filter(Boolean); if (links.length) cols.push({ key, title, links }); };
  // Muallifning Settings bo'limi guruhlari (ruxsat va menyu sozlamasi bo'yicha).
  const nv = navLayer();
  for (const s of (m.subsystems || []).filter(isAuthorSettings)) {
    for (const g of s.groups || []) {
      const items = g.items.filter((it) => objVisible(it.kind, it.name) && !nv.hidden.has(`${it.kind}/${it.name}`));
      col(`author/${g.name}`, g.title || lbl(g), items.map((it) =>
        h("a", { href: objHref(it.kind, it.name), "data-key": `${it.kind}/${it.name}` }, icon(KIND_ICON[it.kind] || "box"), h("span", null, objLabel(it.kind, it.name)))));
    }
  }
  col("settings", t("settings.col_settings"), [
    me.admin && (m.features || []).length ? sysLink("features", "settings.features") : null,
    (m.constants || []).length ? sysLink("constants", "settings.common") : null,
    (m.catalogs || []).length ? sysLink("allcatalogs", "settings.all_catalogs") : null,
  ]);
  col("personal", t("settings.col_personal"), [
    me.auth_enabled ? sysLink("account", "nav.account") : null,
    appearanceLink(),
    (m.subsystems || []).length ? h("a", { href: "#", onclick: (e) => { e.preventDefault(); navSetupDialog(); } }, t("navset.title")) : null,
  ]);
  col("admin", t("settings.col_admin"), [
    me.admin ? sysLink("users", "nav.users") : null,
    me.admin ? sysLink("branding", "nav.branding") : null,
    me.admin ? sysLink("lockdate", "nav.lock_date") : null,
    me.admin ? sysLink("backups", "nav.backups") : null,
    me.admin ? sysLink("update", "nav.update") : null,
    me.admin ? sysLink("bulkpost", "nav.bulkpost") : null,
    me.admin ? sysLink("repost", "nav.repost") : null,
    me.admin ? sysLink("trash", "nav.trash") : null,
    me.admin && m.scheduled_jobs ? sysLink("jobs", "nav.jobs") : null,
    me.admin && m.configurator ? h("a", { href: "/configurator", target: "_blank" }, t("nav.configurator")) : null,
    me.admin && m.configurator ? sysLink("ext-files", "nav.ext_files") : null,
  ]);
  col("integrations", t("settings.col_integrations"), [
    me.admin && (m.onec_sources || []).length ? sysLink("onec", "nav.onec") : null,
    me.admin && (m.exchange_plans || []).length ? sysLink("exchange", "nav.exchange") : null,
    me.admin && (m.telegram_bots || []).length ? sysLink("telegram", "nav.telegram") : null,
    me.admin && (m.phone_lines || []).length ? sysLink("phone", "nav.phone") : null,
    me.phone_calls && (m.phone_lines || []).length ? sysLink("phone-calls", "nav.phone_calls") : null,
    me.admin && (m.outbox_endpoints || []).length ? sysLink("outbox", "nav.outbox") : null,
    me.admin && (m.http_endpoints || []).length ? sysLink("http-endpoints", "nav.http_endpoints") : null,
    me.admin && (m.mailboxes || []).length ? sysLink("mailboxes", "nav.mailboxes") : null,
    me.admin ? sysLink("ai", "nav.ai") : null,
  ]);
  col("analytics", t("settings.col_analytics"), [
    me.query !== false ? sysLink("query", "nav.query") : null,
    (m.datasets || []).length ? sysLink("bi", "nav.bi_catalog") : null,
    me.admin && (m.datasets || []).length ? sysLink("datasets", "nav.datasets") : null,
    (m.reports || []).length ? sysLink("exports", "nav.exports") : null,
  ]);
  col("service", t("nav.service"), [
    (m.documents || []).some((d) => d.state_route) ? sysLink("stages", "nav.stages") : null,
    (m.documents || []).some((d) => d.approval) ? sysLink("approvals", "nav.approvals") : null,
    m.help_index || (m.help || []).length ? sysLink("help", "nav.help") : null,
  ]);
  return cols;
}

// systemLinks - yuqoridagi "Система" menyusi: shaxsiy sozlamalar va yordam (til - langMenuBlock, alohida).
function systemLinks() {
  const me = state.meta.me || {};
  const m = state.meta;
  return [
    h("a", { href: "#/settings", "data-key": "settings/undefined" }, t("nav.settings")),
    appearanceLink(),
    me.auth_enabled ? sysLink("account", "nav.account") : null,
    m.help_index || (m.help || []).length ? sysLink("help", "nav.help") : null,
    reportLink(),
    aboutLink(),
  ].filter(Boolean);
}

// settingsSection - chap menyudagi o'rnatilgan "Настройки" bo'limi (har doim oxirida, yashirib bo'lmaydi).
// block/flatBlock - buildNav ichidagi blok chizuvchilari (yig'iladigan / popover ustuni).
function settingsSection(popover, block, flatBlock, keepPop) {
  const s = { name: SETTINGS_SUB, title: t("nav.settings"), icon: "settings" };
  const head = h("a", { href: "#/settings", class: "nav-section", "data-sub": SETTINGS_SUB, "data-key": "settings/undefined" }, icon("settings"), h("span", null, s.title));
  const body = (flat) => settingsColumns().flatMap((c) => (flat ? flatBlock : block)(`${SETTINGS_SUB}/${c.key}`, c.title, c.links, false));
  if (popover) {
    const open = (focus) => openNavPopover(s, head, () => body(true), focus);
    head.addEventListener("click", (e) => { e.preventDefault(); open(true); });
    if (keepPop === SETTINGS_SUB) queueMicrotask(() => open(false));
    return [head];
  }
  return state.sub === SETTINGS_SUB ? [head, h("div", { class: "nav-section-body" }, body(false))] : [head];
}

// Dastur nomi va oyna sarlavhasi (2026-12-16, administrator sozlamasi `settings/shared/ui/branding`):
// {window_title, app_name, hide_app_name}. Oyna sarlavhasi standarti - "IrmoqDev"; yuqoridagi nom - sozlamadagi
// yoki app.yaml sinonimi, yashirilsa faqat belgi qoladi.
const DEFAULT_WINDOW_TITLE = "IrmoqDev";
function windowTitle() {
  const b = uiPrefs.branding || {};
  return (b.window_title || "").trim() || DEFAULT_WINDOW_TITLE;
}
function applyBranding(brand, app) {
  const b = uiPrefs.branding || {};
  const name = (b.app_name || "").trim() || (app ? lbl(app) : "IRMOQ");
  brand.textContent = b.hide_app_name ? "" : name;
  brand.classList.toggle("name-hidden", !!b.hide_app_name);
  brand.setAttribute("aria-label", name);
  const title = windowTitle();
  document.title = title;
  // WebView2 oynasi sarlavhasi document.title dan olinmaydi - dastur bergan funksiya orqali (standalone).
  if (typeof window.irmoqSetWindowTitle === "function") {
    try { window.irmoqSetWindowTitle(title); } catch (err) { /* eski dastur */ }
  }
}
async function brandingView() {
  const b = (await api("GET", "/api/v1/settings/shared/ui/branding")) || {};
  const app = state.meta.app;
  const winTitle = h("input", { type: "text", maxlength: 100, value: b.window_title || "", placeholder: DEFAULT_WINDOW_TITLE });
  const appName = h("input", { type: "text", maxlength: 100, value: b.app_name || "", placeholder: app ? lbl(app) : "IRMOQ" });
  const hide = h("input", { type: "checkbox", checked: !!b.hide_app_name });
  const sync = () => { appName.disabled = hide.checked; };
  hide.addEventListener("change", sync);
  sync();
  const slot = h("div");
  const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
  save.addEventListener("click", () => act(slot, [save], async () => {
    const body = {};
    if (winTitle.value.trim()) body.window_title = winTitle.value.trim();
    if (appName.value.trim()) body.app_name = appName.value.trim();
    if (hide.checked) body.hide_app_name = true;
    await api("PUT", "/api/v1/settings/shared/ui/branding", body);
    uiPrefs.branding = body;
    buildNav();
    toast(t("common.saved"));
  }));
  return h("div", null,
    pageHead(t("nav.branding"), t("const.kicker")),
    slot,
    h("section", { class: "card" },
      h("p", { class: "muted" }, t("branding.hint")),
      formGrid([
        [t("branding.window_title"), winTitle],
        [t("branding.app_name"), appName],
        [t("branding.hide_app_name"), hide],
      ]),
      h("div", { class: "form-actions" }, save)));
}

// settingsView - "Настройки" sahifasi (1C УК kabi ustunlar) va qidiruv.
function settingsView() {
  const cols = settingsColumns();
  const grid = h("div", { class: "settings-grid" }, cols.map((c) =>
    h("div", { class: "settings-col" }, h("h3", null, c.title), h("div", { class: "settings-links" }, c.links))));
  const search = h("input", { type: "search", placeholder: t("settings.search"), class: "settings-search" });
  search.addEventListener("input", () => {
    const q = search.value.trim().toLowerCase();
    for (const c of grid.querySelectorAll(".settings-col")) {
      let any = false;
      for (const a of c.querySelectorAll(".settings-links a")) {
        const on = !q || a.textContent.toLowerCase().includes(q);
        a.hidden = !on;
        any = any || on;
      }
      c.hidden = !any;
    }
  });
  return h("div", null, pageHead(t("nav.settings"), ""), h("div", { class: "settings-toolbar" }, search), grid);
}

// featuresView - "Еще больше возможностей" (2026-12-12; funksional opsiyalar, metadata/features.go): chapda bo'limlar,
// o'ngda belgilash katakchalari va "?" yordami. Belgi bosilganda konstanta saqlanadi va menyu/formalar qayta quriladi.
async function featuresView() {
  const st = await api("GET", "/api/v1/constants");
  const feats = state.meta.features || [];
  const secTitle = (sec) => (sec ? valLbl(state.meta.feature_sections || {}, sec) : t("features.general"));
  const sections = [...new Set(feats.map((f) => f.section || ""))];
  let cur = state.featuresSection !== undefined && sections.includes(state.featuresSection) ? state.featuresSection : sections[0];
  const left = h("div", { class: "features-sections" });
  const right = h("div", { class: "features-body" });
  const slot = h("div");
  const search = h("input", { type: "search", class: "settings-search", placeholder: t("features.search") });
  const save = async (f, box) => {
    box.disabled = true;
    try {
      const res = await api("PUT", "/api/v1/constants", { values: { [f.name]: box.checked }, version: st.version });
      st.version = res.version;
      f.value = box.checked;
      await reloadMeta();
      toast(t("features.saved"));
    } catch (err) {
      box.checked = !box.checked;
      setError(slot, err);
    }
    box.disabled = false;
  };
  const row = (f) => {
    const box = h("input", { type: "checkbox", checked: !!f.value, disabled: !(state.meta.me || {}).admin });
    box.addEventListener("change", () => save(f, box));
    const helpText = lbl({ synonyms: f.help, name: "" });
    const tip = helpText ? h("p", { class: "features-help muted", hidden: true }, helpText) : null;
    const q = helpText ? h("button", { type: "button", class: "features-q", title: helpText, "aria-label": t("nav.help") }, "?") : null;
    if (q) q.addEventListener("click", () => { tip.hidden = !tip.hidden; });
    return h("div", { class: "features-row" }, h("label", null, box, h("span", null, lbl(f))), q, tip);
  };
  const draw = () => {
    const needle = search.value.trim().toLowerCase();
    left.replaceChildren(...sections.map((sec) => {
      const groups = [...new Set(feats.filter((f) => (f.section || "") === sec).map((f) => lbl({ synonyms: f.group, name: "" })).filter(Boolean))];
      const a = h("button", { type: "button", class: "features-sec" + (sec === cur && !needle ? " active" : "") },
        h("b", null, secTitle(sec)), groups.length ? h("small", { class: "muted" }, groups.join(" • ")) : null);
      a.addEventListener("click", () => { cur = sec; state.featuresSection = sec; search.value = ""; draw(); });
      return a;
    }));
    const list = feats.filter((f) => (needle ? lbl(f).toLowerCase().includes(needle) : (f.section || "") === cur));
    const byGroup = new Map();
    for (const f of list) {
      const g = needle ? secTitle(f.section || "") : lbl({ synonyms: f.group, name: "" });
      if (!byGroup.has(g)) byGroup.set(g, []);
      byGroup.get(g).push(f);
    }
    right.replaceChildren(...[...byGroup].map(([g, fs]) => h("div", { class: "features-group" }, g ? h("h3", null, g) : null, fs.map(row))),
      list.length ? "" : h("p", { class: "muted" }, t("features.none")));
  };
  search.addEventListener("input", draw);
  draw();
  return h("div", null, pageHead(t("settings.features"), t("nav.settings")), slot,
    h("div", { class: "settings-toolbar" }, search), h("div", { class: "features-layout" }, left, right));
}

// reloadMeta - sxema özgargach (taşqi fayl, opsiya) metadata va menyu qayta olinadi.
async function reloadMeta() {
  state.meta = await loadMeta();
  showChartNotice();
  buildNav();
  markActiveNav();
}

// configCall - konfiguratsiyani almaştiradigan sörov (taşqi fayl, BI naşri). reload_unfinished: yangi sxema amalda, faqat oxirgi
// qadamlar qolgan - oyna yangisini körsatadi, xato esa baribir aytiladi.
async function configCall(method, path, body, after) {
  let res, unfinished = null;
  try {
    res = await api(method, path, body);
  } catch (err) {
    if (err.code !== "reload_unfinished") throw err;
    unfinished = err;
  }
  await reloadMeta();
  if (!unfinished) return res;
  await after();
  throw unfinished;
}

// extFilesView - taşqi kontur (B55, 2026-12-16): mijozga xos hisobot, işlov va bosma şakl fayllari (external/).
// Fayl tanlanadi (.yaml) yoki matn qöyiladi; server sxemani tekşiradi va darhol qöllaydi.
async function extFilesView() {
  const slot = h("div");
  const list = h("div");
  const kindLabel = (x) => (x.kind === "document_extension" ? t("ext.kind_print", { doc: x.extends || "" }) : t("ext.kind_" + x.kind));
  const draw = async () => {
    const rows = await api("GET", "/api/v1/ext-files");
    list.replaceChildren(rows.length ? table([
      { label: t("ext.col_file"), value: (x) => x.file },
      { label: t("ext.col_kind"), value: (x) => kindLabel(x) },
      { label: t("ext.col_state"), value: (x) => (x.enabled ? t("ext.enabled") : t("ext.disabled")) },
      { label: "", value: (x) => h("span", { class: "inline" },
        h("button", { type: "button", class: "btn small", onclick: () => act(slot, [], async () => {
          await configCall("POST", `/api/v1/ext-files/${enc(x.file)}/enabled`, { enabled: !x.enabled }, draw);
          await draw();
        }) }, x.enabled ? t("ext.disable") : t("ext.enable")),
        h("a", { class: "btn small", href: `/api/v1/ext-files/${enc(x.file)}`, onclick: (e) => { e.preventDefault(); downloadAuthed(`/api/v1/ext-files/${enc(x.file)}`).catch((err) => toast(err, "err")); } }, t("ext.download")),
        h("button", { type: "button", class: "btn small danger", onclick: () => {
          if (!window.confirm(t("ext.delete_confirm", { file: x.file }))) return;
          act(slot, [], async () => { await configCall("DELETE", `/api/v1/ext-files/${enc(x.file)}`, undefined, draw); await draw(); });
        } }, t("common.delete"))) },
    ], rows) : h("p", { class: "muted" }, t("ext.none")));
  };
  const fileInp = h("input", { type: "file", accept: ".yaml,.yml" });
  const text = h("textarea", { rows: 10, class: "mono", placeholder: "kind: report\nname: ...\nquery: |\n  SELECT ..." });
  fileInp.addEventListener("change", async () => { const f = fileInp.files[0]; if (f) text.value = await f.text(); });
  const upload = h("button", { type: "button", class: "btn primary", onclick: () => act(slot, [upload], async () => {
    if (!text.value.trim()) return;
    const res = await configCall("POST", "/api/v1/ext-files", { content: text.value }, draw);
    toast(t("ext.saved", { file: res.file }));
    text.value = ""; fileInp.value = "";
    await draw();
  }) }, t("ext.upload"));
  await draw();
  return h("div", null, pageHead(t("nav.ext_files"), t("nav.settings")),
    h("p", { class: "muted" }, t("ext.hint")), slot,
    h("section", { class: "card" }, list),
    h("section", { class: "card" }, h("h2", null, t("ext.add")), h("div", { class: "form-actions" }, fileInp), text, h("div", { class: "form-actions" }, upload)));
}

// allCatalogsView - "Все справочники": foydalanuvchi ko'ra oladigan barcha ma'lumotnomalar, alifbo tartibida.
function allCatalogsView() {
  const items = (state.meta.catalogs || []).map((c) => ({ name: c.name, label: lbl(c) })).sort((a, b) => a.label.localeCompare(b.label));
  return h("div", null, pageHead(t("settings.all_catalogs"), t("nav.settings")),
    h("div", { class: "card settings-catalogs" }, items.map((c) =>
      h("a", { href: objHref("catalog", c.name) }, icon(KIND_ICON.catalog || "book"), h("span", null, c.label)))));
}
// "Внешний вид" (2026-12-06): rang sxemasi va hujjat tugmalari joyi - hamma foydalanuvchiga.
function appearanceLink() {
  return h("a", { href: "#", onclick: (e) => { e.preventDefault(); showAppearance(); } }, t("appearance.title"));
}

// Swatch ranglari - style.css dagi sxemalar bilan bir xil (ko'rsatish uchun).
const SCHEME_SWATCH = {
  "daftar": ["#1d5fb8", "#1f2833", "#fff2b8"],
  "default": ["#4f46e5", "#ffffff", "#f4f6fb"],
  "1c-taxi": ["#fbd33a", "#fdf3c8", "#efefef"],
  "emerald": ["#059669", "#ffffff", "#f6fbf8"],
  "graphite": ["#374151", "#111827", "#1f2937"],
  "ocean": ["#0e7490", "#ffffff", "#f3fafc"],
};

// showAppearance - "Внешний вид": rang sxemasi darhol (F5'siz) qo'llanadi, "Отмена" eski holatga qaytaradi.
// Foydalanuvchi o'zi uchun saqlaydi; administrator "Для всех" qatlamida hamma uchun standartni belgilaydi
// (foydalanuvchining o'z tanlovi bo'lsa, u ustun).
const NUM_KEYS = ["number_group", "number_decimal", "number_zeros"];
function showAppearance() {
  const me = state.meta.me || {};
  const ui = state.meta.ui || {};
  const themes = ui.themes || ["default"];
  const positions = ui.form_actions_values || ["panel", "bottom", "top", "both"];
  let layer = "user";
  const before = uiPrefs.theme;
  const beforeDensity = uiPrefs.density;
  const densities = ui.densities || ["normal", "compact"];
  const draft = {};
  const load = () => {
    const src = layer === "user" ? uiPrefs.user : uiPrefs.shared;
    draft.theme = src.theme || "";
    draft.form_actions = src.form_actions || "";
    draft.density = src.density || "";
    for (const k of NUM_KEYS) draft[k] = src[k] || "";
  };
  // Sonlar namunasi (2026-12-07): tanlov (yoki quyi qatlam) bilan "1 234 567,50" va "590 000".
  const numSample = () => {
    const keep = uiPrefs.number;
    const eff = (k, def) => draft[k] || (layer === "user" ? uiPrefs.shared[k] : "") || ui[k] || def;
    uiPrefs.number = { group: eff("number_group", ""), decimal: eff("number_decimal", ""), zeros: eff("number_zeros", "hide") };
    const out = [fmtDec("1234567.50"), fmtDec("590000.00"), fmtDec("-2.500")].join("    ");
    uiPrefs.number = keep;
    return out;
  };
  // Oldindan ko'rish: shu qatlam tanlovi bo'lmasa - quyi qatlamdan keladigan qiymat.
  const preview = () => {
    const base = layer === "user" ? (uiPrefs.shared.theme || ui.theme) : ui.theme;
    applyScheme(draft.theme || base || "daftar");
    const dbase = layer === "user" ? (uiPrefs.shared.density || ui.density) : ui.density;
    applyDensity(draft.density || dbase || "normal");
  };
  const close = (restore) => {
    if (restore) { applyScheme(before); applyDensity(beforeDensity); }
    overlay.remove();
    document.removeEventListener("keydown", onKey);
  };
  const onKey = (e) => { if (e.key === "Escape") close(true); };
  const slot = h("div");
  const tabs = h("div", { class: "seg" });
  const body = h("div");
  const sample = h("div", { class: "num-fmt-sample" });
  const draw = () => {
    tabs.replaceChildren(...[["user", t("appearance.mine")], ...(me.admin ? [["shared", t("navset.all")]] : [])].map(([k, title]) =>
      h("button", { type: "button", class: "seg-btn" + (k === layer ? " active" : ""), onclick: () => { layer = k; load(); preview(); draw(); } }, title)));
    const inherit = t(layer === "user" ? "appearance.inherit_admin" : "appearance.inherit_schema");
    const schemeBtn = (name, title) => h("button", {
      type: "button", class: "scheme-opt" + (draft.theme === name ? " on" : ""), "aria-pressed": draft.theme === name ? "true" : "false",
      onclick: () => { draft.theme = name; preview(); draw(); },
    }, name ? h("span", { class: "scheme-sw" }, (SCHEME_SWATCH[name] || []).map((c) => h("i", { style: `background:${c}` }))) : null, h("span", null, title));
    const numSelect = (key, values, title) => {
      const def = key === "number_zeros" ? inherit : t("appearance.num_lang");
      const sel = h("select", null, h("option", { value: "", selected: !draft[key] }, def),
        values.map((v) => h("option", { value: v, selected: draft[key] === v }, t(`appearance.${key}_${v}`))));
      sel.addEventListener("change", () => { draft[key] = sel.value; sample.textContent = numSample(); });
      return h("label", { class: "num-fmt-opt" }, h("span", { class: "muted small" }, title), sel);
    };
    const radio = (value, title, key = "form_actions") => {
      const r = h("input", { type: "radio", name: key, value, checked: draft[key] === value });
      r.addEventListener("change", () => { draft[key] = value; if (key === "density") preview(); });
      return h("label", null, r, " ", title);
    };
    body.replaceChildren(
      h("fieldset", null, h("legend", null, t("appearance.scheme")),
        h("div", { class: "scheme-list" }, schemeBtn("", inherit), themes.map((n) => schemeBtn(n, t("appearance.scheme_" + n))))),
      h("fieldset", null, h("legend", null, t("appearance.density")),
        h("div", { class: "radio-row" }, radio("", inherit, "density"), densities.map((v) => radio(v, t("appearance.density_" + v), "density")))),
      h("fieldset", null, h("legend", null, t("appearance.form_actions")),
        h("div", { class: "radio-row" }, radio("", inherit), positions.map((v) => radio(v, t("appearance.fa_" + v))))),
      h("fieldset", null, h("legend", null, t("appearance.numbers")),
        h("div", { class: "num-fmt-row" },
          numSelect("number_group", ui.number_groups || [], t("appearance.num_group")),
          numSelect("number_decimal", ui.number_decimals || [], t("appearance.num_decimal")),
          numSelect("number_zeros", ui.number_zeros_values || [], t("appearance.num_zeros"))),
        sample),
      h("p", { class: "muted small" }, t("appearance.mode_hint")));
    sample.textContent = numSample();
  };
  const save = h("button", { type: "button", class: "btn primary" }, t("common.save"));
  save.addEventListener("click", () => act(slot, [save], async () => {
    const scope = layer === "user" ? "user" : "shared";
    const theme = draft.theme ? { theme: draft.theme } : {};
    const fa = draft.form_actions ? { form_actions: draft.form_actions } : {};
    await api("PUT", `/api/v1/settings/${scope}/ui/theme`, theme);
    await api("PUT", `/api/v1/settings/${scope}/ui/form_actions`, fa);
    const dens = draft.density ? { density: draft.density } : {};
    await api("PUT", `/api/v1/settings/${scope}/ui/density`, dens);
    const num = {};
    if (draft.number_group) num.group = draft.number_group;
    if (draft.number_decimal) num.decimal = draft.number_decimal;
    if (draft.number_zeros) num.zeros = draft.number_zeros;
    await api("PUT", `/api/v1/settings/${scope}/ui/number`, num);
    const numKeys = { number_group: num.group, number_decimal: num.decimal, number_zeros: num.zeros };
    if (layer === "user") uiPrefs.user = { ...theme, ...fa, ...dens, ...numKeys }; else uiPrefs.shared = { ...theme, ...fa, ...dens, ...numKeys };
    effectiveUI();
    close(false);
    toast(t("common.saved"));
    render(); // tugmalar joyi va sonlar ko'rinishi ochiq sahifada darhol
  }));
  load();
  draw();
  const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(true); } },
    h("div", { class: "card appearance-dialog" },
      h("div", { class: "card-head" }, h("h2", null, t("appearance.title")), h("button", { type: "button", class: "icon-btn", onclick: () => close(true) }, "\u2715")),
      tabs, slot, body,
      h("div", { class: "form-actions" }, save, h("span", { class: "spacer" }), h("button", { type: "button", class: "btn", onclick: () => close(true) }, t("common.cancel")))));
  document.addEventListener("keydown", onKey);
  document.body.append(overlay);
}

// mirrorBar - hujjat tugmalari panelining ikkinchi nusxasi (form_actions: both): har tugma asl tugmani bosadi,
// shuning uchun mantiq bitta joyda qoladi; issiq tugmalar (Ctrl+S) faqat aslida.
function mirrorBar(bar) {
  const copy = bar.cloneNode(false);
  copy.classList.add("top-actions");
  for (const n of bar.childNodes) {
    const c = n.cloneNode(true);
    if (c.nodeType === 1) {
      c.removeAttribute("data-hotkey");
      if (n.tagName === "BUTTON") {
        c.addEventListener("click", (e) => { e.preventDefault(); n.click(); });
        new MutationObserver(() => { c.disabled = n.disabled; c.textContent = n.textContent; }).observe(n, { attributes: true, childList: true, characterData: true, subtree: true });
      }
    }
    copy.append(c);
  }
  return copy;
}

// showWhenLong - pastki tugmalar qatori (form_actions: both) faqat hujjat ekranga siğmaganda körinadi (2026-12-26):
// qisqa hujjatda u tepadagining takrori edi. Ölçov - qator oldidagi belgining sahifadagi joyi: u qator körinişiga
// bog'liq emas, şuning uçun miltillaş yöq. Yaşirin qatordagi issiq tugmalar işlayveradi (click()).
function showWhenLong(bar, form) {
  const mark = h("div", { "aria-hidden": "true" });
  bar.before(mark);
  bar.hidden = true;
  const fit = () => {
    if (!form.isConnected) { ro.disconnect(); window.removeEventListener("resize", later); return; }
    bar.hidden = mark.getBoundingClientRect().top + window.scrollY <= window.innerHeight;
  };
  const later = () => requestAnimationFrame(fit); // kuzatuvçi içida ölçamni özgartirmaslik uçun
  const ro = new ResizeObserver(later);
  ro.observe(form);
  window.addEventListener("resize", later);
}

// "Сообщить об ошибке" (B47): hamma foydalanuvchiga.
function reportLink() {
  return h("a", { href: "#/bugreport", "data-key": "bugreport/undefined" }, t("nav.report"));
}

// "Dastur haqida" (B44, 1C "О программе"): hamma foydalanuvchiga ko'rinadi.
function aboutLink() {
  return h("a", { href: "#", onclick: (e) => { e.preventDefault(); showAbout(); } }, t("nav.about"));
}

// appShortName - dastur sarlavhasining qisqa qismi (" - " dan oldin): yuqori paneldagi "Savdo 1.0.0" uchun.
function appShortName() {
  const a = state.meta.about && state.meta.about.app;
  const full = a && a.title ? lbl({ synonyms: a.title }) : "";
  return full.split(/\s+[\u2014\u2013-]\s+/)[0];
}

function showAbout() {
  const ab = state.meta.about || {};
  const app = ab.app || {};
  const title = app.title ? lbl({ synonyms: app.title }) : "IRMOQ";
  const edition = app.edition ? lbl({ synonyms: app.edition }) : "";
  const cfg = [title, edition].filter(Boolean).join(", ") + (app.version ? ` (${app.version})` : "");
  const row = (label, value) => (value ? h("div", { class: "about-row" }, h("span", { class: "muted" }, label), h("span", null, value)) : null);
  const lang = (i18n.languages || []).find((l) => l.tag === i18n.lang);
  const mode = ab.backend === "sqlite" ? t("about.mode_file") : ab.backend === "postgres" ? t("about.mode_server") : "";
  const site = app.website ? h("a", { href: app.website, target: "_blank", rel: "noopener noreferrer" }, app.website) : null;
  const close = () => { overlay.remove(); document.removeEventListener("keydown", onKey); };
  const onKey = (e) => { if (e.key === "Escape" || e.key === "Enter") close(); };
  const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
    h("div", { class: "card about-dialog", role: "dialog", "aria-modal": "true" },
      h("div", { class: "card-head" }, h("h2", null, t("nav.about")), h("button", { type: "button", class: "icon-btn", onclick: close }, "✕")),
      // Ishlab chiqaruvchi logotipi (app.yaml logo:) - oq plitkada, qorong'i mavzuda ham ko'rinadi.
      app.logo ? h("div", { class: "about-logo" }, h("img", { src: "/api/v1/app/logo", alt: app.vendor || "" })) : null,
      row(t("about.config"), cfg),
      row(t("about.vendor"), app.vendor),
      app.copyright ? h("p", { class: "muted small about-copy" }, app.copyright) : null,
      site ? h("div", { class: "about-row" }, h("span", { class: "muted" }, t("about.website")), site) : null,
      row(t("about.support"), app.support),
      h("hr"),
      row(t("about.platform"), `${ab.platform || "IRMOQ"} ${ab.platform_version || ""}`.trim()),
      row(t("about.schema"), String(ab.schema_version || "").slice(0, 12)),
      row(t("about.mode"), mode),
      row(t("about.db_path"), ab.db_path),
      row(t("about.user"), ab.auth_enabled ? ab.user : ""),
      row(t("about.lang"), lang ? lang.name : i18n.lang),
      h("div", { class: "form-actions" }, h("span", { class: "spacer" }), h("button", { type: "button", class: "btn primary", onclick: close }, t("about.ok")))));
  document.addEventListener("keydown", onKey);
  document.body.append(overlay);
  overlay.querySelector(".btn.primary").focus();
}

function buildNav() {
  // Ochiq "Меню функций" paneli: jonli yangilanishda (render) sahifa manzili o'zgarmagan bo'lsa qayta ochiladi.
  const keepPop = navPop && navPop.hash === location.hash ? navPop.name : null;
  closeNavPopover();
  const me = state.meta.me || {};
  const $tabs = document.getElementById("tabs");
  const sysWrap = document.getElementById("sys-wrap");
  const app = state.meta.app;
  const brand = document.getElementById("brand");
  applyBranding(brand, app);
  // Dastur belgisi (app.yaml icon:) - IRMOQ gradient belgisi o'rniga (B44).
  const appIcon = state.meta.about && state.meta.about.app && state.meta.about.app.icon;
  brand.classList.toggle("has-icon", !!appIcon);
  if (appIcon) brand.prepend(h("img", { class: "brand-icon", src: "/api/v1/app/icon", alt: "" }));

  // Ikkinchi qator (1C uslubi, 2026-12-01): "Главная" + ochiq formalar yorliqlari (render) + masshtab.
  const homeTab = document.getElementById("home-tab");
  homeTab.replaceChildren(icon("home"), h("span", null, t("nav.home")));
  homeTab.title = t("nav.home");
  $tabs.hidden = false;
  sysWrap.hidden = false;

  // Kassir ekrani (O178): `pos:` li hujjat turgan bölimda tepada. Sotuvçi kun böyi şu ekranda işlaydi.
  const posLinks = (items) => {
    const docs = (state.meta.documents || []).filter((d) => d.pos && d.can_write !== false && d.can_create !== false && items.some((it) => it.kind === "document" && it.name === d.name));
    return docs.map((d) => h("a", { href: objHref("pos", d.name), "data-key": `pos/${d.name}`, class: "nav-important" }, icon("cash"),
      h("span", null, docs.length > 1 ? `${t("pos.open_screen")}: ${lbl(d)}` : t("pos.open_screen"))));
  };
  if (!(state.meta.subsystems || []).length) {
    // Tekis menyu (podsistemasiz sxemalar): obyekt guruhlari va oxirida o'rnatilgan "Настройки".
    document.body.classList.remove("with-subsystems");
    document.getElementById("sys-menu").replaceChildren(...systemLinks(), langMenuBlock());
    const links = posLinks((state.meta.documents || []).map((d) => ({ kind: "document", name: d.name })));
    for (const [group, kind, title] of GROUPS) {
      if (!state.meta[group].length) continue;
      links.push(h("div", { class: "nav-group" }, t(title)));
      for (const it of state.meta[group]) {
        links.push(h("a", { href: `#/${kind}/${enc(it.name)}`, "data-key": `${kind}/${it.name}` }, lbl(it)));
      }
    }
    links.push(h("a", { href: "#/settings", class: "nav-section", "data-key": "settings/undefined" }, icon("settings"), h("span", null, t("nav.settings"))));
    $nav.replaceChildren(...links);
    return;
  }

  document.body.classList.add("with-subsystems");
  const subs = visibleSubsystems();

  // Tizim menyusi (o'ngda): tizim sahifalari va til.
  document.getElementById("sys-menu").replaceChildren(...systemLinks(), langMenuBlock());

  // Chap panel: joriy bo'lim (bosh sahifada — barcha bo'limlar guruhlari).
  // Yig'ilganlik localStorage'da: odatda ochiq guruhlar uchun "yopilganlar", odatda yopiq ("См. также") uchun "ochilganlar".
  const collapsed = new Set(JSON.parse(localStorage.getItem("irmoq_nav_collapsed") || "[]"));
  const opened = new Set(JSON.parse(localStorage.getItem("irmoq_nav_opened") || "[]"));
  const kindTitle = (kind) => { const g = GROUPS.find((x) => x[1] === kind); return g ? t(g[2]) : kind; };
  const favs = new Set(navLayer().favorites);
  const navLink = (it, important) => {
    const k = `${it.kind}/${it.name}`;
    // B81: yulduzcha - "Избранное"ga qo'shish/olib tashlash (sichqoncha ustida ko'rinadi).
    const star = h("button", { type: "button", class: "fav-btn" + (favs.has(k) ? " on" : ""), title: t("navset.favorite"), "aria-label": t("navset.favorite"), "aria-pressed": favs.has(k) ? "true" : "false" }, favs.has(k) ? "★" : "☆");
    star.addEventListener("click", (e) => { e.preventDefault(); e.stopPropagation(); toggleFavorite(it); });
    return h("a", { href: objHref(it.kind, it.name), "data-key": k, class: important ? "nav-important" : null, title: kindTitle(it.kind) },
      icon(KIND_ICON[it.kind] || "box"), h("span", null, objLabel(it.kind, it.name)), star);
  };
  const block = (gkey, title, links, defaultClosed) => {
    const closed = defaultClosed ? !opened.has(gkey) : collapsed.has(gkey);
    const items = h("div", { class: "nav-items" }, links);
    items.hidden = closed;
    const head = h("button", { type: "button", class: "nav-group nav-toggle" + (closed ? " closed" : "") }, title);
    head.addEventListener("click", () => {
      items.hidden = !items.hidden;
      head.classList.toggle("closed", items.hidden);
      const set = defaultClosed ? opened : collapsed;
      const open = !items.hidden;
      if (defaultClosed ? open : !open) set.add(gkey); else set.delete(gkey);
      localStorage.setItem(defaultClosed ? "irmoq_nav_opened" : "irmoq_nav_collapsed", JSON.stringify([...set]));
    });
    return [head, items];
  };
  // "Меню функций" (popover, 2026-12-07): bloklar yig'ilmaydi - har biri panelda alohida ustun.
  const flatBlock = (gkey, title, links) => [h("div", { class: "nav-pop-col" }, h("div", { class: "nav-group" }, title), h("div", { class: "nav-items" }, links))];
  // Bo'lim ichi 1C tartibida: "Создать", muallif guruhlari (ro'yxatlar; important - tepada, qalin), "Отчёты",
  // "Сервис", yig'ilgan "См. также". Bir obyekt bitta blokda bir marta.
  const section = (s, flat) => {
    const block2 = flat ? flatBlock : block;
    const hidden = new Set(s.hide_create || []);
    const out = [];
    out.push(...posLinks(s.groups.flatMap((g) => g.items)));
    if (s.dashboard) out.push(h("a", { href: objHref("dashboard", s.dashboard), "data-key": `dashboard/${s.dashboard}` }, icon("grid"), h("span", null, objLabel("dashboard", s.dashboard))));
    const imp = new Set((s.important || []).map((it) => `${it.kind}/${it.name}`));
    const role = (it) => (imp.has(`${it.kind}/${it.name}`) ? "main" : NAV_ROLE[it.kind] || "main");
    const pool = { reports: [], service: [], seealso: [] };
    const seen = new Set();
    const creates = [];
    for (const g of s.groups) {
      for (const it of g.items) {
        if (it.kind !== "document" || hidden.has(it.name) || creates.some((x) => x.name === it.name)) continue;
        const d = (state.meta.documents || []).find((x) => x.name === it.name);
        if (d && d.can_write !== false && d.can_create !== false) creates.push(it);
      }
    }
    if (creates.length) {
      out.push(...block2(`${s.name}/__create`, t("nav.create"), creates.map((it) =>
        h("a", { href: `#/document/${enc(it.name)}/new`, "data-key": `create/${it.name}`, class: "nav-create" }, icon("plus"), h("span", null, objLabel("document", it.name)))), false));
    }
    for (const g of s.groups) {
      const main = [];
      for (const it of g.items) {
        const k = `${it.kind}/${it.name}`;
        const r = role(it);
        if (r !== "main") { if (!seen.has(k)) { seen.add(k); pool[r].push(it); } continue; }
        if (main.some((x) => `${x.kind}/${x.name}` === k)) continue;
        main.push(it);
      }
      main.sort((a, b) => imp.has(`${b.kind}/${b.name}`) - imp.has(`${a.kind}/${a.name}`));
      if (main.length) out.push(...block2(`${s.name}/${g.name}`, g.title || lbl(g), main.map((it) => navLink(it, imp.has(`${it.kind}/${it.name}`))), false));
    }
    if (pool.reports.length) out.push(...block2(`${s.name}/__reports`, t("nav.reports"), pool.reports.map((it) => navLink(it)), false));
    if (pool.service.length) out.push(...block2(`${s.name}/__service`, t("nav.service"), pool.service.map((it) => navLink(it)), false));
    if (pool.seealso.length) out.push(...block2(`${s.name}/__seealso`, t("nav.see_also"), pool.seealso.map((it) => navLink(it)), true));
    return out;
  };
  // B81: "Избранное" - bo'limlardan oldin, ruxsat etilgan (ko'rinadigan) elementlar.
  const favItems = [...favs].map((k) => { const [kind, ...rest] = k.split("/"); return { kind, name: rest.join("/") }; })
    .filter((it) => objVisible(it.kind, it.name));
  const favBlock = favItems.length ? [h("div", { class: "nav-section-body nav-favs" }, ...block("__favorites", "★ " + t("navset.favorites"), favItems.map((it) => navLink(it)), false))] : [];
  // Chap panel (1C uslubi): bo'limlar ro'yxati; joriy bo'lim ochiq - uning guruhlari va obyektlari ostida.
  const popover = (state.meta.ui || {}).nav_style === "popover";
  document.body.classList.toggle("nav-popover-mode", popover);
  $nav.replaceChildren(...favBlock, ...subs.flatMap((s) => {
    const head = h("a", { href: subsystemHref(s), class: "nav-section", "data-sub": s.name }, icon(s.icon || "box"), h("span", null, s.title || lbl(s)));
    if (popover) {
      // "Меню функций": bo'lim bosilganda o'ngda bo'lim tarkibi bir necha ustunli panelda.
      const open = (focus) => openNavPopover(s, head, () => section(s, true), focus);
      head.addEventListener("click", (e) => { e.preventDefault(); open(true); });
      if (keepPop === s.name) queueMicrotask(() => open(false));
      return [head];
    }
    return s.name === state.sub ? [head, h("div", { class: "nav-section-body" }, section(s))] : [head];
  }), ...settingsSection(popover, block, flatBlock, keepPop), h("button", { type: "button", class: "nav-setup", onclick: navSetupDialog }, icon("settings"), h("span", null, t("navset.title"))));
}

// "Меню функций" paneli (ui.nav_style: popover). Bitta panel: boshqa bo'lim bosilsa almashadi, o'sha bo'lim
// qayta bosilsa, havola tanlansa, Esc, tashqariga bosish yoki sahifa o'zgarsa yopiladi.
let navPop = null;
function closeNavPopover() {
  if (!navPop) return;
  navPop.el.remove();
  navPop.head.classList.remove("open");
  document.removeEventListener("keydown", navPop.onKey);
  document.removeEventListener("mousedown", navPop.onDown, true);
  window.removeEventListener("hashchange", navPop.onHash);
  navPop = null;
}

function openNavPopover(s, head, content, focus) {
  const same = navPop && navPop.name === s.name;
  closeNavPopover();
  if (same) return;
  const cols = h("div", { class: "nav-pop-cols nav-section-body" }, content());
  const el = h("div", { class: "nav-popover", role: "dialog", "aria-label": s.title || lbl(s) },
    h("div", { class: "nav-pop-head" }, icon(s.icon || "box"), h("b", null, s.title || lbl(s)),
      h("button", { type: "button", class: "icon-btn", title: t("nav.close_menu"), "aria-label": t("nav.close_menu"), onclick: closeNavPopover }, "✕")),
    cols);
  const r = $nav.getBoundingClientRect();
  el.style.left = Math.round(r.right) + "px";
  el.style.top = Math.round(r.top) + "px";
  el.style.maxHeight = `calc(100vh - ${Math.round(r.top) + 12}px)`;
  el.addEventListener("click", (e) => { if (e.target.closest("a") && !e.target.closest(".fav-btn")) closeNavPopover(); });
  const onKey = (e) => { if (e.key === "Escape") closeNavPopover(); };
  const onDown = (e) => { if (!el.contains(e.target) && !head.contains(e.target)) closeNavPopover(); };
  const onHash = () => closeNavPopover();
  document.addEventListener("keydown", onKey);
  document.addEventListener("mousedown", onDown, true);
  window.addEventListener("hashchange", onHash);
  head.classList.add("open");
  document.body.append(el);
  navPop = { name: s.name, hash: location.hash, el, head, onKey, onDown, onHash };
  const first = focus && el.querySelector(".nav-pop-cols a");
  if (first) first.focus();
}

// So'rov konsoli (2026-09-20): so'rov tili matni -> POST /api/v1/query (faqat o'qish). Decimal butun yo'l davomida MATN.
// Namuna so'rov (2026-12-07) - joriy sxemadan: foydalanuvchi ko'ra oladigan birinchi ma'lumotnoma (bo'lmasa hujjat)
// va uning oddiy maydonlari. Qattiq yozilgan "Catalog.Items" boshqa konfiguratsiyada ishlamas edi.
// Zaxiralangan so'z yoki oddiy bo'lmagan nom qo'shtirnoqqa olinadi (query/lexer.go reserved bilan bir xil ro'yxat).
const QUERY_RESERVED = new Set(("SELECT DISTINCT FROM WHERE GROUP BY HAVING ORDER UNION ALL AS JOIN INNER LEFT RIGHT FULL OUTER ON AND OR NOT "
  + "IN BETWEEN LIKE IS NULL TRUE FALSE CASE WHEN THEN ELSE END EXISTS ASC DESC LIMIT OFFSET TOTALS OVERALL").split(" "));
const queryIdent = (n) => (QUERY_RESERVED.has(String(n).toUpperCase()) || !/^[\p{L}_][\p{L}\p{N}_]*$/u.test(n) ? `"${n}"` : n);

function querySample() {
  const m = state.meta || {};
  const plain = (f) => ["string", "int", "decimal", "bool", "timestamp", "enum"].includes(f.type) && !f.format;
  const build = (from, alias, first, fields) => {
    const cols = [first, ...fields.filter(plain).map((f) => f.name).filter((n) => n !== first)].filter(Boolean).slice(0, 3);
    if (!cols.length) return null;
    const q = (n) => `${alias}.${queryIdent(n)}`;
    return `SELECT ${cols.map(q).join(", ")}\nFROM ${from} AS ${alias}\nORDER BY ${q(cols[0])}\nLIMIT 100`;
  };
  for (const c of m.catalogs || []) {
    const s = build(`Catalog.${queryIdent(c.name)}`, "c", labelField(c), c.fields || []);
    if (s) return s;
  }
  for (const d of m.documents || []) {
    const s = build(`Document.${queryIdent(d.name)}`, "d", "date", d.header || []);
    if (s) return s;
  }
  return "";
}

// So'rov tarixi (2026-09-26) — FAQAT shu brauzerda (localStorage), serverga hech narsa
// yozilmaydi: muvaffaqiyatli bajarilgan so'rovlar matni va parametrlari, eng yangisi tepada,
// takrorlanmaydi. Saqlash ishlamasa (shaxsiy oyna, bloklangan saqlash) — jim o'tkazib yuboriladi.
const QUERY_HISTORY_KEY = "irmoq_query_history";
const QUERY_HISTORY_MAX = 20;

function queryHistory() {
  try {
    const raw = JSON.parse(localStorage.getItem(QUERY_HISTORY_KEY) || "[]");
    return Array.isArray(raw) ? raw.filter((x) => x && typeof x.q === "string") : [];
  } catch (err) {
    return [];
  }
}

function queryHistoryAdd(q, params) {
  const item = { q, p: params, at: new Date().toISOString() };
  const list = [item, ...queryHistory().filter((x) => x.q !== q)].slice(0, QUERY_HISTORY_MAX);
  try {
    localStorage.setItem(QUERY_HISTORY_KEY, JSON.stringify(list));
  } catch (err) { /* saqlanmaydi — tarix shunchaki bo'sh qoladi */ }
}

// isQueryDML — matn (izohlardan keyin) INSERT/UPDATE/DELETE bilan boshlanadimi (query.IsDML bilan bir xil).
function isQueryDML(src) {
  const s = String(src).replace(/^(\s|--[^\n]*(\n|$)|\/\*[\s\S]*?\*\/)*/, "");
  return /^(insert|update|delete)\b/i.test(s);
}

// confirmDML — sinov natijasi (nechta yozuv, namuna) bilan tasdiq oynasi. true - bajarish.
function confirmDML(plan) {
  return new Promise((resolve) => {
    const done = (ok) => { overlay.remove(); document.removeEventListener("keydown", onKey); resolve(ok); };
    const onKey = (e) => { if (e.key === "Escape") done(false); };
    const sample = plan.sample || [];
    const cols = sample.length ? Object.keys(sample[0]) : [];
    const table = sample.length ? h("div", { class: "table-wrap" }, h("table", { class: "grid" },
      h("thead", null, h("tr", null, ...cols.map((c) => h("th", null, c)))),
      h("tbody", null, ...sample.map((r) => h("tr", null, ...cols.map((c) => h("td", null, r[c] == null ? "" : String(r[c])))))))) : null;
    const yes = h("button", { type: "button", class: "btn primary", disabled: !plan.affected, onclick: () => done(true) }, t("query.dml_execute"));
    const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) done(false); } },
      h("div", { class: "card about-dialog", role: "dialog", "aria-modal": "true" },
        h("div", { class: "card-head" }, h("h2", null, t("query.dml_title")), h("button", { type: "button", class: "icon-btn", onclick: () => done(false) }, "✕")),
        h("p", null, t("query.dml_summary", { kind: plan.kind, object: plan.object, n: plan.affected })),
        sample.length < plan.affected ? h("p", { class: "muted small" }, t("query.dml_sample", { n: sample.length })) : null,
        table,
        h("p", { class: "muted small" }, t("query.dml_note")),
        h("div", { class: "actions" }, yes, h("button", { type: "button", class: "btn", onclick: () => done(false) }, t("common.cancel")))));
    document.addEventListener("keydown", onKey);
    document.body.append(overlay);
    yes.focus();
  });
}

function queryView() {
  const text = h("textarea", { class: "code-area", rows: 9, spellcheck: "false" });
  text.value = state.queryText || querySample();
  const params = h("textarea", { class: "code-area", rows: 3, spellcheck: "false" });
  params.value = state.queryParams || "{}";
  const slot = h("div");
  const out = h("div");
  const run = h("button", { type: "button", class: "btn primary" }, t("query.run"));
  const go = async () => {
    setError(slot, null);
    out.replaceChildren();
    state.queryText = text.value;
    state.queryParams = params.value;
    const query = text.value, raw = params.value.trim() || "{}";
    const body = (more) => new RawBody(JSON.stringify({ query, ...more }).slice(0, -1) + ',"params":' + raw + "}");
    try {
      const p = JSON.parse(raw);
      if (p === null || typeof p !== "object" || Array.isArray(p)) throw new Error();
    } catch (e) {
      setError(slot, new Error(t("query.bad_params")));
      return;
    }
    run.disabled = true;
    try {
      // INSERT / UPDATE / DELETE (2026-12-07): avval sinov (dry_run), tasdiqdan keyin bajariladi.
      if (isQueryDML(query)) {
        const plan = await api("POST", "/api/v1/query/exec", body({ dry_run: true }));
        if (!(await confirmDML(plan))) return;
        const res = await api("POST", "/api/v1/query/exec", body());
        queryHistoryAdd(text.value, params.value);
        renderHistory();
        out.replaceChildren(h("div", { class: "alert ok" }, t("query.dml_done", { n: res.affected, object: res.object })));
        return;
      }
      const res = await api("POST", "/api/v1/query", body());
      queryHistoryAdd(text.value, params.value);
      renderHistory();
      out.replaceChildren(queryResultView(res));
    } catch (err) {
      setError(slot, err);
    } finally {
      run.disabled = false;
    }
  };
  run.addEventListener("click", go);
  text.addEventListener("keydown", (e) => { if ((e.ctrlKey || e.metaKey) && e.key === "Enter") go(); });

  // "Hisobot sifatida saqlash" (2026-09-24): IRMOQ'da saqlangan so'rov — bu
  // hisobot (`kind: report`, `query:`), shuning uchun alohida "saqlangan
  // so'rovlar" ombori yo'q: konsoldagi matn Konfigurator orqali sxemaga
  // yoziladi va darhol menyuda paydo bo'ladi (sxema issiq qayta yuklanadi).
  // Faqat sxema papkasi diskda bo'lsa ko'rinadi (standalone .exe'da yo'q).
  // Tarix: tanlash so'rov va parametrlarni maydonlarga qo'yadi (bajarmaydi — avval ko'rib chiqiladi).
  const hist = h("select", { class: "query-history" });
  const renderHistory = () => {
    const list = queryHistory();
    hist.replaceChildren(h("option", { value: "" }, t("query.history")),
      ...list.map((it, i) => h("option", { value: String(i) }, it.q.replace(/\s+/g, " ").slice(0, 80))));
    hist.value = "";
    hist.disabled = !list.length;
  };
  hist.addEventListener("change", () => {
    const it = queryHistory()[Number(hist.value)];
    hist.value = "";
    if (!it) return;
    text.value = it.q;
    params.value = it.p || "{}";
    state.queryText = text.value;
    state.queryParams = params.value;
  });
  renderHistory();

  const save = h("button", { type: "button", class: "btn" }, t("query.save_as_report"));
  save.addEventListener("click", async () => {
    const name = (prompt(t("query.report_name")) || "").trim();
    if (!name) return;
    setError(slot, null);
    save.disabled = true;
    try {
      await api("PUT", `/api/v1/configurator/reports/${enc(name)}`, { title: name, query: text.value });
      await api("POST", "/api/v1/configurator/reload"); // darhol ko'rinishi uchun
      await reloadMeta();
      location.hash = "#/report/" + enc(name);
    } catch (err) {
      setError(slot, err);
    } finally {
      save.disabled = false;
    }
  });

  return h("div", null,
    pageHead(t("query.title"), "IRMOQ"),
    h("section", { class: "card" },
      h("p", { class: "muted small" }, t("query.hint")),
      h("label", { class: "small muted" }, t("query.text")), text,
      h("label", { class: "small muted" }, t("query.params")), params,
      h("div", { class: "actions" }, run, state.meta && state.meta.configurator ? save : null, hist)),
    slot, out);
}

function queryCell(v, col) {
  if (v === null || v === undefined) return h("td", { class: "muted" }, "NULL");
  if (col.type.startsWith("decimal")) return h("td", { class: "num" }, fmtDec(v));
  if (col.type === "timestamp") return h("td", null, wall(v));
  if (col.type === "bool") return h("td", null, v ? "✓" : "");
  return h("td", null, String(v));
}

function queryTable(cols, rows) {
  return h("div", { class: "table-wrap" }, h("table", { class: "grid" },
    h("thead", null, h("tr", null, ...cols.map((c) => h("th", { title: c.type }, c.name)))),
    h("tbody", null, ...rows.map((r) => h("tr", null, ...r.map((v, i) => queryCell(v, cols[i])))))));
}

// queryHints - serverning maslahatlari (query/hints.go): sörov töğri, lekin muallif boşqa narsa kutgan bölişi mumkin.
const queryHints = (res) => (res.hints || []).map((x) =>
  h("p", { class: "alert info", "data-query-hint": x.code }, `${x.line}:${x.column}  ` + t("query.hint_" + x.code, { source: x.source, field: x.field })));

function queryResultView(res) {
  const box = h("section", { class: "card" }, ...queryHints(res), h("p", { class: "muted small" }, t("query.rows", { n: String(res.rows.length) })));
  if (res.rows.length) {
    const csv = h("button", { type: "button", class: "btn" }, t("report.csv"));
    csv.addEventListener("click", () => downloadQueryCsv(res));
    box.append(h("div", { class: "actions" }, csv));
  }
  if (res.totals) {
    box.append(h("h3", null, t("query.totals")), queryTotalsView(res.totals));
  } else if (!res.rows.length) {
    box.append(h("p", { class: "muted" }, t("query.empty")));
  } else {
    box.append(queryTable(res.columns, res.rows));
  }
  return box;
}

// downloadQueryCsv — so'rov natijasi CSV bo'lib yuklanadi (brauzer tomonida,
// server ishtirokisiz — hisobot CSV'si bilan bir xil qoida): decimal serverdan
// kelgan ANIQ matn (formatlanmaydi), vaqt — RFC3339, NULL — bo'sh katak.
function downloadQueryCsv(res) {
  downloadCsv("query", [res.columns.map((c) => c.name), ...res.rows]);
}

// TOTALS daraxti: har tugun — darajasi, kaliti va jamlanma qiymatlari; eng pastki darajada batafsil qatorlar.
function queryTotalsView(tr, opts = {}) {
  const rows = [];
  const showRows = opts.rows !== false;
  const walk = (n, depth) => {
    if (n.level) {
      const label = n.level === "OVERALL" ? "OVERALL" : n.level + ": " + (n.key === null ? "NULL" : String(n.key));
      const cells = [h("td", { style: "padding-left:" + (depth * 16 + 6) + "px;font-weight:600" }, label)];
      (n.totals || []).forEach((v, i) => cells.push(queryCell(v, tr.totals_columns[i])));
      rows.push(h("tr", { class: "total-row" }, ...cells));
    }
    for (const c of n.children || []) walk(c, depth + (n.level ? 1 : 0));
    for (const r of showRows ? n.rows || [] : []) {
      const cells = [h("td", { style: "padding-left:" + ((depth + 1) * 16 + 6) + "px", class: "muted small" }, r.map((v, i) => (v === null ? "NULL" : tr.columns[i].type.startsWith("decimal") ? fmtDec(v) : String(v))).join(" | "))];
      rows.push(h("tr", null, ...cells));
    }
  };
  walk(tr.root, 0);
  return h("div", { class: "table-wrap" }, h("table", { class: "grid" },
    h("thead", null, h("tr", null, h("th", null, ""), ...tr.totals_columns.map((c) => h("th", { title: c.type }, c.name)))),
    h("tbody", null, ...rows)));
}

// Saqlanmagan o'zgarishlar (2026-12-01, 1C "Данные были изменены"): forma ochilgach maydonlar qiymatlari
// suratga olinadi; boshqa sahifaga o'tishda (havola, menyu, orqaga) farq bo'lsa tasdiq so'raladi. Dastur
// o'zi qilgan o'tishlar (saqlagandan keyin go()) tekshirilmaydi.
let dirtyGuard = null;
// Surat: element -> qiymat, sahifadagi tartibda. Bosqiç darhol yoziladi, formula hisoblanadi, .ref-text - havolaning nomi (qiymati
// yonidagi yaşirin maydonda): bular saqlanmagan özgariş emas.
function formSnapshot(root) {
  return new Map([...root.querySelectorAll("input, select, textarea, .rich-edit, .img-field")]
    .filter((e) => !e.closest(".doc-filter, .group-bar, .overlay, .stage-bar, [data-formula], .ref-text"))
    .map((e) => [e, inputState(e)]));
}
const inputState = (e) => (e.rawState ? e.rawState() : e.type === "checkbox" ? (e.checked ? "1" : "0") : halfDate(e) ? "\u0003" : e.value); // çala sana ham özgariş; rawState - formatlangan matn va rasm
const TOUCHED = "\u0002"; // suratgaça foydalanuvçi özgartirgan: heç qaysi qiymatga teng emas
function watchDirty(root) {
  const g = { root, snap: null, typed: new Set() };
  dirtyGuard = g;
  setTimeout(() => { // röyxatlar yuklangach
    if (dirtyGuard !== g) return;
    g.snap = formSnapshot(root);
    for (const e of g.typed) if (g.snap.has(e)) g.snap.set(e, TOUCHED);
  }, 900);
}
function isDirty() {
  if ([...document.querySelectorAll(".overlay")].some((o) => o.dirty && o.dirty())) return true; // tez yaratiş oynasi
  const g = dirtyGuard;
  if (!g || !document.body.contains(g.root)) return false;
  if (g.snap === null) return g.typed.size > 0; // surat hali olinmagan
  return [...formSnapshot(g.root).values()].join("\u0001") !== [...g.snap.values()].join("\u0001");
}
// discardOk - amal formani bazadagi holatidan qayta oçadi (bekor qiliş, belgilaş) yoki undan çiqadi (asosida kiritiş): yozilgani
// yöqolişi avval söraladi. Avval bu amallar savolsiz bajarilib, saqlanmagan miqdor jimgina eskisiga qaytardi (2027-01-02).
const discardOk = () => !isDirty() || window.confirm(t("form.unsaved_action"));
// rebaseDirty - skript özgartirgan va qöşgan maydonlar suratga hozirgi qiymati bilan kiradi (before - skriptdan oldingi holat),
// foydalanuvçi özgartirgani esa saqlanmagan bölib qoladi. keepDirty - keyinroq qöyilgan bitta maydon.
function rebaseDirty(g, before) {
  g.snap = new Map([...formSnapshot(g.root)].map(([e, v]) => [e, before.get(e) !== v ? v : g.snap.has(e) ? g.snap.get(e) : TOUCHED]));
}
function keepDirty(g, e) {
  if (g.snap.has(e)) g.snap.set(e, inputState(e));
}

// Kim tahrirlayapti (0.59, api/editing.go): server hujjat formasi oçiqligini va özgartirila boşlaganini biladi, şu
// hujjatni oçgan boşqalarga aytadi. Bu blokirovka emas: saqlaş avvalgidek versiya böyiça tekşiriladi. Xato bölsa jim.
const editing = { doc: "", id: "", state: "", sent: "", rev: 0, byUser: true, queue: Promise.resolve() };

// editingForm - ekrandagi forma almaşdi: f = {doc, id} yoki null (hujjat formasi emas yoki faqat öqiş).
function editingForm(f) {
  const next = f || { doc: "", id: "" };
  if (editing.id && (next.doc !== editing.doc || next.id !== editing.id)) editingSend(editing.doc, editing.id, "leave");
  Object.assign(editing, { doc: next.doc, id: next.id, state: next.id ? "open" : "", sent: "", byUser: true });
  editingSync();
}

function editingPost(doc, id, state, keepalive, quiet) {
  const headers = { "Content-Type": "application/json", "X-Irmoq-Client": CLIENT_ID };
  if (quiet) headers["X-Irmoq-Background"] = "1"; // maydonni forma taymeri özgartirdi: foydalanuvçi faolligi emas
  const token = localStorage.getItem("irmoq_token");
  if (token) headers["Authorization"] = "Bearer " + token;
  return fetch(`/api/v1/documents/${enc(doc)}/${enc(id)}/editing`, { method: "POST", headers, body: JSON.stringify({ state }), keepalive: !!keepalive });
}

// Sörovlar navbat bilan ketadi: joyi almaşib, "edit" dan keyin eski "open" yetib bormasin.
function editingSend(doc, id, state, quiet) {
  editing.queue = editing.queue.then(async () => {
    const resp = await editingPost(doc, id, state, false, quiet);
    if (resp.ok && state !== "leave") editingShow({ document: doc, id, ...(await resp.json()) });
  }).catch(() => {}); // aloqa yöq: oqim qayta ulanganda yana yuboriladi
}

function editingSync() {
  if (!editing.id || editing.sent === editing.state) return;
  editing.sent = editing.state;
  editingSend(editing.doc, editing.id, editing.state, !editing.byUser);
}

function editingShow(ev) {
  if (ev.document !== editing.doc || ev.id.toLowerCase() !== editing.id.toLowerCase() || ev.rev < editing.rev) return;
  editing.rev = ev.rev;
  const old = $main.querySelector(".live-editing");
  if (!ev.editors.length) { if (old) old.remove(); return; }
  const day = (v) => localTime(v).split(" ")[0];
  const who = ev.editors.map((e) => t("live.editing_who", {
    user: e.self ? t("live.editing_self") : e.user || t("live.editing_other"),
    time: (day(e.since) === day(new Date()) ? "" : day(e.since) + " ") + (localTime(e.since).split(" ")[1] || "").slice(0, 5),
  }));
  const bar = h("div", { class: "card live-editing", role: "status" },
    h("b", null, t("live.editing", { users: who.join(", ") })), h("span", null, t("live.editing_hint")));
  if (old) old.replaceWith(bar); else $main.prepend(bar);
}

// Özgariş bor-yöqligi: maydonga yozilganda ham, qator qöşilib öçirilganda (bosişda) ham tekşiriladi.
let editingTimer = 0, editingQuiet = true; // editingQuiet - kutilayotgan xabarga foydalanuvçi emas, taymer sabab
for (const type of ["input", "change", "click"]) {
  $main.addEventListener(type, (e) => {
    const g = dirtyGuard;
    // Surat olinguncha yozib ulgurdi; havola tanlovi yaşirin maydonning "change" i bölib keladi (refCombo, setVal), hisob oynasiniki - "picked" belgisi bilan.
    if (g && g.snap === null && (type === "input" ? e.isTrusted : type === "change" && (e.target.type === "hidden" || e.detail === "picked"))) g.typed.add(e.target);
    if (!editing.id) return;
    const quiet = apiQuiet && editingQuiet;
    editingQuiet = quiet;
    clearTimeout(editingTimer);
    editingTimer = setTimeout(() => {
      editingQuiet = true;
      if (!editing.id) return;
      editing.state = isDirty() || (dirtyGuard && dirtyGuard.typed.size) ? "edit" : "open";
      editing.byUser = !quiet;
      editingSync();
    }, 300);
  });
}

let lastHash = location.hash;
let ignoreHash = false;
function onHashChange() {
  if (ignoreHash) { ignoreHash = false; pendingTabClose = null; return; }
  if (isDirty() && !window.confirm(t("form.unsaved"))) {
    ignoreHash = true;
    location.hash = lastHash;
    return;
  }
  for (const o of document.querySelectorAll(".overlay")) if (o.gone) o.gone();
  dirtyGuard = null;
  copySeq++;
  clearTimeout(live.refreshTimer); // oldingi sahifaning yangilanişi
  lastHash = location.hash;
  if (state.ownerPrefill && state.ownerPrefill.hash !== location.hash) state.ownerPrefill = null; // B70
  render();
  if (state.repostStopped) showRepostNotice(); // navbatni bittalab ham tugatişadi: eslatma eskirib qolmasin
}
// Kassa savati boşqa sahifaga ötganda saqlanadi, oyna yopilganda esa yöqoladi.
window.addEventListener("beforeunload", (e) => { if (isDirty() || $main.querySelector('.pos[data-cart="1"]')) { e.preventDefault(); e.returnValue = ""; } });
// Klavishlar (2026-12-01): Ctrl+S — saqlash, Ctrl+Enter — saqlash va o'tkazish (formadagi tugmalar).
document.addEventListener("keydown", (e) => {
  if (!(e.ctrlKey || e.metaKey) || e.altKey) return;
  const which = e.key === "s" || e.key === "S" || e.code === "KeyS" ? "save" : e.key === "Enter" ? "post" : "";
  if (!which) return;
  if (document.querySelector(".overlay, .search-overlay")) { if (which === "save") e.preventDefault(); return; } // oyna orqasidagi hujjat yozilmaydi
  const b = document.querySelector(`main [data-hotkey="${which}"]`);
  if (!b || b.disabled) return;
  e.preventDefault();
  b.click();
});

// ---------------------------------------------------------------------------
// Ochiq sahifalar yorliqlari (B26, 2026-12-01): sahifa tepasidagi ingichka panel - oxirgi ochilgan
// sahifalar (hash marshrutlar). Eng ko'pi 6 ta; 7-chisi ochilganda eng eski ishlatilgani tushadi,
// takroriy ochish dublikat qo'shmaydi. Ro'yxat localStorage'da, baza (location.host) bo'yicha alohida.
// Yorliq bosilganda oddiy havola kabi `location.hash` o'zgaradi - onHashChange himoyasi ishlaydi.
// ---------------------------------------------------------------------------
const PAGE_TABS_KEY = "irmoq_open_tabs";
const PAGE_TABS_MAX = 6;
const PAGE_TAB_LABEL_MAX = 32;
let pendingTabClose = null; // faol yorliq yopilganda: o'tish muvaffaqiyatli bo'lgach ro'yxatdan olinadi

function loadPageTabs() {
  try {
    const all = JSON.parse(localStorage.getItem(PAGE_TABS_KEY) || "{}");
    const list = all && all[location.host];
    if (!Array.isArray(list)) return [];
    return list.filter((x) => x && typeof x.h === "string").map((x) => (x.g === i18n.lang ? x : { ...x, l: tabRelabel(x), g: i18n.lang }));
  } catch (_) { return []; }
}
function savePageTabs(list) {
  try {
    let all = {};
    try { all = JSON.parse(localStorage.getItem(PAGE_TABS_KEY) || "{}") || {}; } catch (_) { all = {}; }
    all[location.host] = list;
    localStorage.setItem(PAGE_TABS_KEY, JSON.stringify(all));
  } catch (_) { /* localStorage yo'q - yorliqlar saqlanmaydi, sahifa ishlayveradi */ }
}
function pageTabLabel(hash, view) {
  const h1 = view && view.querySelector ? view.querySelector("h1") : null;
  let txt = ((h1 && h1.textContent) || "").trim().replace(/\s+/g, " ");
  const ff = view && view.querySelector ? view.querySelector(".fixed-filter") : null; // qat'iy отбор - yorliqda ham
  if (txt && ff && ff.dataset.tab) txt += ": " + ff.dataset.tab;
  if (!txt) { try { txt = decodeURIComponent(hash.replace(/^#\/?/, "")); } catch (_) { txt = hash; } }
  return txt.slice(0, 200);
}
// tabRelabel (O197) - boşqa tilda saqlangan yorliq (x.g) joriy tilda: obyekt nomi almaşadi, raqam yoki element nomi qoladi.
function tabRelabel(x) {
  const parts = x.h.split("?")[0].split("/"), [, kind, name = "", id] = parts;
  const grp = GROUPS.find(([, k]) => k === kind);
  let obj;
  try { obj = grp && name && (state.meta[grp[0]] || []).find((o) => o.name === decodeURIComponent(name)); } catch (_) { /* buzuq havola */ }
  if (!obj) {
    const sys = name ? null : searchMenuEntries().find((e) => e.href === x.h);
    return sys ? sys.text : String(x.l || "");
  }
  const fresh = id === "new" ? { catalog: "catalog.new_item", document: "doc.new_title", task: "task.new" }[kind] : id && kind === "task" ? "task.edit" : null;
  if (fresh) return t(fresh, { name: lbl(obj) });
  if (id && kind === "catalog") return String(x.l || ""); // element nomi
  const was = lblIn(obj, x.g), old = String(x.l || "");
  return old.startsWith(was) ? lbl(obj) + old.slice(was.length) : old;
}
// rememberPageTab - joriy sahifani ro'yxatga qo'shadi/yangilaydi; ro'yxatni qaytaradi.
function rememberPageTab(hash, label) {
  let list = loadPageTabs();
  if (pendingTabClose && pendingTabClose !== hash) list = list.filter((x) => x.h !== pendingTabClose);
  pendingTabClose = null;
  const now = Date.now();
  const cur = list.find((x) => x.h === hash);
  if (cur) { cur.l = label; cur.u = now; cur.g = i18n.lang; }
  else list.push({ h: hash, l: label, u: now, g: i18n.lang });
  while (list.length > PAGE_TABS_MAX) {
    let oldest = 0;
    for (let i = 1; i < list.length; i++) if (list[i].u < list[oldest].u) oldest = i;
    if (list[oldest].h === hash) break; // joriy sahifa hech qachon tushmaydi
    list.splice(oldest, 1);
  }
  savePageTabs(list);
  return list;
}
function pageTabsBar(list, active) {
  if (!list.length) return null;
  const items = list.map((x) => {
    const on = x.h === active;
    return h("div", { class: "ptab" + (on ? " active" : ""), title: x.l },
      h("a", { class: "ptab-link", href: x.h, "aria-current": on ? "page" : false }, x.l.length > PAGE_TAB_LABEL_MAX ? x.l.slice(0, PAGE_TAB_LABEL_MAX - 1) + "…" : x.l),
      h("button", { class: "ptab-x", type: "button", title: t("tabs.close"), "aria-label": t("tabs.close"), onclick: (e) => {
        e.preventDefault();
        e.stopPropagation();
        const i = list.findIndex((y) => y.h === x.h);
        if (!on) {
          const rest = list.filter((y) => y.h !== x.h);
          savePageTabs(rest);
          const bar = pageTabsBar(rest, active);
          const old = document.getElementById("page-tabs");
          if (bar) old.replaceWith(bar); else old.remove();
          return;
        }
        pendingTabClose = x.h;
        location.hash = i > 0 ? list[i - 1].h : "#/";
      } }, "×"));
  });
  return h("nav", { id: "page-tabs", class: "page-tabs" }, items);
}
// pageTabsFor - render() uchun: yorliqlar panelini qaytaradi (bosh sahifa va bosma ko'rinish yorliqsiz).
function pageTabsFor(kind, view) {
  const hash = location.hash;
  if (!kind || kind === "print" || kind === "print-catalog") {
    let list = loadPageTabs();
    if (pendingTabClose) { // faol yorliq yopilib, bosh sahifaga o'tilgan
      list = list.filter((x) => x.h !== pendingTabClose);
      savePageTabs(list);
    }
    pendingTabClose = null;
    return pageTabsBar(list, hash);
  }
  return pageTabsBar(rememberPageTab(hash, pageTabLabel(hash, view)), hash);
}

// ---------------------------------------------------------------------------
// Foydalanuvchi qo'llanmasi (B80, 2026-12-07): sxemadagi `help/` Markdown matnlari. Markdown HTMLsiz chiziladi -
// faqat DOM tugunlari va textContent (sarlavha, xatboshi, ro'yxat, iqtibos, kod, jadval, qalin/kursiv,
// havola: http(s), mailto va ilova ichidagi "#/..."); matndagi HTML teglar oddiy matn bo'lib qoladi.

const HELP_GROUPS = { catalog: "catalogs", document: "documents", register: "registers", info: "info_registers",
  ledger: "accounting_registers", report: "reports", dashboard: "dashboards", processor: "processors", task: "tasks", journal: "journals" };

function mdInline(text) {
  const out = [];
  const re = /(\*\*([^*]+)\*\*|__([^_]+)__|\*([^*\s][^*]*)\*|`([^`]+)`|\[([^\]]+)\]\(([^)\s]+)\))/g;
  let last = 0, m;
  while ((m = re.exec(text))) {
    if (m.index > last) out.push(text.slice(last, m.index));
    if (m[2] !== undefined || m[3] !== undefined) out.push(h("strong", null, m[2] ?? m[3]));
    else if (m[4] !== undefined) out.push(h("em", null, m[4]));
    else if (m[5] !== undefined) out.push(h("code", null, m[5]));
    else {
      const href = m[7];
      if (/^(https?:|mailto:)/i.test(href)) out.push(h("a", { href, target: "_blank", rel: "noopener noreferrer" }, m[6]));
      else if (href.startsWith("#/")) out.push(h("a", { href }, m[6]));
      else out.push(m[6]);
    }
    last = re.lastIndex;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

function mdNodes(src) {
  const lines = String(src || "").replace(/\r\n?/g, "\n").split("\n");
  const out = [];
  let i = 0;
  const isTableSep = (l) => /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/.test(l);
  const cells = (l) => l.trim().replace(/^\||\|$/g, "").split("|").map((c) => c.trim());
  while (i < lines.length) {
    const line = lines[i];
    if (!line.trim()) { i++; continue; }
    if (line.startsWith("```")) {
      const code = [];
      i++;
      while (i < lines.length && !lines[i].startsWith("```")) code.push(lines[i++]);
      i++;
      out.push(h("pre", { class: "md-code" }, code.join("\n")));
      continue;
    }
    const hm = /^(#{1,4})\s+(.*)$/.exec(line);
    if (hm) { out.push(h("h" + Math.min(hm[1].length + 1, 5), null, mdInline(hm[2]))); i++; continue; }
    if (/^\s*([-*_])(\s*\1){2,}\s*$/.test(line)) { out.push(h("hr")); i++; continue; }
    if (line.includes("|") && i + 1 < lines.length && isTableSep(lines[i + 1])) {
      const head = cells(line);
      i += 2;
      const rows = [];
      while (i < lines.length && lines[i].includes("|") && lines[i].trim()) rows.push(cells(lines[i++]));
      out.push(h("table", { class: "grid md-table" }, h("thead", null, h("tr", null, head.map((c) => h("th", null, mdInline(c))))),
        h("tbody", null, rows.map((r) => h("tr", null, r.map((c) => h("td", null, mdInline(c))))))));
      continue;
    }
    if (/^\s*>/.test(line)) {
      const q = [];
      while (i < lines.length && /^\s*>/.test(lines[i])) q.push(lines[i++].replace(/^\s*>\s?/, ""));
      out.push(h("blockquote", { class: "md-quote" }, mdNodes(q.join("\n"))));
      continue;
    }
    const lm = /^\s*([-*+]|\d+[.)])\s+/.exec(line);
    if (lm) {
      const ordered = /\d/.test(lm[1]);
      const items = [];
      while (i < lines.length) {
        const m = /^\s*([-*+]|\d+[.)])\s+(.*)$/.exec(lines[i]);
        if (!m || /\d/.test(m[1]) !== ordered) break;
        items.push(h("li", null, mdInline(m[2])));
        i++;
      }
      out.push(h(ordered ? "ol" : "ul", null, items));
      continue;
    }
    const para = [];
    while (i < lines.length && lines[i].trim() && !/^(#{1,4}\s|```|\s*>|\s*([-*+]|\d+[.)])\s+)/.test(lines[i])) para.push(lines[i++].trim());
    if (!para.length) { para.push(line.trim()); i++; }
    out.push(h("p", null, mdInline(para.join(" "))));
  }
  return out;
}

function metaOrNull(group, name) {
  return (state.meta[group] || []).find((x) => x.name === name) || null;
}

async function fetchHelp(key) {
  const path = key === "index" ? "/api/v1/help/index" : `/api/v1/help/${key.split("/").map(encodeURIComponent).join("/")}`;
  return api("GET", `${path}?lang=${encodeURIComponent(i18n.lang || "")}`);
}

// helpKeyFor - joriy sahifa uchun yordam kaliti ("documents/Sale") yoki null.
function helpKeyFor(kind, name) {
  const g = HELP_GROUPS[kind];
  if (!g || !name) return null;
  const key = `${g}/${name}`;
  return (state.meta.help || []).includes(key) ? key : null;
}

async function showHelpDialog(key) {
  const d = await fetchHelp(key);
  const close = () => { overlay.remove(); document.removeEventListener("keydown", onKey); };
  const onKey = (e) => { if (e.key === "Escape") close(); };
  const open = h("a", { href: `#/help/${key}`, class: "btn", onclick: () => close() }, t("help.open_full"));
  const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
    h("div", { class: "card choose-list help-dialog" },
      h("div", { class: "card-head" }, h("h2", null, t("help.title")), h("button", { type: "button", class: "icon-btn", onclick: close }, "✕")),
      h("div", { class: "md" }, mdNodes(d.text)),
      h("div", { class: "form-actions" }, open)));
  document.addEventListener("keydown", onKey);
  document.body.append(overlay);
}

// attachHelp - sahifa sarlavhasiga "?" tugmasi (shu obyekt uchun yordam matni bo'lsa).
function attachHelp(kind, name) {
  const key = helpKeyFor(kind, name);
  if (!key) return;
  const actions = $main.querySelector(".page-head .actions");
  if (!actions || actions.querySelector(".help-btn")) return;
  actions.append(h("button", { type: "button", class: "btn help-btn", title: t("help.button_hint"), onclick: () => showHelpDialog(key).catch((err) => toast(err, "err")) }, "?"));
}

// helpView - "Система -> Справка": umumiy qo'llanma va obyektlar ro'yxati; `#/help/<guruh>/<Obyekt>` - bitta obyekt.
async function helpView(group, name) {
  if (group && name) {
    const key = `${group}/${name}`;
    const d = await fetchHelp(key);
    const meta = { catalogs: "catalogs", documents: "documents", registers: "registers", info_registers: "info_registers",
      accounting_registers: "ledgers", reports: "reports", dashboards: "dashboards", processors: "processors", tasks: "tasks", journals: "journals" }[group];
    const obj = meta ? metaOrNull(meta, name) : null;
    return h("div", null, pageHead(obj ? lbl(obj) : name, t("help.title"), h("a", { href: "#/help", class: "btn" }, t("help.contents"))),
      h("section", { class: "card md" }, mdNodes(d.text)));
  }
  const list = await api("GET", "/api/v1/help");
  const parts = [];
  if ((list.index || []).length) {
    const d = await fetchHelp("index");
    parts.push(h("section", { class: "card md" }, mdNodes(d.text)));
  }
  if ((list.objects || []).length) {
    const metaGroup = { accounting_registers: "ledgers" };
    parts.push(h("section", { class: "card" }, h("h2", null, t("help.objects")),
      h("ul", { class: "help-list" }, list.objects.map((o) => {
        const obj = metaOrNull(metaGroup[o.group] || o.group, o.name);
        return h("li", null, h("a", { href: `#/help/${o.group}/${encodeURIComponent(o.name)}` }, obj ? lbl(obj) : o.name));
      }))));
  }
  if ((list.warnings || []).length) {
    parts.push(h("section", { class: "card" }, h("h2", null, t("help.warnings")), h("ul", null, list.warnings.map((w) => h("li", { class: "muted small" }, w)))));
  }
  if (!parts.length) parts.push(h("section", { class: "card" }, h("p", { class: "muted" }, t("help.none"))));
  return h("div", null, pageHead(t("nav.help"), t("const.kicker")), ...parts);
}

// ---------------------------------------------------------------------------
// Manzildagi отбор (2026-12-18; OneBase "Открыть список или отчёт с отбором из кода"): "#/document/Sale?customer=<id>"
// - ro'yxat şu qat'iy отбор bilan oçiladi (tepada "Отбор: ... [Снять]"), hisobot - parametrlari töldirilib, darhol.
// Havolani forma tugmasi (`related:`), skript (`link.list`, `open`, `notify`) yoki foydalanuvçi beradi. Ruxsat va
// qator çeklovi serverda odatdagidek tekşiriladi - havola hech qanday huquq bermaydi.
// ---------------------------------------------------------------------------
function routeParts() {
  return location.hash.replace(/^#\/?/, "").split("?")[0].split("/").filter(Boolean).map(decodeURIComponent);
}
function routeQuery() {
  const i = location.hash.indexOf("?");
  return new URLSearchParams(i < 0 ? "" : location.hash.slice(i + 1));
}
// Ro'yxatning öz parametrlari (sahifa, tartib, eksport) havoladan olinmaydi.
const ROUTE_RESERVED = new Set(["limit", "offset", "order", "include_deleted", "format", "columns", "lang", "q", "sort", "parent", "_group", "_totals", "_pivot"]);
function routeFilter() {
  const out = {};
  for (const [k, v] of routeQuery()) if (!ROUTE_RESERVED.has(k) && v !== "") out[k] = v;
  return out;
}
// linkLabel - "#/document/Sale?customer=.." -> "Продажа (отбор)": işlov oçgan havolalar tugmasi uçun.
function linkLabel(href) {
  const [path, q] = String(href).replace(/^#\/?/, "").split("?");
  const [kind, name, id] = path.split("/").map(decodeURIComponent);
  const base = objLabel(kind, name);
  return id ? `${base} …${shortId(id)}` : q ? `${base} (${t("list.fixed_filter").replace(/:$/, "")})` : base;
}
// fixedFilterBar - qat'iy отбор paneli: "Отбор: Покупатель = Ali [Снять отбор]"; отбор yöq bo'lsa null.
// fields - obyekt maydonlari (yorliq va havola nomi uçun); qolgan kalitlar (posted, date__from ...) - shu yerda.
async function fixedFilterBar(fields, filter) {
  const keys = Object.keys(filter);
  if (!keys.length) return null;
  const extra = [{ name: "posted", type: "bool", synonyms: { en: t("doc.col_status") } }, { name: "date", type: "timestamp", synonyms: { en: t("doc.col_date") } },
    { name: "number", type: "string", synonyms: { en: t("doc.col_number") } }];
  const all = [...fields, ...extra];
  const refs = await preloadRefs(fields, [filter]).catch(() => new Map());
  const texts = [];
  const parts = keys.map((k) => {
    const base = k.replace(/__(from|to)$/, "");
    const f = all.find((x) => x.name === base);
    let label = f ? lbl(f) : k;
    if (k.endsWith("__from")) label = t("common.from", { field: label });
    if (k.endsWith("__to")) label = t("common.to", { field: label });
    let v = filter[k];
    if (f && f.type === "bool") v = v === "true";
    const shown = f ? fmt(f, v, refs, false) : v;
    texts.push(typeof shown === "string" ? shown : (shown && shown.textContent) || String(filter[k]));
    return h("span", { class: "ff-item" }, h("span", { class: "muted" }, label + ": "), h("strong", null, shown));
  });
  return h("div", { class: "alert info fixed-filter", "data-tab": texts.join(", ") },
    h("span", null, t("list.fixed_filter")), ...parts,
    h("a", { class: "btn small", href: location.hash.split("?")[0] }, t("list.fixed_filter_clear")));
}

// pageLoading (O180) - sahifa 300 ms da tayyor bölmasa tepada ingiçka yuklaniş çizig'i: eski sahifa turganida bosiş ötgani
// bilinadi, odam qayta bosmaydi. Jonli yangilaşda (hold) çiqmaydi.
let loadTimer = 0;
function pageLoading(on) {
  clearTimeout(loadTimer);
  const show = (v) => {
    const bar = document.getElementById("load-bar");
    bar.setAttribute("aria-label", t("common.loading"));
    bar.hidden = !v;
    $main.setAttribute("aria-busy", String(v));
  };
  if (on) loadTimer = setTimeout(show, 300, true); else show(false);
}

async function render(hold) { // hold - sahifa tayyor bölgaç ham qöyilmasin (jonli yangilaş: foydalanuvçi yozyapti)
  const seq = ++state.renderSeq, hash = location.hash;
  const [kind, name, id, extra] = routeParts();
  const key = kind ? `${kind}/${name}` : "";
  const qi = location.hash.indexOf("?");
  const pageKey = key + (qi < 0 ? "" : location.hash.slice(qi)); // boşqa отбор - sahifalaş boşidan
  if (pageKey !== state.pageKey) { state.pages.clear(); state.pageKey = pageKey; }
  if (state.groupResult && state.groupResult.key !== key) state.groupResult = null; // boşqa bölimga ötildi
  pickSubsystem(kind, name);
  buildNav();
  for (const a of document.querySelectorAll("#nav a, #tabs a, #sys-menu a")) a.classList.toggle("active", a.dataset.key === key || (a.dataset.sub !== undefined && a.dataset.sub === state.sub));
  document.body.classList.remove("nav-open");
  if (kind !== "document" || state.openedForm !== `${name}/${id}`) { // boşqa forma: on_open xabarlari unga tegişli emas
    state.openedForm = "";
    dropUserMessages("form-open");
  }
  moveUserMessages(!!id && !!pendingTabClose);
  if (!hold) pageLoading(true);

  let view;
  let failed = false;
  try {
    const recId = id === "new" ? null : id;
    switch (kind) {
      case undefined: view = await homeView(); break;
      case "catalog": view = id ? await catalogForm(name, recId) : await catalogList(name); break;
      case "processor": view = await processorView(name); break;
      case "calcreg": view = await calcRegisterView(name); break;
      case "mapping": view = await mappingView(name); break;
      case "task": view = id ? await taskForm(name, recId) : await taskList(name); break;
      case "document": view = id ? await documentForm(name, recId) : await documentList(name); break;
      case "register": view = await registerView(name); break;
      case "info": view = await infoView(name); break;
      case "chart": view = id ? await chartAccountForm(name, recId) : await chartView(name); break;
      case "ledger": view = await ledgerView(name); break;
      case "turnover": view = await turnoverView(name); break;
      case "ledgerbalance": view = await ledgerBalanceView(name); break;
      case "regturnover": view = await regTurnoverView(name); break;
      case "report": view = await reportView(name); break;
      case "dashboard": view = await dashboardView(name); break;
      case "journal": view = await journalView(name); break;
      case "query": view = queryView(); break;
      case "users": view = await usersView(); break;
      case "constants": view = await constantsView(); break;
      case "lockdate": view = await lockDateView(); break;
      case "branding": view = await brandingView(); break;
      case "ai": view = await aiSettingsView(); break;
      case "onec": view = await onecView(); break;
      case "outbox": view = await outboxView(); break;
      case "http-endpoints": view = await httpEndpointsView(); break;
      case "mailboxes": view = await mailboxesView(); break;
      case "telegram": view = await telegramView(); break;
      case "phone": view = await phoneView(); break;
      case "phone-calls": view = await phoneCallsView(); break;
      case "datasets": view = await datasetsView(); break;
      case "formpreview": view = await formPreviewView(name, id); break;
      case "bi": view = name === "chart" ? await biChartEditor(id) : name === "dash" ? await biDashView(id) : name === "dash-edit" ? await biDashEditor(id) : await biCatalogView(); break;
      case "repost": view = await repostView(); break;
      case "bulkpost": view = await bulkPostView(); break;
      case "backups": view = await backupsView(); break;
      case "exports": view = await exportsView(); break;
      case "update": view = await updateView(); break;
      case "help": view = await helpView(name, id); break;
      case "trash": view = await trashView(); break;
      case "jobs": view = await jobsView(name); break;
      case "bugreport": view = await bugReportView(); break;
      case "stages": view = await stagesView(); break;
      case "approvals": view = await approvalsView(); break;
      case "exchange": view = await exchangeView(); break;
      case "account": view = accountView(); break;
      case "settings": view = settingsView(); break;
      case "allcatalogs": view = allCatalogsView(); break;
      case "ext-files": view = await extFilesView(); break;
      case "features": view = await featuresView(); break;
      case "print": view = await printView("documents", name, id, extra); break;
      case "print-catalog": view = await printView("catalogs", name, id, extra); break;
      case "pos": view = await posView(name); break;
      default: throw new Error(t("common.page_not_found"));
    }
  } catch (err) {
    failed = true;
    view = h("div", null, pageHead(t("common.error"), ""), errorBox(err));
  }
  if (seq !== state.renderSeq) return; // foydalanuvchi boshqa sahifaga o'tib ulgurdi
  pageLoading(false);
  if (hold && hold()) { liveScheduleRefresh(hash); return; }
  if (!failed) { // 0.31: buyruqlar paneli (konfiguratsiyadagi command_panel)
    const pv = kind === "formpreview";
    const cpKind = pv ? String(name || "").replace(/^cmd-/, "") : kind;
    if ((cpKind === "document" || cpKind === "catalog") && (pv || id)) {
      try { applyCmdPanel(view, metaOf(cpKind + "s", pv ? id : name).command_panel); } catch { /* sxemada yo'q */ }
    } else if (cpKind === "journal") {
      try { applyCmdPanel(view, metaOf("journals", pv ? id : name).command_panel); } catch { /* sxemada yo'q */ }
    }
  }
  const tabsBar = failed ? null : pageTabsFor(kind, view);
  if (failed) pendingTabClose = null;
  // Ochiq formalar yorliqlari - ikkinchi qatorda "Главная" yonida (2026-12-01).
  document.getElementById("ptabs").replaceChildren(...(tabsBar ? [tabsBar] : []));
  const activeTab = document.querySelector("#ptabs .ptab.active");
  if (activeTab) activeTab.scrollIntoView({ block: "nearest", inline: "nearest" }); // tor ekranda faol forma ko'rinsin
  const gridKey = document.activeElement && document.activeElement.dataset.grid;
  if (view.onCommit) view.onCommit();
  $main.replaceChildren(view);
  const sameGrid = gridKey && [...$main.querySelectorAll("[data-grid]")].find((x) => x.dataset.grid === gridKey);
  if (sameGrid) sameGrid.focus({ preventScroll: true });
  syncRowBars(); // sahifa tayyorlanguniça qator amali tugagan bölişi mumkin
  if (!failed) attachHelp(kind, name); // B80: "?" - shu obyekt uchun yordam
  // Formalar (hujjat, ma'lumotnoma elementi, topshiriq) — saqlanmagan o'zgarishlarni kuzatish (2026-12-01).
  if (id && (kind === "document" || kind === "catalog" || kind === "task") || kind === "constants" && !failed) watchDirty($main);
  else dirtyGuard = null;
  editingForm(!failed && kind === "document" && view.editable ? { doc: name, id } : null);
}

// ---------------------------------------------------------------------------
// Global qidiruv paneli (B36, 2026-12-01): Ctrl+K / Cmd+K yoki yuqori paneldagi tugma.
// Uch guruh: menyu obyektlari (brauzerda, darhol), ma'lumotnoma elementlari va raqamli hujjatlar
// (serverda, `?q=`, 250 ms kechiktirib; eskirgan javoblar tashlanadi). Ruxsat etilmagan turlar
// state.meta'da yo'q, bir tur xato bersa (masalan 403) panel buzilmaydi (Promise.allSettled).
// Ochish `location.hash` orqali - "saqlanmagan o'zgarishlar" himoyasi (onHashChange) ishlaydi.
// ---------------------------------------------------------------------------

const SEARCH_MENU_MAX = 8;
const SEARCH_HITS_PER_TYPE = 3;
const SEARCH_GROUP_MAX = 10;
const SEARCH_MIN_CHARS = 2;
const SEARCH_DEBOUNCE_MS = 250;

// searchMenuEntries - foydalanuvchi ko'radigan barcha obyektlar va tizim sahifalari (menyu bilan bir xil marshrutlar).
function searchMenuEntries() {
  const me = state.meta.me || {};
  const out = [];
  for (const [group, kind, title] of GROUPS) {
    for (const o of state.meta[group] || []) {
      if (!objVisible(kind, o.name)) continue;
      out.push({ text: lbl(o), ident: o.name, hint: t(title), href: objHref(kind, o.name) });
    }
  }
  const sys = (cond, path, key) => { if (cond) out.push({ text: t(key), ident: path, hint: t("nav.settings"), href: "#/" + path }); };
  sys(me.query !== false, "query", "nav.query");
  sys((state.meta.constants || []).length > 0, "constants", "nav.constants");
  sys(!!me.admin, "users", "nav.users");
  sys(!!me.admin, "lockdate", "nav.lock_date");
  sys(!!me.admin, "ai", "nav.ai");
  sys(!!me.admin && (state.meta.onec_sources || []).length > 0, "onec", "nav.onec");
  sys(!!me.admin, "bulkpost", "nav.bulkpost");
  sys(!!me.admin, "repost", "nav.repost");
  sys(!!me.admin, "backups", "nav.backups");
  sys(!!me.admin, "update", "nav.update");
  sys(!!state.meta.help_index || (state.meta.help || []).length > 0, "help", "nav.help");
  sys(!!me.admin, "trash", "nav.trash");
  sys(!!me.admin && !!state.meta.scheduled_jobs, "jobs", "nav.jobs");
  sys(true, "bugreport", "nav.report");
  sys(!!me.auth_enabled, "account", "nav.account");
  return out;
}

// searchMenu - nom (lbl) yoki identifikator bo'yicha katta-kichik harfga sezgir bo'lmagan qism-satr;
// nom boshidan mos kelganlar oldinda.
function searchMenu(q) {
  const needle = q.trim().toLowerCase();
  if (!needle) return [];
  const hits = [];
  for (const e of searchMenuEntries()) {
    const name = e.text.toLowerCase();
    const idx = name.indexOf(needle);
    if (idx >= 0 || e.ident.toLowerCase().includes(needle)) hits.push({ e, rank: idx === 0 ? 0 : 1 });
  }
  hits.sort((a, b) => a.rank - b.rank);
  return hits.slice(0, SEARCH_MENU_MAX).map((x) => x.e);
}

// searchRemote - ma'lumotnoma elementlari va raqamli hujjatlar; har tur alohida so'rov.
async function searchRemote(q) {
  const jobs = [];
  for (const cat of state.meta.catalogs || []) {
    if (!catSearchable(cat)) continue; // `?q=` matn maydonisiz (yoki search_fields: []) ro'yxatda xato beradi
    jobs.push({
      kind: "catalog",
      req: api("GET", `/api/v1/catalogs/${enc(cat.name)}?q=${enc(q)}&limit=${SEARCH_HITS_PER_TYPE}`),
      map: (r) => ({ text: refRowLabel(cat.name, r), ident: "", hint: lbl(cat), href: `#/catalog/${enc(cat.name)}/${enc(r.id)}` }),
    });
  }
  for (const doc of state.meta.documents || []) {
    // Raqamli hujjatlar va `search_fields` e'lon qilgan hujjatlar (2026-12-17: tabel qismi böyiça ham, masalan tovar nomi).
    if (!docSearchable(doc) || !(doc.numbered || doc.search_fields)) continue;
    jobs.push({
      kind: "document",
      req: api("GET", `/api/v1/documents/${enc(doc.name)}?q=${enc(q)}&limit=${SEARCH_HITS_PER_TYPE}&sort=date&order=desc`),
      map: (r) => ({ text: r.number || wall(r.date) || "…" + shortId(r.id), ident: "", hint: lbl(doc), href: `#/document/${enc(doc.name)}/${enc(r.id)}` }),
    });
  }
  const settled = await Promise.allSettled(jobs.map((j) => j.req));
  const res = { catalog: [], document: [] };
  settled.forEach((s, i) => {
    if (s.status !== "fulfilled" || !Array.isArray(s.value)) return;
    for (const r of s.value) res[jobs[i].kind].push(jobs[i].map(r));
  });
  res.catalog = res.catalog.slice(0, SEARCH_GROUP_MAX);
  res.document = res.document.slice(0, SEARCH_GROUP_MAX);
  return res;
}

let searchPalette = null; // ochiq panel bo'lsa {close}

function openSearchPalette() {
  if (searchPalette || !state.meta) return;
  const prevFocus = document.activeElement;
  let seq = 0;
  let timer = null;
  let active = 0;
  let loading = false;
  let remote = { catalog: [], document: [] };
  let menuHits = [];

  const input = h("input", { type: "text", class: "search-input", autocomplete: "off", spellcheck: "false", placeholder: t("search.placeholder"), "aria-label": t("search.placeholder") });
  const list = h("div", { class: "search-results", role: "listbox" });
  const panel = h("div", { class: "search-panel", role: "dialog", "aria-modal": "true" }, input, list);
  const overlay = h("div", { class: "search-overlay" }, panel);

  const groups = () => [
    { title: t("search.group_menu"), items: menuHits },
    { title: t("search.group_catalogs"), items: remote.catalog },
    { title: t("search.group_documents"), items: remote.document },
  ].filter((g) => g.items.length);
  const flat = () => groups().flatMap((g) => g.items);

  const open = (item) => {
    close();
    location.hash = item.href;
  };

  const paint = () => {
    const all = flat();
    if (active >= all.length) active = Math.max(0, all.length - 1);
    const q = input.value.trim();
    const kids = [];
    let n = 0;
    for (const g of groups()) {
      kids.push(h("div", { class: "search-group" }, g.title));
      for (const it of g.items) {
        const idx = n++;
        const row = h("div", { class: "search-item" + (idx === active ? " active" : ""), role: "option", "data-idx": String(idx) },
          h("span", { class: "search-text" }, it.text),
          h("span", { class: "search-hint muted small" }, it.hint));
        row.addEventListener("mouseenter", () => { active = idx; mark(); });
        row.addEventListener("mousedown", (e) => e.preventDefault()); // kiritish maydonidan fokus ketmasin
        row.addEventListener("click", () => open(it));
        kids.push(row);
      }
    }
    if (!q) kids.push(h("div", { class: "search-empty muted" }, t("search.hint")));
    else if (!all.length) kids.push(h("div", { class: "search-empty muted" }, loading ? t("search.searching") : t("search.nothing")));
    else if (loading) kids.push(h("div", { class: "search-empty muted small" }, t("search.searching")));
    list.replaceChildren(...kids);
    const cur = list.querySelector(".search-item.active");
    if (cur) cur.scrollIntoView({ block: "nearest" });
  };
  const mark = () => {
    for (const el of list.querySelectorAll(".search-item")) el.classList.toggle("active", Number(el.dataset.idx) === active);
    const cur = list.querySelector(".search-item.active");
    if (cur) cur.scrollIntoView({ block: "nearest" });
  };

  const onInput = () => {
    const q = input.value.trim();
    menuHits = searchMenu(q);
    active = 0;
    clearTimeout(timer);
    const my = ++seq; // eskirgan javoblarni tashlash
    remote = { catalog: [], document: [] };
    loading = false;
    if (q.length >= SEARCH_MIN_CHARS) {
      loading = true;
      timer = setTimeout(async () => {
        let res;
        try { res = await searchRemote(q); } catch (e) { res = { catalog: [], document: [] }; }
        if (my !== seq || !searchPalette) return;
        loading = false;
        remote = res;
        paint();
      }, SEARCH_DEBOUNCE_MS);
    }
    paint();
  };

  const onKey = (e) => {
    if (e.key === "Escape" || e.key === "Enter") e.stopPropagation(); // orqadagi sahifa va oynaga yetmaydi (Ctrl+Enter - ötkaziş)
    if (e.key === "Escape") { e.preventDefault(); close(); return; }
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      const all = flat();
      if (!all.length) return;
      e.preventDefault();
      active = (active + (e.key === "ArrowDown" ? 1 : -1) + all.length) % all.length;
      mark();
    } else if (e.key === "Enter") {
      const it = flat()[active];
      if (it) { e.preventDefault(); open(it); }
    } else if (e.key === "Tab") {
      e.preventDefault(); // fokus panel ichida qoladi
    }
  };

  function close() {
    clearTimeout(timer);
    seq++;
    document.removeEventListener("keydown", onKey, true);
    overlay.remove();
    searchPalette = null;
    if (prevFocus && prevFocus.focus && document.body.contains(prevFocus)) prevFocus.focus();
  }

  input.addEventListener("input", onInput);
  overlay.addEventListener("mousedown", (e) => { if (e.target === overlay) close(); });
  document.addEventListener("keydown", onKey, true);
  searchPalette = { close };
  document.body.append(overlay);
  paint();
  input.focus();
}

function setupSearch() {
  const btn = document.getElementById("search-btn");
  if (btn) {
    btn.replaceChildren(icon("search"), h("span", { class: "search-label" }, t("search.button")), h("kbd", null, "Ctrl+K"));
    btn.setAttribute("aria-label", t("search.button"));
    btn.title = t("search.button") + " (Ctrl+K)";
    btn.addEventListener("click", openSearchPalette);
    btn.hidden = false;
  }
  document.addEventListener("keydown", (e) => {
    if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return;
    if (!(e.key === "k" || e.key === "K" || e.code === "KeyK")) return;
    e.preventDefault();
    if (searchPalette) searchPalette.close(); else openSearchPalette();
  });
}

// ---------------------------------------------------------------------------
// Jonli ro'yxat va bildirishnomalar (B72): server -> brauzer SSE (`/api/v1/events`), token sarlavhada bo'lgani uchun
// EventSource emas, fetch oqimi. `change` - ochiq ro'yxat qayta chiziladi (o'z o'zgarishimiz va forma emas),
// ochiq formada esa "boshqa foydalanuvchi o'zgartirdi" ogohlantirishi (kiritilgan ma'lumot yo'qolmasin).
// `notify` - skriptdan xabar. Uzilsa 2..30 soniyada qayta ulanadi va ochiq ro'yxatni yangilaydi.
// ---------------------------------------------------------------------------

const live = { ctrl: null, delay: 2000, timer: 0, refreshTimer: 0, connectedOnce: false };

// change hodisasi turi -> UI marshrut turlari (ro'yxatlar).
const LIVE_ROUTES = { catalog: ["catalog"], document: ["document"], task: ["task"], register: ["register", "regturnover"], ledger: ["ledger", "turnover", "ledgerbalance"], info: ["info"] };

function liveStart() {
  if (live.ctrl) live.ctrl.abort();
  clearTimeout(live.timer);
  live.ctrl = new AbortController();
  liveConnect(live.ctrl.signal);
}

// Sahifa tark etilganda oqim uziladi: brauzer eski sahifani "orqaga" uçun xotirada saqlab, ulanişni 15 soniyagaça band
// qiladi, bitta serverga esa 6 ta ulaniş beradi - bir neça marta çiqib kirgan foydalanuvçida dastur qotardi (2026-12-26).
window.addEventListener("pagehide", () => {
  clearTimeout(live.timer);
  if (live.ctrl) live.ctrl.abort();
  if (editing.id) editingPost(editing.doc, editing.id, "leave", true).catch(() => {}); // F5 da öz "eski oynamiz" körinmasin
});
window.addEventListener("pageshow", (e) => { if (e.persisted && live.ctrl) liveStart(); });

async function liveConnect(signal) {
  const headers = { Accept: "text/event-stream", "X-Irmoq-Client": CLIENT_ID };
  const token = localStorage.getItem("irmoq_token");
  if (token) headers["Authorization"] = "Bearer " + token;
  let resp;
  try {
    resp = await fetch("/api/v1/events", { headers, signal, cache: "no-store" });
  } catch {
    if (!signal.aborted) liveRetry(signal);
    return;
  }
  if (resp.status === 401 || resp.status === 403) return; // kirgach (loginDialog) qayta boshlanadi
  if (!resp.ok || !resp.body) { liveRetry(signal); return; }
  live.delay = 2000;
  if (live.connectedOnce) liveScheduleRefresh(); // uzilish paytidagi o'zgarishlar
  live.connectedOnce = true;
  const reader = resp.body.getReader();
  const dec = new TextDecoder();
  let buf = "";
  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      buf += dec.decode(value, { stream: true });
      let i;
      buf = buf.replace(/\r\n/g, "\n");
      while ((i = buf.indexOf("\n\n")) >= 0) {
        const frame = buf.slice(0, i);
        buf = buf.slice(i + 2);
        let type = "message";
        const data = [];
        for (const line of frame.split("\n")) {
          if (line.startsWith("event:")) type = line.slice(6).trim();
          else if (line.startsWith("data:")) data.push(line.slice(5).trim());
        }
        if (!data.length) continue;
        let payload;
        try { payload = JSON.parse(data.join("\n")); } catch { continue; }
        liveDispatch(type, payload);
      }
    }
  } catch { /* uzildi */ }
  if (!signal.aborted) liveRetry(signal);
}

function liveRetry(signal) {
  clearTimeout(live.timer);
  live.timer = setTimeout(() => { if (!signal.aborted) liveConnect(signal); }, live.delay);
  live.delay = Math.min(live.delay * 2, 30000);
}

function liveDispatch(type, ev) {
  if (type === "ready") { // (qayta) ulandi: server almaşgan yoki yozuvimizni öçirgan bölişi mumkin
    editing.rev = 0;
    editing.sent = "";
    editing.byUser = false; // qayta ulaniş ham foydalanuvçi faolligi emas
    editingSync();
    return;
  }
  if (type === "editing") { editingShow(ev); return; }
  if (type === "backup") { // jadval böyiça zaxira tugadi: ogohlantiriş çiqadi yoki ketadi
    if (state.meta) state.meta.backup_errors = ev.errors;
    showBackupNotice();
    return;
  }
  if (type === "approval") {
    // Kelishuv: joriy qadam roliga so'rov, yuboruvchiga natija. Ochiq forma kartasi o'zi yangilanadi.
    window.dispatchEvent(new CustomEvent("irmoq-approval", { detail: ev }));
    const [kind, name, id] = routeParts();
    if (kind === "approvals") liveScheduleRefresh();
    if (kind === "document" && name === ev.document && id === ev.id) return;
    const docName = metaLbl("documents", ev.document);
    toast(ev.status === "pending" ? t("approval.request_toast", { doc: docName }) : ev.status === "approved" ? t("approval.done_approved", { doc: docName }) : t("approval.done_rejected", { doc: docName }), ev.status === "rejected" ? "err" : "info");
    return;
  }
  if (type === "repost") { // qayta ötkaziş boşlandi yoki tugadi: eslatma va ötkaziş belgilari
    showRepostNotice();
    const [kind, , id] = routeParts();
    if (!ev.running && !id && (kind === "document" || kind === "journal")) liveScheduleRefresh();
    return;
  }
  if (type === "notify") {
    const text = (ev.from ? ev.from + ": " : "") + ev.message;
    // Havolali bildirişnoma yopilguncha turadi: toast'ni keyingi "Готово" xabari bosib ketardi.
    if (ev.link) showUserMessages([{ text, href: ev.link }]); else toast(text, "info");
    return;
  }
  if (type === "job") {
    // 2026-12-07: fon ishi tugadi - ishlov sahifasida bo'lmasa xabar.
    const [kind, name] = routeParts();
    if (ev.kind === "export") {
      if (kind === "exports") { liveScheduleRefresh(); return; }
      const rt = metaLbl("reports", ev.object);
      toast(ev.state === "done" ? t("export.ready", { name: rt }) : t("export.failed", { name: rt }), ev.state === "done" ? "info" : "err");
      return;
    }
    if (ev.kind === "bulk_post") {
      if (kind !== "bulkpost") toast(ev.state === "done" ? t("bulkpost.finished") : t("bulkpost.stopped"), ev.state === "done" ? "info" : "err", "#/bulkpost");
      return;
    }
    if (kind === "processor" && name === ev.object) return;
    const title = metaLbl("processors", ev.object);
    toast(ev.state === "done" ? t("processor.bg_finished", { name: title }) : ev.state === "canceled" ? t("processor.bg_canceled") : t("processor.bg_failed", { err: title }), ev.state === "done" ? "info" : "err");
    return;
  }
  if (type !== "change" || (ev.client && ev.client === CLIENT_ID)) return;
  if (ev.action === "files") { // yozuvning özi özgarmagan: forma eskirmaydi, faqat fayllar röyxati
    for (const el of document.querySelectorAll(".attachments")) el.dispatchEvent(new CustomEvent("irmoq-files", { detail: ev }));
    return;
  }
  const [kind, name, id] = routeParts();
  const routes = LIVE_ROUTES[ev.kind] || [];
  if (kind === "journal" && ev.kind === "document") {
    const j = (state.meta.journals || []).find((x) => x.name === name);
    if (j && (j.documents || []).includes(ev.object)) liveScheduleRefresh();
    return;
  }
  if (!routes.includes(kind) || name !== ev.object) return;
  if (!id) { liveScheduleRefresh(); return; }
  if (ev.id && ev.id === id) liveStaleBanner();
}

// liveRefreshList - şu oynaning öz amali (keçikkan saqlaş yoki ötkaziş) ekrandagi röyxatni özgartirdi: jonli hodisa öz
// oynasiga qaytib kelmaydi, şuning uçun yangilaş şu yerda.
function liveRefreshList(kind, object) {
  if (!routeParts()[2]) liveDispatch("change", { kind, object });
}

// liveScheduleRefresh - ochiq RO'YXATNI qayta chizish (yig'ib, 600 ms dan keyin; oyna yoki forma ochiq bo'lsa kutiladi). hash -
// yangilanadigan sahifa: orada boşqasiga ötilgan bölsa unga tegilmaydi (kassada yiğilgan çek yöqolardi).
function liveScheduleRefresh(hash = location.hash) {
  clearTimeout(live.refreshTimer);
  live.refreshTimer = setTimeout(async () => {
    if (location.hash !== hash) return;
    const id = routeParts()[2];
    if (id) return; // formada avtomatik yangilanmaydi
    // Foydalanuvchi filtr yozyapti, oyna ochiq yoki sana çala (qayta çizişda yöqolardi) - keyinroq. Maʼlumot kelguniça ham boşlaşi mumkin.
    const busy = () => !!(document.querySelector(".overlay") || (document.activeElement && /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement.tagName) && $main.contains(document.activeElement)) || halfIn($main));
    if (busy()) { liveScheduleRefresh(hash); return; }
    const y = window.scrollY;
    const my = $main.scrollTop;
    await render(busy);
    if (location.hash !== hash) return;
    window.scrollTo(0, y);
    $main.scrollTop = my;
  }, 600);
}

function liveStaleBanner() {
  if ($main.querySelector(".live-stale")) return;
  const bar = h("div", { class: "card live-stale", role: "status" },
    h("span", null, t("live.stale")), " ",
    h("button", { type: "button", class: "btn", onclick: () => { dirtyGuard = null; render(); } }, t("live.reload")));
  $main.prepend(bar);
}

// takeSSO - SSO kirişidan qaytiş (`#sso`): tokenni server faqat kirişni boşlagan brauzerga beradi (api/oidc.go). Begona havolada
// javob 401 - joriy kiriş özgarmaydi.
async function takeSSO() {
  if (location.hash !== "#sso") return;
  history.replaceState(null, "", location.pathname + location.search + "#/");
  try {
    const r = await fetch("/api/v1/auth/oidc/session", { method: "POST" });
    if (r.ok) localStorage.setItem("irmoq_token", (await r.json()).token);
  } catch { /* kiriş sahifasi çiqadi */ }
}

async function init() {
  await takeSSO();
  await initI18n();
  setupLanguageSelect();
  setupZoom();
  setupTheme();
  document.getElementById("menu-toggle").setAttribute("aria-label", t("app.menu"));
  $main.replaceChildren(h("p", { class: "muted" }, t("common.loading")));
  document.getElementById("menu-toggle").addEventListener("click", () => {
    if (window.matchMedia("(max-width: 760px)").matches) document.body.classList.toggle("nav-open");
    else document.body.classList.toggle("nav-collapsed");
  });
  const sysBtn = document.getElementById("sys-btn");
  sysBtn.textContent = t("nav.system");
  sysBtn.addEventListener("click", (e) => { e.stopPropagation(); document.getElementById("sys-menu").hidden ^= true; });
  document.addEventListener("click", (e) => {
    if (e.target.closest && e.target.closest(".sys-lang")) return; // til tanlanayotganda menyu yopilmasin
    document.getElementById("sys-menu").hidden = true;
  });
  try {
    state.meta = await loadMeta();
  } catch (err) {
    $main.replaceChildren(h("h1", null, t("app.schema_not_loaded")), errorBox(err));
    return;
  }
  // Platforma versiyasi (2026-12-01) va konfiguratsiya (sxema) xeshi.
  const cfgVer = state.meta.about && state.meta.about.app && state.meta.about.app.version;
  const cfgName = appShortName();
  const verText = (cfgVer ? `${cfgName ? cfgName + " " : ""}${cfgVer} · ` : "") + (state.meta.platform_version ? `IRMOQ ${state.meta.platform_version} · ` : "") + t("app.schema_version", { version: String(state.meta.version).slice(0, 12) });
  document.getElementById("version").textContent = verText;
  document.getElementById("brand").title = verText; // versiya - nom ustida (qator joyini band qilmasin)
  await loadUIPrefs(); // rang sxemasi va tugmalar joyi (2026-12-06)
  if ((state.meta.subsystems || []).length) await loadNavSettings(); // B81
  buildNav();
  setupUserChip();
  setupSearch();
  window.addEventListener("hashchange", onHashChange);
  render();
  showLayerNotice();
  showIndexNotice();
  showBackupNotice();
  showChartNotice();
  showNavNotice();
  showNamesNotice();
  showStorageNotice();
  showRepostNotice();
  showWhatsNew();
  mountAIChat();
  liveStart();
}

// "Что нового" (B50d): konfiguratsiya yangilangach birinchi kirishda bir marta - yangi relizlar matni
// (`releases/<versiya>.md`, matn sifatida ko'rsatiladi, HTML emas).
function showWhatsNew() {
  const items = state.meta.whats_new || [];
  const ver = state.meta.about && state.meta.about.app && state.meta.about.app.version;
  if (!items.length || !ver) return;
  const key = "irmoq_whatsnew_seen";
  try { if (localStorage.getItem(key) === ver) return; } catch { /* saqlanmaydi */ }
  const close = () => { overlay.remove(); try { localStorage.setItem(key, ver); } catch { /* saqlanmaydi */ } };
  const overlay = h("div", { class: "overlay", onclick: (e) => { if (e.target === overlay) close(); } },
    h("div", { class: "card about-dialog", role: "dialog", "aria-modal": "true" },
      h("div", { class: "card-head" }, h("h2", null, t("whatsnew.title", { version: ver })), h("button", { type: "button", class: "icon-btn", onclick: close }, "✕")),
      items.map((it) => h("div", null, h("h3", null, it.version), h("div", { class: "whatsnew-text" }, it.text))),
      h("div", { class: "form-actions" }, h("span", { class: "spacer" }), h("button", { type: "button", class: "btn primary", onclick: close }, t("about.ok")))));
  document.body.append(overlay);
}

// B66: takrorlar tufayli yoqilmagan noyob indekslar - administratorga (matn serverdan, tafsilot sarlavha ustida).
function showIndexNotice() {
  const box = document.getElementById("index-notice");
  const list = state.meta && state.meta.index_problems;
  if (!box || !list || !list.length) return;
  box.replaceChildren(h("span", null, t("index.problems", { n: list.length })));
  box.title = list.join("\n");
  box.hidden = false;
}

// Oxirgi zaxira nusxa olinmagan, tekşiruvdan ötmagan yoki S3 ga yuklanmagan (O144) - administratorga.
function showBackupNotice() {
  const box = document.getElementById("backup-notice");
  const list = (state.meta && state.meta.backup_errors) || [];
  if (!box) return;
  box.replaceChildren(h("a", { href: "#/backups" }, t("backup.problems")));
  box.title = list.join("\n");
  box.hidden = !list.length;
}

// Sxemadagi balansdan taşqari belgilar bazaga yozilmagan: dastur bazadagi eski belgilar bilan işlayapti (2026-12-31).
function showChartNotice() {
  const box = document.getElementById("chart-notice");
  const list = (state.meta && state.meta.chart_problems) || [];
  if (!box) return;
  box.replaceChildren(h("span", null, t("chart.problems") + (state.meta && state.meta.configurator ? " " + t("chart.problems_play") : "")));
  box.title = list.join("\n");
  box.hidden = !list.length;
}

// Menyuda bir bo'limda bir xil nom bilan ko'rinadigan elementlar (2026-12-06) - administratorga.
function showNavNotice() {
  const box = document.getElementById("nav-notice");
  const list = state.meta && state.meta.nav_problems;
  if (!box || !list || !list.length) return;
  box.replaceChildren(h("span", null, t("nav.problems", { n: list.length })));
  box.title = list.join("\n");
  box.hidden = false;
}

// Nomsiz elementlar (2026-12-06): joriy tilda sinonimi yo'q obyekt, maydon va tabel qismlari - foydalanuvchi
// ularni identifikator bilan ko'radi ("rows"). Faqat administratorga; yopilsa shu til uchun sessiya davomida chiqmaydi.
function missingNameText(m) {
  if (m.what === "section") return `${m.object}: ${t("doc.section").toLowerCase()} ${m.name}`;
  if (m.what === "field") return `${m.object}.${m.name}`;
  return m.object;
}

async function showNamesNotice() {
  const box = document.getElementById("names-notice");
  const me = state.meta && state.meta.me;
  if (!box || (me && me.admin === false)) return;
  const key = "irmoq_names_notice_" + i18n.lang;
  if (sessionStorage.getItem(key)) return;
  let res;
  try { res = await api("GET", `/api/v1/missing-names?lang=${enc(i18n.lang)}`); } catch { return; }
  const items = (res && res.items) || [];
  if (!items.length) { box.hidden = true; return; }
  const close = h("button", { type: "button", class: "icon-btn", title: t("common.close") }, "✕");
  close.addEventListener("click", () => { sessionStorage.setItem(key, "1"); box.hidden = true; });
  box.replaceChildren(h("span", null, t("names.missing", { n: items.length })),
    h("a", { class: "btn", href: "/configurator", target: "_blank" }, t("nav.configurator")), close);
  box.title = items.slice(0, 40).map(missingNameText).join("\n") + (items.length > 40 ? "\n..." : "");
  box.hidden = false;
}

// Konfiguratsiya qatlami xatosi (B64): dastur asos konfiguratsiya bilan ochilgan - administratorga.
function showLayerNotice() {
  const box = document.getElementById("layer-notice");
  const cl = state.meta && state.meta.config_layer;
  if (!box || !cl || (!cl.error && !cl.conflicts)) return;
  box.replaceChildren(h("span", null, cl.error ? t("layer.error") : t("layer.conflicts", { n: cl.conflicts })),
    h("a", { class: "btn", href: "/configurator", target: "_blank" }, t("nav.configurator")));
  box.title = cl.error;
  box.hidden = false;
}

// Baza hajmi ogohlantirishi (2026-09-19): SQLite kattalashganda serverga o'tish eslatmasi.
// Sessiya davomida yopilsa — shu daraja qayta chiqmaydi; daraja o'zgarsa (notice -> move) yana ko'rinadi.
async function showStorageNotice() {
  const box = document.getElementById("storage-notice");
  try {
    const st = await api("GET", "/api/v1/storage");
    if (st.advice !== "notice" && st.advice !== "move") return;
    let dismissed = "";
    try { dismissed = sessionStorage.getItem("irmoq_storage_notice") || ""; } catch (e) { /* brauzer saqlashi yo'q */ }
    if (dismissed === st.advice) return;
    const group = (n) => String(n).replace(/\B(?=(\d{3})+(?!\d))/g, " ");
    const text = t("storage." + st.advice, {
      rows: group(st.movement_rows),
      size: (st.size_bytes / (1 << 30)).toFixed(1),
      move: group(st.move_rows),
    });
    const close = h("button", { class: "btn", type: "button" }, t("storage.dismiss"));
    close.addEventListener("click", () => {
      box.hidden = true;
      try { sessionStorage.setItem("irmoq_storage_notice", st.advice); } catch (e) { /* ixtiyoriy */ }
    });
    box.className = "storage-notice " + st.advice;
    box.replaceChildren(h("span", null, text), close);
    box.hidden = false;
  } catch (e) {
    // Ogohlantirish ixtiyoriy: xato bo'lsa jim o'tamiz.
  }
}

init();

// ---------------------------------------------------------------------------
// Kassir ekrani (K2, 2026-12-12; metadata/pos.go, docs/pos_screen.md): `#/pos/<Hujjat>`. Skaner yoki qidiruv
// bilan qator qöşiladi, jami serverda (formula, /compute), tölov oynasi (F2), hujjat saqlanib ötkaziladi
// (post_external client bo'lsa - so'rovni brauzer yuboradi), bosma şakl yangi oynada. Pul hisobi - matn
// (decimal), float yöq; qaytim - BigInt (decSum).
// ---------------------------------------------------------------------------

// negDec - decimal matn ishorasini almaştiradi ("-" + "-5" xato bo'lmasin).
function negDec(v) { const x = String(v); return x.startsWith("-") ? x.slice(1) : "-" + x; }

async function posView(name) {
  const doc = metaOf("documents", name);
  const pos = doc.pos;
  if (!pos) throw new Error(t("pos.not_configured", { name: lbl(doc) }));
  const sec = doc.sections.find((s) => s.name === pos.section);
  const fieldOf = (list, n) => (n ? list.find((f) => f.name === n) : null);
  const itemF = fieldOf(sec.fields, pos.item);
  const qtyF = fieldOf(sec.fields, pos.quantity);
  const priceF = fieldOf(sec.fields, pos.price);
  const amountF = fieldOf(sec.fields, pos.amount);
  const totalF = fieldOf(doc.header, pos.total);
  const payFs = (pos.payments || []).map((n) => fieldOf(doc.header, n)).filter(Boolean);
  const headFs = (pos.head || []).map((n) => fieldOf(doc.header, n)).filter(Boolean);
  const watched = new Set(doc.on_change || []);
  const ext = doc.post_external;
  const st = state.pos || (state.pos = new Map());
  const cartKey = `irmoq_pos:${(state.meta.me || {}).name || ""}:${name}`;
  const desk = st.get(cartKey) || {}; // owner - savatni saqlaydigan oxirgi körinişi, paying - ketayotgan tölov
  st.set(cartKey, desk);
  await desk.paying; // sahifadan çiqib qaytildi: çekning natijasini kutadi, aks holda savat ikkinçi marta sotilardi
  const owner = desk.owner = {};
  const cart = await posCart(cartKey, name);
  const keep = cart.head || {};

  const constVals = headFs.some((f) => f.default_constant) ? (await api("GET", "/api/v1/constants")).values : {};
  const headInputs = headFs.map((f) => {
    const v = keep[f.name] !== undefined ? keep[f.name] : (f.default_constant ? constVals[f.default_constant] : undefined);
    const i = input(f, v ?? "", {});
    i.el.addEventListener("change", () => { keep[f.name] = rawValueOf(f, i); recompute(); });
    return [f, i];
  });
  const headVals = () => Object.fromEntries(headInputs.map(([f, i]) => [f.name, rawValueOf(f, i)]));

  const root = h("div", { class: "pos" });
  const at = location.hash;
  const onPage = () => root.isConnected && location.hash === at;
  let rows = cart.rows || []; // [{vals: {maydon: xom qiymat}, label}]
  let sel = -1;
  let total = "0";
  let docId = cart.docId || null; // saqlangan, lekin hali ötkazilmagan çek (qayta uriniş uçun)
  let sent = cart.sent || ""; // öşa çekning bazadagi mazmuni (content): savat keyin özgargan bölsa qayta saqlanadi
  // stored - savat va tepadagi maydonlar şu oynada saqlanadi: boşqa sahifaga ötib qaytilganda yoki sahifa yangilanganda turadi.
  let draft = cart.draft || null; // javobi hali kelmagan yangi çek {key, body, text}: qayta urinişda aynan şu sörov takrorlanadi
  const stored = () => {
    if (desk.owner !== owner) return; // sahifaning yangi körinişi oçilgan
    try { sessionStorage.setItem(cartKey, JSON.stringify({ head: keep, rows: rows.map(({ vals, label }) => ({ vals, label })), docId, sent, draft })); } catch { /* töla */ }
    root.dataset.cart = rows.length ? "1" : "";
  };
  let busy = false;
  const qScale = qtyF.scale || 0;
  const aScale = (totalF || amountF || qtyF).scale || 0;

  const status = h("div", { class: "pos-status" });
  const search = h("input", { type: "text", class: "pos-search", autocomplete: "off", placeholder: t("pos.search_placeholder") });
  const hits = h("div", { class: "pos-hits" });
  hits.hidden = true;
  const tbody = h("tbody");
  const totalEl = h("div", { class: "pos-total-sum" });
  const payBtn = h("button", { type: "button", class: "btn primary pos-pay" }, t("pos.pay"));
  const clearBtn = h("button", { type: "button", class: "btn" }, t("pos.clear"));

  const rawRows = () => rows.map((r) => ({ ...r.vals }));
  let computeSeq = 0;
  // Ketayotgan işlar (tovar qidiruvi, narx, jami): tölov oynasi ularni kutadi - eski jami yoki narxsiz qator bilan oçilmasin.
  const jobs = new Set();
  const job = (p) => { const off = () => jobs.delete(p); jobs.add(p); p.then(off, off); return p; };
  let notices = 0; // kassir körişi kerak bölgan xabar yoki tanlov: kutiş paytida çiqsa tölov oynasi oçilmaydi
  const recompute = () => job(compute());
  async function compute() {
    const seq = ++computeSeq;
    drawRows();
    if (!rows.length) { total = "0"; drawTotal(); return; }
    try {
      const hdr = headVals();
      for (const f of payFs) hdr[f.name] = hdr[f.name] ?? "0";
      const res = await api("POST", `/api/v1/documents/${enc(name)}/compute`, {
        header: Object.fromEntries(Object.entries(hdr).filter(([k]) => !(fieldOf(doc.header, k) || {}).formula)),
        sections: { [sec.name]: rawRows() },
      });
      if (seq !== computeSeq) return;
      const out = (res.sections || {})[sec.name] || [];
      out.forEach((r, i) => { if (rows[i] && amountF && r[amountF.name] != null) rows[i].vals[amountF.name] = String(r[amountF.name]); });
      total = totalF && res.header && res.header[totalF.name] != null ? String(res.header[totalF.name])
        : decSum(rows.map((r) => (amountF ? r.vals[amountF.name] : "0")), aScale);
    } catch (err) {
      if (seq === computeSeq) setStatus(err, "err");
      return;
    }
    drawRows();
    drawTotal();
  }
  const drawTotal = () => { totalEl.textContent = fmtDec(total); };

  // Qator elementlari BIR marta yasaladi, keyin faqat qiymati yangilanadi: qayta çizilsa, siçqonça bilan kirilgan
  // katak fokusni (va yozilayotgan sonni) yöqotardi.
  function rowEl(r) {
    const numIn = (cls, commit) => {
      const el = h("input", { type: "text", class: cls });
      wireNumInput(el);
      el.addEventListener("change", () => commit(normNum(el.value)));
      el.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); search.focus(); } }); // keyingi skaner qidiruvga tuşsin
      return el;
    };
    const el = {
      no: h("td", { class: "num muted" }),
      qty: numIn("pos-qty", (v) => setQty(r, v)),
      price: priceF ? numIn("pos-price", (v) => { r.vals[priceF.name] = v; recompute(); }) : null,
      amount: amountF ? h("td", { class: "num" }) : null,
    };
    el.tr = h("tr", { onclick: () => { sel = rows.indexOf(r); drawRows(); } },
      el.no,
      h("td", null, r.label),
      h("td", { class: "num" }, el.qty),
      priceF ? h("td", { class: "num" }, el.price) : null,
      el.amount,
      h("td", null, h("button", { type: "button", class: "icon-btn", title: t("pos.remove"), onclick: (e) => { e.stopPropagation(); removeRow(rows.indexOf(r)); } }, "✕")));
    return el;
  }
  function drawRows() {
    const put = (el, v) => { if (el && document.activeElement !== el) setNumInput(el, v); };
    rows.forEach((r, i) => {
      const el = r.el || (r.el = rowEl(r));
      el.tr.classList.toggle("sel", i === sel);
      el.no.textContent = String(i + 1);
      put(el.qty, r.vals[qtyF.name]);
      if (priceF) put(el.price, r.vals[priceF.name]);
      if (amountF) el.amount.textContent = fmtDec(r.vals[amountF.name] ?? "");
    });
    if (tbody.children.length !== rows.length || rows.some((r, i) => tbody.children[i] !== r.el.tr)) tbody.replaceChildren(...rows.map((r) => r.el.tr));
    payBtn.disabled = busy || !rows.length;
    stored();
  }

  function setQty(r, v) {
    if (!/^\d+(\.\d+)?$/.test(v) || /^0+(\.0+)?$/.test(v)) {
      setStatus(t("pos.bad_qty"), "err");
      setNumInput(r.el.qty, r.vals[qtyF.name]); // katak hali fokusda - drawRows unga tegmaydi
      return;
    }
    r.vals[qtyF.name] = v;
    setStatus("");
    recompute();
  }
  function removeRow(i) {
    rows.splice(i, 1);
    sel = Math.min(sel, rows.length - 1);
    recompute();
  }

  const addItem = (id, label, qty) => job(addRow(id, label, qty));
  async function addRow(id, label, qty) {
    const ex = rows.findIndex((r) => r.vals[itemF.name] === id);
    if (ex >= 0) {
      rows[ex].vals[qtyF.name] = decSum([rows[ex].vals[qtyF.name], qty], qScale);
      sel = ex;
      return recompute();
    }
    const row = { vals: { [itemF.name]: id, [qtyF.name]: qty }, label };
    if (priceF) row.vals[priceF.name] = "0";
    rows.push(row);
    sel = rows.length - 1;
    if (watched.has(`${sec.name}.${itemF.name}`)) {
      try {
        const res = await api("POST", `/api/v1/documents/${enc(name)}/on-change`, {
          field: `${sec.name}.${itemF.name}`, header: { date: fromLocalInput(nowLocalInput()), ...headVals() }, row: { ...row.vals }, sections: { [sec.name]: rawRows() },
        });
        for (const [k, v] of Object.entries(res.row || {})) if (k !== itemF.name && k !== qtyF.name) row.vals[k] = v == null ? "" : String(v);
      } catch (err) { setStatus(err, "err"); }
    }
    return recompute();
  }

  // Skaner/qidiruv: "3*kod" - miqdor bilan; avval ştrix-kod registri, keyin ma'lumotnoma qidiruvi.
  async function lookup(text) {
    let q = text.trim();
    let qty = "1";
    const m = /^(\d+(?:[.,]\d+)?)\*(.+)$/.exec(q);
    if (m) { qty = normNum(m[1]); q = m[2].trim(); }
    if (!q) return;
    if (pos.barcode) {
      const found = await api("GET", `/api/v1/info-registers/${enc(pos.barcode.register)}?${enc(pos.barcode.code)}=${enc(q)}&limit=1`).catch(() => []);
      const r = Array.isArray(found) && found[0];
      if (r && r[pos.barcode.item]) {
        search.value = "";
        return addItem(r[pos.barcode.item], await refLabelOf(itemF.ref_name, r[pos.barcode.item]), qty);
      }
    }
    const list = await refSearch(itemF.ref_name, q, 20, refServerFilter(itemF));
    if (!list.length) { setStatus(t("pos.not_found", { q }), "err"); return; }
    if (list.length === 1) {
      search.value = "";
      return addItem(list[0].id, refRowLabel(itemF.ref_name, list[0]), qty);
    }
    showHits(list, qty);
  }
  let hitList = [], hitQty = "1", hitActive = 0;
  function showHits(list, qty) {
    hitList = list; hitQty = qty; hitActive = 0; notices++;
    drawHits();
    hits.hidden = false;
  }
  function drawHits() {
    hits.replaceChildren(...hitList.map((row, i) => h("div", { class: "pos-hit" + (i === hitActive ? " active" : ""), onmousedown: (e) => { e.preventDefault(); pickHit(i); } }, refRowLabel(itemF.ref_name, row))));
  }
  function pickHit(i) {
    const row = hitList[i];
    hits.hidden = true;
    search.value = "";
    if (row) addItem(row.id, refRowLabel(itemF.ref_name, row), hitQty);
    search.focus();
  }
  search.addEventListener("keydown", (e) => {
    if (!hits.hidden && (e.key === "ArrowDown" || e.key === "ArrowUp")) {
      e.preventDefault();
      hitActive = (hitActive + (e.key === "ArrowDown" ? 1 : hitList.length - 1)) % hitList.length;
      drawHits();
      return;
    }
    if (e.key === "Enter") {
      e.preventDefault();
      if (!hits.hidden) { pickHit(hitActive); return; }
      setStatus("");
      job(lookup(search.value).catch((err) => setStatus(err, "err")));
    }
    if (e.key === "Escape" && !hits.hidden) { e.stopPropagation(); hits.hidden = true; }
  });
  search.addEventListener("blur", () => setTimeout(() => { hits.hidden = true; }, 150));

  function setStatus(msg, kind, extra) {
    if (kind === "err") notices++;
    status.replaceChildren();
    if (msg) status.append(h("div", { class: "alert " + (kind || "ok") }, msg instanceof Error ? [errText(msg), errTech(msg)] : msg, extra || null));
  }
  // markError - xato çek qatoriga yoki tepadagi maydonga tegişli bölsa ötib belgilaydi.
  function markError(err) {
    const f = err.field;
    if (!f || f.group !== "documents" || f.object !== name) return;
    if (!f.section) {
      const hit = headInputs.find(([x]) => x.name === f.field);
      if (hit) markField(hit[1].el);
      return;
    }
    if (f.section !== sec.name || !rows[f.row - 1]) return;
    sel = f.row - 1;
    drawRows();
    const tr = tbody.children[sel];
    markField((priceF && f.field === priceF.name && tr.querySelector(".pos-price")) || (f.field === qtyF.name && tr.querySelector(".pos-qty")) || tr.children[1]);
  }
  const reset = () => {
    rows = []; sel = -1; total = "0"; docId = null; sent = ""; draft = null;
    search.value = "";
    drawRows(); drawTotal();
    search.focus();
  };
  clearBtn.addEventListener("click", () => { if (!rows.length || window.confirm(t("pos.confirm_clear"))) { reset(); setStatus(""); } });

  // headMissing - tepadagi böş majburiy maydonlar (masalan kassa) tölovdan OLDIN aytiladi: avval buni faqat server,
  // kassir pulni olgandan keyin aytardi.
  // actions - xato yonidagi tugmalar (qayta uriniş): sana tuzatilgaç ham kerak bölgani uçun sabab bilan birga qoladi.
  function headMissing(actions) {
    const bad = headInputs.filter(([f, i]) => halfIn(i.el) || (!f.optional && !f.formula && f.type !== "bool" && [null, undefined, ""].includes(rawValueOf(f, i))));
    if (!bad.length) return false;
    clearFieldMarks();
    setStatus(bad.map(([f, i]) => t(halfIn(i.el) ? "errmsg.datetime_partial" : "errmsg.required", { label: lbl(f) })).join(". "), "err", actions);
    for (const [, i] of bad.slice(1)) flagField(i.el);
    markField(bad[0][1].el);
    return true;
  }

  // Tölov oynasi: birinçi tölov maydoniga jami qöyiladi; ortiqçasi - qaytim, u birinçi (naqd) maydondan ayriladi.
  async function payDialog() {
    if ((!rows.length && !jobs.size) || busy) return;
    const before = notices;
    if (document.activeElement !== search && root.contains(document.activeElement)) search.focus(); // F2: katak va maydonda yozilayotgani qabul qilinadi
    if (headMissing()) return;
    while (jobs.size) await Promise.all(jobs);
    if (!rows.length || busy || notices !== before || !onPage() || document.querySelector(".overlay") || headMissing()) return;
    const ins = payFs.map((f, i) => {
      const el = h("input", { type: "text", class: "pos-pay-in", value: i === 0 ? total : "" });
      wireNumInput(el);
      return [f, el];
    });
    const change = h("div", { class: "pos-change" });
    const err = h("div");
    const paid = () => decSum(ins.map(([, el]) => normNum(el.value) || "0"), aScale);
    const diff = () => decSum([paid(), negDec(total)], aScale);
    const upd = () => {
      const d = diff();
      change.textContent = d.startsWith("-") ? t("pos.left", { sum: fmtDec(d.slice(1)) }) : t("pos.change", { sum: fmtDec(d) });
      change.classList.toggle("neg", d.startsWith("-"));
    };
    for (const [, el] of ins) el.addEventListener("input", upd);
    upd();
    const close = () => { overlay.remove(); document.removeEventListener("keydown", onKey, true); window.removeEventListener("hashchange", close); search.focus(); };
    window.addEventListener("hashchange", close); // boşqa sahifaga ötilsa oyna u yerda qolmasin
    const ok = h("button", { type: "button", class: "btn primary" }, t("pos.confirm_pay"));
    const submit = () => {
      if (diff().startsWith("-")) { setError(err, new Error(t("pos.paid_less"))); return; }
      const vals = Object.fromEntries(ins.map(([f, el]) => [f.name, normNum(el.value) || "0"]));
      const d = diff();
      if (!/^0+(\.0+)?$/.test(d)) vals[payFs[0].name] = decSum([vals[payFs[0].name], negDec(d)], aScale);
      if (vals[payFs[0].name].startsWith("-")) { setError(err, new Error(t("pos.change_too_big"))); return; }
      close();
      pay(vals, d);
    };
    ok.addEventListener("click", submit);
    const onKey = (e) => {
      if (!isTopOverlay(overlay)) return; // ustida qidiruv oçiq: Enter pulni ötkazmaydi
      if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(); }
      if (e.key === "Enter") { e.preventDefault(); e.stopPropagation(); submit(); }
    };
    document.addEventListener("keydown", onKey, true);
    const overlay = h("div", { class: "overlay" },
      h("div", { class: "card pos-pay-dialog" },
        h("div", { class: "card-head" }, h("h2", null, t("pos.pay_title")), h("button", { type: "button", class: "icon-btn", onclick: close }, "✕")),
        h("div", { class: "pos-pay-total" }, t("pos.total"), ": ", h("b", null, fmtDec(total))),
        formGrid(ins.map(([f, el]) => [lbl(f), el])),
        change, err,
        h("div", { class: "form-actions" }, ok, h("button", { type: "button", class: "btn", onclick: close }, t("common.cancel")))));
    document.body.append(overlay);
    if (ins[0]) { ins[0][1].focus(); ins[0][1].select(); }
  }

  // Taşqi tizim (post_external, client): so'rovni brauzer yuboradi, javob serverga qaytadi.
  async function externalViaBrowser(id) {
    const base = `/api/v1/documents/${enc(name)}/${enc(id)}/external`;
    const cur = await api("GET", base);
    if (cur.status === "done") return;
    const prep = await api("POST", base + "/prepare", {});
    if (prep.done) return; // natija so'rovsiz (sinov rejimi)
    const req = prep.request;
    const ctl = new AbortController();
    const timer = setTimeout(() => ctl.abort(), prep.timeout_ms || 30000);
    let resp, body;
    try {
      resp = await fetch(req.url, { method: req.method, headers: req.headers || {}, body: req.method === "GET" ? undefined : req.body, signal: ctl.signal });
      body = await resp.text();
    } catch (e) {
      clearTimeout(timer);
      await api("POST", base + "/finish", { error: String(e && e.message || e) });
      return;
    }
    clearTimeout(timer);
    await api("POST", base + "/finish", { status: resp.status, body });
  }

  // content - çekning saqlanadigan mazmuni (sanasiz); hisoblanadigan maydonlarni server özi hisoblaydi.
  const typedOnly = (vals, fields) => Object.fromEntries(Object.entries(vals).filter(([k]) => !(fieldOf(fields, k) || {}).formula));
  const content = (payVals) => ({ header: { ...typedOnly(headVals(), doc.header), ...payVals }, sections: { [sec.name]: rows.map((r) => typedOnly(r.vals, sec.fields)) } });
  // saveReceipt - çek birinçi marta yaratiladi; ötmay qolgan çek savat özgargan bölsagina yangilanadi. Fiskal javobi
  // nomaʼlum çekka tegilmaydi: çek çiqqan bölişi mumkin, buni keyingi qadam aytadi.
  async function saveReceipt(payVals) {
    const body = content(payVals), text = JSON.stringify(body);
    const url = `/api/v1/documents/${enc(name)}`;
    if (!docId) {
      draft = draft || { key: CLIENT_ID + "-" + Date.now().toString(36), text, body: { ...body, header: { ...body.header, date: fromLocalInput(nowLocalInput()) } } };
      stored();
      try {
        docId = (await api("POST", url, draft.body, { user: true, key: draft.key })).id;
        sent = draft.text;
        draft = null;
      } catch (err) {
        if (!noAnswer(err)) draft = null; // rad etildi: çek yaratilmagan
        throw err;
      } finally {
        stored();
      }
    }
    if (text === sent) return;
    if (ext && (await api("GET", `${url}/${enc(docId)}/external`)).status === "pending") return;
    body.header.date = fromLocalInput(nowLocalInput());
    await api("PUT", `${url}/${enc(docId)}`, body);
    sent = text;
    stored();
  }

  const pay = (payVals, change) => (desk.paying = sell(payVals, change));
  async function sell(payVals, change) {
    busy = true; drawRows();
    clearFieldMarks();
    let failed = null;
    setStatus(t("pos.sending"), "info");
    try {
      await saveReceipt(payVals);
      if (ext && ext.transport === "client") await externalViaBrowser(docId);
      await api("POST", `/api/v1/documents/${enc(name)}/${enc(docId)}/post`, {});
      const id = docId;
      const changeMsg = /^0+(\.0+)?$/.test(change) ? "" : " " + t("pos.change", { sum: fmtDec(change) });
      reset();
      if (!onPage()) toast(t("pos.done") + changeMsg);
      setStatus(t("pos.done") + changeMsg, "ok", h("a", { class: "btn small", href: `#/document/${enc(name)}/${enc(id)}` }, t("pos.open_doc")));
      if (pos.print) window.open(`${location.pathname}#/print/${enc(name)}/${enc(id)}/${enc(pos.print)}`, "_blank");
    } catch (err) {
      const actions = [], box = h("span", { class: "pos-err-actions" });
      const again = () => { // savat özgargan - tölov yangidan söraladi
        if (headMissing(box)) return;
        if (JSON.stringify(content(payVals)) === sent) pay(payVals, change); else payDialog();
      };
      if (docId) actions.push(h("a", { class: "btn small", href: `#/document/${enc(name)}/${enc(docId)}` }, t("pos.open_doc")));
      if (err.code === "external_unknown" && docId) {
        const id = docId;
        actions.push(h("button", { type: "button", class: "btn small", onclick: async () => {
          if (headMissing(box) || !window.confirm(t("pos.confirm_reset"))) return;
          try { await api("POST", `/api/v1/documents/${enc(name)}/${enc(id)}/external/reset`, {}); again(); } catch (e) { setStatus(e, "err"); }
        } }, t("pos.reset_retry")));
      } else if (docId) {
        actions.push(h("button", { type: "button", class: "btn small", onclick: again }, t("pos.retry")));
      }
      box.append(...actions);
      if (!onPage()) toast(err, "err");
      setStatus(err, "err", box);
      failed = err;
    } finally {
      busy = false; drawRows();
    }
    if (failed) markError(failed);
  }
  payBtn.addEventListener("click", payDialog);

  // Klaviatura: F2 tölov, F4 miqdor, Delete - tanlangan qator, Esc - qidiruvga.
  const onKey = (e) => {
    if (!root.isConnected) { document.removeEventListener("keydown", onKey); return; }
    if (document.querySelector(".overlay")) return;
    const inInput = /INPUT|SELECT|TEXTAREA/.test((e.target && e.target.tagName) || "");
    if (e.key === "F2") { e.preventDefault(); payDialog(); }
    else if (e.key === "F4") {
      e.preventDefault();
      const i = sel >= 0 ? sel : rows.length - 1;
      const q = tbody.querySelectorAll(".pos-qty")[i];
      if (q) { sel = i; q.focus(); q.select(); }
    } else if (e.key === "Delete" && !inInput && sel >= 0) { e.preventDefault(); removeRow(sel); }
    else if (e.key === "Escape") { search.focus(); }
  };
  document.addEventListener("keydown", onKey);

  const head = h("thead", null, h("tr", null,
    h("th", null, "#"), h("th", null, lbl(itemF)), h("th", { class: "num" }, lbl(qtyF)),
    priceF ? h("th", { class: "num" }, lbl(priceF)) : null, amountF ? h("th", { class: "num" }, lbl(amountF)) : null, h("th")));
  root.append(
    pageHead(lbl(doc), t("pos.kicker"), h("a", { class: "btn", href: `#/document/${enc(name)}` }, t("pos.to_list"))),
    headInputs.length ? h("div", { class: "card pos-head" }, formGrid(headInputs.map(([f, i]) => [lbl(f), i.el]))) : null,
    h("div", { class: "pos-main" },
      h("div", { class: "pos-left card" },
        h("div", { class: "pos-search-box" }, search, hits),
        h("div", { class: "pos-table-wrap" }, h("table", { class: "grid pos-table" }, head, tbody))),
      h("div", { class: "pos-right card" },
        h("div", { class: "pos-total-label" }, t("pos.total")), totalEl, payBtn, clearBtn,
        h("p", { class: "muted small pos-keys" }, t("pos.keys")))),
    status);
  drawTotal();
  recompute();
  setTimeout(() => search.focus(), 0);
  return root;
}

// posCart - oldin yiğilgan savat (sessionStorage: faqat şu oyna, kalitida foydalanuvçi nomi). Uning saqlangan çeki orada hujjat
// formasidan ötkazilgan bölsa savat sotilgan, öçirişga belgilangan bölsa çek yangidan yaratiladi.
async function posCart(key, doc) {
  let c = {};
  try { c = JSON.parse(sessionStorage.getItem(key) || "{}") || {}; } catch { /* buzilgan yozuv */ }
  if (!c.docId) return c;
  try {
    const d = (await api("GET", `/api/v1/documents/${enc(doc)}/${enc(c.docId)}`)).header;
    if (d.posted) return { head: c.head };
    if (!d.deleted) return c;
  } catch (err) {
    if (err.status !== 404) return c;
  }
  return { ...c, docId: null, sent: "" };
}

// Faollik signali (2026-12-12): brauzerda oçilgan dastur (WebView2 yöq) ham oyna yopilgaç tugaşi uçun server
// "işlatilayotganini" biladi (api/idle.go); bu signal tab oçiq turganida dasturni yopib qöymaydi.
setInterval(() => { fetch("/healthz", { cache: "no-store" }).catch(() => {}); }, 60000);
