"use strict";
// Konfigurator: obyekt ustida amallar va qidiruv (2026-12-26). configurator.html bu faylni configurator.js dan OLDIN
// ulaydi: faqat tariflar. Server - api/configurator_refs.go.
//
//   - daraxt menyusi: qayerda işlatilgan, nusxa, nomini özgartiriş, öçiriş;
//   - Ctrl+P - obyekt yoki faylni tez oçiş; Ctrl+Shift+F - butun konfiguratsiya matnidan qidiriş;
//   - daraxtda "Modullar" va "Testlar" (*.tengo).

const FILE_NODES = [["modules", "cfg.g_modules", "// {n}\nexport {\n\thello: func(name) { return \"salom, \" + name }\n}\n"],
  ["tests", "cfg.g_tests", "// {n}: `assert` bilan tekşiruvlar\nassert.ok(true, \"{n}\")\n"]];
const tools = { recent: [], search: { q: "", matchCase: false, word: false, seq: 0 } };

function objectUrl(kind, name) { return `/api/v1/configurator/objects/${enc(kind)}/${enc(name)}`; }

// nothingUnsaved - fayllarni server özgartiradigan amal oldidan: saqlanmagan matn ustidan yozilmasin.
function nothingUnsaved() {
  if (![...state.tabs.values()].some((tab) => tab.dirty) && !anyDesignerDirty()) return true;
  setStatus(t("cfg.save_first"), "err");
  return false;
}

// syncTabs - server fayllarni özgartirgandan keyin: oçiq tablar yangilanadi, yöq bölgan fayllar yopiladi.
async function syncTabs() {
  if (!window.monaco) return;
  for (const [path, tab] of [...state.tabs]) {
    const at = tab.model.getAlternativeVersionId();
    let res = null;
    try { res = await api("GET", `/api/v1/configurator/file?path=${enc(path)}`); } catch (_) { /* fayl yöq */ }
    if (tab.model.isDisposed() || tab.model.getAlternativeVersionId() !== at) continue; // kutilganda matn yozildi: eski asosi bilan qoladi
    if (!res) { tab.dirty = false; closeTab(path); continue; }
    if (tab.model.getValue() !== res.content) tab.model.setValue(res.content);
    tab.savedId = tab.model.getAlternativeVersionId();
    tab.base = tab.model.getValue();
    tab.dirty = false;
  }
  for (const m of monaco.editor.getModels()) if (pathOfModel(m) && !state.tabs.has(pathOfModel(m))) m.dispose();
  if (!ow.open && $formDesigner.hidden) renderTabs();
}

async function afterObjectChange(message, openPath) {
  if (ow.open) { ow.open = false; $objwin.hidden = true; $tabs.hidden = false; $editorHost.hidden = false; }
  await syncTabs();
  langRefPromise = null;
  await loadTree();
  if (openPath) await openText(openPath); else renderTabs();
  setStatus(message + " " + t("cfg.apply_hint"), "ok");
}

// --- Qayerda işlatilgan -----------------------------------------------------

// usageList - fayl böyiça guruhlangan joylar. onOpen - bosilganda; checks - Set berilsa "ehtimol" joylarga belgi qöyiladi.
function usageList(usages, name, onOpen, checks) {
  const byPath = new Map();
  for (const u of usages) { if (!byPath.has(u.path)) byPath.set(u.path, []); byPath.get(u.path).push(u); }
  const mark = (u) => [u.text.slice(0, u.at), el("mark", null, u.text.slice(u.at, u.at + name.length)), u.text.slice(u.at + name.length)];
  return el("div", { class: "us-list" }, [...byPath].map(([path, list]) => el("div", { class: "us-file" },
    el("div", { class: "us-path" }, path, el("span", { class: "muted" }, ` (${list.length})`)),
    list.map((u) => {
      const key = `${u.path}:${u.line}:${u.column}`;
      const box = checks && !u.sure ? el("input", { type: "checkbox", checked: checks.has(key), onclick: (e) => e.stopPropagation(),
        onchange: (e) => { if (e.target.checked) checks.add(key); else checks.delete(key); } }) : null;
      return el("div", { class: "us-row", onclick: () => onOpen(u) }, box, el("span", { class: "us-line" }, String(u.line)), el("code", null, mark(u)));
    }))));
}

async function objectInfo(kind, name) {
  try { return await api("GET", objectUrl(kind, name) + "/usages"); } catch (err) { setStatus(err.message, "err"); return null; }
}

function dataNote(info) {
  return [info.rows ? el("p", { class: "warn" }, t("cfg.obj_rows", { n: info.rows })) : null,
    info.users ? el("p", { class: "warn" }, t("cfg.obj_users", { n: info.users })) : null];
}

async function showUsages(kind, name) {
  const info = await objectInfo(kind, name);
  if (!info) return;
  const body = el("div", { class: "pad" });
  const dlg = modalBox(t("cfg.usages_title", { name: kindLabel(kind) + " " + name }), body);
  const open = (u) => { dlg.close(); openAt(u.path, u.line, u.column); };
  const sure = info.usages.filter((u) => u.sure), maybe = info.usages.filter((u) => !u.sure);
  body.append(...[!info.usages.length ? el("p", { class: "muted" }, t("cfg.usages_none")) : null,
    sure.length ? usageList(sure, name, open) : null,
    maybe.length ? el("h4", null, t("cfg.usages_maybe")) : null, maybe.length ? usageList(maybe, name, open) : null].filter(Boolean));
}

// --- Nusxa, nom, öçiriş -----------------------------------------------------

async function copyObject(kind, name) {
  if (!nothingUnsaved()) return;
  const next = prompt(t("cfg.copy_prompt", { name }), name + "2");
  if (!next) return;
  try {
    const res = await api("POST", objectUrl(kind, name) + "/copy", { name: next.trim() });
    await afterObjectChange(t("cfg.copied", { name: res.name }), res.path);
  } catch (err) { alert(err.message); }
}

async function renameObject(kind, name) {
  if (!nothingUnsaved()) return;
  const info = await objectInfo(kind, name);
  if (!info) return;
  const maybe = info.usages.filter((u) => !u.sure), sure = info.usages.filter((u) => u.sure);
  const checks = new Set(maybe.map((u) => `${u.path}:${u.line}:${u.column}`));
  const input = el("input", { type: "text", value: name, spellcheck: "false", "data-rename": "1" });
  const errBox = el("p", { class: "err" });
  const blocked = info.rows > 0 || info.users > 0;
  const go = el("button", { type: "button", class: "play", disabled: blocked, onclick: async () => {
    const next = input.value.trim();
    if (!next || next === name) return;
    go.disabled = true; errBox.textContent = "";
    try {
      const res = await api("POST", objectUrl(kind, name) + "/rename", { name: next, maybe: [...checks] });
      dlg.close();
      await afterObjectChange(t("cfg.renamed", { from: name, to: next, n: res.replaced, files: res.files.length }), res.path);
      if (res.problems.length) setProblems(res.problems);
    } catch (err) { errBox.textContent = err.message; go.disabled = false; }
  } }, t("cfg.rename"));
  input.addEventListener("keydown", (e) => { if (e.key === "Enter" && !go.disabled) go.click(); });
  const open = (u) => { dlg.close(); openAt(u.path, u.line, u.column); };
  const body = el("div", { class: "pad" }, el("div", { class: "rn-line" }, input, go), errBox,
    blocked ? [dataNote(info), el("p", null, t("cfg.rename_blocked"))] : el("p", { class: "muted" }, t("cfg.rename_note", { n: sure.length })),
    maybe.length && !blocked ? [el("h4", null, t("cfg.usages_maybe_check")), usageList(maybe, name, open, checks)] : null,
    sure.length ? el("details", { open: !maybe.length }, el("summary", null, t("cfg.usages_sure", { n: sure.length })), usageList(sure, name, open)) : null);
  const dlg = modalBox(t("cfg.rename_title", { name: kindLabel(kind) + " " + name }), body);
  input.focus(); input.select();
}

async function deleteObject(kind, name) {
  if (!nothingUnsaved()) return;
  const info = await objectInfo(kind, name);
  if (!info) return;
  const usages = info.usages.filter((u) => u.path !== info.path);
  const errBox = el("p", { class: "err" });
  const del = el("button", { type: "button", class: "play danger", "data-delete": "1", onclick: async () => {
    del.disabled = true; errBox.textContent = "";
    try {
      await api("DELETE", objectUrl(kind, name), { rev: info.rev });
      dlg.close();
      await afterObjectChange(t("cfg.deleted", { name }));
    } catch (err) { errBox.textContent = err.code === "stale_state" ? t("cfg.dz_conflict", { name }) : err.message; del.disabled = false; }
  } }, t("common.delete"));
  const open = (u) => { dlg.close(); openAt(u.path, u.line, u.column); };
  const body = el("div", { class: "pad" }, dataNote(info),
    usages.length ? [el("p", { class: "warn" }, t("cfg.delete_used", { n: usages.length })), usageList(usages, name, open)] : el("p", null, t("cfg.usages_none")),
    el("p", { class: "muted" }, t("cfg.delete_note")), errBox, el("div", null, del));
  const dlg = modalBox(t("cfg.delete_title", { name: kindLabel(kind) + " " + name }), body);
}

// objectActions - daraxtdagi obyekt menyusining qöşimça bandlari.
function objectActions(kind, name) {
  return [[t("cfg.usages"), () => showUsages(kind, name)], [t("cfg.rel_title"), () => showRelations(kind, name)], [t("cfg.copy"), () => copyObject(kind, name)],
    [t("cfg.rename"), () => renameObject(kind, name)], [t("common.delete"), () => deleteObject(kind, name)]];
}

// --- Modullar va testlar (daraxt) -------------------------------------------

// fileNodes - renderTree uçun: modules/ va tests/ dagi *.tengo fayllar.
function fileNodes(q) {
  const out = [];
  for (const [dir, label, tmpl] of FILE_NODES) {
    const files = (state.files || []).filter((p) => p.startsWith(dir + "/") && p.endsWith(".tengo") && (!q || p.toLowerCase().includes(q)));
    if (q && !files.length) continue;
    const key = "m:" + dir;
    const head = treeRow(1, { key, label: t(label), ic: "module", hasKids: files.length > 0, count: files.length ? `(${files.length})` : null, active: treeUI.sel === key,
      onclick: () => { treeUI.sel = key; renderTree(); }, oncontext: (ev) => showMenu(ev, [[t("cfg.new_file"), () => createFile(dir, tmpl)]]) });
    out.push(head.row);
    if (head.open) for (const p of files) {
      out.push(treeRow(2, { key: "p:" + p, label: p.slice(dir.length + 1, -6), ic: "module", title: p, active: !ow.open && state.activePath === p, onclick: () => openText(p) }).row);
    }
  }
  return out;
}

async function createFile(dir, tmpl) {
  const name = (prompt(t("cfg.new_file_prompt", { dir })) || "").trim().replace(/\.tengo$/, "");
  if (!name) return;
  const path = `${dir}/${name}.tengo`;
  if (!/^[A-Za-z_]\w*$/.test(name)) { alert(t("cfg.bad_name")); return; }
  if ((state.files || []).includes(path)) { openText(path); return; }
  try {
    await api("PUT", `/api/v1/configurator/file?path=${enc(path)}`, { content: tmpl.replaceAll("{n}", name), old: "" });
    langRefPromise = null;
    await loadTree();
    openText(path);
  } catch (err) { alert(err.message); }
}

function showMenu(ev, actions) {
  ev.preventDefault();
  $ctx.replaceChildren(...actions.map(([label, fn]) => el("div", { class: "mi", onclick: () => { hideCtx(); fn(); } }, label)));
  $ctx.hidden = false;
  $ctx.style.left = Math.min(ev.clientX, innerWidth - $ctx.offsetWidth - 4) + "px";
  $ctx.style.top = Math.min(ev.clientY, innerHeight - $ctx.offsetHeight - 4) + "px";
}

// --- Ctrl+P: tez oçiş -------------------------------------------------------

function quickItems() {
  const used = new Set(), out = [];
  for (const g of (state.tree && state.tree.groups) || []) for (const it of g.items) {
    used.add(it.path);
    out.push({ kind: g.kind, name: it.name, path: it.path, syn: synText(metaObj(g.kind, it.name)) });
  }
  for (const p of state.files || []) if (!used.has(p)) out.push({ kind: null, name: p.split("/").pop(), path: p, syn: "" });
  return out;
}

// quickScore - kiçik yaxşi; null - mos emas. Tartib: nom boşi, nom içi, sinonim, yöl, harflar ketma-ketligi (cusord -> CustomerOrder).
function quickScore(it, q) {
  const n = it.name.toLowerCase(), s = it.syn.toLowerCase(), p = it.path.toLowerCase();
  if (n.startsWith(q)) return n.length;
  if (n.includes(q)) return 100 + n.length;
  if (s.includes(q)) return 200 + s.length;
  if (q.split(/\s+/).every((w) => p.includes(w) || s.includes(w) || n.includes(w))) return 300 + p.length;
  let i = 0;
  for (const c of n) if (c === q[i]) i++;
  return i === q.length ? 400 + n.length : null;
}

function quickOpen() {
  if (document.querySelector(".quick")) return;
  const input = el("input", { type: "text", placeholder: t("cfg.quick_placeholder"), spellcheck: "false", "data-quick": "1" });
  const list = el("div", { class: "quick-list" });
  const dlg = modalBox(t("cfg.quick_title"), el("div", { class: "quick" }, input, list), "quick-box");
  const all = quickItems();
  let shown = [], sel = 0;
  const go = (it, props) => {
    dlg.close();
    tools.recent = [it.path, ...tools.recent.filter((p) => p !== it.path)].slice(0, 20);
    if (props && it.kind) openObject(it.kind, it.name, "main"); else openText(it.path);
  };
  const paint = () => {
    list.replaceChildren(...shown.map((it, i) => el("div", { class: "quick-row" + (i === sel ? " active" : ""), onclick: (e) => go(it, e.ctrlKey) },
      it.kind ? icon(it.kind) : icon("module"), el("b", null, it.name), it.syn ? el("span", null, it.syn) : null, el("span", { class: "muted" }, it.path))));
    const a = list.children[sel];
    if (a) a.scrollIntoView({ block: "nearest" });
  };
  const filter = () => {
    const q = input.value.trim().toLowerCase();
    sel = 0;
    if (!q) shown = tools.recent.map((p) => all.find((it) => it.path === p)).filter(Boolean).concat(all.filter((it) => !tools.recent.includes(it.path))).slice(0, 50);
    else shown = all.map((it) => [quickScore(it, q), it]).filter(([s]) => s !== null).sort((a, b) => a[0] - b[0]).slice(0, 50).map(([, it]) => it);
    paint();
  };
  input.addEventListener("input", filter);
  input.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); sel = Math.max(0, Math.min(shown.length - 1, sel + (e.key === "ArrowDown" ? 1 : -1))); paint(); }
    if (e.key === "Enter" && shown[sel]) { e.preventDefault(); go(shown[sel], e.ctrlKey); }
  });
  filter();
  input.focus();
}

// --- Ctrl+Shift+F: matn qidiruvi --------------------------------------------

function showSearch() {
  const st = tools.search;
  let box = document.getElementById("search-panel");
  if (!box) {
    const input = el("input", { type: "search", placeholder: t("cfg.find_placeholder"), spellcheck: "false" });
    const toggle = (key, label, title) => el("button", { type: "button", class: "sp-opt", title, onclick: (e) => { st[key] = !st[key]; e.target.classList.toggle("on", st[key]); run(); } }, label);
    const count = el("span", { class: "muted" }), list = el("div", { class: "pb-list" });
    let timer = 0;
    const run = async () => {
      const q = input.value;
      if (q.trim().length < 2) { list.replaceChildren(); count.textContent = ""; return; }
      const seq = ++st.seq;
      let res;
      try { res = await api("GET", `/api/v1/configurator/search?q=${enc(q)}${st.matchCase ? "&case=1" : ""}${st.word ? "&word=1" : ""}`); } catch (err) { count.textContent = err.message; return; }
      if (seq !== st.seq) return;
      count.textContent = t(res.more ? "cfg.find_more" : "cfg.find_count", { n: res.matches.length });
      list.replaceChildren(usageList(res.matches, q, (m) => openAt(m.path, m.line, m.column)));
    };
    input.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(run, 200); });
    input.addEventListener("keydown", (e) => { if (e.key === "Escape") box.hidden = true; });
    box = el("div", { id: "search-panel" }, splitter("--h-bottom", () => box, -1), el("div", { class: "pb-head" }, el("b", null, t("cfg.find")), input,
      toggle("matchCase", "Aa", t("cfg.find_case")), toggle("word", "\\b", t("cfg.find_word")), count,
      el("button", { type: "button", class: "pb-close", title: t("common.close"), onclick: () => { box.hidden = true; } }, "×")), list);
    $workspace.append(box);
  }
  box.hidden = false;
  const input = box.querySelector("input");
  const sel = editor && editor.hasTextFocus() && editor.getModel() ? editor.getModel().getValueInRange(editor.getSelection()) : "";
  if (sel && !sel.includes("\n")) { input.value = sel; input.dispatchEvent(new Event("input")); }
  input.focus(); input.select();
}

// Klavişlar: Monaco va brauzerdan oldin (capture) - Ctrl+P brauzerda çop etişni oçadi.
function wireToolKeys() {
  window.addEventListener("keydown", (e) => {
    if (!(e.ctrlKey || e.metaKey) || e.altKey) return;
    const run = !e.shiftKey && e.code === "KeyP" ? quickOpen : e.shiftKey && e.code === "KeyF" ? showSearch : null;
    if (!run) return;
    e.preventDefault();
    e.stopPropagation();
    if (!cfgLoginWait) run(); // kiriş oynasi oçiq: orqada boşqa oyna oçilmaydi
  }, true);
}
