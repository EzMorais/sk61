import { Call, Events } from "/wails/runtime.js";

const go = (method, ...args) => Call.ByName("main.App." + method, ...args);
const $ = id => document.getElementById(id);
const root = document.documentElement;

const FN = 62, DISABLED = "02000000", SLOTS = 4;
const COLORS = [["Branco", "#ffffff"], ["Vermelho", "#ff3347"], ["Laranja", "#ff8a1f"], ["Amarelo", "#ffd21f"],
  ["Verde", "#25e07a"], ["Ciano", "#1fd8ff"], ["Azul", "#2f7bff"], ["Roxo", "#9a4dff"], ["Rosa", "#ff4db8"]];
const EFFECTS = [["static", "Fixa"], ["breath", "Respiração"], ["cycle", "Ciclo"], ["wave", "Onda"], ["off", "Apagada"]];
const ICONS = {
  keys: "M10 8h.01M12 12h.01M14 8h.01M16 12h.01M18 8h.01M6 8h.01M7 16h10M8 12h.01M4 4h16a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z",
  light: "M12 2C6.5 2 2 6.500 2 12s4.500 10 10 10c.9 0 1.600-.7 1.600-1.700 0-.4-.2-.8-.4-1.100-.3-.3-.4-.7-.4-1.100a1.600 1.600 0 0 1 1.600-1.700h2c3 0 5.600-2.500 5.600-5.500C22 6 17.500 2 12 2zM13.500 6.500h.01M17.500 10.500h.01M8.500 7.500h.01M6.500 12.500h.01",
  macros: "M6 3l14 9-14 9z",
  auto: "M12 14l4-4M3.300 19a10 10 0 1 1 17.400 0",
  games: "M6 11h4M8 9v4M15 12h.01M18 10h.01M17.300 5H6.700a4 4 0 0 0-4 3.600L2 16a3 3 0 0 0 5.200 2L9 16h6l1.800 2a3 3 0 0 0 5.200-2l-.7-7.400a4 4 0 0 0-4-3.600z",
  device: "M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6",
};
const TABS = [["keys", "Teclas"], ["light", "Iluminação"], ["macros", "Macros"], ["auto", "Automações"], ["games", "Jogos"], ["device", "Ajustes"]];

let state, cfg, status;
let slot = 0, tab = "keys", selected = null, fn = false, color = COLORS[1][1], macroID = null, query = "";
let capture = null; // gets every key event while a shortcut or macro is being recorded
let info = null;
const keys = new Map(); // key ID -> { key, el, cap, led, face }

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
    const e = el("button", { className: "key", style: `--x:${k.x};--y:${k.y};--w:${k.w}`, onclick: () => choose(k.id) }, led, cap);
    e.dataset.id = k.id;
    keys.set(k.id, { key: k, el: e, cap, led, face });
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

// The key under the pointer rises, and its neighbors follow it a little.
function hover(id) {
  const at = id === null ? null : keys.get(id).key;
  for (const k of keys.values()) {
    const near = at ? Math.max(0, 1 - distance(at, k.key) / 150) : 0;
    k.el.style.setProperty("--lift", !at ? 0 : k.key.id === id ? 1 : (near * near * .55).toFixed(3));
  }
  const tip = $("tip");
  tip.classList.toggle("show", !!at);
  if (!at) return;
  const act = id === FN ? null : actions()[id];
  tip.replaceChildren(el("b", {}, at.name), act ? el("span", {}, (fn ? "Fn: " : "") + describe(act)) : "");
  const stage = $("stage").getBoundingClientRect(), r = keys.get(id).el.getBoundingClientRect(), w = tip.offsetWidth;
  const x = Math.min(Math.max(r.left + r.width / 2 - w / 2 - stage.left, 6), stage.width - w - 6);
  tip.style.transform = `translate(${x}px, ${Math.max(r.top - stage.top - tip.offsetHeight - r.height * .45, 4)}px)`;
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
  const total = [0, 0, 0];
  for (const { key: k, el: e, face } of keys.values()) {
    const c = l.effect === "off" ? "#000000" : dim(l.colors[k.id] || "#000000", l.brightness);
    e.style.setProperty("--c", c);
    [1, 3, 5].forEach((at, i) => total[i] += parseInt(c.slice(at, at + 2), 16));
    const normal = p.keys[k.id], second = p.fn[k.id], act = fn ? second : normal;
    const top = fn ? (second ? short(second) : k.sub || k.cap) : normal ? short(normal) : k.cap;
    const low = fn ? (k.sub || second ? k.cap : "") : second ? short(second) : k.sub;
    face.replaceChildren(top, low ? el("i", {}, low) : "");
    face.classList.toggle("small", top.length > 2);
    e.classList.toggle("changed", !!act || !fn && (!!auto.hold[k.id] || auto.lock.includes(k.id)));
    e.classList.toggle("dead", act === DISABLED);
    e.setAttribute("aria-pressed", tab === "keys" && selected === k.id);
    e.setAttribute("aria-label", k.name + (act ? ": " + describe(act) : ""));
  }
  const n = keys.size;
  document.querySelector(".aura").style.setProperty("--c", ["cycle", "wave"].includes(l.effect) ? "#5a5cff" : `rgb(${total.map(v => Math.round(v / n)).join(" ")})`);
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
  const { effect, speed, brightness } = profile().light, box = $("keys");
  const live = ["breath", "cycle", "wave"].includes(effect), period = (effect === "breath" ? 12000 : 18000) / speed;
  frame = clearInterval(frame);
  box.classList.toggle("live", live);
  box.style.removeProperty("--glow");
  if (!live) return;
  const step = () => {
    if (document.hidden || frame && !document.hasFocus()) return;
    const t = cfg.still ? 0 : performance.now() / period % 1;
    if (effect === "breath") return box.style.setProperty("--glow", (.54 + .46 * Math.cos(t * 2 * Math.PI)).toFixed(2));
    for (const { key: k, el: e } of keys.values()) e.style.setProperty("--c", dim(hue((t + (effect === "wave" ? center(k)[0] / 867 : 0)) % 1 * 360), brightness));
  };
  step();
  if (!cfg.still) frame = setInterval(step, 70);
}

function choose(id) {
  if (tab === "light") return;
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
  const l = profile().light, perKey = ["static", "breath"].includes(l.effect);
  const fill = ids => { for (const id of ids) l.colors[id] = color; save(); draw(); };
  const change = f => v => { f(v); save(); showKeys(); };
  return [head("Iluminação"),
    el("div", {}, el("h3", {}, "Efeito"), seg(EFFECTS, l.effect, v => { l.effect = v; save(); draw(); }, { className: "seg wide" })),
    isFun60() && l.effect === "breath" && el("p", { className: "hint" }, "No FUN60 a respiração usa uma cor só: a mais usada no perfil"),
    perKey && el("div", {}, el("h3", {}, "Cor"), swatches(color, c => { color = c; draw(); }), el("p", { className: "hint", style: "margin-top:8px" }, "Clique nas teclas ou arraste para pintar.")),
    perKey && el("div", {}, el("h3", {}, "Pintar de uma vez"), el("div", { className: "chips" },
      button("Tudo", () => fill([...keys.keys()])), button("WASD", () => fill([16, 29, 30, 31])), button("Números", () => fill([1, 2, 3, 4, 5, 6, 7, 8, 9, 10])),
      button("Modificadores", () => fill([14, 28, 41, 52, 53, 54, 55, 59, 60, 61, 62])))),
    l.effect !== "off" && range("Brilho", "", 10, 100, 10, l.brightness, change(v => l.brightness = v)),
    !["static", "off"].includes(l.effect) && range("Velocidade", "", 1, 5, 1, l.speed, change(v => l.speed = v))];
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
  return [head("Perfil e jogos", "O perfil entra sozinho quando um destes jogos está na frente"),
    el("input", { value: p.name, "aria-label": "Nome do perfil", maxLength: 24, oninput: e => { p.name = e.target.value || "Perfil"; save(); showScope(); } }),
    el("div", { className: "list" }, p.games.map(g => el("div", { className: "row" }, el("span", {}, g), button("Remover", () => { p.games = p.games.filter(x => x !== g); save(); draw(); })))),
    programs ? el("div", {}, el("h3", {}, "Programas abertos"), el("div", { className: "list" }, programs.map(x => el("button", { className: "item", onclick: () => add(x) }, x))),
      !programs.length && el("p", { className: "hint" }, "Abra o jogo e tente de novo, ou procure o arquivo."))
      : null,
    el("div", { className: "chips" }, button("Adicionar jogo aberto", () => go("Programs").then(x => { programs = x; draw(); }, fail)), button("Procurar arquivo", () => go("PickProgram").then(add, fail))),
    !(cfg.written || []).includes(slot) && p.games.length > 0 && el("p", { className: "note" }, "Grave este perfil no teclado para ele entrar sozinho."),
    slot > 0 && el("div", {}, button("Apagar perfil", remove, { className: "btn danger" }))];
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
  return [head("Ajustes"),
    el("div", { className: "stack" },
      toggle("Animações", "", !cfg.still, on => { cfg.still = !on; look(); save(); setLook(); animate(); }),
      toggle("Tema escuro", "", cfg.dark, on => { cfg.dark = on; look(); save(); setLook(); }),
      toggle("Iniciar com o Windows", "", state.autostart, on => go("SetAutostart", on).then(() => state.autostart = on, e => { fail(e); draw(); }))),
    el("div", {}, el("h3", {}, "Teclado"), el("p", { className: "hint" }, !info ? "Lendo…" : info.error ? info.error : `${model}, firmware ${info.firmware}`)),
    el("div", {}, el("h3", {}, "Voltar ao original"),
      el("p", { className: "hint", style: "margin-bottom:8px" }, isFun60()
        ? "Volta o perfil ao que estava no teclado antes da primeira gravação, pela cópia que o app guardou."
        : "Vale para o perfil selecionado. Fn + Esc + Q no teclado apaga todos."),
      button("Restaurar no teclado", restore, { className: "btn danger" }))];
}
const PANELS = { keys: keyPanel, light: lightPanel, macros: macroPanel, auto: autoPanel, games: gamesPanel, device: devicePanel };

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
  const panel = $("panel"), top = panel.scrollTop, focus = focusable().indexOf(document.activeElement);
  $("rail").replaceChildren(...TABS.map(([id, name]) => el("button", { role: "tab", "aria-selected": tab === id, title: name, onclick() {
    capture = null; tab = id; selected = null; info = null; programs = null; fn = false; draw(true);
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
  if (tab === "auto" && was.blocked !== s.blocked) draw();
});
Events.On("boards", e => {
  const raw = Array.isArray(e.data) ? e.data : [], list = Array.isArray(raw[0]) ? raw[0] : raw;
  if (!list.length || !list.every(b => b && typeof b.id === "string")) return;
  state.boards = list;
  showBoard();
});
