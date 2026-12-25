"use strict";
// Konfigurator körinişi (2026-12-26): yorug'/qorong'i mavzu va panel ölçamlari. configurator.html bu faylni <head> da,
// boşqalaridan oldin ulaydi: mavzu va ölçamlar birinçi çizişdan oldin qöllanadi.

// Mavzu tanlovi asosiy dastur bilan umumiy (irmoq_theme: system | light | dark). CSS bitta atributga qaraydi,
// "tizimdagidek" şu yerda hisoblanadi.
const CFG_THEMES = ["system", "light", "dark"], CFG_LAYOUT_KEY = "irmoq_cfg_layout";
const cfgLightMedia = window.matchMedia("(prefers-color-scheme: light)");

function cfgThemeMode() {
  let v = null;
  try { v = localStorage.getItem("irmoq_theme"); } catch (_) { /* private rejim */ }
  return CFG_THEMES.includes(v) ? v : "system";
}
function cfgIsLight() { const m = cfgThemeMode(); return m === "system" ? cfgLightMedia.matches : m === "light"; }
function monacoTheme() { return cfgIsLight() ? "vs" : "vs-dark"; }

function applyCfgTheme() {
  document.documentElement.dataset.theme = cfgIsLight() ? "light" : "dark";
  if (window.monaco && monaco.editor) monaco.editor.setTheme(monacoTheme());
  const btn = document.getElementById("themebtn");
  if (btn && typeof t === "function") {
    const m = cfgThemeMode();
    btn.textContent = { system: "◐", light: "☀", dark: "☾" }[m];
    btn.title = t("theme." + m);
  }
}
function nextCfgTheme() {
  try { localStorage.setItem("irmoq_theme", CFG_THEMES[(CFG_THEMES.indexOf(cfgThemeMode()) + 1) % CFG_THEMES.length]); } catch (_) { /* private rejim */ }
  applyCfgTheme();
  // Jonli köriniş (iframe) - dasturning özi: u tanlovni faqat oçilayotganda öqiydi.
  for (const f of document.querySelectorAll("iframe")) {
    const d = f.contentDocument && f.contentDocument.documentElement;
    if (d) { if (cfgThemeMode() === "system") d.removeAttribute("data-theme"); else d.dataset.theme = cfgThemeMode(); }
  }
}

// --- Panel ölçamlari ----------------------------------------------------------

// Ölçam CSS özgaruvçisida (html style), qiymatlar brauzerda saqlanadi. [min, max] - piksel; max - oyna ulişi ham.
const CFG_PANES = { "--w-tree": [180, 0.5], "--h-bottom": [90, 0.75], "--w-left": [180, 0.45], "--w-right": [200, 0.45], "--h-top": [140, 0.8] };

function cfgLayout() {
  try { return JSON.parse(localStorage.getItem(CFG_LAYOUT_KEY) || "{}") || {}; } catch (_) { return {}; }
}
function setCfgPane(name, px, save) {
  const [min, share] = CFG_PANES[name], full = name.startsWith("--w") ? innerWidth : innerHeight;
  const all = cfgLayout();
  if (px === null) { document.documentElement.style.removeProperty(name); delete all[name]; } else {
    px = Math.round(Math.max(min, Math.min(full * share, px)));
    document.documentElement.style.setProperty(name, px + "px");
    all[name] = px;
  }
  if (save) try { localStorage.setItem(CFG_LAYOUT_KEY, JSON.stringify(all)); } catch (_) { /* private rejim */ }
}
function applyCfgLayout() { for (const [k, v] of Object.entries(cfgLayout())) if (CFG_PANES[k] && Number.isFinite(v)) setCfgPane(k, v); }

// splitter - panel çetidagi tutqiç. panel - ölçami özgaradigan element; dir: 1 - öngga/pastga tortilsa kattalaşadi,
// -1 - aksinça. Ikki marta bosiş - standart ölçam.
function splitter(name, panel, dir) {
  const horiz = name.startsWith("--w");
  const bar = document.createElement("div");
  bar.className = "splitter " + (horiz ? "sp-x" : "sp-y");
  bar.dataset.pane = name;
  bar.addEventListener("pointerdown", (e) => {
    if (e.button !== 0) return;
    e.preventDefault();
    const box = panel().getBoundingClientRect(), from = horiz ? e.clientX : e.clientY, size = horiz ? box.width : box.height;
    try { bar.setPointerCapture(e.pointerId); } catch (_) { /* sinovdagi sunʼiy hodisa */ }
    bar.classList.add("on");
    const move = (ev) => setCfgPane(name, size + dir * ((horiz ? ev.clientX : ev.clientY) - from));
    const up = (ev) => {
      bar.classList.remove("on");
      bar.removeEventListener("pointermove", move);
      bar.removeEventListener("pointerup", up);
      bar.removeEventListener("pointercancel", up);
      if (ev.type === "pointerup" && (horiz ? ev.clientX : ev.clientY) !== from) setCfgPane(name, size + dir * ((horiz ? ev.clientX : ev.clientY) - from), true);
    };
    bar.addEventListener("pointermove", move);
    bar.addEventListener("pointerup", up);
    bar.addEventListener("pointercancel", up);
  });
  bar.addEventListener("dblclick", () => setCfgPane(name, null, true));
  return bar;
}

applyCfgTheme();
applyCfgLayout();
cfgLightMedia.addEventListener("change", applyCfgTheme);
window.addEventListener("storage", (e) => { if (e.key === "irmoq_theme") applyCfgTheme(); }); // dastur oynasida almaştirildi
