"use strict";
// Konfigurator: sörov konstruktori (2026-12-26, 1C "Конструктор запроса"). Jadval, maydon, şart va tartib tanlanadi, matn
// (docs/query_language.md) özi yoziladi, şu yerning özida sinab köriladi. Manba röyxati - GET /query/schema (sörov
// muharriri takliflari bilan bitta). Mavjud matn qayta oçilmaydi: konstruktor yangi sörov yasaydi. Faqat tariflar.

const QC_AGG = ["", "SUM", "COUNT", "MIN", "MAX", "AVG"];
const QC_OPS = ["=", "<>", ">", ">=", "<", "<=", "LIKE", "IS NULL", "IS NOT NULL"];
const QC_PERIODS = ["", "day", "week", "month", "quarter", "year"];
const QC_PREFIX = { catalog: "Catalog.", document: "Document.", chart: "Chart." };

function qcNumeric(c) { return c.type === "int" || c.type.startsWith("decimal"); }

// qcColumns - jadvalning natija ustunlari (virtual jadval va davr bilan).
function qcColumns(tb) {
  const rel = qlRelation(tb.path).rel;
  if (!rel) return [];
  if (!tb.virtual) return rel.columns;
  const cols = qlVirtualColumns(rel, tb.virtual);
  return tb.period ? [{ name: "period", type: "timestamp" }, ...cols] : cols;
}
function qcRefColumns(c) {
  const rel = c.ref_kind && QC_PREFIX[c.ref_kind] ? qlRelation(QC_PREFIX[c.ref_kind] + c.ref_name).rel : null;
  return rel ? rel.columns : [];
}
function qcPeriodic(tb) { return tb.path.startsWith("Register.") && (tb.virtual === "Turnover" || tb.virtual === "BalanceAndTurnover"); }

// qcAlias - jadval nomining boş harflari: Register.Stock -> s, Document.Sale.rows -> sr; band bölsa raqam bilan.
function qcAlias(path, used) {
  const base = path.split(".").slice(1).map((p) => p[0].toLowerCase()).join("") || "t";
  let a = base;
  for (let i = 2; used.has(a) || /^(as|by|in|is|on|or)$/.test(a); i++) a = base + i;
  return a;
}

// qcJoinOn - ulaş şarti taklifi: havola -> id, tabel qismi -> hujjati, aks holda umumiy havola ustunlari.
function qcJoinOn(tb, before) {
  const cols = qcColumns(tb), pointsTo = (c, o) => c.ref_kind && !o.virtual && o.path === (QC_PREFIX[c.ref_kind] || "") + c.ref_name;
  for (const o of before) {
    const theirs = qcColumns(o);
    let c = theirs.find((x) => pointsTo(x, tb));
    if (c) return `${o.alias}.${c.name} = ${tb.alias}.id`;
    c = cols.find((x) => pointsTo(x, o));
    if (c) return `${tb.alias}.${c.name} = ${o.alias}.id`;
    const common = cols.filter((x) => x.ref_kind && theirs.some((y) => y.name === x.name && y.ref_kind === x.ref_kind && y.ref_name === x.ref_name));
    if (common.length) return common.map((x) => `${o.alias}.${x.name} = ${tb.alias}.${x.name}`).join(" AND ");
    // Nomi boşqa, nişoni bitta: Settlements.counterparty - Contracts.owner. Bir neçta bölsa taxmin qilinmaydi.
    const pairs = cols.flatMap((x) => (x.ref_kind ? theirs.filter((y) => y.ref_kind === x.ref_kind && y.ref_name === x.ref_name).map((y) => `${o.alias}.${y.name} = ${tb.alias}.${x.name}`) : []));
    if (pairs.length === 1) return pairs[0];
  }
  return "";
}

// qcMissing - töldirilmagan joy bor (matnda "?" turadi): bunday sörovni sinaş ham, qöyiş ham mumkin emas.
function qcMissing(q) { return q.tables.some((tb, i) => i && !tb.on) || q.where.some((w) => !w.op.startsWith("IS") && !w.value); }

// qcText - konstruktor holati -> sörov matni.
function qcText(q) {
  if (!q.tables.length || !q.fields.length) return "";
  const args = (tb) => (tb.virtual === "Balance" || tb.virtual === "SliceLast" ? "(&AsOf)" : "(&From, &To" + (tb.period ? ", " + tb.period : "") + ")");
  const src = (tb) => `${tb.path}${tb.virtual ? "." + tb.virtual + args(tb) : ""} AS ${tb.alias}`;
  const expr = (f) => (f.agg ? `${f.agg}(${f.expr})` : f.expr);
  const out = ["SELECT" + (q.distinct ? " DISTINCT" : "")];
  out.push(q.fields.map((f) => `  ${expr(f)} AS ${f.alias}`).join(",\n"));
  q.tables.forEach((tb, i) => out.push(i ? `${tb.join} JOIN ${src(tb)} ON ${tb.on || "?"}` : `FROM ${src(tb)}`));
  const where = q.where.filter((w) => w.expr).map((w) => (w.op.startsWith("IS") ? `${w.expr} ${w.op}` : `${w.expr} ${w.op} ${w.value || "?"}`));
  if (where.length) out.push("WHERE " + where.join("\n  AND "));
  const plain = q.fields.filter((f) => !f.agg);
  if (plain.length && plain.length < q.fields.length) out.push("GROUP BY " + plain.map((f) => f.expr).join(", "));
  if (q.order.length) out.push("ORDER BY " + q.order.map((o) => o.alias + (o.desc ? " DESC" : "")).join(", "));
  if (q.limit > 0) out.push("LIMIT " + q.limit);
  return out.join("\n");
}

// openQueryConstructor - onInsert(matn): "Qöyiş" bosilganda.
async function openQueryConstructor(onInsert) {
  await loadQuerySchema();
  const q = { tables: [], fields: [], where: [], order: [], distinct: false, limit: 0 };
  const params = {}; // sinov uçun parametr qiymatlari
  const open = new Set(); // yoyilgan havola ustunlari
  const list = el("div", { class: "qc-list" }), mid = el("div", { class: "qc-mid" }), right = el("div", { class: "qc-right" });
  const sql = el("pre", { class: "qc-sql", "data-qc-sql": "1" }), parBox = el("div", { class: "rd-row" }), result = el("div", { class: "qc-result" });
  const search = el("input", { type: "search", placeholder: t("cfg.qc_find"), "data-qc-find": "1", oninput: () => drawList() });
  const insert = el("button", { type: "button", class: "play", "data-qc-insert": "1", onclick: () => { const text = qcText(q); dlg.close(); onInsert(text); } }, t("cfg.qc_insert"));
  const run = el("button", { type: "button", class: "play", "data-qc-run": "1", onclick: () => test() }, "▶ " + t("cfg.qc_run"));
  const body = el("div", { class: "qc" }, el("div", { class: "qc-cols" }, el("div", { class: "qc-left" }, search, list), mid, right),
    el("div", { class: "qc-foot" }, el("div", { class: "qc-text" }, sql, parBox, el("div", { class: "qc-btns" }, run, insert)), result));
  const dlg = modalBox(t("cfg.qc_title"), body, "qc-box", () => !q.fields.length || confirm(t("cfg.confirm_unsaved")));

  const change = () => { drawMid(); drawRight(); drawText(); };
  const aliasOf = (expr) => { // s.item.title -> item_title; band bölsa raqam bilan
    const base = expr.split(".").slice(1).join("_");
    let a = base;
    for (let i = 2; q.fields.some((f) => f.alias === a); i++) a = base + i;
    return a;
  };
  const select = (opts, value, onchange, attrs) => el("select", { ...attrs, onchange: (e) => onchange(e.target.value) }, opts.map((o) => el("option", { value: o, selected: o === value }, o || "-")));

  const drawList = () => {
    const w = search.value.trim().toLowerCase().split(/\s+/).filter(Boolean);
    const syn = (r) => {
      const [k, name] = r.name.split(".");
      return synText(metaObj({ Catalog: "catalog", Document: "document", Register: "register", InfoRegister: "information_register", Ledger: "accounting_register", Chart: "chart_of_accounts" }[k], name));
    };
    list.replaceChildren(...querySchema.relations.map((r) => [r, syn(r)]).filter(([r, s]) => w.every((x) => (r.name + " " + s).toLowerCase().includes(x)))
      .flatMap(([r, s]) => ["", ...(r.virtual || [])].map((v) => el("div", { class: "qc-table" + (v ? " qc-virtual" : ""), "data-qc-table": r.name + (v ? "." + v : ""), title: t("cfg.qc_add"),
        onclick: () => addTable(r.name, v) }, v ? "." + v : r.name, v ? null : el("span", { class: "muted" }, " " + s)))));
  };
  const addTable = (path, virtual) => {
    const tb = { path, virtual, period: "", alias: qcAlias(path, new Set(q.tables.map((x) => x.alias))), join: "LEFT", on: "" };
    tb.on = qcJoinOn(tb, q.tables);
    q.tables.push(tb);
    change();
    mid.lastElementChild.scrollIntoView({ block: "start" });
  };
  const removeTable = (tb) => {
    const mine = (expr) => expr.startsWith(tb.alias + ".");
    q.tables = q.tables.filter((x) => x !== tb);
    q.fields = q.fields.filter((f) => !mine(f.expr));
    q.where = q.where.filter((w) => !mine(w.expr));
    q.order = q.order.filter((o) => q.fields.some((f) => f.alias === o.alias));
    for (const o of q.tables) if (new RegExp(`\\b${tb.alias}\\.`).test(o.on)) o.on = qcJoinOn(o, q.tables.slice(0, q.tables.indexOf(o)));
    change();
  };
  const toggle = (expr, c) => {
    const i = q.fields.findIndex((f) => f.expr === expr);
    if (i >= 0) { const [f] = q.fields.splice(i, 1); q.order = q.order.filter((o) => o.alias !== f.alias); } else q.fields.push({ expr, alias: aliasOf(expr), agg: "", type: c.type });
    change();
  };
  // columnRows - ustunlar; havola ustuni yoyilsa nişon obyektning maydonlari (uning içida yana havola - çeksiz emas, 3 pog'ona).
  const columnRows = (cols, prefix, depth) => cols.flatMap((c) => {
    const expr = prefix + "." + c.name, sub = depth < 3 ? qcRefColumns(c) : [];
    const row = el("div", { class: "qc-col", style: `padding-left:${depth * 16}px` },
      el("span", { class: "tw", onclick: () => { if (!sub.length) return; if (open.has(expr)) open.delete(expr); else open.add(expr); drawMid(); } }, sub.length ? (open.has(expr) ? "−" : "+") : ""),
      el("label", null, el("input", { type: "checkbox", "data-qc-col": expr, checked: q.fields.some((f) => f.expr === expr), onchange: () => toggle(expr, c) }), " " + c.name),
      el("span", { class: "muted" }, c.ref_name || c.type),
      el("button", { type: "button", class: "fd-mini", title: t("cfg.qc_add_where"), "data-qc-where": expr, onclick: () => { q.where.push({ expr, type: c.type, op: "=", value: c.type === "bool" ? "TRUE" : "&" + aliasParam(c.name) }); change(); } }, "⧩"));
    return open.has(expr) ? [row, ...columnRows(sub, expr, depth + 1)] : [row];
  });
  const aliasParam = (n) => n.split("_").map((p) => p.charAt(0).toUpperCase() + p.slice(1)).join("");

  const drawMid = () => {
    if (!q.tables.length) { mid.replaceChildren(el("p", { class: "muted" }, t("cfg.qc_pick"))); return; }
    const top = mid.scrollTop;
    mid.replaceChildren(...q.tables.map((tb, i) => el("div", { class: "qc-tb" },
      el("div", { class: "qc-tbhead" }, el("b", null, tb.path + (tb.virtual ? "." + tb.virtual : "")), el("span", { class: "muted" }, " AS " + tb.alias),
        qcPeriodic(tb) ? el("label", null, t("cfg.rd.period") + " ", select(QC_PERIODS, tb.period, (v) => { tb.period = v; if (!v) q.fields = q.fields.filter((f) => f.expr !== tb.alias + ".period"); change(); })) : null,
        el("button", { type: "button", class: "fd-mini", title: t("cfg.remove"), onclick: () => removeTable(tb) }, "✕")),
      i ? el("div", { class: "rd-row" }, select(["LEFT", "INNER", "RIGHT", "FULL"], tb.join, (v) => { tb.join = v; drawText(); }), "ON",
        el("input", { type: "text", class: "qc-on", "data-qc-need": "1", placeholder: t("cfg.qc_on_hint"), value: tb.on, spellcheck: "false", oninput: (e) => { tb.on = e.target.value.trim(); drawText(); } })) : null,
      columnRows(qcColumns(tb), tb.alias, 0))));
    mid.scrollTop = top;
  };

  const block = (title, rows, empty) => el("div", { class: "rd-block" }, el("h3", null, title), rows.length ? rows : el("p", { class: "muted" }, empty));
  const move = (arr, i, d) => { const j = i + d; if (j < 0 || j >= arr.length) return; [arr[i], arr[j]] = [arr[j], arr[i]]; change(); };
  const drawRight = () => right.replaceChildren(
    block(t("cfg.qc_fields"), q.fields.map((f, i) => el("div", { class: "rd-row qc-field" },
      select(qcNumeric(f) ? QC_AGG : ["", "COUNT", "MIN", "MAX"], f.agg, (v) => { f.agg = v; change(); }, { "data-qc-agg": f.expr, title: t("cfg.qc_agg") }),
      el("span", { class: "qc-expr", title: f.expr }, f.expr), "AS",
      el("input", { type: "text", value: f.alias, spellcheck: "false", onchange: (e) => {
        const v = e.target.value.trim();
        if (!/^[\p{L}_][\p{L}\p{N}_]*$/u.test(v) || q.fields.some((x) => x !== f && x.alias === v)) { e.target.value = f.alias; return; }
        for (const o of q.order) if (o.alias === f.alias) o.alias = v;
        f.alias = v; change();
      } }),
      el("button", { type: "button", class: "fd-mini", onclick: () => move(q.fields, i, -1) }, "↑"), el("button", { type: "button", class: "fd-mini", onclick: () => move(q.fields, i, 1) }, "↓"),
      el("button", { type: "button", class: "fd-mini", title: t("cfg.qc_sort"), "data-qc-sort": f.alias, onclick: () => { if (!q.order.some((o) => o.alias === f.alias)) q.order.push({ alias: f.alias, desc: false }); change(); } }, "⇅"),
      el("button", { type: "button", class: "fd-mini", onclick: () => toggle(f.expr, f) }, "✕"))), t("cfg.qc_no_fields")),
    block(t("cfg.qc_where"), q.where.map((w, i) => el("div", { class: "rd-row" }, el("span", { class: "qc-expr", title: w.expr }, w.expr), select(QC_OPS, w.op, (v) => { w.op = v; change(); }),
      w.op.startsWith("IS") ? null : el("input", { type: "text", "data-qc-need": "1", value: w.value, spellcheck: "false", title: t("cfg.qc_value_hint"), oninput: (e) => { w.value = e.target.value.trim(); drawText(); } }),
      el("button", { type: "button", class: "fd-mini", onclick: () => { q.where.splice(i, 1); change(); } }, "✕"))), t("cfg.qc_no_where")),
    block(t("cfg.rd.sort"), q.order.map((o, i) => el("div", { class: "rd-row" }, el("span", { class: "qc-expr" }, o.alias),
      el("label", { class: "rd-check" }, el("input", { type: "checkbox", checked: o.desc, onchange: (e) => { o.desc = e.target.checked; drawText(); } }), "DESC"),
      el("button", { type: "button", class: "fd-mini", onclick: () => { q.order.splice(i, 1); change(); } }, "✕"))), t("cfg.qc_no_sort")),
    el("div", { class: "rd-row" }, el("label", { class: "rd-check" }, el("input", { type: "checkbox", checked: q.distinct, onchange: (e) => { q.distinct = e.target.checked; drawText(); } }), t("cfg.qc_distinct")),
      el("label", { class: "rd-check" }, t("cfg.qc_limit"), el("input", { type: "number", min: "0", value: q.limit || "", oninput: (e) => { q.limit = Math.max(0, Math.floor(Number(e.target.value) || 0)); drawText(); } }))));

  // Parametr turi uni işlatgan şartdan: sinovda butun son va mantiqiy qiymat matn bölib ketmasin.
  const paramType = (name) => { const w = q.where.find((x) => x.value === "&" + name); return w ? w.type : "timestamp"; };
  const drawText = () => {
    const text = qcText(q);
    sql.textContent = text || t("cfg.qc_no_fields");
    run.disabled = insert.disabled = !text || qcMissing(q);
    for (const i of body.querySelectorAll("[data-qc-need]")) i.classList.toggle("qc-need", !i.value.trim());
    const names = [...new Set([...text.matchAll(/&([A-Za-z_]\w*)/g)].map((m) => m[1]))];
    const day = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
    const now = new Date();
    parBox.replaceChildren(...names.map((n) => {
      const date = paramType(n).startsWith("timestamp");
      if (params[n] === undefined) params[n] = !date ? "" : n === "From" ? day(new Date(now.getFullYear(), now.getMonth(), 1)) : day(now);
      return el("label", { class: "rd-check" }, "&" + n, el("input", { type: date ? "date" : "text", value: params[n], "data-qc-param": n, onchange: (e) => { params[n] = e.target.value; } }));
    }));
  };
  const test = async () => {
    const values = {};
    for (const i of parBox.querySelectorAll("[data-qc-param]")) {
      const n = i.dataset.qcParam, type = paramType(n);
      if (type.startsWith("timestamp") && !i.value) { // böş yoki çala sana: toISOString() jim yiqilardi
        result.replaceChildren(el("p", { class: "err" }, t(i.validity.badInput ? "errmsg.date_partial" : "errmsg.required", { label: "&" + n })));
        i.focus();
        return;
      }
      // Kun oxiri: "To" va "AsOf" şu kunni ham qamraydi.
      values[n] = type.startsWith("timestamp") ? new Date(i.value + (n === "From" ? "T00:00:00" : "T23:59:59")).toISOString() : type === "int" ? Number(i.value) : type === "bool" ? /^(true|1)$/i.test(i.value) : i.value;
    }
    result.replaceChildren(el("p", { class: "muted" }, t("cfg.loading")));
    try {
      const r = await api("POST", "/api/v1/query", { query: qcText(q), params: values, max_rows: 1000 });
      result.replaceChildren(el("p", { class: "ok", "data-qc-ok": r.rows.length }, t("cfg.qc_rows", { n: r.rows.length })),
        el("table", { class: "ow-grid" }, el("thead", null, el("tr", null, r.columns.map((c) => el("th", null, c.name)))),
          el("tbody", null, r.rows.slice(0, 20).map((row) => el("tr", null, row.map((v) => el("td", null, v === null ? "" : String(v))))))));
    } catch (err) { result.replaceChildren(el("p", { class: "err" }, err.message)); }
  };
  drawList();
  change();
  search.focus();
}

// queryIntoReport - hisobot konstruktoridagi sörov matni örniga (Ctrl+Z qaytaradi).
function queryIntoReport(text) {
  if (!rd) return;
  if (!rdQueryEditor) { rd.p.query = text; rdDirty(); return; }
  if (rd.p.query && rd.p.query.trim() && !confirm(t("cfg.qc_replace"))) return;
  rdQueryEditor.executeEdits("qc", [{ range: rdQueryEditor.getModel().getFullModelRange(), text }]);
  rdQueryEditor.focus();
}

// queryIntoCode - kod muharririga, kursor joyiga. Skriptda query.run(...) bilan, YAML'dagi `query: |` da - matnning özi.
function queryIntoCode(ed, text) {
  const model = ed.getModel(), pos = ed.getPosition(), line = model.getLineContent(pos.lineNumber);
  const pad = /^\s*/.exec(line.slice(0, pos.column - 1))[0];
  let code = text;
  if (inScript(model, pos.lineNumber)) {
    const names = [...new Set([...text.matchAll(/&([A-Za-z_]\w*)/g)].map((m) => m[1]))];
    code = "query.run(`" + text + "`" + (names.length ? ", {" + names.map((n) => n + ": undefined").join(", ") + "}" : "") + ")";
  }
  ed.executeEdits("qc", [{ range: ed.getSelection(), text: code.replaceAll("\n", "\n" + pad) }]);
  ed.focus();
}

// inScript - qator Tengo kodidami: .tengo fayl yoki YAML'dagi skript bloki.
function inScript(model, lineNumber) {
  if (model.getLanguageId() === "tengo") return true;
  const indentOf = (s) => /^\s*/.exec(s)[0].length;
  let ind = indentOf(model.getLineContent(lineNumber)) || 1;
  for (let n = lineNumber - 1, found = false; n > 0; n--) {
    const s = model.getLineContent(n);
    if (!s.trim() || indentOf(s) >= ind) continue;
    ind = indentOf(s);
    const key = /^\s*(?:-\s+)?"?([\w.]+)"?:/.exec(s);
    if (!key) continue;
    if (SCRIPT_KEY.test(key[1]) || (found && key[1] === "on_change")) return true;
    if (found) return false;
    found = true;
  }
  return false;
}
