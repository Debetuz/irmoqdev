"use strict";
// Konfigurator: obyektlar bog'lanişi sxemasi (2026-12-26). Maʼlumot - GET /configurator/relations
// (api/configurator_relations.go). Faqat tariflar.
//
//   - bitta obyekt atrofi: çapda uni işlatadiganlar, öngda u işlatadiganlar;
//   - "Hujjatlar va registrlar": qaysi hujjat qaysi registrga yozadi.

const REL_TYPES = ["writes", "ref", "based_on", "owner", "source"];

async function showRelations(kind, name) {
  let edges;
  try { edges = (await api("GET", "/api/v1/configurator/relations")).edges; } catch (err) { setStatus(err.message, "err"); return; }
  const view = { node: kind ? { kind, name } : null, off: new Set(), back: [] };
  const head = el("div", { class: "rel-head" }), stage = el("div", { class: "rel-stage" });
  const dlg = modalBox(t("cfg.rel_title"), el("div", { class: "rel" }, head, stage), "rel-box");
  const same = (a, b) => a.kind === b.kind && a.name === b.name;
  const id = (n) => n.kind + "/" + n.name;
  const go = (node) => { view.back.push(view.node); view.node = node; draw(); };
  const shown = () => edges.filter((e) => !view.off.has(e.type));

  const card = (node, extra, cls) => el("div", { class: "rel-card " + (cls || ""), "data-rel": id(node), onclick: () => { if (!view.node || !same(node, view.node)) go(node); } },
    icon(node.kind), el("div", { class: "rel-text" }, el("b", null, node.name), el("span", { class: "muted" }, " " + synText(metaObj(node.kind, node.name))), extra),
    el("button", { type: "button", class: "rel-open", title: t("cfg.rel_open"), onclick: (e) => { e.stopPropagation(); dlg.close(); openObject(node.kind, node.name, "main"); } }, "↗"));

  // side - bitta tomondagi obyektlar; bitta obyekt bilan bir neçta bog'laniş bölişi mumkin.
  const side = (list, other) => {
    const by = new Map();
    for (const e of list) { const k = id(e[other]); if (!by.has(k)) by.set(k, { node: e[other], edges: [] }); by.get(k).edges.push(e); }
    return [...by.values()].sort((a, b) => (a.node.kind + a.node.name).localeCompare(b.node.kind + b.node.name)).map((g) => card(g.node,
      el("div", { class: "rel-why" }, g.edges.map((e) => el("span", { class: "rel-tag rel-" + e.type }, t("cfg.rel_" + e.type) + (e.fields ? ": " + e.fields.join(", ") : ""))))));
  };

  // lines - kartalar orasidagi çiziqlar; kartalar joylaşgandan keyin çiziladi.
  const lines = (pairs) => {
    const old = stage.querySelector(":scope > svg"); // kartalar içida ham belgi (svg) bor
    if (old) old.remove();
    const NS = "http://www.w3.org/2000/svg", svg = document.createElementNS(NS, "svg"), box = stage.getBoundingClientRect();
    svg.setAttribute("width", stage.scrollWidth);
    svg.setAttribute("height", stage.scrollHeight);
    for (const p of pairs) {
      const a = stage.querySelector(`.${p.fromCol} [data-rel="${CSS.escape(id(p.from))}"]`), b = stage.querySelector(`.${p.toCol} [data-rel="${CSS.escape(id(p.to))}"]`);
      if (!a || !b) continue;
      const ra = a.getBoundingClientRect(), rb = b.getBoundingClientRect();
      const x1 = ra.right - box.left + stage.scrollLeft, y1 = ra.top + ra.height / 2 - box.top + stage.scrollTop;
      const x2 = rb.left - box.left + stage.scrollLeft, y2 = rb.top + rb.height / 2 - box.top + stage.scrollTop, mid = (x1 + x2) / 2;
      const path = document.createElementNS(NS, "path");
      path.setAttribute("d", `M${x1},${y1} C${mid},${y1} ${mid},${y2} ${x2},${y2}`);
      path.setAttribute("class", "rel-line rel-" + p.type);
      path.dataset.a = id(p.from);
      path.dataset.b = id(p.to);
      svg.append(path);
    }
    stage.prepend(svg);
  };
  const highlight = (e) => {
    const c = e.target.closest && e.target.closest("[data-rel]"), key = c && c.dataset.rel;
    stage.classList.toggle("rel-focus", !!key);
    const near = new Set([key]);
    for (const p of stage.querySelectorAll(".rel-line")) {
      const on = !!key && (p.dataset.a === key || p.dataset.b === key);
      p.classList.toggle("on", on);
      if (on) { near.add(p.dataset.a); near.add(p.dataset.b); }
    }
    for (const x of stage.querySelectorAll("[data-rel]")) x.classList.toggle("on", near.has(x.dataset.rel));
  };
  stage.addEventListener("mouseover", highlight);
  stage.addEventListener("mouseleave", highlight);

  const col = (cls, title, cards) => el("div", { class: "rel-col " + cls }, el("div", { class: "rel-coltitle" }, title), cards.length ? cards : el("p", { class: "muted" }, t("cfg.rel_none")));
  const draw = () => {
    const legend = view.node ? REL_TYPES : [];
    head.replaceChildren(...[
      el("button", { type: "button", disabled: !view.back.length, title: t("cfg.rel_back"), onclick: () => { view.node = view.back.pop(); draw(); } }, "←"),
      el("button", { type: "button", class: view.node ? "" : "on", "data-rel-all": "1", onclick: () => { if (view.node) go(null); } }, t("cfg.rel_all")),
      ...legend.map((k) => el("label", { class: "rel-tag rel-" + k }, el("input", { type: "checkbox", checked: !view.off.has(k),
        onchange: (e) => { if (e.target.checked) view.off.delete(k); else view.off.add(k); draw(); } }), t("cfg.rel_" + k))),
      el("span", { class: "muted" }, t("cfg.rel_card_hint"))]);
    let pairs;
    if (view.node) {
      const n = view.node, inn = shown().filter((e) => same(e.to, n) && !same(e.from, n)), out = shown().filter((e) => same(e.from, n));
      stage.replaceChildren(col("rel-l", t("cfg.rel_in", { n: inn.length }), side(inn, "from")), col("rel-c", kindLabel(n.kind), [card(n, null, "rel-self")]),
        col("rel-r", t("cfg.rel_out", { n: out.length }), side(out, "to")));
      pairs = [...inn.map((e) => ({ ...e, fromCol: "rel-l", toCol: "rel-c" })), ...out.map((e) => ({ ...e, fromCol: "rel-c", toCol: "rel-r" }))];
    } else {
      const writes = edges.filter((e) => e.type === "writes");
      const uniq = (list) => [...new Map(list.map((n) => [id(n), n])).values()].sort((a, b) => id(a).localeCompare(id(b)));
      stage.replaceChildren(col("rel-l", t(NAV_KEYS.document), uniq(writes.map((e) => e.from)).map((n) => card(n))), el("div", { class: "rel-gap" }),
        col("rel-r", t("cfg.rel_registers"), uniq(writes.map((e) => e.to)).map((n) => card(n))));
      pairs = writes.map((e) => ({ ...e, fromCol: "rel-l", toCol: "rel-r" }));
    }
    stage.classList.remove("rel-focus");
    stage.scrollTop = 0;
    const self = stage.querySelector(".rel-self");
    if (self) self.scrollIntoView({ block: "nearest" });
    lines(pairs);
    view.pairs = pairs;
  };
  draw();
  const ro = new ResizeObserver(() => { if (!stage.isConnected) ro.disconnect(); else if (view.pairs) lines(view.pairs); });
  ro.observe(stage);
}
