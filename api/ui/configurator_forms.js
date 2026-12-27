"use strict";
// Konfigurator: forma dizayneri qulayliklari (2026-12-26). configurator.html bu faylni configurator.js dan OLDIN
// ulaydi: faqat tariflar. Dizaynerning özi (ft*) - configurator.js, jonli körinişdagi suriş va kenglik - app.js
// (wireFormDesign), xabarlar: irmoq-form-move, -drop, -width.
//
//   - ftPlace: elementni boşqa element oldiga, keyiniga yoki içiga köçiriş (daraxt va jonli körinişdan);
//   - Ctrl+C / Ctrl+X / Ctrl+V: element va guruhlar, boşqa formaga ham (localStorage);
//   - tayyor şablonlar; körinişning ekran ölçami; maydonning on_change skripti.

const FT_CLIP_KEY = "irmoq_ft_clip", FT_SIZE_KEY = "irmoq_ft_size";
const FT_SIZES = { desktop: 0, tablet: 768, phone: 390 }; // iframe kengligi, 0 - töliq

function ftNumeric(f) { return f.type === "decimal" || f.type === "int"; }
// ftCanHide - maydon böş qolsa ham saqlaş buzilmaydi: yaşiriş, faqat öqiş va "matn" körinişi faqat şunday maydonda.
function ftCanHide(f) { return !!f && !!(f.system || f.optional || f.formula || f.default_constant || f.type === "bool"); }

// ftPlace - src: {path} (köp tanlangan bölsa hammasi) yoki {add: {kind, name}}; targetPath null - forma oxiriga;
// pos: before | after | into.
function ftPlace(src, targetPath, pos) {
  let nodes;
  if (src.add) nodes = [{ kind: src.add.kind, name: src.add.name }];
  else {
    const all = ftSelection();
    const paths = all.length > 1 && all.includes(src.path) ? all : [src.path];
    if (targetPath !== null && paths.some((p) => targetPath === p || targetPath.startsWith(p + "/"))) return; // öz içiga emas
    nodes = paths.map((p) => ftGet(p)).filter(Boolean);
  }
  const target = targetPath === null ? null : ftGet(targetPath);
  if (!nodes.length || (targetPath !== null && !target)) return;
  if (target && pos === "into" && !FT_CONTAINERS.has(target.kind)) pos = "after";
  const parent = target ? ftParent(targetPath) : null;
  const dest = !target ? ft.layout : pos === "into" ? (target.items ||= []) : parent.arr;
  const destKind = !target ? "" : pos === "into" ? target.kind : parent.parentPath ? ftGet(parent.parentPath).kind : "";
  if (nodes.some((n) => (n.kind === "page") !== (destKind === "pages"))) { setStatus(t("cfg.ft.page_rule"), "err"); return; }
  if (!src.add) for (const n of nodes) { const p = ftParent(ftPathOf(n)); p.arr.splice(p.index, 1); }
  const at = !target || pos === "into" ? dest.length : dest.indexOf(target) + (pos === "after" ? 1 : 0);
  dest.splice(at, 0, ...nodes);
  ftSelectNodes(nodes);
}

// ftSelectNodes - özgarişdan keyin: yangi örnidagi elementlarni tanlab, hammasini qayta çizadi.
function ftSelectNodes(nodes) {
  ft.sel = ft.anchor = ftPathOf(nodes[0]);
  ftChanged();
  if (nodes.length > 1) { ft.multi = nodes.map((n) => ftPathOf(n)); ftRender(false); }
}

// ftInsert - yangi elementlar: tanlangan konteyner içiga yoki tanlangan elementdan keyin.
function ftInsert(nodes) {
  const sel = ft.sel ? ftGet(ft.sel) : null;
  const pages = nodes[0].kind === "page";
  if (sel && (pages ? sel.kind === "pages" : FT_CONTAINERS.has(sel.kind) && sel.kind !== "pages")) (sel.items ||= []).push(...nodes);
  else if (sel && (sel.kind === "page") === pages) { const p = ftParent(ft.sel); p.arr.splice(p.index + 1, 0, ...nodes); }
  else if (pages) { // sahifa sahifalar taşqarisida bölmaydi
    const wrap = { kind: "pages", name: ftNewName("pages"), items: nodes };
    if (sel) { const p = ftParent(ft.sel); p.arr.splice(p.index + 1, 0, wrap); } else ft.layout.push(wrap);
  } else ft.layout.push(...nodes);
  ftSelectNodes(nodes);
}

// --- Nusxa va qöyiş ----------------------------------------------------------

function ftCopy(cut) {
  const nodes = ftSelection().map((p) => ftGet(p));
  if (!nodes.length) return;
  localStorage.setItem(FT_CLIP_KEY, JSON.stringify(nodes));
  if (cut) ftDelete();
  setStatus(t("cfg.ft.copied", { n: nodes.length }), "ok");
}

// ftPaste - formada maydon va tabel qismi bir marta turadi: bu hujjatda yöq yoki allaqaçon joylangani qöyilmaydi,
// xossalari maydon turiga moslanadi (boşqa hujjatda şu nomli maydon boşqa turda bölişi mumkin).
function ftPaste() {
  let clip = null;
  try { clip = JSON.parse(localStorage.getItem(FT_CLIP_KEY) || "null"); } catch (_) { /* buzilgan bufer */ }
  if (!Array.isArray(clip) || !clip.length) { setStatus(t("cfg.ft.clip_empty"), "err"); return; }
  const used = ftUsed();
  let skipped = 0;
  const fresh = (name) => {
    let n = name;
    for (let i = 1; used.names.has(n.toLowerCase()); i++) n = name.replace(/\d+$/, "") + i;
    used.names.add(n.toLowerCase());
    return n;
  };
  const clean = (node) => {
    const c = JSON.parse(JSON.stringify(node));
    if (c.kind === "field") {
      const f = ft.fields.find((x) => x.name === c.name);
      if (!f || used.f.has(c.name)) { skipped++; return null; }
      used.f.add(c.name);
      if (c.view === "radio" && f.type !== "enum" && f.type !== "bool") delete c.view;
      if (f.type !== "string") delete c.multiline;
      if (!ftCanHide(f)) { delete c.hidden; delete c.readonly; if (c.view === "label") delete c.view; }
    } else if (c.kind === "section") {
      const s = ft.sections.find((x) => x.name === c.name);
      if (!s || used.s.has(c.name)) { skipped++; return null; }
      used.s.add(c.name);
      if (c.columns) c.columns = c.columns.filter((n) => s.fields.some((f) => f.name === n));
      if (!c.columns || !c.columns.length) delete c.columns;
    } else if (FT_CONTAINERS.has(c.kind)) {
      c.name = fresh(c.name);
      c.items = (node.items || []).map(clean).filter(Boolean);
    }
    return c;
  };
  const nodes = clip.map(clean).filter(Boolean);
  if (nodes.length) ftInsert(nodes);
  if (skipped) setStatus(t("cfg.ft.paste_skipped", { n: skipped }), nodes.length ? "ok" : "err");
}

// --- Şablonlar ---------------------------------------------------------------

// ftTemplate - butun formani qayta joylaydi. Maydonlarning xossalari (kenglik, yozuv, körinişi) saqlanadi, guruh va
// yozuvlar almaşadi; Ctrl+Z bilan qaytadi.
function ftTemplate(key) {
  const old = new Map();
  const walk = (items) => items.forEach((it) => { if (it.kind === "field" || it.kind === "section") old.set(it.kind + ":" + it.name, it); walk(it.items || []); });
  walk(ft.layout);
  const node = (kind) => (o) => old.get(kind + ":" + o.name) || { kind, name: o.name };
  const all = ft.fields.filter((f) => !f.system || old.has("field:" + f.name));
  const fields = (list) => list.map(node("field")), sections = ft.sections.map(node("section"));
  const group = (name, items, more) => ({ kind: "group", name, hide_title: true, ...more, items });
  if (key === "document") {
    const totals = all.filter((f) => f.formula && ftNumeric(f));
    const notes = all.filter((f) => f.type === "string" && !totals.includes(f) && /comment|note|izoh/i.test(f.name));
    const rest = all.filter((f) => !totals.includes(f) && !notes.includes(f));
    ft.layout = [group("header", fields(rest), { cols: 2 }), ...sections];
    if (totals.length || notes.length) {
      ft.layout.push(group("footer", [...fields(notes).map((n) => ({ ...n, stretch: true })), ...fields(totals)], { direction: "horizontal" }));
    }
  } else if (key === "columns") {
    const half = Math.ceil(all.length / 2);
    ft.layout = [group("columns", [group("left", fields(all.slice(0, half))), group("right", fields(all.slice(half)))], { direction: "horizontal" }), ...sections];
  } else {
    const page = (name, title, items) => ({ kind: "page", name, title, items });
    const must = all.filter((f) => !f.optional), more = all.filter((f) => f.optional);
    const split = must.length && more.length && !sections.length; // tabel qismi yöq: şart va qöşimça maydonlar alohida
    const pages = [page("page_main", t("cfg.ft.main_page"), [group("main", fields(split ? must : all), { cols: 2 })])];
    ft.sections.forEach((s, i) => pages.push(page("page_" + s.name, ftSyn(s), [sections[i]])));
    if (split) pages.push(page("page_more", t("cfg.ft.more_page"), [group("more", fields(more), { cols: 2 })]));
    ft.layout = [{ kind: "pages", name: "pages", items: pages }];
  }
  ft.sel = null;
  ftChanged();
  setStatus(t("cfg.ft.tpl_done"), "ok");
}

function ftTemplateMenu(ev) {
  showMenu(ev, [["document", "cfg.ft.tpl_document"], ["columns", "cfg.ft.tpl_columns"], ["tabs", "cfg.ft.tpl_tabs"]].map(([k, l]) => [t(l), () => ftTemplate(k)]));
}

// --- Ekran ölçami -------------------------------------------------------------

function ftSize() { const s = localStorage.getItem(FT_SIZE_KEY); return s in FT_SIZES ? s : "desktop"; }
function ftSizeSwitch() {
  return el("select", { class: "ft-size", title: t("cfg.ft.size"), onchange: (e) => { localStorage.setItem(FT_SIZE_KEY, e.target.value); ftApplySize(); } },
    Object.keys(FT_SIZES).map((k) => el("option", { value: k, selected: k === ftSize() }, t("cfg.ft.size_" + k))));
}
function ftApplySize() {
  if (!ft || !ft.frame) return;
  const w = FT_SIZES[ftSize()];
  ft.frame.style.width = w ? `min(100%, ${w}px)` : "";
}

// --- Jonli körinişdan kelgan amallar --------------------------------------------

function ftPreviewMessage(m) {
  if (m.type === "irmoq-form-move" && ftGet(m.from)) ftPlace({ path: m.from }, m.to, m.pos);
  if (m.type === "irmoq-form-drop" && ftDrag) { ftPlace(ftDrag, m.to, m.pos); ftDrag = null; }
  if (m.type === "irmoq-form-width" && ftGet(m.path)) {
    const it = ftGet(m.path);
    if (m.width) { it.width = m.width; delete it.stretch; } else delete it.width;
    ft.sel = ft.anchor = m.path;
    ftChanged();
  }
}

// --- on_change ---------------------------------------------------------------

// ftLoadHandlers - hujjatning on_change skriptlari: qaysi maydonda kod borligi xossalar panelida körinadi.
async function ftLoadHandlers() {
  const cur = ft;
  if (cur.kind !== "document") return;
  try {
    const obj = await api("GET", `/api/v1/configurator/object/document/${enc(cur.name)}`);
    cur.onChange = (obj.props && obj.props.on_change) || {};
  } catch (_) { return; }
  if (ft === cur && ftPropsHost) ftPropsHost.replaceChildren(ftProps());
}

// ftHandlerButton - key: "maydon" yoki "qism.maydon".
function ftHandlerButton(key, short) {
  if (!ft.onChange) return null;
  const has = !!ft.onChange[key];
  return el("button", { type: "button", class: "ft-code" + (has ? " has" : ""), "data-handler": key, title: t(has ? "cfg.ft.handler_open" : "cfg.ft.handler_add"),
    onclick: () => ftHandler(key) }, short ? "ƒ" : "ƒ " + t(has ? "cfg.ft.handler_open" : "cfg.ft.handler_add"));
}

// ftHandler - skript oynasi. Saqlaş öz böyiça (forma qoralamasiga tegmaydi); böş matn - hodisa olib taşlanadi.
function ftHandler(key) {
  const cur = ft;
  let text = cur.onChange[key] || "// set({...})\n";
  const first = text;
  const errBox = el("p", { class: "err" });
  const save = async () => {
    errBox.textContent = "";
    try {
      // Boşqa maydonlarning skripti şu orada özgargan bölişi mumkin - yangisi ustiga yoziladi.
      const obj = await api("GET", `/api/v1/configurator/object/document/${enc(cur.name)}`);
      const next = { ...((obj.props && obj.props.on_change) || {}) };
      if (text.trim()) next[key] = text; else delete next[key];
      await api("PUT", `/api/v1/configurator/object/document/${enc(cur.name)}`, { set: { on_change: Object.keys(next).length ? next : null } });
      cur.onChange = next;
      dlg.close();
      if (ft === cur) ftPropsHost.replaceChildren(ftProps());
      setStatus(t("cfg.ft.handler_saved") + " " + t("cfg.apply_hint"), "ok");
    } catch (err) { errBox.textContent = err.message; }
  };
  const dlg = modalBox(`on_change: ${key}`, el("div", { class: "pad" }, scriptBox(text, (v) => { text = v; }, 320, null, () => ({ kind: "document", name: cur.name, parent: "on_change", key })), errBox,
    el("div", { class: "ft-add-foot" }, el("button", { type: "button", class: "play", "data-handler-save": "1", onclick: save }, t("cfg.save")))),
  "", () => text === first || confirm(t("cfg.ft.discard")));
}
