"use strict";
// Konfigurator: sörov konstruktori (2026-12-26, 1C "Конструктор запроса"). Jadval, maydon, şart va tartib tanlanadi, matn
// (docs/query_language.md) özi yoziladi, şu yerning özida sinab köriladi. Manba röyxati - GET /query/schema (sörov
// muharriri takliflari bilan bitta). Mavjud matnni server öqiydi (query/builder.go): konstruktor ifodalay olmagan qism öz
// matni bilan turadi, yasalgan matn asli bilan solişturiladi - farq bölsa oçilmaydi (O91). Faqat tariflar.

const QC_AGG = ["", "SUM", "COUNT", "MIN", "MAX", "AVG"];
const QC_OPS = ["=", "<>", ">", ">=", "<", "<=", "LIKE", "NOT LIKE", "IN", "NOT IN", "IS NULL", "IS NOT NULL"];
const QC_PERIODS = ["", "day", "week", "month", "quarter", "year"];
const QC_PREFIX = { catalog: "Catalog.", document: "Document.", chart: "Chart." };

function qcNumeric(c) { return c.type === "int" || c.type.startsWith("decimal"); }

// Nomlar matnda qöştirnoqda bölişi mumkin ("Order"): qcIdent - matnga, qcName - matndan.
function qcIdent(n) { return /^[\p{L}_][\p{L}\p{N}_]*$/u.test(n) && !(querySchema.reserved || []).includes(n.toUpperCase()) ? n : '"' + n.replaceAll('"', '""') + '"'; }
function qcName(s) { return s.replace(/"((?:[^"]|"")*)"/g, (m, n) => n.replaceAll('""', '"')); }
// qcCode - satr, izoh va qöştirnoqli nomlar olib taşlangan matn.
function qcCode(s) { return s.replace(/'(?:[^']|'')*'|"(?:[^"]|"")*"|--[^\n]*|\/\*[\s\S]*?\*\//g, " "); }
function qcParams(text) { return [...new Set([...qcCode(text).matchAll(/&([\p{L}_][\p{L}\p{N}_]*)/gu)].map((m) => m[1]))]; }
// qcRef - jadvalga ifodada qanday murojaat qilinadi: taxallus, u bölmasa nomining oxirgi qismi.
function qcRef(tb) { return tb.alias || qcIdent(tb.virtual ? qcName(tb.virtual) : qcName(tb.path).split(".").pop()); }

// qcFind - oddiy yöl (s.item.title yoki title) qaysi jadvalning qaysi ustuni; topilmasa col - null.
function qcFind(q, expr) {
  const parts = qcName(expr).split("."), eq = (a, b) => a.toLowerCase() === b.toLowerCase();
  let tb = parts.length > 1 ? q.tables.find((x) => eq(qcName(qcRef(x)), parts[0])) : null;
  if (tb) parts.shift(); else tb = q.tables.find((x) => qcColumns(x).some((c) => eq(c.name, parts[0])));
  if (!tb) return { tb: null, col: null, key: qcName(expr).toLowerCase() };
  let cols = qcColumns(tb), col = null;
  for (const p of parts) { col = cols.find((c) => eq(c.name, p)) || null; cols = col ? qcRefColumns(col) : []; }
  return { tb, col, key: (qcName(qcRef(tb)) + "." + parts.join(".")).toLowerCase() };
}
// qcUses - ifoda şu jadvalga murojaat qiladimi.
function qcUses(q, expr, tb) {
  const ref = qcName(qcRef(tb)).replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  if (new RegExp(`(^|[^\\p{L}\\p{N}_.])${ref}\\s*\\.`, "iu").test(qcName(expr.replace(/'(?:[^']|'')*'/g, " ")))) return true;
  return /^[\p{L}\p{N}_."]+$/u.test(expr) && qcFind(q, expr).tb === tb;
}

// qcColumns - jadvalning natija ustunlari (virtual jadval va davr bilan).
function qcColumns(tb) {
  if (tb.sub) return (tb.columns || []).map((name) => ({ name, type: "" }));
  const rel = qlRelation(qcName(tb.path)).rel;
  if (!rel) return [];
  if (!tb.virtual) return rel.columns;
  const cols = qlVirtualColumns(rel, qcName(tb.virtual));
  return tb.period ? [{ name: "period", type: "timestamp" }, ...cols] : cols;
}
function qcRefColumns(c) {
  const rel = c.ref_kind && QC_PREFIX[c.ref_kind] ? qlRelation(QC_PREFIX[c.ref_kind] + c.ref_name).rel : null;
  return rel ? rel.columns : [];
}
function qcPeriodic(tb) { return /^Register\./i.test(tb.path || "") && /^(Turnover|BalanceAndTurnover)$/i.test(tb.virtual || ""); }

// qcAlias - jadval nomining boş harflari: Register.Stock -> s, Document.Sale.rows -> sr; band bölsa raqam bilan.
function qcAlias(path, used) {
  const base = qcName(path).split(".").slice(1).map((p) => p[0].toLowerCase()).join("") || "t";
  let a = base;
  for (let i = 2; used.has(a) || /^(as|by|in|is|on|or)$/.test(a); i++) a = base + i;
  return a;
}

// qcJoinOn - ulaş şarti taklifi: havola -> id, tabel qismi -> hujjati, aks holda umumiy havola ustunlari.
function qcJoinOn(tb, before) {
  const cols = qcColumns(tb), pointsTo = (c, o) => c.ref_kind && !o.virtual && !o.sub && qcName(o.path) === (QC_PREFIX[c.ref_kind] || "") + c.ref_name;
  const at = (t1, c) => qcRef(t1) + "." + qcIdent(c.name);
  for (const o of before) {
    const theirs = qcColumns(o);
    let c = theirs.find((x) => pointsTo(x, tb));
    if (c) return `${at(o, c)} = ${qcRef(tb)}.id`;
    c = cols.find((x) => pointsTo(x, o));
    if (c) return `${at(tb, c)} = ${qcRef(o)}.id`;
    const common = cols.filter((x) => x.ref_kind && theirs.some((y) => y.name === x.name && y.ref_kind === x.ref_kind && y.ref_name === x.ref_name));
    if (common.length) return common.map((x) => `${at(o, x)} = ${at(tb, x)}`).join(" AND ");
    // Nomi boşqa, nişoni bitta: Settlements.counterparty - Contracts.owner. Bir neçta bölsa taxmin qilinmaydi.
    const pairs = cols.flatMap((x) => (x.ref_kind ? theirs.filter((y) => y.ref_kind === x.ref_kind && y.ref_name === x.ref_name).map((y) => `${at(o, y)} = ${at(tb, x)}`) : []));
    if (pairs.length === 1) return pairs[0];
  }
  return "";
}

// qcMissing - töldirilmagan joy bor (matnda "?" turadi): bunday sörovni sinaş ham, qöyiş ham mumkin emas.
function qcMissing(q) {
  return q.tables.some((tb, i) => (i && !tb.on) || tb.sub === "") || q.fields.some((f) => !f.expr) || q.where.some((w) => (w.raw === undefined ? !w.op.startsWith("IS") && !w.value : !w.raw));
}

function qcEmpty() { return { tables: [], fields: [], where: [], group: [], order: [], distinct: false, limit: "", offset: "", having: "", totals: "", explicit: false, comments: [], types: {} }; }

// qcArgs - virtual jadval argumentlari: sanalar, davr, qolgani (subconto turlari, şart).
function qcArgs(tb) {
  if (!tb.args) tb.args = /^(Balance|SliceLast)$/i.test(tb.virtual) ? ["&AsOf"] : ["&From", "&To"];
  return "(" + [...tb.args, tb.period, tb.rest].filter(Boolean).join(", ") + ")";
}

// qcGroup - GROUP BY: matndan kelgan tartib, keyin agregatsiz maydonlardan yetişmagani.
function qcGroup(q) {
  if (!q.explicit && !q.having && !q.fields.some((f) => f.agg || f.has_agg)) return [];
  const group = q.group || [];
  return [...group, ...q.fields.filter((f) => !f.agg && !f.nogroup && !group.includes(f.expr)).map((f) => f.expr)];
}

// qcText - konstruktor holati -> sörov matni.
function qcText(q) {
  if (!q.tables.length || !q.fields.length) return "";
  const src = (tb) => (tb.sub === undefined ? tb.path + (tb.virtual ? "." + tb.virtual + qcArgs(tb) : "") : `(${tb.sub})`) + (tb.alias ? " AS " + tb.alias : "");
  const expr = (f) => (f.agg ? `${f.agg}(${f.expr || "?"})` : f.expr || "?");
  // Qölda yozilgan OR qavssiz qolsa, qoşni şart bilan boşqaça bog'lanadi.
  const cond = (w) => {
    if (w.raw !== undefined) return /\b(OR|AND)\b/i.test(qcCode(w.raw)) ? `(${w.raw})` : w.raw || "?";
    if (w.op.startsWith("IS")) return `${w.expr} ${w.op}`;
    return `${w.expr} ${w.op} ${w.value && w.op.endsWith("IN") && !w.value.startsWith("(") ? `(${w.value})` : w.value || "?"}`;
  };
  const out = [...(q.comments || []), "SELECT" + (q.distinct ? " DISTINCT" : "")];
  out.push(q.fields.map((f) => `  ${expr(f)}${f.alias ? " AS " + f.alias : ""}`).join(",\n"));
  q.tables.forEach((tb, i) => out.push(i ? `${tb.join} JOIN ${src(tb)} ON ${tb.on || "?"}` : `FROM ${src(tb)}`));
  if (q.where.length) out.push("WHERE " + q.where.map(cond).join("\n  AND "));
  const group = qcGroup(q), limited = q.limit !== "" && q.limit !== undefined && q.limit !== null;
  if (group.length) out.push("GROUP BY " + group.join(", "));
  if (q.having) out.push("HAVING " + q.having);
  if (q.order.length) out.push("ORDER BY " + q.order.map((o) => o.alias + (o.desc ? " DESC" : "")).join(", "));
  if (limited) out.push("LIMIT " + q.limit + (q.offset ? " OFFSET " + q.offset : ""));
  if (q.totals) out.push("TOTALS " + q.totals);
  return out.join("\n");
}

// qcLoad - matn -> konstruktor holati. Holatdan yasalgan matn asl sörov bilan bir xilligini server tasdiqlaydi:
// nimadir yöqolsa, sörov umuman oçilmaydi (error - sababi).
async function qcLoad(text) {
  let r;
  try {
    r = await api("POST", "/api/v1/configurator/query", { text });
    if (r.reason) return { error: t("cfg.qc_no_" + r.reason) };
    const q = { ...qcEmpty(), ...r.query, types: r.params };
    for (const w of q.where) if (!w.raw) delete w.raw;
    for (const tb of q.tables) if (tb.args === undefined && tb.virtual) tb.args = [];
    q.explicit = q.group.length > 0 && !q.having && !q.fields.some((f) => f.agg || f.has_agg);
    const back = await api("POST", "/api/v1/configurator/query", { text: qcText(q), same: text });
    return back.same ? { q } : { error: t("cfg.qc_lossy") };
  } catch (err) { return { error: err.message }; }
}

// openQueryConstructor - onInsert(matn, loaded): "Qöyiş" bosilganda. text - oçiladigan sörov, q - uning öqilgan holati
// (qcLoad); loaded - konstruktordagi sörov şu matndan (tozalanmagan). Hali özgartirilmagan sörov asl matni bilan qaytadi.
async function openQueryConstructor(onInsert, text, loadedQuery) {
  await loadQuerySchema();
  const q = loadedQuery || qcEmpty();
  let loaded = !!loadedQuery, initial = qcText(q);
  const params = {}; // sinov uçun parametr qiymatlari
  const open = new Set(); // yoyilgan havola ustunlari
  const kept = new Set(["having", "totals", "offset"].filter((k) => q[k])); // konstruktorda tugmasi yöq qismlar - matndan kelgani körinadi
  const list = el("div", { class: "qc-list" }), mid = el("div", { class: "qc-mid" }), right = el("div", { class: "qc-right" });
  const sql = el("pre", { class: "qc-sql", "data-qc-sql": "1" }), parBox = el("div", { class: "rd-row" }), result = el("div", { class: "qc-result" });
  const search = el("input", { type: "search", placeholder: t("cfg.qc_find"), "data-qc-find": "1", oninput: () => drawList() });
  const insert = el("button", { type: "button", class: "play", "data-qc-insert": "1", onclick: () => { const now = qcText(q); dlg.close(); onInsert(loaded && now === initial ? text : now, loaded); } }, t("cfg.qc_insert"));
  const run = el("button", { type: "button", class: "play", "data-qc-run": "1", onclick: () => test() }, "▶ " + t("cfg.qc_run"));
  const clear = el("button", { type: "button", "data-qc-clear": "1", onclick: () => { if (qcText(q) !== initial && !confirm(t("cfg.confirm_unsaved"))) return; Object.assign(q, qcEmpty()); loaded = false; initial = ""; change(); } }, t("cfg.qc_clear"));
  const body = el("div", { class: "qc" }, el("div", { class: "qc-cols" }, el("div", { class: "qc-left" }, search, list), mid, right),
    el("div", { class: "qc-foot" }, el("div", { class: "qc-text" }, sql, parBox, el("div", { class: "qc-btns" }, clear, run, insert)), result));
  const dlg = modalBox(t("cfg.qc_title"), body, "qc-box", () => !q.fields.length || qcText(q) === initial || confirm(t("cfg.confirm_unsaved")));

  const change = () => { drawMid(); drawRight(); drawText(); };
  const aliasOf = (expr) => { // s.item.title -> item_title; band bölsa raqam bilan
    const base = qcName(expr).split(".").slice(1).join("_");
    let a = qcIdent(base);
    for (let i = 2; q.fields.some((f) => f.alias === a); i++) a = qcIdent(base + i);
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
    const tb = { path: path.split(".").map(qcIdent).join("."), virtual, period: "", rest: "", alias: qcAlias(path, new Set(q.tables.map((x) => qcName(qcRef(x)).toLowerCase()))), join: "LEFT", on: "" };
    tb.on = qcJoinOn(tb, q.tables);
    q.tables.push(tb);
    change();
    mid.lastElementChild.scrollIntoView({ block: "start" });
  };
  const removeTable = (tb) => {
    const mine = (expr) => qcUses(q, expr, tb);
    dropFields(q.fields.filter((f) => mine(f.expr)));
    q.where = q.where.filter((w) => !mine(w.raw === undefined ? w.expr : w.raw));
    q.group = q.group.filter((g) => !mine(g));
    q.order = q.order.filter((o) => !mine(o.alias));
    const broken = q.tables.filter((o) => o !== tb && o.on && mine(o.on));
    q.tables = q.tables.filter((x) => x !== tb);
    for (const o of broken) o.on = qcJoinOn(o, q.tables.slice(0, q.tables.indexOf(o)));
    change();
  };
  // pinOrder - `ORDER BY 2` ustun örniga bog'langan: örinlar özgarişidan oldin uning nomiga almaştiriladi.
  const pinOrder = () => { for (const o of q.order) { const f = /^\d+$/.test(o.alias) && q.fields[Number(o.alias) - 1]; if (f) o.alias = f.alias || (f.agg ? `${f.agg}(${f.expr})` : f.expr); } };
  const dropFields = (gone) => {
    pinOrder();
    q.fields = q.fields.filter((f) => !gone.includes(f));
    q.order = q.order.filter((o) => !gone.some((f) => f.alias && f.alias === o.alias));
    q.group = q.group.filter((g) => !gone.some((f) => !f.agg && f.expr === g));
  };
  const picked = (expr) => { const { key } = qcFind(q, expr); return q.fields.filter((f) => !f.raw && qcFind(q, f.expr).key === key); };
  const toggle = (expr, c) => {
    const was = picked(expr);
    if (was.length) dropFields(was); else q.fields.push({ expr, alias: aliasOf(expr), agg: "", type: c.type });
    change();
  };
  // columnRows - ustunlar; havola ustuni yoyilsa nişon obyektning maydonlari (uning içida yana havola - çeksiz emas, 3 pog'ona).
  const columnRows = (cols, prefix, depth) => cols.flatMap((c) => {
    const expr = prefix + "." + qcIdent(c.name), sub = depth < 3 ? qcRefColumns(c) : [];
    const row = el("div", { class: "qc-col", style: `padding-left:${depth * 16}px` },
      el("span", { class: "tw", onclick: () => { if (!sub.length) return; if (open.has(expr)) open.delete(expr); else open.add(expr); drawMid(); } }, sub.length ? (open.has(expr) ? "−" : "+") : ""),
      el("label", null, el("input", { type: "checkbox", "data-qc-col": expr, checked: picked(expr).length > 0, onchange: () => toggle(expr, c) }), " " + c.name),
      el("span", { class: "muted" }, c.ref_name || c.type),
      el("button", { type: "button", class: "fd-mini", title: t("cfg.qc_add_where"), "data-qc-where": expr, onclick: () => { q.where.push({ expr, type: c.type, op: "=", value: c.type === "bool" ? "TRUE" : "&" + aliasParam(c.name) }); change(); } }, "⧩"));
    return open.has(expr) ? [row, ...columnRows(sub, expr, depth + 1)] : [row];
  });
  const aliasParam = (n) => n.split("_").map((p) => p.charAt(0).toUpperCase() + p.slice(1)).join("");

  const textIn = (value, set, attrs) => el("input", { type: "text", value, spellcheck: "false", ...attrs, oninput: (e) => { set(e.target.value.trim()); drawText(); } });

  const drawMid = () => {
    if (!q.tables.length) { mid.replaceChildren(el("p", { class: "muted" }, t("cfg.qc_pick"))); return; }
    const top = mid.scrollTop;
    mid.replaceChildren(...q.tables.map((tb, i) => el("div", { class: "qc-tb" },
      el("div", { class: "qc-tbhead" }, el("b", null, tb.sub === undefined ? tb.path + (tb.virtual ? "." + tb.virtual : "") : t("cfg.qc_subquery")), tb.alias ? el("span", { class: "muted" }, " AS " + tb.alias) : null,
        qcPeriodic(tb) ? el("label", null, t("cfg.rd.period") + " ", select(QC_PERIODS, tb.period.toLowerCase(), (v) => { tb.period = v; if (!v) dropFields(q.fields.filter((f) => { const x = qcFind(q, f.expr); return !f.raw && x.tb === tb && x.key.endsWith(".period"); })); change(); })) : null,
        el("button", { type: "button", class: "fd-mini", title: t("cfg.remove"), onclick: () => removeTable(tb) }, "✕")),
      i ? el("div", { class: "rd-row" }, select(["LEFT", "INNER", "RIGHT", "FULL"], tb.join, (v) => { tb.join = v; drawText(); }), "ON",
        el("input", { type: "text", class: "qc-on", "data-qc-need": "1", placeholder: t("cfg.qc_on_hint"), value: tb.on, spellcheck: "false", oninput: (e) => { tb.on = e.target.value.trim(); drawText(); } })) : null,
      tb.virtual ? el("div", { class: "rd-row", "data-qc-args": tb.alias }, tb.args && tb.args.map((a, n) => textIn(a, (v) => { tb.args[n] = v; }, { "data-qc-need": "1", title: t("cfg.qc_date_hint") })),
        textIn(tb.rest || "", (v) => { tb.rest = v; }, { class: "qc-on", placeholder: t("cfg.qc_rest_hint"), title: t("cfg.qc_rest_hint") })) : null,
      tb.sub === undefined ? null : el("textarea", { class: "qc-sub", "data-qc-need": "1", rows: "4", spellcheck: "false", oninput: (e) => { tb.sub = e.target.value.trim(); drawText(); } }, tb.sub),
      columnRows(qcColumns(tb), qcRef(tb), 0))));
    mid.scrollTop = top;
  };

  const block = (title, rows, empty) => el("div", { class: "rd-block" }, el("h3", null, title), rows.length ? rows : el("p", { class: "muted" }, empty));
  const move = (arr, i, d) => { const j = i + d; if (j < 0 || j >= arr.length) return; pinOrder(); [arr[i], arr[j]] = [arr[j], arr[i]]; change(); };
  const typeOf = (x) => (x.type === undefined ? (qcFind(q, x.expr).col || { type: "" }).type : x.type);
  const aggs = (f) => { const type = f.raw ? "" : typeOf(f); return !type || qcNumeric({ type }) ? QC_AGG : ["", "COUNT", "MIN", "MAX"]; };
  const setAgg = (f, v) => { if (v) q.group = q.group.filter((g) => g !== f.expr); f.agg = v; change(); };
  // rename - ORDER BY dagi nom maydon taxallusi bilan birga özgaradi.
  const rename = (f, e) => {
    const v = e.target.value.trim(), name = v && qcIdent(qcName(v));
    if ((v && !/^([\p{L}_][\p{L}\p{N}_]*|"([^"]|"")+")$/u.test(v)) || (!v && f.alias) || (name && q.fields.some((x) => x !== f && x.alias === name))) { e.target.value = f.alias; return; }
    pinOrder();
    for (const o of q.order) if (f.alias && o.alias === f.alias) o.alias = name || f.expr;
    f.alias = name; change();
  };
  const reexpr = (f) => (v) => {
    const at = q.group.indexOf(f.expr);
    if (!f.agg && at >= 0) q.group[at] = v;
    f.expr = v;
    if (!f.agg) f.has_agg = /\b(SUM|COUNT|MIN|MAX|AVG)\s*\([^()]*\)(?!\s*OVER\b)/i.test(qcCode(v));
    if (f.has_agg) { f.nogroup = true; q.group = q.group.filter((g) => g !== v); }
  };
  const extra = () => q.group.map((g, i) => [g, i]).filter(([g]) => !q.fields.some((f) => !f.agg && f.expr === g));
  const drawRight = () => right.replaceChildren(
    block(t("cfg.qc_fields"), q.fields.map((f, i) => el("div", { class: "rd-row qc-field" },
      f.has_agg || f.nogroup && f.raw ? null : select(aggs(f), f.agg, (v) => setAgg(f, v), { "data-qc-agg": f.expr, title: t("cfg.qc_agg") }),
      f.raw ? textIn(f.expr, reexpr(f), { class: "qc-on", "data-qc-need": "1", "data-qc-raw": "1", title: f.expr }) : el("span", { class: "qc-expr", title: f.expr }, f.expr), "AS",
      el("input", { type: "text", value: f.alias, spellcheck: "false", onchange: (e) => rename(f, e) }),
      el("button", { type: "button", class: "fd-mini", onclick: () => move(q.fields, i, -1) }, "↑"), el("button", { type: "button", class: "fd-mini", onclick: () => move(q.fields, i, 1) }, "↓"),
      el("button", { type: "button", class: "fd-mini", title: t("cfg.qc_sort"), "data-qc-sort": f.alias || f.expr, onclick: () => { const by = f.alias || (f.agg ? `${f.agg}(${f.expr})` : f.expr); if (!q.order.some((o) => o.alias === by)) q.order.push({ alias: by, desc: false }); change(); } }, "⇅"),
      el("button", { type: "button", class: "fd-mini", onclick: () => { dropFields([f]); change(); } }, "✕"))), t("cfg.qc_no_fields")),
    block(t("cfg.qc_where"), q.where.map((w, i) => el("div", { class: "rd-row" },
      w.raw === undefined ? [el("span", { class: "qc-expr", title: w.expr }, w.expr), select(QC_OPS, w.op, (v) => { w.op = v; change(); }, { "data-qc-op": w.expr }),
        w.op.startsWith("IS") ? null : textIn(w.value, (v) => { w.value = v; }, { "data-qc-need": "1", title: t("cfg.qc_value_hint") })]
        : textIn(w.raw, (v) => { w.raw = v; }, { class: "qc-on", "data-qc-need": "1", "data-qc-raw": "1", title: w.raw }),
      el("button", { type: "button", class: "fd-mini", onclick: () => { q.where.splice(i, 1); change(); } }, "✕"))), t("cfg.qc_no_where")),
    extra().length ? block("GROUP BY", extra().map(([g, i]) => el("div", { class: "rd-row" }, el("span", { class: "qc-expr", title: g }, g),
      el("button", { type: "button", class: "fd-mini", onclick: () => { q.group.splice(i, 1); change(); } }, "✕")))) : "",
    ...[["having", "HAVING"], ["totals", "TOTALS"]].filter(([k]) => kept.has(k)).map(([k, title]) => block(title, [el("div", { class: "rd-row" }, textIn(q[k], (v) => { q[k] = v; }, { class: "qc-on", "data-qc-part": k, title: q[k] }))])),
    block(t("cfg.rd.sort"), q.order.map((o, i) => el("div", { class: "rd-row" }, el("span", { class: "qc-expr" }, o.alias),
      el("label", { class: "rd-check" }, el("input", { type: "checkbox", checked: o.desc, onchange: (e) => { o.desc = e.target.checked; drawText(); } }), "DESC"),
      el("button", { type: "button", class: "fd-mini", onclick: () => { q.order.splice(i, 1); change(); } }, "✕"))), t("cfg.qc_no_sort")),
    el("div", { class: "rd-row" }, el("label", { class: "rd-check" }, el("input", { type: "checkbox", checked: q.distinct, onchange: (e) => { q.distinct = e.target.checked; drawText(); } }), t("cfg.qc_distinct")),
      el("label", { class: "rd-check" }, t("cfg.qc_limit"), el("input", { type: "number", min: "0", value: q.limit, "data-qc-limit": "1", oninput: (e) => { q.limit = /^\d+$/.test(e.target.value) ? e.target.value : ""; drawText(); } })),
      kept.has("offset") ? el("label", { class: "rd-check" }, "OFFSET", el("input", { type: "number", min: "0", value: q.offset, oninput: (e) => { q.offset = /^\d+$/.test(e.target.value) ? e.target.value : ""; drawText(); } })) : null));

  // Parametr turi uni işlatgan şartdan: sinovda butun son va mantiqiy qiymat matn bölib ketmasin.
  const paramType = (name) => {
    const has = (s) => qcParams(s || "").includes(name), w = q.where.find((x) => x.raw === undefined && has(x.value));
    return (w && typeOf(w)) || (q.tables.some((tb) => (tb.args || []).some(has)) ? "timestamp" : q.types[name] || "string");
  };
  const drawText = () => {
    const text = qcText(q);
    sql.textContent = text || t("cfg.qc_no_fields");
    run.disabled = insert.disabled = !text || qcMissing(q);
    for (const i of body.querySelectorAll("[data-qc-need]")) i.classList.toggle("qc-need", !i.value.trim());
    const names = qcParams(text);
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

// openReportQuery - hisobotdagi sörov konstruktorda; oçilmasa (sababi aytiladi) yangisini boşlaş mumkin.
async function openReportQuery() {
  const text = rd.p.query;
  if (!text || !text.trim()) return openQueryConstructor(queryIntoReport);
  const { q, error } = await qcLoad(text);
  if (error && !confirm(t("cfg.qc_cant", { reason: error }) + "\n\n" + t("cfg.qc_open_empty"))) return;
  return openQueryConstructor(queryIntoReport, text, q);
}

// queryIntoReport - hisobot konstruktoridagi sörov matni örniga (Ctrl+Z qaytaradi).
function queryIntoReport(text, loaded) {
  if (!rd) return;
  if (!rdQueryEditor) { rd.p.query = text; rdDirty(); return; }
  if (text === rd.p.query || (!loaded && rd.p.query && rd.p.query.trim() && !confirm(t("cfg.qc_replace")))) return;
  rdQueryEditor.executeEdits("qc", [{ range: rdQueryEditor.getModel().getFullModelRange(), text }]);
  rdQueryEditor.focus();
}

// queryIntoCode - kod muharririga, kursor joyiga. Skriptda query.run(...) bilan, YAML'dagi `query: |` da - matnning özi.
function queryIntoCode(ed, text) {
  const model = ed.getModel(), pos = ed.getPosition(), line = model.getLineContent(pos.lineNumber);
  const pad = /^\s*/.exec(line.slice(0, pos.column - 1))[0];
  let code = text;
  if (inScript(model, pos.lineNumber)) {
    const names = qcParams(text);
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

// tengoStrings - Tengo matnidagi satrlar: {from, to} - qöştirnoq içi, quote; izoh va belgilar ötkazib yuboriladi.
function tengoStrings(src) {
  const out = [];
  for (const m of src.matchAll(/\/\/[^\n]*|\/\*[\s\S]*?\*\/|'(?:[^'\\\n]|\\.)*'|"((?:[^"\\\n]|\\.)*)"|`([^`]*)`/g)) {
    if (m[1] !== undefined || m[2] !== undefined) out.push({ from: m.index + 1, to: m.index + m[0].length - 1, quote: m[0][0] });
  }
  return out;
}

const QC_SELECT = /^\s*(?:(?:--[^\n]*\n|\/\*[\s\S]*?\*\/)\s*)*(?:\(\s*)*SELECT\b/i;

// queryAt - kursor turgan sörov: {text, range, quote}; quote yöq - YAML'dagi `query: |` bloki. Sörov bölmasa null.
function queryAt(ed) {
  const model = ed.getModel(), pos = ed.getPosition(), yaml = model.getLanguageId() === YAML_LANG;
  if (yaml && !scriptBlock(model, pos.lineNumber)) {
    const b = literalBlock(model, pos.lineNumber, (key) => key === "query");
    if (!b || !b.literal || b.empty) return null;
    const lines = [];
    for (let i = b.from; i <= b.to; i++) lines.push(model.getLineContent(i).slice(b.indent.length));
    const text = lines.join("\n");
    return QC_SELECT.test(text) ? { text, indent: b.indent, range: new monaco.Range(b.from, 1, b.to, model.getLineMaxColumn(b.to)) } : null;
  }
  const b = yaml ? scriptBlock(model, pos.lineNumber) : { from: 1, to: model.getLineCount() };
  const base = model.getOffsetAt({ lineNumber: b.from, column: 1 });
  const src = model.getValueInRange(new monaco.Range(b.from, 1, b.to, model.getLineMaxColumn(b.to))), at = model.getOffsetAt(pos) - base;
  const read = (s) => { const raw = src.slice(s.from, s.to); if (s.quote === "`") return raw.replaceAll("\r", ""); try { return JSON.parse('"' + raw + '"'); } catch (err) { return null; } };
  const found = tengoStrings(src).map((s) => ({ ...s, text: read(s) })).filter((s) => s.text !== null && QC_SELECT.test(s.text));
  // Satr içida yoki qatordagi yagona sörov.
  const line = (o) => model.getPositionAt(base + o).lineNumber;
  const near = found.filter((s) => line(s.from) <= pos.lineNumber && line(s.to) >= pos.lineNumber);
  const s = found.find((x) => at >= x.from - 1 && at <= x.to + 1) || (near.length === 1 ? near[0] : null);
  if (!s) return null;
  const p1 = model.getPositionAt(base + s.from - 1), p2 = model.getPositionAt(base + s.to + 1);
  return { text: s.text, quote: s.quote, concat: /\+\s*$/.test(src.slice(0, s.from - 1)) || /^\s*\+/.test(src.slice(s.to + 1)),
    indent: /^\s*/.exec(model.getLineContent(p1.lineNumber))[0], range: new monaco.Range(p1.lineNumber, p1.column, p2.lineNumber, p2.column) };
}

// openCodeQuery - kursor turgan sörov konstruktorda oçiladi, natija öşa joyga qaytadi; sörov bölmasa - yangisi qöyiladi.
async function openCodeQuery(ed) {
  const hit = queryAt(ed);
  if (!hit) return openQueryConstructor((text) => queryIntoCode(ed, text));
  const model = ed.getModel(), version = model.getVersionId();
  const { q, error } = hit.concat ? { error: t("cfg.qc_no_concat") } : await qcLoad(hit.text);
  if (error) { alert(t("cfg.qc_cant", { reason: error })); return; }
  return openQueryConstructor((text, loaded) => {
    if (text === hit.text || (!loaded && !confirm(t("cfg.qc_replace")))) return;
    if (model.isDisposed() || model.getVersionId() !== version) { alert(t("cfg.format_changed")); return; }
    let code = text.replaceAll("\n", "\n" + hit.indent);
    if (!hit.quote) code = hit.indent + code;
    else code = text.includes("`") ? JSON.stringify(text) : "`" + code + "`";
    ed.pushUndoStop();
    ed.executeEdits("qc", [{ range: hit.range, text: code }]);
    ed.pushUndoStop();
    ed.focus();
    // Çaqiruvdagi parametrlar röyxati skriptniki: konstruktor uni özgartirmaydi, farqini aytadi.
    const was = qcParams(hit.text), now = qcParams(text), add = now.filter((n) => !was.includes(n)), gone = was.filter((n) => !now.includes(n));
    if (hit.quote && (add.length || gone.length)) alert(t("cfg.qc_params", { add: add.join(", ") || "-", gone: gone.join(", ") || "-" }));
  }, hit.text, q);
}
