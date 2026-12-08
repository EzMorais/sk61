import test from "node:test";
import assert from "node:assert/strict";

const logic = await import("../assets/logic.js");

// --- Distances ---------------------------------------------------------------

test("clampMM rounds to 0.01 mm and keeps the press travel between 0.01 and 3.30", () => {
  assert.equal(logic.clampMM("Press", 0.104), 0.1);
  assert.equal(logic.clampMM("Press", 0.106), 0.11);
  assert.equal(logic.clampMM("Press", 0), 0.01);
  assert.equal(logic.clampMM("Press", 9), 3.3);
  assert.equal(logic.clampMM("Release", 1.234), 1.23);
  assert.equal(logic.clampMM("Release", 0.001), 0.01);
});

test("clampMM keeps the Rapid Trigger range between 0.01 and 2.00 mm", () => {
  assert.equal(logic.clampMM("RTPress", 0), 0.01);
  assert.equal(logic.clampMM("RTPress", 2.5), 2);
  assert.equal(logic.clampMM("RTPress", 1.239), 1.24);
  assert.equal(logic.clampMM("RTRelease", 0.555), 0.56);
});

test("clampMM keeps dead zones between 0 and 1.00 mm", () => {
  assert.equal(logic.clampMM("BottomDead", -0.4), 0);
  assert.equal(logic.clampMM("BottomDead", 1.5), 1);
  assert.equal(logic.clampMM("TopDead", 0.333), 0.33);
});

test("clampMM ignores values that are not numbers", () => {
  assert.equal(logic.clampMM("Press", "nada"), 0.01);
  assert.equal(logic.clampMM("TopDead", undefined), 0);
});

test("fmtMM shows millimetres with two decimal places", () => {
  assert.equal(logic.fmtMM(0.1), "0.10");
  assert.equal(logic.fmtMM(3.3), "3.30");
  assert.equal(logic.fmtMM(1.234), "1.23");
});

test("depthRatio turns millimetres into the key travel shown on screen", () => {
  assert.equal(logic.depthRatio(0), 0);
  assert.equal(logic.depthRatio(1.65), 0.5);
  assert.equal(logic.depthRatio(3.3), 1);
  assert.equal(logic.depthRatio(4), 1);
  assert.equal(logic.depthRatio(-1), 0);
  assert.equal(logic.depthRatio("nada"), 0);
});

// --- Light effects -----------------------------------------------------------

test("the SK61 keeps its five effects", () => {
  assert.deepEqual(logic.effects("sk61").map(e => e[0]), ["static", "breath", "cycle", "wave", "off"]);
});

test("the FUN60 offers the native effects and leaves music and screen out", () => {
  const names = logic.effects("fun60pro").map(e => e[0]);
  for (const name of ["static", "constante", "breath", "cycle", "wave", "ripple", "gotas", "cobra", "ao toque",
    "convergir", "senoide", "caleidoscopio", "linhas", "laser", "circulos", "arco-iris", "chuva", "meteoro",
    "ao toque apagando", "trem", "fogos", "off"]) {
    assert.ok(names.includes(name), "falta o efeito " + name);
  }
  for (const out of ["musica 2", "musica 3", "musica", "tela", "music", "screen"]) {
    assert.ok(!names.includes(out), "não deveria oferecer " + out);
  }
});

test("the effect labels follow the app's tone", () => {
  const labels = Object.fromEntries(logic.effects("fun60pro"));
  assert.equal(labels.static, "Fixa (cores por tecla)");
  assert.equal(labels.constante, "Constante");
  assert.equal(labels.breath, "Respiração");
  assert.equal(labels.cycle, "Neon");
  assert.equal(labels.wave, "Onda");
  assert.equal(labels.off, "Apagada");
});

test("only single-colour native effects take a colour", () => {
  assert.equal(logic.usesColor("fun60pro", "constante"), true);
  assert.equal(logic.usesColor("fun60pro", "laser"), true);
  assert.equal(logic.usesColor("fun60pro", "static"), false);
  assert.equal(logic.usesColor("fun60pro", "arco-iris"), false);
  assert.equal(logic.usesColor("sk61", "static"), false);
});

test("native effects take dazzle and a direction", () => {
  assert.equal(logic.usesDazzle("fun60pro", "ripple"), true);
  assert.equal(logic.usesDazzle("fun60pro", "static"), false);
  assert.equal(logic.usesDirection("fun60pro", "chuva"), true);
  assert.equal(logic.usesDirection("fun60pro", "off"), false);
  assert.equal(logic.usesDirection("sk61", "wave"), false);
});

test("effect previews fall back to a generic animation", () => {
  assert.equal(logic.preview("breath"), "breath");
  assert.equal(logic.preview("cycle"), "cycle");
  assert.equal(logic.preview("wave"), "wave");
  assert.equal(logic.preview("static"), "none");
  assert.equal(logic.preview("off"), "none");
  assert.equal(logic.preview("laser"), "generic");
});

// --- Calibration -------------------------------------------------------------

test("calibration starts the minimum step and turns it off when moving on", () => {
  const start = logic.calibStart();
  assert.deepEqual(start.commands, [["min", true]]);
  assert.equal(start.state.step, 1);
  assert.equal(start.state.active, "min");

  const next = logic.calibNext(start.state);
  assert.deepEqual(next.commands, [["min", false], ["max", true]]);
  assert.equal(next.state.step, 2);
  assert.equal(next.state.active, "max");

  const finish = logic.calibFinish(next.state);
  assert.deepEqual(finish.commands, [["max", false]]);
  assert.equal(finish.state.active, null);
  assert.equal(finish.state.running, false);
});

test("calibration cancel turns off whatever step is on", () => {
  const started = logic.calibStart();
  const cancelled = logic.calibCancel(started.state);
  assert.deepEqual(cancelled.commands, [["min", false]]);
  assert.equal(cancelled.state.active, null);

  const second = logic.calibNext(started.state);
  assert.deepEqual(logic.calibCancel(second.state).commands, [["max", false]]);
});

// --- Magnet values -----------------------------------------------------------

test("magnetKey gives the defaults of a key that was never read", () => {
  const mag = logic.emptyMagnet();
  const k = logic.magnetKey(mag, 16);
  assert.equal(k.Press, 0.1);
  assert.equal(k.Release, 0.1);
  assert.equal(k.RTPress, 0.1);
  assert.equal(k.RTRelease, 0.1);
  assert.equal(k.BottomDead, 0);
  assert.equal(k.TopDead, 0);
  assert.equal(k.RT, false);
  assert.equal(k.Mode, 0);
  assert.equal(k.Partner, -1);
});

test("magnetKey reads the Go field names from the JSON", () => {
  const mag = { Keys: { 16: { Press: 1.2, Release: 0.9, RTPress: 0.3, RTRelease: 0.4, BottomDead: 0.2, TopDead: 0.1, RT: true, Mode: 0, Partner: -1 } } };
  assert.equal(logic.magnetKey(mag, "16").Press, 1.2);
  assert.equal(logic.magnetKey(mag, 16).RT, true);
});

test("setMagnetValue clamps and stores in the Go shape", () => {
  const mag = logic.emptyMagnet();
  logic.setMagnetValue(mag, 16, "Press", 4);
  assert.equal(mag.Keys[16].Press, 3.3);
  logic.setMagnetValue(mag, 16, "TopDead", -1);
  assert.equal(mag.Keys[16].TopDead, 0);
  logic.setMagnetValue(mag, 16, "RT", true);
  assert.equal(mag.Keys[16].RT, true);
});

// --- Snap Tap pairs ----------------------------------------------------------

test("snapPairs reads each Snap Tap pair once from the two sides", () => {
  const mag = { Keys: {
    16: { Mode: 7, Partner: 30 },
    30: { Mode: 7, Partner: 16 },
    17: { Mode: 0, Partner: -1 },
    31: { Mode: 7, Partner: -1 },
  } };
  assert.deepEqual(logic.snapPairs(mag), [[16, 30]]);
});

test("snapPairs ignores unknown and self partners", () => {
  const mag = { Keys: {
    16: { Mode: 7, Partner: 16 },
    30: { Mode: 7, Partner: 99 },
  } };
  assert.deepEqual(logic.snapPairs(mag), []);
});

test("setSnapPairs makes both sides point at each other", () => {
  const mag = { Keys: {
    16: { Press: 1, Mode: 0, Partner: -1 },
    30: { Press: 2, Mode: 0, Partner: -1 },
  } };
  logic.setSnapPairs(mag, [[16, 30]]);
  assert.equal(mag.Keys[16].Mode, 7);
  assert.equal(mag.Keys[16].Partner, 30);
  assert.equal(mag.Keys[30].Mode, 7);
  assert.equal(mag.Keys[30].Partner, 16);
  assert.equal(mag.Keys[16].Press, 1);
});

test("setSnapPairs clears the pairs that were removed", () => {
  const mag = { Keys: {
    16: { Mode: 7, Partner: 30 },
    30: { Mode: 7, Partner: 16 },
    17: { Mode: 2, Partner: -1 },
  } };
  logic.setSnapPairs(mag, []);
  assert.equal(mag.Keys[16].Mode, 0);
  assert.equal(mag.Keys[16].Partner, -1);
  assert.equal(mag.Keys[30].Mode, 0);
  assert.equal(mag.Keys[17].Mode, 2, "outros modos ficam como estavam");
});
