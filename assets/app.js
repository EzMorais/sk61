import { Call, Events } from "/wails/runtime.js";
import {
  LIMITS, effects, fmtMM, clampMM, depthRatio, calibStart, calibNext, calibFinish, calibCancel,
  emptyMagnet, magnetKey, setMagnetValue, snapPairs, setSnapPairs, preview,
  usesColor, usesDazzle, usesDirection,
} from "./logic.js";

const go = (method, ...args) => Call.ByName("main.App." + method, ...args);
const $ = id => document.getElementById(id);
const root = document.documentElement;

const FN = 62, DISABLED = "02000000", SLOTS = 4;
const COLORS = [["Branco", "#ffffff"], ["Vermelho", "#ff3347"], ["Laranja", "#ff8a1f"], ["Amarelo", "#ffd21f"],
  ["Verde", "#25e07a"], ["Ciano", "#1fd8ff"], ["Azul", "#2f7bff"], ["Roxo", "#9a4dff"], ["Rosa", "#ff4db8"]];
const ICONS = {  keys: "M10 8h.01M12 12h.01M14 8h.01M16 12h.01M18 8h.01M6 8h.01M7 16h10M8 12h.01M4 4h16a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z",
  light: "M12 2C6.5 2 2 6.500 2 12s4.500 10 10 10c.9 0 1.600-.7 1.600-1.700 0-.4-.2-.8-.4-1.100-.3-.3-.4-.7-.4-1.100a1.600 1.600 0 0 1 1.600-1.700h2c3 0 5.600-2.500 5.600-5.500C22 6 17.500 2 12 2zM13.500 6.500h.01M17.500 10.500h.01M8.500 7.500h.01M6.500 12.500h.01",
  macros: "M6 3l14 9-14 9z",
  auto: "M12 14l4-4M3.300 19a10 10 0 1 1 17.400 0",
  games: "M6 11h4M8 9v4M15 12h.01M18 10h.01M17.300 5H6.700a4 4 0 0 0-4 3.600L2 16a3 3 0 0 0 5.200 2L9 16h6l1.800 2a3 3 0 0 0 5.200-2l-.7-7.400a4 4 0 0 0-4-3.600z",
  device: "M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6",
  magnet: "M6 4v7a6 6 0 0 0 12 0V4M6 11h4M14 11h4",
};
const TABS = [["keys", "Teclas"], ["light", "Iluminação"], ["macros", "Macros"], ["auto", "Automações"], ["games", "Jogos"], ["device", "Ajustes"]];
const TABS_FUN60 = [["keys", "Teclas"], ["magnet", "Magnético"], ["light", "Iluminação"], ["macros", "Macros"], ["auto", "Automações"], ["games", "Jogos"], ["device", "Ajustes"]];

let state, cfg, status;
let slot = 0, tab = "keys", selected = null, fn = false, color = COLORS[1][1], macroID = null, query = "";
let capture = null; // gets every key event while a shortcut or macro is being recorded
let info = null;
let magnetPerKey = false; // the Magnético tab shows one key instead of all
let options = null, optionsLoading = false, optionsBoard = null; // FUN60 performance settings
let monitoring = false; // the live key test is on
let calibState = null, calibTimer; // calibration wizard
const magnetFetched = new Set(); // board:slot already read when the tab opened
const keys = new Map(); // key ID -> { key, el, cap, led, face, badge }
const tabs = () => isFun60() ? TABS_FUN60 : TABS;

/* Small helpers */

function el(tag, props = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (v === undefined) continue;
    if (k.includes("-") || k === "role" || k === "style") e.setAttribute(k, v); else e[k] = v;
  }
  e.append(...children.flat().filter(c => c !== null && c !== undefined && c !== false));
  return e;
}
function icon(name) {
  const s = document.createElementNS("http://www.w3.org/2000/svg", "svg"), p = document.createElementNS(s.namespaceURI, "path");
  s.setAttribute("viewBox", "0 0 24 24"); s.setAttribute("class", "i"); s.setAttribute("aria-hidden", "true");
  p.setAttribute("d", ICONS[name]); s.append(p);
  return s;
}
const button = (text, onclick, props = {}) => el("button", { className: "btn", onclick, ...props }, text);
const seg = (options, value, pick, props = {}) => el("div", { className: "seg", role: "group", ...props },
  options.map(([v, text]) => el("button", { "aria-pressed": v === value, onclick: () => pick(v) }, text)));
const row = (text, hint, control) => el("label", { className: "row" }, el("span", {}, text, hint && el("small", {}, hint)), control);
const toggle = (text, hint, checked, change, disabled = false) =>
  row(text, hint, el("input", { type: "checkbox", checked, disabled, onchange: e => change(e.target.checked) }));
const range = (text, hint, min, max, step, value, change) => row(text, hint,
  el("input", { type: "range", min, max, step, value, oninput: e => change(+e.target.value) }));
const select = (options, value, change, props = {}) => {
  const s = el("select", { onchange: () => change(s.value), ...props }, options.map(([v, text]) => el("option", { value: v }, text)));
  s.value = value;
  return s;
};
function swatches(value, pick) {
  return el("div", { className: "colors" },
    COLORS.map(([name, c]) => el("button", { title: name, "aria-label": name, "aria-pressed": c === value, style: `--v:${c}`, onclick: () => pick(c) })),
    el("input", { type: "color", title: "Outra cor", "aria-label": "Outra cor", value: value || "#ffffff", onchange: e => pick(e.target.value) }));
}

let toastTimer;
function toast(text) {
  $("toast").textContent = text;
  $("toast").classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => $("toast").classList.remove("show"), 4500);
}
const fail = err => toast(String(err?.message || err).replace(/^./, c => c.toUpperCase()));

function ask(text, yes) {
  const d = $("ask");
  d.querySelector("p").textContent = text;
  const [no, ok] = d.querySelectorAll("button");
  ok.textContent = yes;
  return new Promise(done => {
    no.onclick = ok.onclick = e => d.close(e.currentTarget.value);
    d.onclose = () => done(d.returnValue === "yes");
    d.returnValue = "";
    d.showModal();
  });
}

/* Configuration */

const profile = () => cfg.profiles.find(p => p.slot === slot);
const isProtected = p => p.games.some(g => g.startsWith("valorant"));
const actions = () => fn ? profile().fn : profile().keys;
const macro = id => cfg.macros.find(m => m.id === id);

let saveTimer;
async function flush() {
  clearTimeout(saveTimer);
  await go("Save", state.board, cfg);
}
function save() {
  clearTimeout(saveTimer);
  saveTimer = setTimeout(() => flush().catch(fail), 250);
  showStatus();
}

// What a profile stores in the keyboard, to tell when it has changed since.
// Each keyboard keeps its own snapshot, stored-<board>-<slot>. The SK61 also
// falls back to the old stored<slot> key, so an update does not mark every
// profile as pending.
const isFun60 = () => state.board === "fun60pro";
const boardName = () => state.boards?.find(b => b.id === state.board)?.name || "SK61";
const stored = s => {
  const p = cfg.profiles.find(x => x.slot === s);
  const used = cfg.macros.filter(m => Object.values({ ...p.keys, ...p.fn, x: "" }).concat(Object.values(p.fn)).includes("macro:" + m.id));
  return JSON.stringify([p.keys, p.fn, p.light, used]);
};
const storedKey = s => `stored-${state.board}-${s}`;
function storedValue(s) {
  const v = localStorage[storedKey(s)];
  return v !== undefined ? v : state.board === "sk61" ? localStorage["stored" + s] : undefined;
}
function forgetStored(s, board = state.board) {
  delete localStorage[`stored-${board}-${s}`];
  if (board === "sk61") delete localStorage["stored" + s];
}
const pending = () => (cfg.written || []).includes(slot) ? storedValue(slot) !== stored(slot) : true;

const MODS = [[1, "Ctrl"], [2, "Shift"], [4, "Alt"], [8, "Win"], [16, "Ctrl dir."], [32, "Shift dir."], [64, "Alt dir."], [128, "Win dir."]];
const bits = n => { let c = 0; while (n) { n &= n - 1; c++; } return c; };
function describe(action) {
  if (!action) return "Função original";
  if (action.startsWith("macro:")) return macro(action.slice(6))?.name || "Macro";
  for (const g of state.groups) for (const a of g.actions) if (a.hex === action) return a.label;
  const k = state.keys.find(x => x.hex === action);
  if (k) return k.name;
  const mods = parseInt(action.slice(6), 16), base = action.slice(0, 6) + "00";
  const names = MODS.filter(([bit]) => mods & bit).map(([, n]) => n);
  if (base !== DISABLED) names.push(describe(base));
  return action.startsWith("0200") ? names.join(" + ") : action;
}
const SHORT = { "Desativada": "Off", "Clique esquerdo": "Clique", "Clique direito": "Clique D", "Clique do meio": "Clique M", "Aumentar volume": "Vol +",
  "Diminuir volume": "Vol −", "Tocar ou pausar": "Play", "Próxima música": "Próx.", "Música anterior": "Ant.", "Capturar tela": "PrtSc", "Bloquear tecla Windows": "Win lock",
  "Caps Lock": "Caps", "Page Up": "PgUp", "Page Down": "PgDn", "Seta para cima": "↑", "Seta para baixo": "↓", "Seta para a esquerda": "←", "Seta para a direita": "→" };
const short = action => {
  const d = describe(action);
  return SHORT[d] || state.keys.find(k => k.hex === action)?.cap || (d.length > 9 ? d.slice(0, 8) + "…" : d);
};

/* The keyboard */

const center = k => [k.x + k.w / 2, k.y + 27];
const distance = (a, b) => Math.hypot(center(a)[0] - center(b)[0], center(a)[1] - center(b)[1]);
const moving = () => !cfg.still;

function build() {
  $("keys").replaceChildren();
  keys.clear();
  for (const k of state.keys) {
    const led = el("span", { className: "led" }), face = el("span", { className: "face" }), cap = el("span", { className: "cap" }, face);
    const badge = el("span", { className: "badge", "aria-hidden": "true" });
    const e = el("button", { className: "key", style: `--x:${k.x};--y:${k.y};--w:${k.w}`, onclick: () => choose(k.id) }, led, cap, badge);
    e.dataset.id = k.id;
    keys.set(k.id, { key: k, el: e, cap, led, face, badge });
    $("keys").append(e);
  }
}

// Registered once: build() runs again when the keyboard changes, and its
// listeners must not pile up.
function bindKeys() {
  const idOf = ev => { const k = ev.target.closest?.(".key"); return k ? +k.dataset.id : null; };
  $("keys").addEventListener("pointerover", ev => {
    const id = idOf(ev);
    if (id === null) return;
    hover(id);
    if (tab === "light" && ev.buttons & 1) paint(id);
  });
  $("keys").addEventListener("pointerleave", () => hover(null));
  $("keys").addEventListener("pointerdown", ev => {
    const id = idOf(ev);
    if (id === null || ev.button !== 0) return;
    ev.preventDefault(); // keep focus where it is, so the space bar does not press this key again
    ev.target.releasePointerCapture?.(ev.pointerId); // lets a touch paint several keys
    press(id);
    if (tab === "light") paint(id);
  });
  addEventListener("pointerup", () => release());
  addEventListener("pointercancel", () => release());
}

function placeTip(id, ...nodes) {
  const tip = $("tip"), r = keys.get(id).el.getBoundingClientRect(), stage = $("stage").getBoundingClientRect();
  tip.replaceChildren(...nodes);
  tip.classList.add("show");
  const x = Math.min(Math.max(r.left + r.width / 2 - tip.offsetWidth / 2 - stage.left, 6), stage.width - tip.offsetWidth - 6);
  tip.style.transform = `translate(${x}px, ${Math.max(r.top - stage.top - tip.offsetHeight - r.height * .45, 4)}px)`;
}

// The key under the pointer rises, and its neighbors follow it a little.
function hover(id) {
  const at = id === null ? null : keys.get(id).key;
  for (const k of keys.values()) {
    const near = at ? Math.max(0, 1 - distance(at, k.key) / 150) : 0;
    k.el.style.setProperty("--lift", !at ? 0 : k.key.id === id ? 1 : (near * near * .55).toFixed(3));
  }
  const tip = $("tip");
  if (!at) { tip.classList.remove("show"); return; }
  const act = id === FN ? null : actions()[id];
  const hint = (fn ? "Fn: " : "") + (act ? describe(act) : "");
  placeTip(id, el("b", {}, at.name), ...(hint ? [el("span", {}, hint)] : []));
}

function press(id) {
  keys.get(id)?.el.classList.add("down");
  ripple(id);
}
function release(id) {
  for (const k of keys.values()) if (id === undefined || k.key.id === id) k.el.classList.remove("down");
}

// A wave of light and movement that leaves one key and fades with distance.
function ripple(id, reach = 330) {
  const from = keys.get(id)?.key;
  if (!from || !moving()) return;
  for (const k of keys.values()) {
    const d = distance(from, k.key), force = 1 - d / reach;
    if (force <= 0 || k.key.id === id) continue;
    const timing = { duration: 380, delay: d * .85, easing: "ease-out" };
    k.cap.animate({ translate: ["0 0", `0 calc(${(-9 * force).toFixed(2)} * var(--u))`, "0 0"] }, timing);
    k.led.animate({ opacity: [.5, .5 + .5 * force, .5], scale: [1, 1 + .09 * force, 1] }, timing);
  }
}

const dim = (c, percent) => "#" + [1, 3, 5].map(i => Math.round(parseInt(c.slice(i, i + 2), 16) * percent / 100).toString(16).padStart(2, "0")).join("");

function showKeys() {
  const p = profile(), l = p.light, auto = p.auto;
  const magnet = isFun60() && tab === "magnet" ? p.magnet : null;
  const native = isFun60() && !["static", "off", "breath", "cycle", "wave"].includes(l.effect);
  const total = [0, 0, 0];
  for (const { key: k, el: e, face, badge } of keys.values()) {
    let base = l.colors[k.id] || "#000000";
    if (native) base = usesColor("fun60pro", l.effect) && l.color ? l.color : "#ffffff";
    if (!/^#[0-9a-f]{6}$/i.test(base)) base = "#ffffff";
    const c = l.effect === "off" ? "#000000" : dim(base, l.brightness);
    e.style.setProperty("--c", c);
    [1, 3, 5].forEach((at, i) => total[i] += parseInt(c.slice(at, at + 2), 16));
    const normal = p.keys[k.id], second = p.fn[k.id], act = fn ? second : normal;
    const top = fn ? (second ? short(second) : k.sub || k.cap) : normal ? short(normal) : k.cap;
    const low = fn ? (k.sub || second ? k.cap : "") : second ? short(second) : k.sub;
    face.replaceChildren(top, low ? el("i", {}, low) : "");
    face.classList.toggle("small", top.length > 2);
    e.classList.toggle("changed", !!act || !fn && (!!auto.hold[k.id] || auto.lock.includes(k.id)));
    e.classList.toggle("dead", act === DISABLED);
    const mk = magnet && k.id !== FN ? magnetKey(magnet, k.id) : null;
    badge.hidden = !mk;
    badge.textContent = mk ? fmtMM(mk.Press) : "";
    e.classList.toggle("rt", !!mk && mk.RT);
    e.setAttribute("aria-pressed", (tab === "keys" || tab === "magnet") && selected === k.id);
    e.setAttribute("aria-label", k.name + (act ? ": " + describe(act) : "") + (mk ? `, acionamento ${fmtMM(mk.Press)} mm` : ""));
  }
  const n = keys.size;
  document.querySelector(".aura").style.setProperty("--c", ["cycle", "wave"].includes(l.effect) || preview(l.effect) === "generic" ? "#5a5cff" : `rgb(${total.map(v => Math.round(v / n)).join(" ")})`);
  animate();
}

// Live effects, as close as possible to what the keyboard does. A timer is
// much cheaper here than an animation that repaints every key on each frame.
const hue = deg => "#" + [0, 240, 120].map(turn => {
  const d = (deg + turn) % 360, v = d < 60 ? 1 : d < 120 ? 2 - d / 60 : d < 240 ? 0 : d < 300 ? d / 60 - 4 : 1;
  return Math.round(255 * v).toString(16).padStart(2, "0");
}).join("");
let frame;
function animate() {
  const light = profile().light, { effect, speed, brightness } = light, box = $("keys");
  const kind = preview(effect), live = kind !== "none", period = (kind === "breath" ? 12000 : 18000) / speed;
  const single = usesColor("fun60pro", effect) && /^#[0-9a-f]{6}$/i.test(light.color || "") ? light.color : null;
  frame = clearInterval(frame);
  box.classList.toggle("live", live);
  box.style.removeProperty("--glow");
  if (!live) return;
  const step = () => {
    if (document.hidden || frame && !document.hasFocus()) return;
    const t = cfg.still ? 0 : performance.now() / period % 1;
    if (kind === "breath") return box.style.setProperty("--glow", (.54 + .46 * Math.cos(t * 2 * Math.PI)).toFixed(2));
    for (const { key: k, el: e } of keys.values()) {
      const at = kind === "wave" || kind === "generic" ? center(k)[0] / 867 : 0;
      const c = single ? dim(single, 40 + 60 * Math.abs(Math.sin((t + at) * 2 * Math.PI)))
        : dim(hue((t + at) % 1 * 360), brightness);
      e.style.setProperty("--c", c);
    }
  };
  step();
  if (!cfg.still) frame = setInterval(step, 70);
}

function choose(id) {
  if (tab === "light") return;
  if (tab === "magnet") {
    magnetPerKey = true;
    selected = id;
    draw();
    return;
  }
  if (tab === "macros" && macro(macroID) && state.keys.find(k => k.id === id).hex) {
    const hex = state.keys.find(k => k.id === id).hex;
    return editSteps(s => s.push({ hex, down: true, delay: 20 }, { hex, down: false, delay: 20 }));
  }
  const open = tab !== "keys" || selected !== id;
  selected = open ? id : null;
  tab = "keys";
  query = "";
  draw(true);
}
function paint(id) {
  profile().light.colors[id] = color;
  save();
  showKeys();
}

/* Recording from the real keyboard */

const EXTRA = { Backquote: "35", Insert: "49", Delete: "4c", Home: "4a", End: "4d", PageUp: "4b", PageDown: "4e", ArrowUp: "52", ArrowDown: "51",
  ArrowLeft: "50", ArrowRight: "4f", PrintScreen: "46", IntlBackslash: "64", IntlRo: "87", MetaRight: "" };
for (let i = 0; i < 12; i++) EXTRA["F" + (i + 1)] = (0x3a + i).toString(16);
const hexOf = code => state.keys.find(k => k.code === code)?.hex || (EXTRA[code] ? "0200" + EXTRA[code] + "00" : null);

// Mouse buttons arrive as pointer events, never as key events, so a recording
// has to ask for them separately. Left, right, middle, back and forward.
const MOUSE = { 0: "01010001", 2: "01010002", 1: "01010004", 3: "01010008", 4: "01010010" };
const mouseHex = e => (e.pointerType === "mouse" && MOUSE[e.button]) || null;

for (const type of ["pointerdown", "pointerup"]) addEventListener(type, e => {
  if (!capture || !mouseHex(e)) return;
  if (e.target.closest?.("button, input, select")) return; // the panel is not part of the recording
  e.preventDefault();
  capture(e, type === "pointerdown");
}, true);

for (const type of ["keydown", "keyup"]) addEventListener(type, e => {
  const id = state?.keys.find(k => k.code === e.code)?.id, down = type === "keydown";
  if (id !== undefined && !e.repeat) down ? press(id) : release(id);
  if (capture) {
    e.preventDefault();
    e.stopPropagation();
    if (!e.repeat) capture(e, down);
  } else if (down && e.key === "Escape" && selected !== null && !$("ask").open) {
    selected = null;
    draw(true);
  }
}, true);
addEventListener("blur", () => release());

function recordShortcut(btn, done) {
  btn.textContent = "Aperte o atalho…";
  btn.classList.add("rec");
  let mods = 0;
  capture = (e, down) => {
    const hex = hexOf(e.code);
    if (!hex) return;
    const key = hex.slice(4, 6), mod = parseInt(hex.slice(6), 16);
    if (key === "00" && down) { mods |= mod; return; }
    if (key === "00" && !mods) return; // released a key that was held before
    capture = null;
    if (isFun60() && key !== "00" && bits(mods) + 1 > 3) { toast("O FUN60 aceita atalhos de até 3 teclas"); draw(); return; }
    done("0200" + key + mods.toString(16).padStart(2, "0"));
  };
}

/* Panels */

const head = (title, hint, ...more) => el("div", { className: "head" }, el("div", {}, el("h2", {}, title), hint && el("small", {}, hint)), more);

function keyPanel() {
  const p = profile(), map = actions();
  if (selected === null) {
    const ids = Object.keys(map);
    return [head(fn ? "Fn: teclas alteradas" : "Teclas alteradas", ids.length ? "" : "Nenhuma neste perfil"),
      el("div", { className: "list" }, ids.map(id => el("button", { className: "item", onclick: () => { selected = +id; draw(true); } }, keys.get(+id).key.name, el("span", {}, describe(map[id]))))),
      el("p", { className: "hint" }, "Clique em uma tecla para mudar a função, a cor e o que ela faz ao segurar.")];
  }
  const k = keys.get(selected).key, act = map[k.id] || "", a = p.auto, guard = isProtected(p);
  const set = value => {
    if (value) map[k.id] = value; else delete map[k.id];
    save();
    draw();
    ripple(k.id, 160);
  };
  const out = [head(k.name, k.id === FN ? "O teclado não deixa mudar a função do Fn" : (fn ? "Com Fn: " : "") + describe(act), button("Fechar", () => { selected = null; draw(true); })),
    el("div", {}, el("h3", {}, "Cor"), swatches(p.light.colors[k.id], c => { p.light.colors[k.id] = c; save(); draw(); }))];
  if (k.id === FN) return out;
  if (!fn) {
    const off = guard || !!act;
    const targets = state.keys.filter(x => x.hex && x.id !== k.id).sort((x, y) => (y.id >= 41 && y.hex.slice(4, 6) === "00") - (x.id >= 41 && x.hex.slice(4, 6) === "00"));
    out.push(el("div", { className: "stack" },
      row("Ao segurar", "", select([["", "Nada"], ...targets.map(x => [x.id, x.name])], a.hold[k.id] ?? "", v => {
        if (v) { a.hold[k.id] = +v; a.lock = a.lock.filter(x => x !== k.id); } else delete a.hold[k.id];
        save(); draw();
      }, { disabled: off })),
      toggle("Travar com um toque", "", a.lock.includes(k.id), on => {
        a.lock = a.lock.filter(x => x !== k.id);
        if (on) { a.lock.push(k.id); delete a.hold[k.id]; }
        save(); draw();
      }, off),
      off && el("p", { className: "hint" }, guard ? "Desativado em perfis do Valorant." : "Só funciona com a função original da tecla.")));
  }
  const list = el("div", { className: "list" });
  const fill = () => {
    const match = t => t.toLowerCase().includes(query.toLowerCase());
    const groups = [...(guard ? [] : [{ name: "Macros", actions: cfg.macros.map(m => ({ hex: "macro:" + m.id, label: m.name })) }]), ...state.groups,
      { name: "Letras, números e modificadores", actions: state.keys.filter(x => x.hex).map(x => ({ hex: x.hex, label: x.name })) }];
    list.replaceChildren(...groups.flatMap(g => {
      const found = g.actions.filter(x => match(x.label) || match(g.name));
      return found.length ? [el("h3", {}, g.name), ...found.map(x => el("button", { className: "item", "aria-pressed": act === x.hex, onclick: () => set(x.hex) }, x.label))] : [];
    }));
    if (!list.children.length) list.append(el("p", { className: "hint" }, "Nada encontrado."));
  };
  fill();
  out.push(el("div", {}, el("h3", {}, "Função"),
    el("div", { className: "chips" }, button("Gravar atalho", e => recordShortcut(e.currentTarget, set)), button("Função original", () => set(""), { disabled: !act }))),
    el("input", { type: "search", placeholder: "Procurar função", "aria-label": "Procurar função", value: query, oninput: e => { query = e.target.value; fill(); } }), list);
  return out;
}

function lightPanel() {
  const l = profile().light, board = isFun60() ? "fun60pro" : "sk61";
  const perKey = board === "sk61" ? ["static", "breath"].includes(l.effect) : l.effect === "static";
  const fill = ids => { for (const id of ids) l.colors[id] = color; save(); draw(); };
  const change = f => v => { f(v); save(); showKeys(); };
  const paint = [perKey && el("div", {}, el("h3", {}, "Cor"), swatches(color, c => { color = c; draw(); }), el("p", { className: "hint", style: "margin-top:8px" }, "Clique nas teclas ou arraste para pintar.")),
    perKey && el("div", {}, el("h3", {}, "Pintar de uma vez"), el("div", { className: "chips" },
      button("Tudo", () => fill([...keys.keys()])), button("WASD", () => fill([16, 29, 30, 31])), button("Números", () => fill([1, 2, 3, 4, 5, 6, 7, 8, 9, 10])),
      button("Modificadores", () => fill([14, 28, 41, 52, 53, 54, 55, 59, 60, 61, 62]))))];
  if (board === "sk61") return [head("Iluminação"),
    el("div", {}, el("h3", {}, "Efeito"), seg(effects(board), l.effect, v => { l.effect = v; save(); draw(); }, { className: "seg wide" })),
    ...paint,
    l.effect !== "off" && range("Brilho", "", 10, 100, 10, l.brightness, change(v => l.brightness = v)),
    !["static", "off"].includes(l.effect) && range("Velocidade", "", 1, 5, 1, l.speed, change(v => l.speed = v))];
  const list = effects(board), kind = preview(l.effect);
  return [head("Iluminação", "Efeitos nativos do FUN60"),
    el("div", {}, el("h3", {}, "Efeito"), el("div", { className: "effects", role: "group", "aria-label": "Efeito" },
      list.map(([v, text]) => el("button", { "aria-pressed": l.effect === v, onclick: () => { l.effect = v; save(); draw(); } }, text)))),
    l.effect === "breath" && el("p", { className: "hint" }, "No FUN60 a respiração usa uma cor só: a mais usada no perfil"),
    kind === "generic" && el("p", { className: "hint" }, "Prévia aproximada: no teclado este efeito tem o movimento próprio dele."),
    ...paint,
    usesColor(board, l.effect) && el("div", {}, el("h3", {}, "Cor"), swatches(l.color || "#ffffff", c => { l.color = c; save(); draw(); })),
    usesDazzle(board, l.effect) && toggle("Arco-íris", "O efeito troca de cor sozinho", l.dazzle, on => { l.dazzle = on; save(); showKeys(); }),
    usesDirection(board, l.effect) && row("Direção", "", select([[0, "Para cima"], [1, "Para baixo"], [2, "Para a esquerda"], [3, "Para a direita"]],
      String(l.direction || 0), v => { l.direction = +v; save(); showKeys(); })),
    l.effect !== "off" && range("Brilho", "", 10, 100, 10, l.brightness, change(v => l.brightness = v)),
    !["static", "off"].includes(l.effect) && range("Velocidade", "", 1, 5, 1, l.speed, change(v => l.speed = v))];
}

/* The Magnético tab and its live test */

function ensureMagnet(p = profile()) {
  if (!p.magnet || typeof p.magnet !== "object") p.magnet = emptyMagnet();
  if (!p.magnet.Keys) p.magnet.Keys = {};
  return p.magnet;
}
const magnetSample = () => magnetKey(profile().magnet, magnetPerKey && selected !== null ? selected : 16);
function editMagnet(field, value) {
  const m = ensureMagnet();
  const ids = magnetPerKey ? [selected ?? 16] : state.keys.filter(k => k.id !== FN).map(k => k.id);
  for (const id of ids) setMagnetValue(m, id, field, value);
  save();
  showKeys();
}
function mmField(text, field, value, disabled, set) {
  const [min, max] = LIMITS[field];
  const num = el("input", { type: "number", min, max, step: 0.01, value: fmtMM(value), disabled });
  const slider = el("input", {
    type: "range", min, max, step: 0.01, value, disabled,
    oninput: e => { num.value = fmtMM(e.target.value); set(+e.target.value); },
  });
  num.onchange = e => {
    const v = clampMM(field, e.target.value);
    e.target.value = fmtMM(v);
    slider.value = v;
    set(v);
  };
  return el("label", { className: "row mmrow" }, el("span", {}, text),
    el("span", { className: "mm" }, slider, num, el("small", {}, "mm")));
}

function readMagnet(btn) {
  busy(btn, "Lendo…", async () => {
    const m = await go("ReadMagnet", state.board, slot);
    if (isProtected(profile())) setSnapPairs(m, []);
    profile().magnet = m;
    save();
    draw();
    toast("Valores magnéticos lidos do teclado.");
  });
}

function clearDepth() {
  $("keys").classList.remove("testing");
  for (const { el: e } of keys.values()) { e.style.removeProperty("--sink"); e.classList.remove("hot"); }
  $("tip").classList.remove("show");
}
async function startTest() {
  if (!status.connected) { toast("Conecte o teclado para testar as teclas."); return; }
  try {
    await go("StartMonitor", state.board);
    monitoring = true;
    $("keys").classList.add("testing");
    draw();
  } catch (e) {
    monitoring = false;
    fail(e);
  }
}
async function stopTest() {
  if (!monitoring) return;
  monitoring = false;
  clearDepth();
  try { await go("StopMonitor", state.board); } catch (e) { fail(e); }
  if (tab === "magnet") draw();
}

function magnetPanel() {
  const p = profile(), guard = isProtected(p);
  // A Valorant profile takes no native Snap Tap: drop pairs read from elsewhere.
  if (guard && p.magnet && snapPairs(p.magnet).length) {
    setSnapPairs(p.magnet, []);
    save();
  }
  // When the profile has no magnetic values yet and the keyboard is here, read
  // them once as the tab opens.
  const key = `${state.board}:${slot}`;
  if (status.connected && !p.magnet && !magnetFetched.has(key)) {
    magnetFetched.add(key);
    go("ReadMagnet", state.board, slot).then(m => {
      const cur = profile();
      if (cur.slot !== slot) return;
      if (isProtected(cur)) setSnapPairs(m, []);
      cur.magnet = m;
      save();
      if (tab === "magnet") draw();
    }, e => { magnetFetched.delete(key); fail(e); });
  }
  const first = state.keys.find(k => k.id !== FN)?.id ?? 0;
  if (magnetPerKey && selected === null) selected = first;
  const k = keys.get(selected)?.key;
  const v = magnetSample();
  const values = el("div", { className: "stack" },
    mmField("Acionamento", "Press", v.Press, false, x => editMagnet("Press", x)),
    mmField("Soltura", "Release", v.Release, false, x => editMagnet("Release", x)),
    toggle("Rapid Trigger", "Soltar e voltar a apertar sem passar pelo acionamento", v.RT, on => editMagnet("RT", on)),
    mmField("RT ao descer", "RTPress", v.RTPress, !v.RT, x => editMagnet("RTPress", x)),
    mmField("RT ao subir", "RTRelease", v.RTRelease, !v.RT, x => editMagnet("RTRelease", x)),
    mmField("Zona morta de cima", "TopDead", v.TopDead, false, x => editMagnet("TopDead", x)),
    mmField("Zona morta de baixo", "BottomDead", v.BottomDead, false, x => editMagnet("BottomDead", x)));

  const out = [head("Magnético", magnetPerKey ? (k ? k.name : "Escolha uma tecla no teclado") : "Todas as teclas"),
    seg([[false, "Todas as teclas"], [true, "Por tecla"]], magnetPerKey, on => {
      magnetPerKey = on;
      if (on && selected === null) selected = first;
      draw();
    }, { className: "seg wide" }),
    magnetPerKey && !k && el("p", { className: "hint" }, "Clique numa tecla do teclado 3D para ajustar só ela."),
    !status.connected && !p.magnet && el("p", { className: "note" }, "Conecte o teclado e use Ler do teclado para ver os valores dele."),
    values,
    el("div", { className: "chips" },
      button("Ler do teclado", e => readMagnet(e.currentTarget), { disabled: !status.connected }),
      button("Gravar no teclado", () => $("write").click(), { className: "btn primary" })),
    el("p", { className: "hint" }, "As mudanças ficam neste perfil e vão para o teclado em Gravar no teclado.")];

  const usable = state.keys.filter(x => x.hex && x.id !== FN);
  const opts = usable.map(x => [x.id, x.name]);
  const pairs = p.magnet ? snapPairs(p.magnet) : [];
  const set = f => { f(); setSnapPairs(ensureMagnet(p), pairs); save(); draw(); };
  out.push(el("div", {}, el("h3", {}, "Snap Tap nativo"),
    guard ? el("p", { className: "note" }, "Snap Tap no teclado não é permitido em perfis do Valorant")
      : [el("div", { className: "list" }, pairs.map((pair, i) => el("div", { className: "row" },
        select(opts, pair[0], v => set(() => pair[0] = +v), { "aria-label": "Primeira tecla" }),
        select(opts, pair[1], v => set(() => pair[1] = +v), { "aria-label": "Segunda tecla" }),
        button("×", () => set(() => pairs.splice(i, 1)), { title: "Remover", "aria-label": "Remover par" })))),
      el("div", { className: "chips", style: "margin-top:6px" }, button("Adicionar par", () => set(() => {
        pairs.push(pairs.some(x => x.includes(16)) ? [29, 31] : [16, 30]);
      }))),
      !p.magnet && el("p", { className: "hint" }, "Leia do teclado para ver os pares que já estão nele.")]));

  out.push(el("div", {}, el("h3", {}, "Testar teclas ao vivo"),
    el("div", { className: "chips" }, monitoring
      ? button("Parar teste", () => stopTest(), { className: "btn rec" })
      : button("Testar teclas ao vivo", () => startTest(), { disabled: !status.connected })),
    el("p", { className: "hint" }, monitoring ? "Aperte as teclas e veja a profundidade em mm." : "As teclas do desenho afundam conforme a profundidade real.")));
  return out;
}

/* Calibration wizard */

function calibDialog() {
  let d = $("calib");
  if (!d) {
    d = el("dialog", { id: "calib" });
    d.addEventListener("cancel", e => { e.preventDefault(); cancelCalib(); });
    document.body.append(d);
  }
  return d;
}
function renderCalib() {
  const d = calibDialog();
  const step = calibState?.step || 1;
  const started = !!calibState?.running;
  const text = !started ? "O assistente tem dois passos. Não calibre durante jogos."
    : step === 1 ? "Solte todas as teclas e espere. Lendo o mínimo…"
      : "Aperte cada tecla até o fundo, uma por uma. Depois clique em Concluir.";
  d.replaceChildren(
    el("h2", {}, "Calibrar teclas"),
    el("p", { className: "warn" }, "Não calibre durante jogos."),
    el("p", {}, text),
    el("div", {}, !started
      ? [button("Começar", () => beginCalib()), button("Cancelar", () => cancelCalib())]
      : step === 1 ? [button("Cancelar", () => cancelCalib())]
        : [button("Cancelar", () => cancelCalib()), button("Concluir", () => finishCalib(), { className: "btn primary" })]));
  if (!d.open) d.showModal();
}
async function calibSend(cmds) {
  for (const [step, start] of cmds) await go("Calibrate", state.board, step, start);
}
async function beginCalib() {
  if (!status.connected) { fail("Conecte o teclado para calibrar."); return; }
  try {
    const s = calibStart();
    calibState = s.state;
    await calibSend(s.commands);
    renderCalib();
    clearTimeout(calibTimer);
    calibTimer = setTimeout(async () => {
      if (!calibState?.running || calibState.step !== 1) return;
      try {
        const n = calibNext(calibState);
        calibState = n.state;
        await calibSend(n.commands);
        renderCalib();
      } catch (e) { fail(e); }
    }, 2000);
  } catch (e) { fail(e); }
}
async function finishCalib() {
  clearTimeout(calibTimer);
  try {
    const f = calibFinish(calibState);
    calibState = f.state;
    await calibSend(f.commands);
    calibDialog().close();
    toast("Teclas calibradas.");
  } catch (e) { fail(e); }
}
async function cancelCalib() {
  clearTimeout(calibTimer);
  try {
    const c = calibCancel(calibState || { active: null });
    calibState = c.state;
    await calibSend(c.commands);
  } catch (e) { fail(e); }
  calibState = null;
  calibDialog().close();
}

function editSteps(f) {
  const m = macro(macroID);
  f(m.steps);
  if (m.steps.length > 63) { m.steps.length = 63; toast("O teclado aceita até 63 ações por macro."); }
  save();
  draw();
}
function stopRecording() {
  capture = null;
  draw();
}
function recordMacro() {
  const steps = macro(macroID).steps = [];
  let last = 0;
  capture = (e, down) => {
    const hex = mouseHex(e) || hexOf(e.code), now = performance.now();
    if (!hex || !down && !steps.some(s => s.hex === hex)) return;
    if (steps.length) steps.at(-1).delay = Math.min(Math.round(now - last), 60000);
    last = now;
    steps.push({ hex, down, delay: 20 });
    if (steps.length >= 63) { toast("O teclado aceita até 63 ações por macro."); capture = null; }
    save();
    draw();
  };
  draw();
}
function macroPanel() {
  const m = macro(macroID);
  if (!m) return [head("Macros", "Sequências que ficam gravadas no teclado"),
    el("div", { className: "list" }, cfg.macros.map(x => el("button", { className: "item", onclick: () => { macroID = x.id; draw(true); } }, x.name, el("span", {}, x.steps.length + " ações")))),
    el("div", {}, button("Criar macro", () => {
      macroID = crypto.randomUUID();
      cfg.macros.push({ id: macroID, name: "Nova macro", repeat: 1, times: 1, steps: [] });
      save(); draw(true);
    }, { disabled: isFun60() && cfg.macros.length >= 16 }),
      isFun60() && cfg.macros.length >= 16 && el("p", { className: "hint", style: "margin-top:6px" }, "O FUN60 guarda até 16 macros"))];
  const remove = async () => {
    if (!await ask(`Apagar a macro "${m.name}"? As teclas que usam ela voltam à função original.`, "Apagar")) return;
    for (const p of cfg.profiles) for (const map of [p.keys, p.fn]) for (const id in map) if (map[id] === "macro:" + m.id) delete map[id];
    cfg.macros = cfg.macros.filter(x => x !== m);
    macroID = null;
    save(); draw(true);
  };
  return [head("Macro", "", button("Voltar", () => { capture = null; macroID = null; draw(true); })),
    el("input", { value: m.name, "aria-label": "Nome da macro", maxLength: 30, oninput: e => { m.name = e.target.value || "Macro"; save(); } }),
    el("div", {}, el("h3", {}, "Repetição"), seg([[1, "Vezes"], [2, "Enquanto segura"], [3, "Liga e desliga"]], m.repeat, v => { m.repeat = v; save(); draw(); }, { className: "seg wide" })),
    m.repeat === 1 && row("Quantas vezes", "", el("input", { type: "number", min: 1, max: 255, value: m.times, onchange: e => { m.times = e.target.value = Math.min(Math.max(+e.target.value || 1, 1), 255); save(); } })),
    el("div", { className: "chips" }, capture ? button("Parar gravação", stopRecording, { className: "btn rec" }) : button("Gravar pelo teclado", recordMacro),
      button("Clique do mouse", () => editSteps(s => s.push({ hex: "01010001", down: true, delay: 20 }, { hex: "01010001", down: false, delay: 20 })), { disabled: !!capture })),
    el("div", { className: "steps" }, m.steps.map((s, i) => el("div", { className: "row" }, el("span", {}, (s.down ? "Aperta " : "Solta ") + describe(s.hex)),
      el("input", { type: "number", min: 0, max: 60000, value: s.delay, "aria-label": "Espera em ms", title: "Espera em ms", onchange: e => { s.delay = e.target.value = Math.min(Math.max(Math.round(+e.target.value) || 0, 0), 60000); save(); } }), "ms",
      button("×", () => editSteps(x => x.splice(i, 1)), { title: "Remover", "aria-label": "Remover ação" })))),
    !m.steps.length && !capture && el("p", { className: "hint" }, "Grave pelo teclado, clique nas teclas da tela ou clique com o mouse, na ordem."),
    el("p", { className: "hint" }, "Para usar, escolha a macro na função de uma tecla."),
    el("div", {}, button("Apagar macro", remove, { className: "btn danger" }))];
}

function autoPanel() {
  const p = profile(), a = p.auto;
  if (isProtected(p)) return [head("Automações"), el("p", { className: "note" }, "Desativadas neste perfil, que é do Valorant.")];
  const opts = state.keys.filter(k => k.hex).map(k => [k.id, k.name]);
  const others = [...Object.keys(a.hold).map(id => [+id, "Segurar: " + keys.get(a.hold[id]).key.name]), ...a.lock.map(id => [id, "Trava com um toque"])];
  const set = f => v => { f(v); save(); draw(); };
  return [head("Automações", "Funcionam com o app aberto e este perfil ativo"),
    status.blocked && el("p", { className: "note" }, "O Valorant está aberto. Tudo aqui está desativado até ele fechar."),
    el("div", {}, el("h3", {}, "Snap Tap"), seg([[0, "Desligado"], [1, "Última"], [2, "Primeira"], [3, "Nenhuma"]], a.snap, set(v => a.snap = v), { className: "seg wide" }),
      el("p", { className: "hint", style: "margin-top:6px" }, "Qual tecla vale quando as duas estão apertadas.")),
    toggle("Counter-strafe", "Ao soltar, toca a tecla oposta", a.strafeMs > 0, set(on => a.strafeMs = on ? 50 : 0)),
    a.strafeMs > 0 && row("Duração do toque", "", el("span", {}, el("input", { type: "number", min: 10, max: 500, value: a.strafeMs, onchange: e => { a.strafeMs = e.target.value = Math.min(Math.max(Math.round(+e.target.value) || 50, 10), 500); save(); } }), " ms")),
    el("div", { className: "stack" }, el("h3", { style: "margin:0" }, "Teclas opostas"), a.pairs.map((pair, i) => el("div", { className: "row" },
      select(opts, pair[0], set(v => pair[0] = +v), { "aria-label": "Primeira tecla" }), select(opts, pair[1], set(v => pair[1] = +v), { "aria-label": "Segunda tecla" }),
      button("×", set(() => a.pairs.splice(i, 1)), { title: "Remover", "aria-label": "Remover par" }))),
      el("div", {}, button("Adicionar par", set(() => a.pairs.push(a.pairs.some(x => x.includes(16)) ? [29, 31] : [16, 30])), { disabled: a.pairs.length > 3 }))),
    el("div", {}, el("h3", {}, "Segurar e travar"), others.length
      ? el("div", { className: "list" }, others.map(([id, text]) => el("button", { className: "item", onclick: () => { tab = "keys"; selected = id; fn = false; draw(true); } }, keys.get(id).key.name, el("span", {}, text))))
      : el("p", { className: "hint" }, "Nenhuma. Clique em uma tecla para configurar.")),
    Object.keys(a.hold).length > 0 && row("Tempo para valer como segurar", "", el("span", {}, el("input", { type: "number", min: 50, max: 2000, value: a.holdMs, onchange: e => { a.holdMs = e.target.value = Math.min(Math.max(Math.round(+e.target.value) || 200, 50), 2000); save(); } }), " ms")),
    el("p", { className: "note" }, "Desligue antes de jogar CS2 online: os servidores oficiais expulsam quem usa Snap Tap.")];
}

let programs = null;
// Reads the state again after an import replaced the profile.
async function reload() {
  const keep = slot;
  const next = await go("State");
  state = next;
  ({ config: cfg, status } = next);
  slot = cfg.profiles.some(p => p.slot === keep) ? keep : status.active;
  selected = null; fn = false; macroID = null; info = null; programs = null; options = null; optionsBoard = null; optionsLoading = false;
  magnetFetched.clear();
  build();
  boardLook();
  look();
  draw(true);
}
function gamesPanel() {
  const p = profile();
  const add = exe => {
    programs = null;
    if (exe && !p.games.includes(exe)) {
      for (const x of cfg.profiles) x.games = x.games.filter(g => g !== exe);
      p.games.push(exe);
      if (isProtected(p)) for (const map of [p.keys, p.fn]) for (const id in map) if (map[id].startsWith("macro:")) delete map[id];
      save();
    }
    draw();
  };
  const remove = async () => {
    if (!await ask(`Apagar o perfil "${p.name}" deste app? O que está gravado no teclado continua lá.`, "Apagar")) return;
    cfg.profiles = cfg.profiles.filter(x => x !== p);
    slot = 0;
    save(); draw(true);
  };
  const exportProfile = e => busy(e.currentTarget, "Salvando…", async () => {
    const path = await go("ExportProfile", state.board, slot);
    if (path) toast("Perfil exportado.");
  });
  const importProfile = async () => {
    if (!await ask(`Importar um arquivo para o perfil "${p.name}"?\n\nIsso substitui as teclas, a luz e as automações deste perfil. As macros que o arquivo usa entram junto.`, "Importar")) return;
    try {
      await go("ImportProfile", state.board, slot);
      await reload();
      toast("Perfil importado.");
    } catch (e) { fail(e); }
  };
  return [head("Perfil e jogos", "O perfil entra sozinho quando um destes jogos está na frente"),
    el("input", { value: p.name, "aria-label": "Nome do perfil", maxLength: 24, oninput: e => { p.name = e.target.value || "Perfil"; save(); showScope(); } }),
    el("div", { className: "list" }, p.games.map(g => el("div", { className: "row" }, el("span", {}, g), button("Remover", () => { p.games = p.games.filter(x => x !== g); save(); draw(); })))),
    programs ? el("div", {}, el("h3", {}, "Programas abertos"), el("div", { className: "list" }, programs.map(x => el("button", { className: "item", onclick: () => add(x) }, x))),
      !programs.length && el("p", { className: "hint" }, "Abra o jogo e tente de novo, ou procure o arquivo."))
      : null,
    el("div", { className: "chips" }, button("Adicionar jogo aberto", () => go("Programs").then(x => { programs = x; draw(); }, fail)), button("Procurar arquivo", () => go("PickProgram").then(add, fail))),
    el("div", {}, el("h3", {}, "Perfil em arquivo"),
      el("p", { className: "hint", style: "margin-bottom:8px" }, "Leva o perfil para outro PC ou guarda uma cópia."),
      el("div", { className: "chips" }, button("Exportar este perfil", exportProfile), button("Importar para este perfil", importProfile))),
    !(cfg.written || []).includes(slot) && p.games.length > 0 && el("p", { className: "note" }, "Grave este perfil no teclado para ele entrar sozinho."),
    slot > 0 && el("div", {}, button("Apagar perfil", remove, { className: "btn danger" }))];
}

const OPTION_DEFAULTS = { Polling: 8000, Debounce: 0, RTStab: 0, AntiMistouch: false, WASDSwap: false };
// Reads the FUN60 performance settings once per keyboard, when Ajustes opens.
function ensureOptions() {
  if (!isFun60()) return;
  if (optionsBoard !== state.board) {
    optionsBoard = state.board;
    options = null;
    optionsLoading = false;
  }
  if (optionsLoading || !status.connected || options) return;
  optionsLoading = true;
  go("ReadOptions", state.board).then(o => {
    options = { ...OPTION_DEFAULTS, ...o };
    optionsLoading = false;
    if (tab === "device") draw();
  }, e => {
    options = { ...OPTION_DEFAULTS };
    optionsLoading = false;
    fail(e);
  });
}

function devicePanel() {
  if (!info) go("Device", state.board).then(x => info = x, e => info = { error: String(e?.message || e) }).then(() => { if (tab === "device") draw(); info = info; });
  const model = state.board === "sk61" ? "SK61 RGB" : "FUN60 Pro";
  const setLook = () => go("SetLook", cfg.dark, cfg.still).catch(fail); // every keyboard keeps the same theme
  const restore = async () => {
    const text = isFun60()
      ? `Voltar o perfil ${slot} do FUN60 ao original?\n\nVolta o perfil ao que estava no teclado antes da primeira gravação, pela cópia que o app guardou. As configurações deste app não mudam.`
      : `Voltar o perfil ${slot ? slot : "base"} do teclado ao original?\n\nAs teclas voltam à função de fábrica, as macros saem e a luz fica branca. As configurações deste app não mudam.`;
    if (!await ask(text, "Voltar ao original")) return;
    const board = state.board, target = slot;
    go("Restore", board, target).then(() => {
      forgetStored(target, board);
      cfg.written = (cfg.written || []).filter(s => s !== target);
      draw();
      toast("Perfil do teclado restaurado.");
    }, fail);
  };
  let performance = null;
  if (isFun60()) {
    ensureOptions();
    const o = options || { ...OPTION_DEFAULTS };
    const apply = e => busy(e.currentTarget, "Aplicando…", async () => {
      await go("WriteOptions", state.board, o);
      toast("Ajustes aplicados no teclado.");
    });
    performance = el("div", {}, el("h3", {}, "Desempenho"),
      row("Polling", "", select([[8000, "8000 Hz"], [4000, "4000 Hz"], [2000, "2000 Hz"], [1000, "1000 Hz"], [500, "500 Hz"], [250, "250 Hz"], [125, "125 Hz"]],
        String(o.Polling), v => o.Polling = +v)),
      row("Debounce", "", el("span", {}, el("input", {
        type: "number", min: 0, max: 255, value: o.Debounce,
        onchange: e => { o.Debounce = e.target.value = Math.min(Math.max(Math.round(+e.target.value) || 0, 0), 255); },
      }), " ms")),
      range("RT Stab", "Estabiliza o Rapid Trigger", 0, 5, 1, o.RTStab, v => o.RTStab = v),
      toggle("Antitoque acidental", "", o.AntiMistouch, on => o.AntiMistouch = on),
      toggle("Trocar WASD e setas", "", o.WASDSwap, on => o.WASDSwap = on),
      el("p", { className: "hint", style: "margin-top:6px" }, "Estes ajustes valem para o teclado todo, não só para este perfil."),
      el("div", { className: "chips", style: "margin-top:8px" }, button("Aplicar no teclado", apply, { disabled: !status.connected })));
  }
  return [head("Ajustes"),
    el("div", { className: "stack" },
      toggle("Animações", "", !cfg.still, on => { cfg.still = !on; look(); save(); setLook(); animate(); }),
      toggle("Tema escuro", "", cfg.dark, on => { cfg.dark = on; look(); save(); setLook(); }),
      toggle("Iniciar com o Windows", "", state.autostart, on => go("SetAutostart", on).then(() => state.autostart = on, e => { fail(e); draw(); }))),
    el("div", {}, el("h3", {}, "Teclado"), el("p", { className: "hint" }, !info ? "Lendo…" : info.error ? info.error : `${model}, firmware ${info.firmware}`)),
    performance,
    isFun60() && el("div", {}, el("h3", {}, "Calibrar teclas"),
      el("p", { className: "hint", style: "margin-bottom:8px" }, "Um assistente em dois passos: soltar todas as teclas e depois apertar cada uma até o fundo."),
      button("Calibrar teclas", () => { calibState = null; renderCalib(); }, { disabled: !status.connected })),
    el("div", {}, el("h3", {}, "Voltar ao original"),
      el("p", { className: "hint", style: "margin-bottom:8px" }, isFun60()
        ? "Volta o perfil ao que estava no teclado antes da primeira gravação, pela cópia que o app guardou."
        : "Vale para o perfil selecionado. Fn + Esc + Q no teclado apaga todos."),
      button("Restaurar no teclado", restore, { className: "btn danger" }))];
}
const PANELS = { keys: keyPanel, magnet: magnetPanel, light: lightPanel, macros: macroPanel, auto: autoPanel, games: gamesPanel, device: devicePanel };

/* Drawing */

function showStatus() {
  $("status").textContent = !status.connected ? "Teclado desconectado" : status.blocked ? "Valorant aberto: automações desativadas"
    : pending() ? "Alterações ainda não gravadas no teclado" : "";
}
function showBoard() {
  const name = boardName();
  $("title").textContent = name;
  document.title = name;
  $("boards").replaceChildren(...(state.boards || []).map(b => el("button", {
    "aria-pressed": b.id === state.board,
    title: b.name + (b.connected ? ": conectado" : ": desconectado"),
    onclick: () => switchBoard(b.id),
  }, b.name, el("span", { className: "dot" + (b.connected ? " on" : ""), "aria-hidden": "true" }))));
}
// The FUN60 Pro the owner has is all white; the SK61 stays black.
const boardLook = () => $("board").classList.toggle("white", isFun60());
let switching = false;
async function switchBoard(id) {
  if (switching || id === state.board) return;
  switching = true;
  monitoring = false;
  clearDepth();
  options = null; optionsBoard = null; optionsLoading = false; magnetPerKey = false;
  try {
    try { await flush(); } catch (e) { fail(e); return; } // save the board being left first
    const before = cfg; // theme and animations belong to the app, not to one keyboard
    const next = await go("SelectBoard", id);
    state = next;
    ({ config: cfg, status } = next);
    const lookChanged = cfg.dark !== before.dark || cfg.still !== before.still;
    cfg.dark = before.dark;
    cfg.still = before.still;
    slot = status.active;
    selected = null; fn = false; macroID = null; info = null; programs = null; capture = null; query = "";
    if (lookChanged) save(); // keep the new keyboard's file in step with the window
    boardLook();
    look();
    build(); // the keys change place between keyboards
    draw(true);
  } catch (e) {
    fail(e);
  } finally {
    switching = false;
  }
}
function showScope() {
  const free = [...Array(SLOTS).keys()].find(s => !cfg.profiles.some(p => p.slot === s));
  $("scope").replaceChildren(...[...cfg.profiles].sort((a, b) => a.slot - b.slot).map(p => el("button", {
    "aria-pressed": p.slot === slot, className: status.active === p.slot && (cfg.written || []).includes(p.slot) ? "on" : "", title: status.active === p.slot ? "Perfil ativo" : "",
    onclick() { const from = slot; slot = p.slot; selected = null; programs = null; if (!slot) fn = false; draw(true); if (from !== slot) ripple(slot > from ? 28 : 40, 1000); },
  }, p.name)), free === undefined ? "" : el("button", {
    onclick() {
      const colors = Object.fromEntries(state.keys.map(k => [k.id, "#ffffff"]));
      cfg.profiles.push({ slot: free, name: "Novo perfil", games: [], keys: {}, fn: {}, light: { effect: "static", colors, brightness: 100, speed: 3 },
        auto: { snap: 0, pairs: [[29, 31]], strafeMs: 0, hold: {}, holdMs: 200, lock: [] } });
      slot = free; tab = "games"; selected = null;
      save(); draw(true);
    },
  }, "+ Novo perfil"));
}
function look() {
  root.classList.toggle("dark", cfg.dark);
  root.classList.toggle("still", cfg.still);
}
const focusable = () => [...$("panel").querySelectorAll("button, input, select")];

function draw(fresh = false) {
  if (!tabs().some(([id]) => id === tab)) tab = "keys";
  if (tab !== "magnet" && monitoring) stopTest();
  const panel = $("panel"), top = panel.scrollTop, focus = focusable().indexOf(document.activeElement);
  $("rail").replaceChildren(...tabs().map(([id, name]) => el("button", { role: "tab", "aria-selected": tab === id, title: name, onclick() {
    capture = null; tab = id; selected = null; info = null; programs = null; fn = false; magnetPerKey = false; draw(true);
  } }, icon(id), el("span", {}, name))));
  showBoard();
  showScope();
  showStatus();
  $("layer").replaceWith(Object.assign(seg([[false, "Normal"], [true, "Com Fn"]], fn, v => { fn = v; draw(true); }), { id: "layer", hidden: tab !== "keys" }));
  $("layer").style.display = tab === "keys" ? "" : "none";
  const second = $("layer").lastChild;
  second.disabled = slot === 0;
  second.title = slot === 0 ? "O perfil base não permite mudar as combinações com Fn" : "";
  panel.replaceChildren(...PANELS[tab]().filter(Boolean));
  panel.scrollTop = fresh ? 0 : top;
  if (fresh) { panel.classList.remove("enter"); void panel.offsetWidth; panel.classList.add("enter"); }
  else if (focus >= 0) focusable()[focus]?.focus({ preventScroll: true });
  showKeys();
}

async function busy(btn, text, work) {
  const label = btn.textContent;
  btn.disabled = true;
  btn.textContent = text;
  try { await work(); } catch (e) { fail(e); }
  btn.disabled = false;
  btn.textContent = label;
}
$("write").onclick = async e => {
  const btn = e.currentTarget, target = slot, name = profile().name;
  const where = isFun60() ? `no perfil ${target} do FUN60` : target ? `no perfil ${target} do teclado` : "no perfil base do teclado";
  const text = isFun60()
    ? `Gravar "${name}" ${where}?\n\nAntes de gravar, o app guarda uma cópia do que está no teclado. Feche a aba do driver da MonsGeek, se estiver aberta.`
    : `Gravar "${name}" ${where}?\n\nIsso substitui o que está gravado nele hoje. O teclado não permite copiar antes.`;
  if (!(cfg.written || []).includes(target) && !await ask(text, "Gravar")) return;
  busy(btn, "Gravando…", async () => {
    await flush();
    const board = state.board, key = storedKey(target), now = stored(target);
    await go("Write", board, target);
    localStorage[key] = now;
    if (board !== state.board) return; // the window moved to the other keyboard
    cfg.written = [...new Set([...(cfg.written || []), target])];
    status.active = target;
    draw();
    ripple(57, 1000);
    toast("Gravado no teclado. Já está valendo.");
  });
};
$("use").onclick = e => busy(e.currentTarget, "Ativando…", async () => {
  const board = state.board, target = slot;
  await go("Use", board, target);
  if (board !== state.board) return;
  status.active = target;
  draw();
});

state = await go("State");
({ config: cfg, status } = state);
slot = status.active;
look();
boardLook();
build();
bindKeys();
draw(true);
Events.On("status", e => {
  const s = Array.isArray(e.data) ? e.data[0] : e.data, was = status;
  status = s;
  const known = state.boards?.find(b => b.id === state.board);
  if (known) known.connected = s.connected;
  showStatus();
  showBoard();
  showScope();
  if (!s.connected && monitoring) stopTest();
  if (was.connected !== s.connected) {
    options = null;
    optionsLoading = false;
    if (["device", "magnet"].includes(tab)) draw();
  }
  if (tab === "auto" && was.blocked !== s.blocked) draw();
});
Events.On("depth", e => {
  if (!monitoring) return;
  const d = Array.isArray(e.data) ? e.data[0] : e.data;
  const entry = d && keys.get(d.key);
  if (!entry) return;
  entry.el.style.setProperty("--sink", depthRatio(d.mm).toFixed(3));
  entry.el.classList.add("hot");
  placeTip(entry.key.id, el("b", {}, entry.key.name), el("span", {}, fmtMM(d.mm) + " mm"));
});
// Hiding the window or leaving the tab turns the live test off, so the
// keyboard never keeps sending depth reports in the background.
document.addEventListener("visibilitychange", () => { if (document.hidden && monitoring) stopTest(); });
addEventListener("pagehide", () => { if (monitoring) stopTest(); });
Events.On("boards", e => {
  const raw = Array.isArray(e.data) ? e.data : [], list = Array.isArray(raw[0]) ? raw[0] : raw;
  if (!list.length || !list.every(b => b && typeof b.id === "string")) return;
  state.boards = list;
  showBoard();
});
