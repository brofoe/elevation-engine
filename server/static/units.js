// Metric/imperial display. The engine and every file stay in SI units; this
// only converts what is shown and what is typed.

const FACTOR = { length: 3.28084, speed: 196.850394, mass: 2.20462262, mm: 1 / 25.4, count: 1 };
const LABEL = {
  metric: { length: "m", speed: "m/s", mass: "kg", mm: "mm", count: "" },
  imperial: { length: "ft", speed: "fpm", mass: "lb", mm: "in", count: "" },
};
const DIGITS = {
  metric: { length: 2, speed: 2, mass: 0, mm: 0, count: 0 },
  imperial: { length: 2, speed: 0, mass: 0, mm: 1, count: 0 },
};

let system = "metric";

export function setSystem(s) { system = s === "imperial" ? "imperial" : "metric"; }
export function getSystem() { return system; }
export function label(kind) { return LABEL[system][kind]; }

// toDisplay converts an SI value to the current system, rounded for display.
export function toDisplay(kind, v) {
  const x = system === "imperial" ? v * FACTOR[kind] : v;
  return round(x, DIGITS[system][kind]);
}

// fromDisplay converts a typed value back to SI.
export function fromDisplay(kind, v) {
  return system === "imperial" ? v / FACTOR[kind] : v;
}

// fmt formats an SI value with its unit, e.g. "1,250 kg" or "689 fpm"
// (feet per minute, the usual unit for elevator speed in the US).
export function fmt(kind, v) {
  return `${toDisplay(kind, v).toLocaleString()} ${label(kind)}`;
}

function round(x, d) {
  const p = 10 ** d;
  return Math.round(x * p) / p;
}
