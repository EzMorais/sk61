// Pure rules of the screen: distances, light effects, calibration and the
// Snap Tap pairs. No DOM here, so node:test can check every rule.

export const TRAVEL = 3.3; // millimetres of the FUN60 key travel
export const STEP = 0.01; // the keyboard works in hundredths of a millimetre

// The limits of each magnetic field, in millimetres.
export const LIMITS = {
  Press: [0.01, TRAVEL],
  Release: [0.01, TRAVEL],
  RTPress: [0.01, 2],
  RTRelease: [0.01, 2],
  BottomDead: [0, 1],
  TopDead: [0, 1],
};

// The defaults the screen shows for a key the keyboard has not been asked about.
export const DEFAULT_KEY = {
  Press: 0.1, Release: 0.1, RTPress: 0.1, RTRelease: 0.1,
  BottomDead: 0, TopDead: 0, RT: false, Mode: 0, Partner: -1,
};

const round = v => Math.round((v + Number.EPSILON) * 100) / 100;

// Rounds to the 0.01 mm step and keeps the value inside the field's limits.
export function clampMM(field, value) {
  const [lo, hi] = LIMITS[field] || [0, TRAVEL];
  const n = Number(value);
  if (!Number.isFinite(n)) return lo;
  return Math.min(hi, Math.max(lo, round(n)));
}

export const fmtMM = mm => Number(mm).toFixed(2);

// The share of the key travel, 0 to 1, for the live key test.
export function depthRatio(mm) {
  const n = Number(mm);
  if (!Number.isFinite(n)) return 0;
  return Math.min(1, Math.max(0, n / TRAVEL));
}

// --- Light effects -----------------------------------------------------------

const SK61_EFFECTS = [
  ["static", "Fixa"], ["breath", "Respiração"], ["cycle", "Ciclo"], ["wave", "Onda"], ["off", "Apagada"],
];

// The native FUN60 effects, in the official driver's order. Music and screen
// need a continuous stream from the PC and stay out for now.
const FUN60_EFFECTS = [
  ["static", "Fixa (cores por tecla)"],
  ["constante", "Constante"],
  ["breath", "Respiração"],
  ["cycle", "Neon"],
  ["wave", "Onda"],
  ["ripple", "Ripple"],
  ["gotas", "Gotas"],
  ["cobra", "Cobra"],
  ["ao toque", "Ao toque"],
  ["convergir", "Convergir"],
  ["senoide", "Senoide"],
  ["caleidoscopio", "Caleidoscópio"],
  ["linhas", "Linhas"],
  ["laser", "Laser"],
  ["circulos", "Círculos"],
  ["arco-iris", "Arco-íris"],
  ["chuva", "Chuva"],
  ["meteoro", "Meteoro"],
  ["ao toque apagando", "Ao toque apagando"],
  ["trem", "Trem"],
  ["fogos", "Fogos"],
  ["off", "Apagada"],
];

export function effects(board) {
  return (board === "fun60pro" ? FUN60_EFFECTS : SK61_EFFECTS).map(([id, label]) => [id, label]);
}

// A single-colour effect takes the Colour control.
const SINGLE_COLOR = new Set([
  "constante", "ripple", "gotas", "cobra", "ao toque", "convergir", "senoide",
  "caleidoscopio", "linhas", "laser", "circulos", "chuva", "meteoro",
  "ao toque apagando", "trem", "fogos",
]);

// The native effects that run with direction and dazzle.
const NATIVE = new Set(FUN60_EFFECTS.map(([id]) => id).filter(id => !["static", "breath", "cycle", "wave", "off"].includes(id)));

export const usesColor = (board, effect) => board === "fun60pro" && SINGLE_COLOR.has(effect);
export const usesDazzle = (board, effect) => board === "fun60pro" && NATIVE.has(effect);
export const usesDirection = (board, effect) => board === "fun60pro" && NATIVE.has(effect);

// What the 3D keyboard plays: the effects that already existed keep their
// animation, the other native ones get a generic preview, and the rest none.
export function preview(effect) {
  if (["breath", "cycle", "wave"].includes(effect)) return effect;
  if (["static", "off"].includes(effect)) return "none";
  return "generic";
}

// --- Calibration -------------------------------------------------------------

const byStep = (step, running, done) => ({ step, active: step === 1 ? "min" : step === 2 ? "max" : null, running, done });

export function calibStart() {
  return { state: byStep(1, true, false), commands: [["min", true]] };
}

// Moves from the minimum step (keys released) to the maximum step (keys
// pressed to the bottom) after the two seconds of the minimum.
export function calibNext(state) {
  if (!state?.running || state.step !== 1) return { state, commands: [] };
  return { state: byStep(2, true, false), commands: [["min", false], ["max", true]] };
}

export function calibFinish(state) {
  const off = state?.active ? [[state.active, false]] : [];
  return { state: { ...byStep(state?.step ?? 2, false, true), active: null }, commands: off };
}

export function calibCancel(state) {
  const off = state?.active ? [[state.active, false]] : [];
  return { state: { ...byStep(state?.step ?? 1, false, false), active: null }, commands: off };
}

// --- Magnet values -----------------------------------------------------------

export function emptyMagnet() {
  return { Keys: {} };
}

// The magnet of a key, in the shape the Go code reads and writes. The JSON has
// no tags, so the field names are the Go ones (Press, RTPress, ...).
export function magnetKey(magnet, id) {
  const got = magnet?.Keys?.[id];
  return { ...DEFAULT_KEY, ...(got || {}) };
}

export function setMagnetValue(magnet, id, field, value) {
  if (!magnet.Keys) magnet.Keys = {};
  const key = (magnet.Keys[id] = magnetKey(magnet, id));
  key[field] = field in LIMITS ? clampMM(field, value) : value;
  return key;
}

// --- Snap Tap pairs ----------------------------------------------------------

// Reads the native Snap Tap pairs from the two sides the keyboard stores. Each
// pair appears once, smaller key first.
export function snapPairs(magnet) {
  const map = magnet?.Keys || {};
  const out = [];
  for (const id of Object.keys(map).map(Number).sort((a, b) => a - b)) {
    const k = map[id];
    if (!k || k.Mode !== 7 || !(k.Partner >= 0) || k.Partner === id || !map[k.Partner]) continue;
    if (id < k.Partner) out.push([id, k.Partner]);
  }
  return out;
}

// Stores the pairs in the magnet, making both sides point at each other. Mode 7
// keys that are no longer in a pair go back to a normal key. Other modes stay
// as they were.
export function setSnapPairs(magnet, pairs) {
  if (!magnet.Keys) magnet.Keys = {};
  for (const id of Object.keys(magnet.Keys)) {
    const key = magnet.Keys[id];
    if (key && key.Mode === 7) {
      key.Mode = 0;
      key.Partner = -1;
    }
  }
  for (const [a, b] of pairs) {
    if (a === b) continue;
    for (const [id, partner] of [[a, b], [b, a]]) {
      const key = (magnet.Keys[id] = magnetKey(magnet, id));
      key.Mode = 7;
      key.Partner = partner;
    }
  }
  return magnet;
}
