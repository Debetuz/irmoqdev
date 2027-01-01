"use strict";
// Konfigurator: kod yoziş qulayliklari (2026-12-26). configurator.html bu faylni configurator.js dan OLDIN ulaydi:
// bu yerda faqat tariflar, çaqiruvlar configurator.js dan (t, el, api, state, ow ... - uning global'lari).
//
//   - xatolar qatorda: matn özgarganda POST /configurator/check (saqlamasdan), Monaco belgilari va "Muammolar" paneli;
//   - avtotöldiriş: sxema maydonlari (header., row., source., modul funksiyalari), xarita kalitlari, YAML ref/type;
//   - F12 (tarifga ötiş), parametrlar maslahati, Ctrl+Shift+O (fayl içidagi funksiyalar);
//   - "Tekşiriş" (butun konfiguratsiya) va "Testlar" oynasi.

const CHECK_DELAY = 700; // yoziş töxtagandan keyin, ms
const code = { timer: 0, seq: 0, problems: [], full: false };

// Monaco bekor qilingan iş uçun "Canceled" bilan rad etilgan Promise qoldiradi (tab almaşganda) - xato emas.
window.addEventListener("unhandledrejection", (e) => { if (e.reason && e.reason.name === "Canceled") e.preventDefault(); });

// --- Modellar ---------------------------------------------------------------

function modelUri(path) { return monaco.Uri.from({ scheme: "irmoq", path: "/" + path }); }
function pathOfModel(model) { return model.uri.scheme === "irmoq" ? model.uri.path.slice(1) : ""; }

// modelFor - fayl modeli (F12 maqsadi va tab bir xil modelni işlatadi). Oçiq tab bölmasa matn serverdan yangilanadi.
async function modelFor(path) {
  const tab = state.tabs.get(path);
  if (tab) return tab.model;
  const res = await api("GET", `/api/v1/configurator/file?path=${enc(path)}`);
  const opened = state.tabs.get(path); // javob kelguniça oçilib, tahrirlangan bölişi mumkin
  if (opened) return opened.model;
  const uri = modelUri(path);
  const m = monaco.editor.getModel(uri);
  if (!m) return monaco.editor.createModel(res.content, languageFor(path), uri);
  if (m.getValue() !== res.content) m.setValue(res.content);
  return m;
}

// openAt - faylni matn rejimida oçib, kerakli joyni körsatadi.
async function openAt(path, line, column) {
  if (await openText(path) === false || state.activePath !== path || !editor) return;
  if (line) {
    editor.revealLineInCenter(line);
    editor.setPosition({ lineNumber: line, column: column || 1 });
  }
  editor.focus();
}

// --- Xatolar qatorda --------------------------------------------------------

function problemText(p) {
  if (p.contexts) return t("cfg.check_wrong_place", { name: p.name, where: p.contexts.join(", ") });
  return p.name ? t("cfg.check_unknown_name", { name: p.name }) : p.message;
}

function markersFor(model, problems) {
  const S = monaco.MarkerSeverity;
  return problems.map((p) => {
    const line = Math.min(Math.max(p.line, 1), model.getLineCount());
    const max = model.getLineMaxColumn(line);
    let start = Math.min(Math.max(p.column, 1), max);
    const w = model.getWordAtPosition({ lineNumber: line, column: start });
    let end = w ? w.endColumn : max;
    if (end <= start) { start = model.getLineFirstNonWhitespaceColumn(line) || 1; end = Math.max(max, start + 1); }
    return { severity: p.severity === "warning" ? S.Warning : S.Error, message: problemText(p), startLineNumber: line, endLineNumber: line, startColumn: start, endColumn: end };
  });
}

function setProblems(list) {
  code.problems = list;
  if (window.monaco) for (const [path, tab] of state.tabs) monaco.editor.setModelMarkers(tab.model, "irmoq", markersFor(tab.model, list.filter((p) => p.path === path)));
  renderProblems();
}

function scheduleCheck() {
  clearTimeout(code.timer);
  code.timer = setTimeout(() => runCheck(false), CHECK_DELAY);
}

// runCheck - full: butun konfiguratsiya (barça skriptlar), aks holda oçiq va özgargan matnlar. Eskirgan javob taşlanadi.
async function runCheck(full) {
  clearTimeout(code.timer);
  const seq = ++code.seq;
  const files = [];
  for (const [path, tab] of state.tabs) if (tab.dirty || (!full && path === state.activePath)) files.push({ path, content: tab.model.getValue() });
  if (!full && !files.length) { setProblems([]); return []; }
  let list;
  try {
    list = (await api("POST", "/api/v1/configurator/check", { files: full ? [] : files })).problems;
  } catch (err) {
    if (full) setStatus(err.message, "err");
    return null;
  }
  if (seq !== code.seq) return null;
  setProblems(list);
  return list;
}

function renderProblems() {
  let box = document.getElementById("problems");
  if (!box) { box = el("div", { id: "problems" }); $workspace.append(box); }
  const list = code.problems;
  box.hidden = !list.length;
  if (!list.length) return;
  const errs = list.filter((p) => p.severity !== "warning").length;
  const rows = list.slice(0, 200).map((p) => el("div", { class: "pb-row " + p.severity, onclick: () => { if (p.path) openAt(p.path, p.line, p.column); } },
    el("span", { class: "pb-ic" }, p.severity === "warning" ? "▲" : "●"),
    el("span", { class: "pb-msg" }, problemText(p)),
    p.path ? el("span", { class: "pb-loc" }, p.path + (p.line ? ":" + p.line : "")) : null));
  box.replaceChildren(splitter("--h-bottom", () => box, -1),
    el("div", { class: "pb-head" }, el("b", null, t("cfg.problems")), " ", t("cfg.problems_count", { errors: errs, warnings: list.length - errs }),
      el("button", { type: "button", class: "pb-close", title: t("common.close"), onclick: () => { box.hidden = true; } }, "×")),
    el("div", { class: "pb-list" }, rows));
}

// attachScriptCheck - xossalar oynasidagi skript muharriri (faylsiz): faqat belgilar, panel emas.
// where() - skriptning sxemadagi joyi yoki {file} - butun fayl (modul) sifatida tekşiriş.
function attachScriptCheck(ed, where) {
  let timer = 0, seq = 0;
  const run = async () => {
    const model = ed.getModel(), n = ++seq;
    if (!model) return;
    let list = [];
    if (model.getValue().trim()) {
      const at = where ? where() : undefined;
      const body = at && at.file ? { files: [{ path: at.file, content: model.getValue() }] } : { script: model.getValue(), where: at };
      try { list = (await api("POST", "/api/v1/configurator/check", body)).problems; } catch (_) { return; }
      if (at && at.file) list = list.filter((p) => p.path === at.file);
    }
    if (n === seq && !model.isDisposed()) monaco.editor.setModelMarkers(model, "irmoq", markersFor(model, list));
  };
  ed.onDidChangeModelContent(() => { clearTimeout(timer); timer = setTimeout(run, CHECK_DELAY); });
  ed.recheck = run; // matn özgarmay joyi özgarsa (asos manbasi almaştirilsa)
  run();
}

// --- Kontekst: kursor qaysi obyekt skriptida --------------------------------

function docDef(name) { return metaObj("document", name); }

// scriptOwner - {kind, name} (YAML matnidan, faylsiz muharrirda - oçiq oynadan) va kursor ustidagi blok kaliti:
// source (based_on manbasi), section (on_change "rows.item").
function scriptOwner(model, lineNo) {
  const text = model.getValue();
  const out = { kind: null, name: null, source: null, section: null };
  if (pathOfModel(model)) {
    out.kind = (/^kind:\s*(\w+)/m.exec(text) || [])[1] || null;
    out.name = (/^name:\s*["']?(\w+)/m.exec(text) || [])[1] || null;
    if (out.kind === "document_extension") { out.kind = "document"; out.name = (/^extends:\s*(\w+)/m.exec(text) || [])[1] || null; }
    let min = Infinity;
    for (let i = lineNo; i >= 1; i--) {
      const l = model.getLineContent(i);
      if (!l.trim()) continue;
      const ind = l.length - l.trimStart().length;
      if (ind >= min && !/^\s*-?\s*source:/.test(l)) continue;
      const sec = /^\s*["']?(\w+)\.\w+["']?:\s*[|>]/.exec(l);
      if (sec && ind < min) out.section = sec[1];
      const src = /^\s*-?\s*source:\s*(\w+)/.exec(l);
      if (src && !out.source) out.source = src[1];
      min = Math.min(min, ind);
      if (min === 0) { if (!/^based_on:/.test(l)) out.source = null; break; }
    }
  } else if (ow.open) { out.kind = ow.kind; out.name = ow.name; }
  return out;
}

function sectionFields(doc, name) {
  const s = doc && (doc.sections || []).find((x) => x.name === name);
  return s ? s.fields || [] : null;
}

// varFields - `v.` uçun maydonlar röyxati yoki null.
function varFields(model, position, v, owner) {
  const doc = owner.kind === "document" ? docDef(owner.name) : null;
  const src = owner.source ? docDef(owner.source) : null;
  if (v === "header" && doc) return doc.header || [];
  if (v === "source" && src) return [{ name: "id", type: "string" }].concat(src.header || []);
  if (v === "object") return doc ? doc.header || [] : ((metaObj(owner.kind, owner.name) || {}).fields || null);
  if (v === "params" && owner.kind === "processor") return (metaObj("processor", owner.name) || {}).fields || null;
  if (v === "row" && owner.section) { const f = sectionFields(doc, owner.section); if (f) return f; }
  const re = new RegExp("\\bfor\\s+(?:\\w+\\s*,\\s*)?" + v + "\\s+in\\s+(?:section_rows\\(\\s*\"(\\w+)\"|(\\w+))");
  for (let i = position.lineNumber; i >= 1; i--) {
    const m = re.exec(model.getLineContent(i));
    if (m) return sectionFields(src, m[1] || m[2]) || sectionFields(doc, m[1] || m[2]);
  }
  return null;
}

// moduleOf - `m := import("units")` özgaruvçisining moduli.
function moduleOf(model, v) {
  const m = new RegExp("\\b" + v + "\\s*:?=\\s*import\\(\\s*\"(\\w+)\"").exec(model.getValue());
  return m ? m[1] : null;
}

// openCall - kursor turgan yopilmagan `f(` : {callee, inMap, atKey, args}. Matn va izohlar taşlab ketiladi.
function openCall(before) {
  let depthP = 0, depthB = 0, map = false, args = 0, keyPos = null;
  const s = before.slice(-4000).replace(/"(?:[^"\\\n]|\\.)*"/g, (x) => '"' + "_".repeat(x.length - 2) + '"').replace(/\/\/[^\n]*/g, (x) => " ".repeat(x.length));
  for (let i = s.length - 1; i >= 0; i--) {
    const c = s[i];
    if (c === ")" || c === "]") depthP++;
    else if (c === "}") depthB++;
    else if (c === "[") { if (depthP) depthP--; else return null; }
    else if (c === "{") {
      if (depthB) { depthB--; continue; }
      if (map) return null;
      map = true;
      if (keyPos === null) keyPos = /^\s*\w*$/.test(s.slice(i + 1));
      args = 0;
    } else if (c === "(") {
      if (depthP) { depthP--; continue; }
      const callee = (/([\w.]+)\s*$/.exec(s.slice(0, i)) || [])[1];
      return callee ? { callee, inMap: map, atKey: !!keyPos, args } : null;
    } else if (c === "," && !depthP && !depthB) {
      if (keyPos === null) keyPos = /^\s*\w*$/.test(s.slice(i + 1));
      args++;
    } else if (c === ":" && !depthP && !depthB && keyPos === null) keyPos = false;
  }
  return null;
}

// callKeys - `movements.Stock.add({` içida yozilişi mumkin bölgan kalitlar.
function callKeys(callee, owner) {
  const p = callee.split(".");
  const doc = owner.kind === "document" ? docDef(owner.name) : null;
  if (p[0] === "set_header" || callee === "fill.header.set") return doc ? doc.header : null;
  if (p[0] === "set_row" && owner.section) return sectionFields(doc, owner.section);
  if (p[0] === "fill" && p[2] === "add") return sectionFields(doc, p[1]);
  if (p.length !== 3) return null;
  if (p[0] === "movements") {
    const r = metaObj("register", p[1]);
    return r && [{ name: "movement_kind", type: "receipt | expense" }].concat(r.dimensions || [], r.resources || [], r.attributes || []);
  }
  if (p[0] === "balances") return (metaObj("register", p[1]) || {}).dimensions;
  if (p[0] === "records") { const r = metaObj("information_register", p[1]); return r && (r.dimensions || []).concat(r.fields || []); }
  if (p[0] === "entries") {
    const r = metaObj("accounting_register", p[1]);
    return r && ["debit", "credit", "subconto_dt", "subconto_ct"].map((n) => ({ name: n, type: "" })).concat(r.resources || [], r.attributes || []);
  }
  if (p[0] === "catalogs") return (metaObj("catalog", p[1]) || {}).fields;
  return null;
}

function fieldType(f) { return (f.type || "") + (f.ref_name ? " → " + f.ref_name : ""); }

// codeSuggestions - sxemadan kelib çiqadigan takliflar; null - umumiy maʼlumotnoma işlaydi (registerTengoCompletion).
function codeSuggestions(model, position, line, range, ref) {
  const K = monaco.languages.CompletionItemKind;
  const field = (f, insert) => ({ label: f.name, kind: f.ref_name ? K.Reference : K.Field, detail: fieldType(f), documentation: synText(f) || undefined, insertText: insert || f.name, range });
  const mods = ref.modules || {};
  if (/import\(\s*"\w*$/.test(line)) return Object.keys(mods).map((n) => ({ label: n, kind: K.Module, detail: mods[n].path, insertText: n, range }));
  const owner = scriptOwner(model, position.lineNumber);
  const dot = /(^|[^\w.])(\w+)\.\w*$/.exec(line);
  if (dot) {
    const mod = moduleOf(model, dot[2]);
    if (mod && mods[mod]) return mods[mod].exports.map((x) => ({ label: x.name, kind: x.func ? K.Function : K.Constant, detail: x.func ? x.name + "(" + x.params.join(", ") + ")" : mod, documentation: x.doc || undefined, insertText: x.func ? x.name + "(" : x.name, range }));
    const f = varFields(model, position, dot[2], owner);
    return f ? f.map((x) => field(x)) : null;
  }
  const before = model.getValueInRange({ startLineNumber: Math.max(1, position.lineNumber - 60), startColumn: 1, endLineNumber: position.lineNumber, endColumn: position.column });
  const call = openCall(before);
  if (call && call.inMap && call.atKey) {
    const keys = callKeys(call.callee, owner);
    if (keys && keys.length) return keys.map((x) => field(x, x.name + ": "));
  }
  return null;
}

// yamlSuggestions - YAML'ning skript bölmagan qismi: `ref:`, `type:`, registrlar va manba nomlari.
const FIELD_TYPES = ["string", "int", "decimal", "bool", "date", "datetime", "enum", "ref", "any_document"];
const REF_KINDS = [["catalog", "Catalog"], ["document", "Document"], ["chart_of_accounts", "ChartOfAccounts"], ["task", "Task"]];
function yamlSuggestions(line, range) {
  const K = monaco.languages.CompletionItemKind;
  const names = (kind) => ((groupsByKind()[kind] || {}).items || []).map((x) => x.name);
  const list = (arr, detail) => arr.map((n) => ({ label: n, kind: K.Value, detail, insertText: n, range }));
  const m = /(?:^|[\s{,-])(\w+):\s*(?:\[[^\]]*)?([\w.]*)$/.exec(line);
  if (!m) return [];
  switch (m[1]) {
    case "ref": {
      const part = m[2].split(".");
      if (part.length > 1) { const k = REF_KINDS.find((x) => x[1] === part[0]); return k ? list(names(k[0]), part[0]) : []; }
      return REF_KINDS.flatMap(([k, pfx]) => names(k).map((n) => ({ label: pfx + "." + n, kind: K.Reference, detail: synText(metaObj(k, n)), insertText: pfx + "." + n, range })));
    }
    case "type": return list(FIELD_TYPES, "");
    case "post_registers": return list(names("register"), kindLabel("register"));
    case "post_ledgers": return list(names("accounting_register"), kindLabel("accounting_register"));
    case "post_info_registers": return list(names("information_register"), kindLabel("information_register"));
    case "source": case "extends": return list(names("document"), kindLabel("document"));
    case "owner": return list(names("catalog"), kindLabel("catalog"));
    case "kind": return list(TREE_LAYOUT.flatMap((x) => x.kinds || [x.kind]), "");
  }
  return [];
}

// --- Tarifga ötiş, parametrlar, fayl tuzilmasi ------------------------------

const REF_PREFIX = { Catalog: "catalog", Document: "document", Register: "register", InformationRegister: "information_register", InfoRegister: "information_register",
  Report: "report", Processor: "processor", Journal: "journal", Dashboard: "dashboard", Task: "task", ChartOfAccounts: "chart_of_accounts", Chart: "chart_of_accounts",
  AccountingRegister: "accounting_register", Ledger: "accounting_register", CalculationRegister: "calculation_register", ChartOfCharacteristics: "chart_of_characteristics", Role: "role", Subsystem: "subsystem",
  movements: "register", balances: "register", doc_movements: "register", entries: "accounting_register", ledger_balances: "accounting_register", records: "information_register",
  catalogs: "catalog", documents: "document", calculations: "calculation_register", registers: "register", info_registers: "information_register", reports: "report", processors: "processor" };

// definitionAt - kursor ostidagi nomning joyi: {path, line, column}. path böş - şu matnning özida.
async function definitionAt(model, position) {
  const w = model.getWordAtPosition(position);
  if (!w) return null;
  const line = model.getLineContent(position.lineNumber);
  const before = line.slice(0, w.startColumn - 1), after = line.slice(w.endColumn - 1);
  const ref = await loadLangRef();
  const mods = ref.modules || {};
  if (/import\(\s*"$/.test(before) && mods[w.word]) return { path: mods[w.word].path, line: 1, column: 1 };
  const pre = (/(\w+)\.$/.exec(before) || [])[1];
  if (pre) {
    const mod = mods[moduleOf(model, pre)];
    const fn = mod && mod.exports.find((x) => x.name === w.word);
    if (fn) return { path: mod.path, line: fn.line, column: 1 };
    const it = REF_PREFIX[pre] && treeItem(REF_PREFIX[pre], w.word);
    if (it) return { path: it.path, line: 1, column: 1 };
  }
  const obj = /^\.(\w+)/.exec(after); // kursor "Catalog" ustida: Catalog.Items
  if (obj && REF_PREFIX[w.word]) { const it = treeItem(REF_PREFIX[w.word], obj[1]); if (it) return { path: it.path, line: 1, column: 1 }; }
  if (!pre) {
    // Şu matndagi birinçi tarif: `nom :=` yoki funksiya parametri.
    const re = new RegExp("(^|[^\\w.])(" + w.word + ")\\s*(?:,\\s*\\w+\\s*)*:=|\\bfunc\\([^)]*\\b(" + w.word + ")\\b|\\bfor\\s+(?:\\w+\\s*,\\s*)?(" + w.word + ")\\s+(?:in|,)");
    for (let i = position.lineNumber; i >= 1; i--) {
      const l = model.getLineContent(i), m = re.exec(l);
      if (m) return { path: "", line: i, column: l.indexOf(w.word, m.index) + 1 };
    }
    // Yagona obyekt nomi (post_registers: [Stock], source: Sale).
    const hits = ((state.tree && state.tree.groups) || []).flatMap((g) => g.items).filter((x) => x.name === w.word && x.path);
    if (hits.length === 1) return { path: hits[0].path, line: 1, column: 1 };
  }
  return null;
}

// isNamespace - `owner.name` metodlari bor iç nomlar fazosimi (query.privileged).
const isNamespace = (ref, owner, name) => ref.items.some((x) => x.kind === "namespace" && x.owner === owner && x.name === name);

// signatureAt - oçiq çaqiruvning parametrlari.
async function signatureAt(model, position) {
  if (model.getLanguageId() === YAML_LANG && !inScriptBlock(model, position.lineNumber)) return null;
  const before = model.getValueInRange({ startLineNumber: Math.max(1, position.lineNumber - 60), startColumn: 1, endLineNumber: position.lineNumber, endColumn: position.column });
  const call = openCall(before);
  if (!call) return null;
  const ref = await loadLangRef();
  const p = call.callee.split("."), name = p[p.length - 1];
  const mod = p.length === 2 && (ref.modules || {})[moduleOf(model, p[0])];
  const fn = mod && mod.exports.find((x) => x.name === name);
  const active = call.inMap ? 0 : call.args;
  if (fn && fn.func) return { signatures: [{ label: name + "(" + fn.params.join(", ") + ")", documentation: fn.doc, parameters: fn.params.map((x) => ({ label: x })) }], activeSignature: 0, activeParameter: Math.min(active, Math.max(0, fn.params.length - 1)) };
  const it = ref.items.find((x) => x.name === name && (p.length === 1 ? x.kind !== "method" && x.kind !== "namespace" : x.owner === p[0])) || (p.length === 3 && ref.items.find((x) => x.name === p[0] && x.kind === "global"));
  if (!it || !it.signature) return null;
  return { signatures: [{ label: it.signature, documentation: { value: langDoc(it) }, parameters: [] }], activeSignature: 0, activeParameter: 0 };
}

function registerCodeNavigation() {
  for (const lang of ["tengo", YAML_LANG]) {
    monaco.languages.registerDefinitionProvider(lang, { provideDefinition: async (model, position) => {
      const d = await definitionAt(model, position);
      if (!d) return null;
      let target = model;
      if (d.path && d.path !== pathOfModel(model)) { try { target = await modelFor(d.path); } catch (_) { return null; } }
      return { uri: target.uri, range: { startLineNumber: d.line, startColumn: d.column, endLineNumber: d.line, endColumn: d.column } };
    } });
    monaco.languages.registerSignatureHelpProvider(lang, { signatureHelpTriggerCharacters: ["(", ","], provideSignatureHelp: async (model, position) => {
      const value = await signatureAt(model, position);
      return value ? { value, dispose() {} } : null;
    } });
    monaco.languages.registerDocumentSymbolProvider(lang, { provideDocumentSymbols: (model) => {
      const out = [], S = monaco.languages.SymbolKind;
      const add = (name, kind, i, col) => { const range = { startLineNumber: i, startColumn: col, endLineNumber: i, endColumn: model.getLineMaxColumn(i) }; out.push({ name, detail: "", kind, tags: [], range, selectionRange: range }); };
      for (let i = 1; i <= model.getLineCount(); i++) {
        const l = model.getLineContent(i);
        let m = /(\w+)\s*:=\s*func\(([^)]*)\)/.exec(l);
        if (m) add(m[1] + "(" + m[2] + ")", S.Function, i, m.index + 1);
        else if (lang === YAML_LANG && (m = /^(\w+):/.exec(l))) add(m[1], S.Property, i, 1);
      }
      return out;
    } });
  }
  // Boşqa fayldagi tarif - tabda oçiladi (standart Monaco faqat joriy modelni biladi).
  monaco.editor.registerEditorOpener({ openCodeEditor(source, resource, sel) {
    if (resource.scheme !== "irmoq" || (source.getModel() && source.getModel().uri.toString() === resource.toString())) return false;
    const pos = sel ? { line: sel.startLineNumber || sel.lineNumber, column: sel.startColumn || sel.column } : {};
    openAt(resource.path.slice(1), pos.line, pos.column);
    return true;
  } });
}

// --- "Tekşiriş" va "Testlar" ------------------------------------------------

async function checkAll() {
  setStatus(t("cfg.check_running"));
  const list = await runCheck(true);
  if (!list) return;
  const errs = list.filter((p) => p.severity !== "warning").length;
  setStatus(list.length ? t("cfg.problems_count", { errors: errs, warnings: list.length - errs }) : t("cfg.check_ok"), errs ? "err" : "ok");
}

// modalBox - sarlavhali oyna: {box, close}.
// canClose - foydalanuvçi yopayotganda (Esc, ✕, taşqariga bosiş) söraladi; qaytgan close() söramaydi.
function modalBox(title, body, cls, canClose) {
  const overlay = el("div", { class: "cfg-overlay" });
  const ask = () => { if (!canClose || canClose()) close(); };
  const close = () => { overlay.remove(); document.removeEventListener("keydown", esc); };
  const esc = (e) => { if (e.key === "Escape") ask(); };
  overlay.addEventListener("mousedown", (e) => { if (e.target === overlay) ask(); });
  document.addEventListener("keydown", esc);
  overlay.append(el("div", { class: "cfg-modal " + (cls || "") }, el("div", { class: "cfg-modal-head" }, el("b", null, title), el("button", { type: "button", title: t("common.close"), onclick: ask }, "✕")), body));
  document.body.append(overlay);
  return { overlay, close };
}

// showTests - tests/*.tengo: bittalab yoki hammasi; har test alohida vaqtinçalik bazada (iş bazasiga tegmaydi).
async function showTests() {
  let names;
  try { names = (await api("GET", "/api/v1/configurator/tests")).tests; } catch (err) { setStatus(err.message, "err"); return; }
  const body = el("div", { class: "pad tests" });
  const dlg = modalBox(t("cfg.tests"), body);
  if (!names.length) { body.append(el("p", { class: "muted" }, t("cfg.tests_none"))); return; }
  const sum = el("span", { class: "muted" });
  const rows = names.map((name) => {
    const st = el("span", { class: "ts-state" }, "○"), note = el("span", { class: "muted" }), out = el("div", { class: "ts-out" });
    const runBtn = el("button", { type: "button", "data-test": name, onclick: async () => { busy(true); await row.run(); busy(false); total(); } }, "▶");
    const row = { ok: null, checks: 0, btn: runBtn, run: async () => {
      st.textContent = "…"; st.className = "ts-state"; note.textContent = ""; out.replaceChildren();
      try {
        const r = await api("POST", `/api/v1/configurator/tests/${enc(name)}/run`, {});
        const checks = r.checks || [], bad = checks.filter((c) => !c.ok);
        row.ok = r.ok; row.checks = checks.length;
        note.textContent = t("cfg.tests_checks", { n: checks.length, sec: (r.ms / 1000).toFixed(1) });
        if (r.error) out.append(el("div", { class: "err" }, r.error));
        for (const c of bad) out.append(el("div", { class: "err" }, c.name + (c.message ? ": " + c.message : "") + (c.line ? ` (tests/${name}.tengo:${c.line})` : "")));
      } catch (err) { row.ok = false; out.append(el("div", { class: "err" }, err.message)); }
      st.textContent = row.ok ? "✓" : "✗"; st.className = "ts-state " + (row.ok ? "ok" : "err");
    } };
    row.el = el("div", { class: "ts-row" }, el("div", { class: "ts-line" }, runBtn, st,
      el("a", { href: "#", onclick: (e) => { e.preventDefault(); dlg.close(); openText("tests/" + name + ".tengo"); } }, name), note), out);
    return row;
  });
  const all = el("button", { type: "button", class: "play", id: "tests-all" }, t("cfg.tests_all"));
  const busy = (on) => { all.disabled = on; for (const r of rows) r.btn.disabled = on; };
  const total = () => {
    const done = rows.filter((r) => r.ok !== null), bad = done.filter((r) => !r.ok).length;
    sum.textContent = t("cfg.tests_total", { done: done.length, all: rows.length, failed: bad });
    sum.className = bad ? "err" : done.length === rows.length ? "ok" : "muted";
  };
  all.addEventListener("click", async () => {
    busy(true);
    for (const r of rows) { if (!dlg.overlay.isConnected) return; await r.run(); total(); }
    busy(false);
  });
  body.append(el("div", { class: "ts-line" }, all, sum), el("p", { class: "muted" }, t("cfg.tests_hint")), ...rows.map((r) => r.el));
}

// wireCodeButtons - yuqori paneldagi "Tekşiriş" va "Testlar" (applyStaticText çaqiradi).
function wireCodeButtons() {
  const cb = document.getElementById("checkbtn"), tb = document.getElementById("testsbtn");
  if (cb && !cb.dataset.wired) {
    cb.dataset.wired = "1";
    cb.textContent = t("cfg.check");
    cb.title = t("cfg.check_title");
    cb.addEventListener("click", checkAll);
  }
  if (tb && !tb.dataset.wired) {
    tb.dataset.wired = "1";
    tb.textContent = t("cfg.tests");
    tb.addEventListener("click", showTests);
  }
}

// --- YAML bo'yaş: içidagi Tengo skripti kod sifatida -------------------------
// Monaco'ning standart YAML bo'yaşi `|` blokni bitta matn deb körsatadi (içki qatorlarda adaşadi ham). Bu yerda öz
// tili bor: blok kaliti skript bölsa (SCRIPT_KEY yoki on_change içida) - Tengo tokenlari.

const YAML_LANG = "irmoq-yaml";
const SCRIPT_KEY = /^(\w*script\w*|before_write|post_question|before_delete|before_unpost|on_open|prepare|finish)$/;
const TENGO_KW = new Set(["func", "if", "else", "for", "in", "return", "break", "continue", "import", "export", "true", "false", "undefined", "error", "immutable"]);
const TENGO_GLOBALS = new Set(["movements", "entries", "records", "balances", "header", "source", "fill", "params", "row", "object", "catalogs", "documents", "query",
  "constants", "decimal", "reject", "log", "set", "set_row", "set_header", "len", "append", "string", "int", "bool", "is_undefined", "format", "copy", "delete"]);

function tengoTokens(line, from, out, comment) {
  const re = /\/\/.*|\/\*|"(?:[^"\\]|\\.)*"?|`[^`]*`?|\d+(?:\.\d+)?|[A-Za-z_]\w*|[{}()[\]]|[<>=!+\-*/%&|:]+|\s+|./g;
  let i = from;
  while (i < line.length) {
    if (comment) {
      const e = line.indexOf("*/", i);
      out.push({ startIndex: i, scopes: "comment" });
      if (e < 0) return true;
      i = e + 2; comment = false;
      continue;
    }
    re.lastIndex = i;
    const s = re.exec(line)[0], c = s[0];
    if (s === "/*") { comment = true; continue; }
    out.push({ startIndex: i, scopes: s.startsWith("//") ? "comment" : c === '"' || c === "`" ? "string" : /\d/.test(c) ? "number"
      : /\w/.test(c) ? (TENGO_KW.has(s) ? "keyword" : TENGO_GLOBALS.has(s) && line[i - 1] !== "." ? "type.identifier" : line[i + s.length] === "(" ? "function" : "identifier") : "delimiter" });
    i += s.length;
  }
  return comment;
}

class YamlState {
  constructor(block, indent, comment, scripts) { this.block = block; this.indent = indent; this.comment = comment; this.scripts = scripts; } // scripts - on_change bölimining çekinişi (-1 - yöq)
  clone() { return new YamlState(this.block, this.indent, this.comment, this.scripts); }
  equals(o) { return o && this.block === o.block && this.indent === o.indent && this.comment === o.comment && this.scripts === o.scripts; }
}

function yamlTokens(line, state) {
  const st = state.clone(), out = [];
  const ind = line.length - line.trimStart().length, blank = !line.trim();
  if (st.block && !blank && ind <= st.indent) { st.block = ""; st.comment = false; }
  if (st.block) {
    if (st.block === "script") st.comment = tengoTokens(line, 0, out, st.comment);
    else out.push({ startIndex: 0, scopes: "string" });
    return { tokens: out.length ? out : [{ startIndex: 0, scopes: "" }], endState: st };
  }
  if (!blank && st.scripts >= 0 && ind <= st.scripts) st.scripts = -1;
  const re = /#.*|"(?:[^"\\]|\\.)*"?|'(?:[^']|'')*'?|[^\s,{}[\]:#"'][^,{}[\]:#]*(?=:(?:\s|$))|[{}[\],]|:(?=\s|$)|-(?=\s)|\s+|[^\s,{}[\]]+/g;
  let i = 0, key = "", keyIndent = ind;
  while (i < line.length) {
    re.lastIndex = i;
    const m = re.exec(line);
    const s = m ? m[0] : line.slice(i), rest = line.slice(i + s.length);
    let scope = "string";
    if (!s.trim()) scope = "";
    else if (s[0] === "#" && (i === 0 || /\s/.test(line[i - 1]))) scope = "comment";
    else if (/^:(\s|$)/.test(rest)) { scope = "type"; key = s.replace(/^["']|["']$/g, ""); keyIndent = i; }
    else if (/^[{}[\],:]$/.test(s) || s === "-") scope = "delimiter";
    else if (/^-?\d+(\.\d+)?$/.test(s)) scope = "number";
    else if (/^(true|false|null|~)$/.test(s)) scope = "keyword";
    else if (/^[|>][-+\d]*$/.test(s) && !rest.replace(/#.*/, "").trim()) {
      scope = "delimiter";
      st.block = SCRIPT_KEY.test(key) || st.scripts >= 0 ? "script" : "text";
      st.indent = keyIndent;
    }
    out.push({ startIndex: i, scopes: scope });
    i += s.length;
  }
  if (key === "on_change" && /^\s*on_change:\s*(#.*)?$/.test(line)) st.scripts = ind;
  return { tokens: out.length ? out : [{ startIndex: 0, scopes: "" }], endState: st };
}

// Markdown içidagi kod bölagi (```yaml) va <style>/<script>: Monaco şu tilning faylini serverdan söraydi, bizning
// tarqatmada esa faqat Markdown bor (monaco/README.md) - har oçilişda 404 va uşlanmagan xato çiqardi. YAML va Tengo
// bölagi öz tillarimizga ulanadi, qolgani oddiy kod matni bölib qoladi.
function limitMarkdownEmbeds(tk) {
  const at = tk.root.findIndex((r) => r[1] && r[1].nextEmbedded);
  const embed = (names, id) => [new RegExp("^\\s*```\\s*(" + names + ")\\b.*$"), { token: "string", next: "@codeblockgh", nextEmbedded: id }];
  tk.root.splice(at, 1, embed("yaml|yml", YAML_LANG), embed("tengo", "tengo"), [/^\s*```\s*[\w\/\-#]+.*$/, { token: "string", next: "@codeblock" }]);
  tk.tag = tk.tag.map((r) => (JSON.stringify(r[1]).includes("nextEmbedded") ? [r[0], "tag", "@pop"] : r));
}

function registerYamlLanguage() {
  monaco.languages.register({ id: YAML_LANG });
  monaco.languages.setLanguageConfiguration(YAML_LANG, {
    comments: { lineComment: "#" }, brackets: [["{", "}"], ["[", "]"], ["(", ")"]],
    autoClosingPairs: [{ open: "{", close: "}" }, { open: "[", close: "]" }, { open: "(", close: ")" }, { open: '"', close: '"', notIn: ["string", "comment"] }],
    onEnterRules: [{ beforeText: /:\s*[|>][-+]?\s*$/, action: { indentAction: monaco.languages.IndentAction.Indent } }, { beforeText: /\{\s*$/, afterText: /^\s*\}/, action: { indentAction: monaco.languages.IndentAction.IndentOutdent } }, { beforeText: /\{\s*$/, action: { indentAction: monaco.languages.IndentAction.Indent } }],
    folding: { offSide: true },
  });
  monaco.languages.setTokensProvider(YAML_LANG, { getInitialState: () => new YamlState("", 0, false, -1), tokenize: yamlTokens });
  monaco.languages.setLanguageConfiguration("tengo", {
    comments: { lineComment: "//", blockComment: ["/*", "*/"] }, brackets: [["{", "}"], ["[", "]"], ["(", ")"]],
    autoClosingPairs: [{ open: "{", close: "}" }, { open: "[", close: "]" }, { open: "(", close: ")" }, { open: '"', close: '"', notIn: ["string", "comment"] }],
    onEnterRules: [{ beforeText: /\{\s*$/, afterText: /^\s*\}/, action: { indentAction: monaco.languages.IndentAction.IndentOutdent } }, { beforeText: /\{\s*$/, action: { indentAction: monaco.languages.IndentAction.Indent } }],
  });
}

// ---------------------------------------------------------------------------
// Kodni tekislaş va tayyor namunalar (O90): skript muharrirlarida, YAML ichidagi skript blokida ham.
// ---------------------------------------------------------------------------

const SCRIPT_HOOKS = ["before_write", "post_question", "before_delete", "before_unpost", "on_open"];

// scriptBlock - YAML'da kursor turgan skript bloki: {key, parents, from, to, indent, literal, empty} yoki null. from-to - blok
// matni qatorlari (1 dan), indent - ularning umumiy boşlig'i; literal - `|` (tekislaş mumkin; `>` qatorlarni birlaştiradi);
// empty - matn hali yöq (to maʼnosiz).
function scriptBlock(model, lineNo) {
  return literalBlock(model, lineNo, (key, parents) => /script/.test(key) || SCRIPT_HOOKS.includes(key) || parents.includes("on_change"));
}

function literalBlock(model, lineNo, accept) {
  const ind = (s) => s.length - s.trimStart().length;
  const cur = model.getLineContent(lineNo);
  let curInd = cur.trim() ? ind(cur) : Infinity;
  for (let i = lineNo - 1; i >= 1; i--) {
    const l = model.getLineContent(i);
    if (!l.trim() || ind(l) >= curInd) continue;
    curInd = ind(l);
    const m = /^(\s*(?:-\s+)?)([\w.]+)\s*:\s*([|>])[-+]?(\d?)[-+]?(?:\s+#.*|\s*)$/.exec(l);
    // Çekiniş kalitdan sanaladi: `- script: |` da keyingi `method:` blokka kirmaydi, `|2` da kenglik aytilgan.
    const keyInd = m ? m[1].length : 0, fixed = m && m[4] ? keyInd + Number(m[4]) : 0;
    if (m && (!cur.trim() || ind(cur) > keyInd)) {
      const parents = [];
      let top = curInd;
      for (let j = i - 1; j >= 1 && top > 0; j--) {
        const p = model.getLineContent(j);
        const k = /^\s*(?:-\s+)?([\w.]+)\s*:/.exec(p);
        if (k && ind(p) < top) { parents.unshift(k[1]); top = ind(p); }
      }
      const key = m[2];
      if (accept(key, parents)) {
        let to = i, width = fixed;
        for (let j = i + 1; j <= model.getLineCount(); j++) {
          const s = model.getLineContent(j);
          if (!s.trim()) continue;
          if (ind(s) <= keyInd) break;
          width = width || ind(s);
          to = j;
        }
        return { key, parents, from: i + 1, to: Math.max(to, i + 1), indent: " ".repeat(width || keyInd + 2), literal: m[3] === "|", empty: to === i };
      }
    }
    if (curInd === 0) break;
  }
  return null;
}

// scriptContexts - kursordagi skript qaysi kontekstda (businesslogic.LangRef); null - noma'lum, hammasi.
// Xossalar oynasi muharriri kontekstni modelning o'zida olib yuradi (scriptBox).
function scriptContexts(model, lineNo) {
  if (model.irmoqContexts) return model.irmoqContexts;
  if (model.getLanguageId() !== YAML_LANG) return tengoContexts(model.getValue());
  const b = scriptBlock(model, lineNo);
  if (!b) return tengoContexts(model.getValue());
  const kind = tengoContexts(model.getValue());
  if (b.key === "script_inline" && kind && !kind.includes("posting")) return kind; // işlov, HTTP servis
  return hookContexts(b.key, b.parents) || kind;
}

function hookContexts(key, parents) {
  if (parents.includes("on_change") || parents.includes("form_commands")) return ["on_change"];
  if (parents.includes("based_on")) return ["fill"];
  if (parents.includes("print_forms") || parents.includes("layout")) return ["print"];
  if (parents.includes("post_external")) return ["post_external"];
  if (SCRIPT_HOOKS.includes(key)) return [key];
  if (key === "script_inline") return ["posting"];
  return null;
}

// formatScript - .tengo matnini yoki YAML'dagi kursor turgan skript blokini tekislaydi (server: FormatScript).
// Bitta bekor qiliş qadami bölib qöyiladi.
async function formatScript(ed) {
  const model = ed.getModel();
  const lang = model.getLanguageId();
  let from = 1, to = model.getLineCount(), indent = "";
  if (lang === YAML_LANG) {
    const b = scriptBlock(model, ed.getPosition().lineNumber);
    if (!b || !b.literal || b.empty) { setStatus(t("cfg.format_no_script"), "err"); return; }
    ({ from, to, indent } = b);
  } else if (lang !== "tengo") {
    setStatus(t("cfg.format_no_script"), "err");
    return;
  }
  const lines = [];
  for (let i = from; i <= to; i++) {
    const l = model.getLineContent(i);
    lines.push(l.startsWith(indent) ? l.slice(indent.length) : l.trimStart());
  }
  const text = lines.join("\n"), version = model.getVersionId();
  let res;
  try {
    res = await api("POST", "/api/v1/configurator/format", { text });
  } catch (err) { setStatus(err.message, "err"); alert(err.message); return; }
  if (model.isDisposed() || ed.getModel() !== model || model.getVersionId() !== version) { setStatus(t("cfg.format_changed"), "err"); return; }
  if (res.text === text) { setStatus(t("cfg.format_same"), "ok"); return; }
  const out = res.text.split("\n").map((l) => (l === "" ? "" : indent + l)).join(model.getEOL());
  ed.pushUndoStop();
  ed.executeEdits("irmoq.format", [{ range: new monaco.Range(from, 1, to, model.getLineMaxColumn(to)), text: out }]);
  ed.pushUndoStop();
  setStatus(t("cfg.format_done"), "ok");
}

// openSnippets - namunalar röyxati (avtotöldirişni bilmaydigan uchun); tanlangani kursor joyiga qöyiladi.
async function openSnippets(ed) {
  const model = ed.getModel();
  const pos = ed.getPosition();
  const yaml = model.getLanguageId() === YAML_LANG, version = model.getVersionId();
  if (yaml && !(scriptBlock(model, pos.lineNumber) || {}).literal) { setStatus(t("cfg.format_no_script"), "err"); return; }
  const ref = await loadLangRef();
  const ctx = scriptContexts(model, pos.lineNumber);
  const list = el("div", { class: "snip-list" });
  const dlg = modalBox(t("cfg.snip_insert"), list, "snip-box");
  for (const s of (ref.snippets || []).filter((x) => !ctx || x.contexts.some((c) => ctx.includes(c)))) {
    list.append(el("button", {
      type: "button", "data-snip": s.id,
      onclick: () => {
        dlg.close();
        if (model.isDisposed() || ed.getModel() !== model || model.getVersionId() !== version) { setStatus(t("cfg.format_changed"), "err"); return; }
        ed.focus();
        ed.setPosition(pos);
        const line = model.getLineContent(pos.lineNumber);
        if (line.trim()) ed.trigger("irmoq", line.slice(0, pos.column - 1).trim() ? "editor.action.insertLineAfter" : "editor.action.insertLineBefore", null);
        if (yaml) padScriptLine(ed);
        ed.getContribution("snippetController2").insert(s.body);
      },
    }, el("b", null, t("cfg.snip_" + s.id)), el("pre", null, snippetPreview(s.body))));
  }
}

// padScriptLine - YAML skript blokidagi böş qator çekinişi bloknikidan kam bölsa töldiriladi, aks holda qöyilgan matn blokdan
// taşqarida qolib, YAML buziladi. Oçiq qavsdan keyin bir pog'ona içkari.
function padScriptLine(ed) {
  const model = ed.getModel(), n = ed.getPosition().lineNumber, line = model.getLineContent(n), b = scriptBlock(model, n);
  if (!b || line.trim() || line.length >= b.indent.length) return;
  let up = n - 1;
  while (up >= b.from && !model.getLineContent(up).trim()) up--;
  const above = up >= b.from ? model.getLineContent(up) : "";
  const pad = above ? /^\s*/.exec(above)[0] + (/[{([]\s*$/.test(above) ? "  " : "") : b.indent;
  ed.executeEdits("irmoq.snippet", [{ range: new monaco.Range(n, 1, n, line.length + 1), text: pad }]);
  ed.setPosition({ lineNumber: n, column: pad.length + 1 });
}

// snippetPreview - namuna matni: ${1:nom} -> nom, $0 - yo'q.
function snippetPreview(body) { return body.replace(/\$\{\d+(?::([^}]*))?\}|\$\d+/g, (m, def) => def || ""); }

// snippetItems - avtotöldirişdagi namunalar: faqat bayonot boşida.
function snippetItems(ref, ctx, range) {
  return (ref.snippets || []).filter((s) => !ctx || s.contexts.some((c) => ctx.includes(c))).map((s) => ({
    label: t("cfg.snip_" + s.id), kind: monaco.languages.CompletionItemKind.Snippet, detail: s.id, filterText: s.id,
    sortText: "~" + s.id, insertText: s.body, insertTextRules: monaco.languages.CompletionItemInsertTextRule.InsertAsSnippet,
    documentation: { value: "```\n" + snippetPreview(s.body) + "\n```" }, range,
  }));
}

// addScriptActions - skript muharririning kontekst menyusi: tekislaş (Shift+Alt+F) va namuna qöyiş.
function addScriptActions(ed) {
  ed.addAction({ id: "irmoq.format", label: t("cfg.format"), keybindings: [monaco.KeyMod.Shift | monaco.KeyMod.Alt | monaco.KeyCode.KeyF],
    contextMenuGroupId: "1_modification", run: formatScript });
  ed.addAction({ id: "irmoq.snippet", label: t("cfg.snip_insert"), contextMenuGroupId: "1_modification", run: openSnippets });
}
