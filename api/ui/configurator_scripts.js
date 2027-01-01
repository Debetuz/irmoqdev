"use strict";

// Obyekt oynasining "Skriptlar" vkladkasi (O104): çapda hamma hodisa va skript joylari, öngda bitta katta muharrir.
// Röyxat va saqlaş - /api/v1/configurator/scripts/{kind}/{name} (api/configurator_scripts.go): YAML'da faqat skript matni almaşadi.
//
// ow.scripts obyekt oynasi yopilguniça yaşaydi: joy yoki vkladka almaşganda yozilayotgan matn (va muharrirdagi "bekor qiliş"
// tarixi) saqlanadi. slot.base - tahrir boşlangan matn; server uni fayldagisi bilan solişturadi, boşqa joyda özgargan skript
// ustidan yozilmaydi.

const SCRIPT_KINDS = ["document", "catalog", "processor", "http_service", "document_extension", "chart_of_accounts_mapping", "chart_of_calculations"];
const SCRIPT_LABELS = { before_write: "cfg.ot_before_write", post_question: "cfg.ot_post_question", before_delete: "cfg.ot_before_delete",
  before_unpost: "cfg.ot_before_unpost", on_open: "cfg.ot_on_open" };
const SCRIPT_GROUPS = { on_change: "cfg.ot_on_change", form_commands: "cfg.sc_commands", based_on: "cfg.ow_based_on", post_external: "cfg.sc_external",
  layout: "cfg.sc_print", handlers: "cfg.sc_handlers" };

function scriptsDirty() { return !!ow.scripts && ow.scripts.slots.some(slotDirty); }
function slotDirty(s) { return s.isNew || s.text !== s.base; }

// savable - joyi yöqolgan qoralama (lost) yuborilmaydi: u boşqa skriptlarni saqlaşga ham xalaqit berardi.
function savable(s) { return slotDirty(s) && !s.read_only && !s.lost; }

function dropScripts() {
  if (!ow.scripts) return;
  for (const s of ow.scripts.slots) if (s.model) s.model.dispose();
  ow.scripts = null;
}

function scriptSlotLabel(s) {
  if (s.module) return s.path;
  if (s.title) return s.title;
  const key = s.path[s.path.length - 1];
  if (key === "script" || key === "script_inline") return t(s.context === "posting" ? "cfg.mv_module" : "cfg.sc_main");
  return SCRIPT_LABELS[key] ? t(SCRIPT_LABELS[key]) : key;
}

// slotsOf - server javobidan joylar röyxati. Modul (O105) - butun fayl: joyi yöq, id'si doimiy.
function slotsOf(res) {
  const out = res.slots.map((x) => ({ ...x, id: x.path.join("/"), base: x.code, text: x.code }));
  const m = res.module;
  if (m && m.exists) out.push(moduleSlot(m, m.code));
  return out;
}

function moduleSlot(m, text) {
  return { id: "@module", module: true, path: m.path, where: { parent: "@module", file: m.path }, base: m.code, text, isNew: !m.exists, read_only: m.read_only };
}

// scriptSlots - serverdagi röyxat; saqlanmagan matnlar (va ularning modellari) eski holatdan ötadi. Joyi fayldan yöqolgan
// saqlanmagan matn ham röyxatda öz id'si bilan qoladi (lost) - uni nusxalab oliş mumkin. Fayldagi raqami siljigan, matni
// özgarmagan element yangi joyidan topiladi. st.sel tanlangan joyga ergaşadi.
function scriptSlots(out, st) {
  const sel = st.sel;
  for (const old of st.slots || []) {
    const same = (s) => (s.title || "") === (old.title || "");
    let cur = old.lost ? null : out.find((s) => s.id === old.id && same(s));
    if (!cur && !old.isNew && !old.module) {
      const moved = out.filter((s) => !s.module && !s.lost && same(s) && s.where.parent === old.where.parent && s.path[s.path.length - 1] === old.path[old.path.length - 1]);
      if (moved.length === 1 && moved[0].base === old.base && !moved[0].model) cur = moved[0];
    }
    if (!cur && slotDirty(old) && !old.isNew && !old.lost && !old.module) {
      let id = old.id + "~";
      while (out.some((s) => s.id === id)) id += "~";
      cur = { ...old, id, lost: true };
      out.push(cur);
      if (sel === old.id) st.sel = id;
      continue;
    }
    if (cur && sel === old.id) st.sel = cur.id;
    if (cur && !slotDirty(old) && cur.base === old.base) Object.assign(cur, { model: old.model, view: old.view });
    else if (!slotDirty(old)) { if (old.model) old.model.dispose(); }
    else if (cur) Object.assign(cur, { model: old.model, view: old.view, text: old.text, base: old.base, isNew: false });
    else out.push(old);
  }
  return out;
}

async function owScripts(pane) {
  const kind = ow.kind, name = ow.name, url = `/api/v1/configurator/scripts/${enc(kind)}/${enc(name)}`;
  pane.replaceChildren(el("p", { class: "muted" }, t("cfg.loading")));
  let res;
  try { res = await api("GET", url); } catch (err) { pane.replaceChildren(el("p", { class: "err" }, err.message)); return; }
  if (ow.kind !== kind || ow.name !== name || ow.tab !== "scripts" || !pane.isConnected) return;
  const st = ow.scripts = { sel: null, ...(ow.scripts || {}), path: res.path, module: res.module };
  st.slots = scriptSlots(slotsOf(res), st);
  if (ow.scriptSel) st.sel = ow.scriptSel;
  ow.scriptSel = null;
  if (!st.slots.some((s) => s.id === st.sel)) st.sel = (st.slots.find((s) => s.text.trim()) || st.slots[0] || {}).id;

  const list = el("div", { class: "sc-list" }), title = el("b"), note = el("span", { class: "muted" }), host = el("div", { class: "sc-editor" });
  const save = el("button", { type: "button", class: "ow-save", "data-scripts-save": "1" }, t("cfg.save_ctrl_s"));
  const openFileBtn = el("button", { type: "button" }, t("cfg.sc_open_file"));
  const current = () => st.slots.find((s) => s.id === st.sel);
  const uses = el("div", { class: "sc-uses" });
  let ed = null, area = null;

  const row = (s) => el("div", { class: "sc-item" + (s.id === st.sel ? " active" : "") + (s.text.trim() ? " has" : "") + (slotDirty(s) ? " dirty" : ""), "data-slot": s.id,
    title: s.line ? `${st.path}:${s.line}` : "", onclick: () => select(s.id) },
    el("span", { class: "sc-dot" }), el("span", { class: "sc-name" }, scriptSlotLabel(s)),
    s.isNew || s.lost ? el("button", { type: "button", class: "ow-del", title: t("cfg.bo_delete"), onclick: (ev) => { ev.stopPropagation(); removeNew(s); } }, "✕") : null);
  const add = (group) => {
    if (kind !== "document") return null;
    if (group === "form_commands") {
      return el("button", { type: "button", class: "sc-add", "data-add": group, onclick: () => {
        const n = (prompt(t("cfg.sc_command_name")) || "").trim();
        if (n) addSlot(group, n);
      } }, "+ " + t("cfg.ot_add"));
    }
    const docs = ((state.meta && state.meta.documents) || []).map((d) => d.name);
    const names = group === "based_on" ? docs : owHeaderFields().map((f) => f.name).concat(...owSections().map((x) => (x.fields || []).map((f) => x.name + "." + f.name)));
    const free = names.filter((n) => !st.slots.some((s) => s.where.parent === group && s.title === n));
    return free.length ? el("select", { class: "sc-add", "data-add": group, onchange: (ev) => { if (ev.target.value) addSlot(group, ev.target.value); } },
      el("option", { value: "" }, "+ " + t("cfg.ot_add")), free.map((n) => el("option", { value: n }, n))) : null;
  };
  const drawList = () => {
    const events = st.slots.filter((s) => !s.where.parent);
    const mod = st.slots.find((s) => s.module);
    const groups = kind === "document" ? ["on_change", "form_commands", "based_on"] : [];
    for (const s of st.slots) if (s.where.parent && !s.module && !groups.includes(s.where.parent)) groups.push(s.where.parent);
    list.replaceChildren(...(events.length ? [el("div", { class: "sc-group" }, t("cfg.sc_events")), ...events.map(row)] : []),
      ...(st.module ? [el("div", { class: "sc-group" }, t("cfg.sc_module")), mod ? row(mod) : el("button", { type: "button", class: "sc-add", "data-add": "module", onclick: () => {
        st.slots.push(moduleSlot(st.module, "// " + st.module.name + ` := import("${st.module.name}")\nexport {\n\thello: func(x) { return x }\n}\n`));
        select("@module");
      } }, "+ " + st.module.path)] : []),
      ...groups.flatMap((g) => [el("div", { class: "sc-group" }, SCRIPT_GROUPS[g] ? t(SCRIPT_GROUPS[g]) : g), ...st.slots.filter((s) => s.where.parent === g).map(row), add(g)].filter(Boolean)));
    save.disabled = !st.slots.some(savable);
  };
  const onText = (text) => {
    const s = current();
    if (!s || s.read_only) return;
    const before = slotDirty(s) + "|" + !!s.text.trim();
    s.text = text;
    if (before !== slotDirty(s) + "|" + !!s.text.trim()) drawList();
  };
  const show = () => {
    const s = current();
    host.hidden = !s;
    title.textContent = s ? scriptSlotLabel(s) : "";
    openFileBtn.hidden = !(s && s.file);
    note.textContent = !s ? t("cfg.sc_none") : s.lost ? t("cfg.sc_moved") : s.file ? t("cfg.mv_script_file", { path: s.file }) : s.read_only ? t(s.module ? "cfg.sc_locked" : "cfg.sc_shared") : s.module ? `${st.module.name} := import("${st.module.name}")` : s.path ? s.path.join(".") : "";
    note.title = note.textContent;
    uses.hidden = !(s && s.module);
    if (!s) return;
    if (s.module) {
      const list = st.module.uses;
      uses.replaceChildren(el("div", { class: "muted" }, list.length ? t("cfg.sc_module_uses", { n: list.length }) : t("cfg.sc_module_unused")),
        ...list.map((u) => el("a", { href: "#", onclick: (ev) => {
          ev.preventDefault();
          const own = u.path === st.path && st.slots.find((x) => !x.module && x.path.join(".") === u.script);
          if (own) select(own.id); else openAt(u.path, u.line, u.column);
        } }, `${u.path}:${u.line}`, u.script ? el("span", { class: "muted" }, " " + u.script) : null)));
    }
    if (area) { area.value = s.text; area.readOnly = !!s.read_only; }
    if (!ed) return;
    if (!s.model) {
      s.model = monaco.editor.createModel(s.text, "tengo");
      s.model.setEOL(monaco.editor.EndOfLineSequence.LF);
      s.model.irmoqContexts = s.context ? [s.context] : null;
    }
    ed.setModel(s.model);
    ed.updateOptions({ readOnly: !!s.read_only });
    if (s.view) ed.restoreViewState(s.view);
    if (ed.recheck) ed.recheck();
  };
  const select = (id) => {
    const s = current();
    if (s && ed) s.view = ed.saveViewState();
    st.sel = id;
    drawList(); show();
    if (ed) ed.focus();
  };
  const addSlot = (group, n) => {
    const old = st.slots.find((s) => s.where.parent === group && s.title === n);
    if (old) { select(old.id); return; }
    const key = group === "on_change" ? n : group === "based_on" ? "script_inline" : "script";
    const base = { title: n, base: "", isNew: true, text: group === "based_on" ? "// fill.header.set({...})\n" : "// set({...})\n", context: group === "based_on" ? "fill" : "on_change",
      where: { kind, name, parent: group, key, ...(group === "based_on" ? { source: n } : {}) } };
    st.slots.push(group === "on_change" ? { ...base, id: "on_change/" + n, path: ["on_change", n] } : { ...base, id: `+${group}/${n}`, path: [group, "+", key], list: group });
    select(st.slots[st.slots.length - 1].id);
  };
  const removeNew = (s) => {
    const shown = s.id === st.sel;
    st.slots = st.slots.filter((x) => x !== s);
    if (shown) st.sel = (st.slots[0] || {}).id;
    drawList();
    if (shown) show();
    if (s.model) s.model.dispose();
  };
  const doSave = async () => {
    if (save.disabled) return;
    const textTab = state.tabs.get(st.path);
    const modTab = st.module && state.tabs.get(st.module.path);
    for (const [tab, path] of [[textTab, st.path], [modTab, st.module && st.module.path]]) {
      if (tab && tab.dirty) { setStatus(t("cfg.save_first"), "err"); alert(t("cfg.sc_text_dirty", { path })); return; }
    }
    const sent = st.slots.filter(savable).map((s) => ({ s, text: s.text }));
    save.disabled = true;
    setStatus(t("cfg.saving"));
    let r;
    try {
      r = await api("PUT", url, { changes: sent.map(({ s, text }) => s.module ? { module: true, old: s.base, code: text } : s.list ? { list: s.list, name: s.title, code: text } : { path: s.path, title: s.title, old: s.base, code: text }) });
    } catch (err) {
      const msg = err.code === "stale_state" ? t("cfg.sc_conflict", { path: st.path }) : err.message;
      setStatus(msg, "err"); alert(msg); drawList();
      return;
    }
    // Yozilgan joylar endi serverdagi matndan boşlanadi; javobgaça yozilgani saqlanmagan bölib qoladi.
    const next = slotsOf(r);
    st.module = r.module;
    for (const s of st.slots) {
      const cur = next.find((x) => (s.list ? x.where.parent === s.list : x.id === s.id) && (x.title || "") === (s.title || ""));
      const done = sent.find((x) => x.s === s);
      if (cur) {
        Object.assign(cur, { model: s.model, view: s.view, text: s.text, base: done ? done.text : s.base });
        if (st.sel === s.id) st.sel = cur.id;
      } else if (s.lost || s.model && !(done && done.text === s.text)) next.push(s); else if (s.model) s.model.dispose();
    }
    st.slots = next;
    if (!current()) st.sel = (next[0] || {}).id;
    langRefPromise = null;
    if (textTab) await reloadTextTab(st.path, textTab);
    if (modTab) await reloadTextTab(st.module.path, modTab);
    setProblems(r.problems || []);
    setStatus(r.note, "ok");
    if (ow.scripts === st && host.isConnected) { drawList(); show(); }
  };
  save.addEventListener("click", doSave);
  openFileBtn.addEventListener("click", () => { const s = current(); if (s && s.file) openText(s.file); });
  ow.saveScripts = doSave;

  pane.replaceChildren(el("div", { class: "sc-body" }, list, el("div", { class: "sc-main" }, el("div", { class: "sc-head" }, title, note, openFileBtn, save), host, uses)));
  drawList(); show();
  try { await loadMonaco(); } catch (_) {
    area = el("textarea", { class: "rd-query", spellcheck: "false", oninput: (ev) => onText(ev.target.value) });
    host.replaceChildren(area);
    show();
    return;
  }
  if (!host.isConnected) return;
  ed = monaco.editor.create(host, { model: null, theme: monacoTheme(), automaticLayout: true, minimap: { enabled: false }, fontSize: 13, scrollBeyondLastLine: false });
  ow.editors.push(ed);
  ed.onDidChangeModelContent(() => onText(ed.getValue()));
  show();
  attachScriptCheck(ed, () => current().where);
  addScriptActions(ed);
}

// reloadTextTab - server yozgan faylning oçiq (saqlanmagani yöq) matn tabi yangilanadi: keyin undan saqlansa eski matn qaytmasin.
async function reloadTextTab(path, tab) {
  const at = tab.model.getAlternativeVersionId();
  try {
    const res = await api("GET", `/api/v1/configurator/file?path=${enc(path)}`);
    if (tab.model.isDisposed() || tab.model.getAlternativeVersionId() !== at) return; // kutilganda matn yozildi: eski asosi bilan qoladi, saqlaşda 409 aytadi
    if (tab.model.getValue() !== res.content) tab.model.setValue(res.content);
    tab.savedId = tab.model.getAlternativeVersionId();
    tab.base = tab.model.getValue();
    tab.dirty = false;
  } catch (_) { /* keyingi oçilişda öqiladi */ }
}

window.addEventListener("keydown", (ev) => {
  if ((ev.ctrlKey || ev.metaKey) && !ev.altKey && ev.code === "KeyS" && ow.open && ow.tab === "scripts" && ow.saveScripts) { ev.preventDefault(); ow.saveScripts(); }
});
window.addEventListener("beforeunload", (ev) => {
  if (anyDesignerDirty() || [...state.tabs.values()].some((tab) => tab.dirty)) { ev.preventDefault(); ev.returnValue = ""; }
});
