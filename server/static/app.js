// ElevatorSim UI. All numbers come from the Go server (design results,
// simulation frames, assessments); this file only collects inputs, sends
// them and presents what comes back.
import { Shafts } from "./shafts.js";
import * as U from "./units.js";
import { initHelp, helpButton as hb, HELP } from "./help.js";

const $ = (id) => document.getElementById(id);
const LOADS = [630, 800, 1000, 1250, 1600];
const SPEEDS = [1.0, 1.6, 2.5, 3.5, 5.0, 6.0];

const state = {
  presets: [],
  catalog: null,       // code families and their declarable facts
  file: null,          // the project (scenario.File), always SI units
  evaluation: null,    // design.Candidate for the current inputs
  recommendation: null,
  assessment: null,    // compliance.Assessment from the last safety check
  assessKey: "",       // design the assessment was run for
  liveKey: "",         // design the live run was started with
  started: null,       // building being simulated
  frame: null,
  live: null,          // latest live metrics
  actions: [],         // what-ifs applied in the live run
  speed: 1,
  ws: null,
  wsReady: false,
  retry: 0,
  menuCar: -1,
};

// ---------------------------------------------------------------- utilities

const pref = {
  get(k) { try { return localStorage.getItem(k); } catch { return null; } },
  set(k, v) { try { localStorage.setItem(k, v); } catch { /* private mode */ } },
};

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

function icon(name) { return `<svg class="i" aria-hidden="true"><use href="#i-${name}"/></svg>`; }

let toastTimer;
function toast(msg) {
  const t = $("toast");
  t.textContent = msg;
  t.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { t.hidden = true; }, 4000);
}

async function api(path, body) {
  const res = await fetch(path, body === undefined ? {} : {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `Request failed (${res.status})`);
  return data;
}

function secs(v) {
  if (!isFinite(v) || v <= 0) return "–";
  return `${v >= 100 ? Math.round(v) : v.toFixed(1)}<small>s</small>`;
}
function mins(v) { return `${v.toFixed(1)} min`; }
function clock(seconds) {
  const s = Math.floor(seconds);
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), r = s % 60;
  return `${h}:${String(m).padStart(2, "0")}:${String(r).padStart(2, "0")}`;
}
function designKey() {
  const f = state.file;
  return JSON.stringify([f.building, f.criteria, f.design]);
}
function describeDesign(d, persons) {
  const p = persons ? ` (${persons} persons)` : "";
  return `${d.cars} car${d.cars === 1 ? "" : "s"} × ${U.fmt("mass", d.ratedLoadKg)}${p} at ${U.fmt("speed", d.speed)}`;
}
function download(name, data) {
  const blob = new Blob([JSON.stringify(data, null, 2)], { type: "application/json" });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}
function slug(s) { return (s || "project").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "project"; }

// ------------------------------------------------------------------- inputs

// Each field maps an input to a place in the project file. kind marks
// values shown in metric or imperial.
const FIELDS = [
  { id: "floors", get: (f) => f.building.floors, set: (f, v) => { f.building.floors = Math.round(v); }, building: true },
  { id: "floorHeight", kind: "length", si: [2, 10, 0.05], imperialStep: 0.1, get: (f) => f.building.floorHeight, set: (f, v) => { f.building.floorHeight = v; }, building: true },
  { id: "population", get: (f) => f.building.population, set: (f, v) => { f.building.population = Math.round(v); }, building: true },
  { id: "maxInterval", get: (f) => f.criteria.maxInterval, set: (f, v) => { f.criteria.maxInterval = v; }, building: true },
  { id: "minHC5", get: (f) => f.criteria.minHC5Percent, set: (f, v) => { f.criteria.minHC5Percent = v; }, building: true },
  { id: "cars", get: (f) => f.design.cars, set: (f, v) => { f.design.cars = Math.round(v); } },
  { id: "ratedLoad", kind: "mass", si: [100, 5000, 50], imperialStep: 100, get: (f) => f.design.ratedLoadKg, set: (f, v) => { f.design.ratedLoadKg = Math.round(v); } },
  { id: "speed", kind: "speed", si: [0.25, 12, 0.1], imperialStep: 10, get: (f) => f.design.speed, set: (f, v) => { f.design.speed = Math.round(v * 1000) / 1000; } },
];

function renderInputs() {
  const f = state.file;
  for (const fd of FIELDS) {
    const el = $(fd.id);
    const v = fd.get(f);
    el.value = fd.kind ? U.toDisplay(fd.kind, v) : v;
    if (fd.si) {
      const imperial = U.getSystem() === "imperial";
      el.min = Math.floor(U.toDisplay(fd.kind, fd.si[0]));
      el.max = Math.ceil(U.toDisplay(fd.kind, fd.si[1]));
      el.step = imperial ? fd.imperialStep : fd.si[2];
    }
    el.closest(".input").classList.remove("invalid");
  }
  for (const el of document.querySelectorAll("[data-unit]")) el.textContent = U.label(el.dataset.unit);
  $("projectName").value = f.name || "";
  $("loads").innerHTML = LOADS.map((v) => `<option value="${U.toDisplay("mass", v)}">`).join("");
  $("speeds").innerHTML = SPEEDS.map((v) => `<option value="${U.toDisplay("speed", v)}">`).join("");
  renderPresetSelect();
}

function renderPresetSelect() {
  const sel = $("preset");
  const id = state.file.presetId || "custom";
  sel.innerHTML = state.presets.map((p) => `<option value="${esc(p.id)}">${esc(p.name)} · ${p.floors} floors</option>`).join("")
    + `<option value="custom">Custom building</option>`;
  sel.value = state.presets.some((p) => p.id === id) ? id : "custom";
  const p = state.presets.find((x) => x.id === sel.value);
  $("presetDesc").textContent = p ? p.description : "Your own building. Pick a preset to start over.";
}

function onFieldInput(fd, el) {
  const raw = parseFloat(el.value);
  const box = el.closest(".input");
  // Bounds are in the displayed unit (converted in renderInputs).
  if (!isFinite(raw) || raw < parseFloat(el.min) || raw > parseFloat(el.max)) {
    box.classList.add("invalid");
    return;
  }
  const v = fd.kind ? U.fromDisplay(fd.kind, raw) : raw;
  box.classList.remove("invalid");
  fd.set(state.file, v);
  if (fd.building && state.file.presetId) {
    state.file.presetId = "";
    renderPresetSelect();
  }
  onDesignChanged();
}

let evalTimer;
function onDesignChanged() {
  clearTimeout(evalTimer);
  evalTimer = setTimeout(evaluate, 120);
  renderStale();
  renderTradeoff();
}

// ------------------------------------------------------------ design check

let evalSeq = 0;
async function evaluate() {
  const seq = ++evalSeq;
  try {
    const cand = await api("/api/evaluate", state.file);
    if (seq !== evalSeq) return;
    state.evaluation = cand;
    renderCheck();
    renderCarPlaceholders();
  } catch (e) {
    if (seq !== evalSeq) return;
    state.evaluation = null;
    const v = $("verdict");
    v.className = "pill st-input";
    v.innerHTML = `${icon("alert")}Check inputs`;
    $("designLine").textContent = e.message;
  }
}

function setMeter(id, value, target, lowerIsBetter, pass) {
  const bar = $(id);
  const scale = Math.max(target * 1.6, value * 1.08);
  bar.querySelector("i").style.width = `${Math.min(100, (value / scale) * 100)}%`;
  bar.querySelector("i").style.background = pass ? "var(--accent)" : "var(--critical)";
  bar.querySelector("b").style.left = `calc(${(target / scale) * 100}% - 1px)`;
  bar.title = `${lowerIsBetter ? "Target at most" : "Target at least"} ${target}`;
}

function renderCheck() {
  const c = state.evaluation;
  if (!c) return;
  const crit = state.file.criteria;
  const v = $("verdict");
  v.className = `pill ${c.pass ? "st-pass" : "st-fail"}`;
  v.innerHTML = c.pass ? `${icon("check")}Meets targets` : `${icon("x")}Misses targets`;
  $("designLine").textContent = describeDesign({ cars: c.cars, ratedLoadKg: c.ratedLoadKg, speed: c.speed }, c.persons);

  const intervalOK = c.interval <= crit.maxInterval;
  $("mInterval").innerHTML = secs(c.interval);
  setMeter("mIntervalBar", c.interval, crit.maxInterval, true, intervalOK);
  $("mIntervalNote").textContent = `Target at most ${crit.maxInterval} s. Lower is better.`;

  const hc5OK = c.hc5Percent >= crit.minHC5Percent;
  $("mHC5").innerHTML = `${c.hc5Percent.toFixed(1)}<small>%</small>`;
  setMeter("mHC5Bar", c.hc5Percent, crit.minHC5Percent, false, hc5OK);
  $("mHC5Note").textContent = `${Math.round(c.hc5)} people per 5 minutes. Target at least ${crit.minHC5Percent}%.`;

  $("tAWT").innerHTML = secs(c.awt);
  $("tATT").innerHTML = secs(c.att);
  $("tRTT").innerHTML = secs(c.rtt);

  const fixes = $("fixes");
  const items = (c.failures || []).map((f, i) => {
    const fix = (c.fixes || [])[i];
    return `<li>${icon("alert")}<span>${esc(cap(f))}${fix ? `: ${esc(fix)}.` : "."}</span></li>`;
  });
  for (const extra of (c.fixes || []).slice((c.failures || []).length)) {
    items.push(`<li>${icon("alert")}<span>${esc(cap(extra))}.</span></li>`);
  }
  fixes.innerHTML = items.join("");
  fixes.hidden = items.length === 0;
}
function cap(s) { return s ? s[0].toUpperCase() + s.slice(1) : s; }

// --------------------------------------------------------------- recommend

async function recommend({ restart = true } = {}) {
  const btn = $("recommendBtn");
  btn.disabled = true;
  try {
    const rec = await api("/api/recommend", state.file);
    state.recommendation = rec;
    const d = rec.design;
    state.file.design = { cars: d.cars, ratedLoadKg: d.ratedLoadKg, speed: d.speed };
    renderInputs();
    $("recNote").innerHTML = rec.pass
      ? `${icon("check")} <b>${esc(describeDesign(state.file.design, d.persons))}</b> is the smallest group that meets both targets.`
      : `<b>No single group of up to 8 cars meets the targets.</b> Filled in the closest design. Consider splitting the building into zones (separate low-rise and high-rise groups).`;
    renderTradeoff();
    await evaluate();
    if (restart) startRun({ replay: false });
  } catch (e) {
    toast(e.message);
  } finally {
    btn.disabled = false;
  }
}

function renderTradeoff() {
  const rec = state.recommendation;
  const box = $("tradeoff");
  if (!rec) { box.hidden = true; return; }
  box.hidden = false;
  const cur = state.file.design;
  $("tradeoffBody").innerHTML = rec.perCarCount.map((c, i) => {
    const current = c.cars === cur.cars && c.ratedLoadKg === cur.ratedLoadKg && c.speed === cur.speed;
    const status = c.pass ? `<span class="pill st-pass" title="Meets targets">${icon("check")}</span>` : `<span class="pill st-fail" title="Misses targets">${icon("x")}</span>`;
    return `<tr class="pick${current ? " current" : ""}" data-i="${i}" title="Use this design">
      <td>${c.cars}</td><td>${U.toDisplay("mass", c.ratedLoadKg).toLocaleString()}</td><td>${U.toDisplay("speed", c.speed)}</td>
      <td>${c.interval.toFixed(1)} s</td><td>${c.hc5Percent.toFixed(1)}%</td><td>${status}</td></tr>`;
  }).join("");
  box.querySelector("thead").innerHTML = `<tr><th>Cars</th><th>${U.label("mass")}</th><th>${U.label("speed")}</th><th>Interval</th><th>HC5</th><th></th></tr>`;
}

// ------------------------------------------------- code and fire strategy
//
// What the checklist needs beyond the sizing inputs: the code family, the
// architect's declarations, the actual car size and an optional separate
// fire service car. All of it lives in state.file.compliance (SI units) and
// is saved with the project. Changing it re-runs the checklist; the server
// caches the safety simulations, so that is instant.

function comp() {
  const c = state.file.compliance;
  c.code ||= "asme-ibc";
  c.car ||= { widthMm: 0, depthMm: 0, doorMm: 0 };
  c.declared ||= {};
  return c;
}

// Optional numeric fields: blank means "not entered" (0 in the file).
const OPT_FIELDS = [
  { id: "carWidth", kind: "mm", si: [600, 5000, 10], imperialStep: 0.5, get: (c) => c.car.widthMm, set: (c, v) => { c.car.widthMm = v; } },
  { id: "carDepth", kind: "mm", si: [600, 5000, 10], imperialStep: 0.5, get: (c) => c.car.depthMm, set: (c, v) => { c.car.depthMm = v; } },
  { id: "carDoor", kind: "mm", si: [500, 3000, 10], imperialStep: 0.5, get: (c) => c.car.doorMm, set: (c, v) => { c.car.doorMm = v; } },
  { id: "fcCount", kind: "count", si: [1, 8, 1], imperialStep: 1, required: true, get: (c) => c.fireServiceCar && (c.fireServiceCar.count || 1), set: (c, v) => { c.fireServiceCar.count = v; } },
  { id: "fcLoad", kind: "mass", si: [100, 5000, 50], imperialStep: 100, required: true, get: (c) => c.fireServiceCar?.ratedLoadKg, set: (c, v) => { c.fireServiceCar.ratedLoadKg = v; } },
  { id: "fcSpeed", kind: "speed", si: [0.25, 12, 0.1], imperialStep: 10, round: 1000, get: (c) => c.fireServiceCar?.speed, set: (c, v) => { c.fireServiceCar.speed = v; } },
  { id: "fcWidth", kind: "mm", si: [600, 5000, 10], imperialStep: 0.5, get: (c) => c.fireServiceCar?.size.widthMm, set: (c, v) => { c.fireServiceCar.size.widthMm = v; } },
  { id: "fcDepth", kind: "mm", si: [600, 5000, 10], imperialStep: 0.5, get: (c) => c.fireServiceCar?.size.depthMm, set: (c, v) => { c.fireServiceCar.size.depthMm = v; } },
  { id: "fcDoor", kind: "mm", si: [500, 3000, 10], imperialStep: 0.5, get: (c) => c.fireServiceCar?.size.doorMm, set: (c, v) => { c.fireServiceCar.size.doorMm = v; } },
];

function codeInfo() {
  return state.catalog?.codes.find((x) => x.id === comp().code) || state.catalog?.codes[0];
}

// renderCompliance redraws the whole card: on start, load, code or unit change.
function renderCompliance() {
  if (!state.catalog) return;
  const c = comp();
  const seg = $("codeSeg");
  if (!seg.children.length) {
    seg.innerHTML = state.catalog.codes.map((x) =>
      `<button type="button" data-code="${esc(x.id)}" title="${esc(x.name)}">${esc(x.short)}</button>`).join("");
  }
  for (const b of seg.children) b.setAttribute("aria-pressed", String(b.dataset.code === c.code));

  const info = codeInfo();
  for (const d of info.declarable) HELP[`decl:${d.name}`] = [d.short, `${cap(d.label)}.${d.unit ? ` In ${d.unit}.` : ""}`];
  $("declList").innerHTML = info.declarable.map((d) => {
    const v = c.declared[d.name];
    const help = `<button class="help" data-help="decl:${esc(d.name)}"></button>`;
    if (!d.yesNo) {
      const val = v === undefined ? "" : v;
      return `<div class="decl-row" id="decl-${esc(d.name)}"><span class="decl-label">${esc(d.short)} ${help}</span>
        <div class="input num"><input type="number" min="1" max="600" step="1" inputmode="decimal" data-decl-num="${esc(d.name)}" value="${val}" placeholder="not set" aria-label="${esc(d.short)}"><span class="unit">${esc(d.unit)}</span></div></div>`;
    }
    const opt = (val, text, label) => `<button type="button" data-v="${val}" aria-pressed="${String(v === undefined ? val === "" : String(v) === val)}" aria-label="${label}">${text}</button>`;
    return `<div class="decl-row" id="decl-${esc(d.name)}"><span class="decl-label">${esc(d.short)} ${help}</span>
      <div class="seg tri" role="group" aria-label="${esc(d.short)}" data-decl="${esc(d.name)}">${opt("", "–", "Not declared")}${opt("1", "Yes", "Yes")}${opt("0", "No", "No")}</div></div>`;
  }).join("");

  const sys = U.getSystem();
  for (const fd of OPT_FIELDS) {
    const el = $(fd.id);
    const v = fd.get(c);
    el.value = v > 0 ? U.toDisplay(fd.kind, v) : "";
    el.min = Math.floor(U.toDisplay(fd.kind, fd.si[0]));
    el.max = Math.ceil(U.toDisplay(fd.kind, fd.si[1]));
    el.step = sys === "imperial" ? fd.imperialStep : fd.si[2];
    el.closest(".input").classList.remove("invalid");
  }
  $("fireCarOn").checked = !!c.fireServiceCar;
  $("fireCarFields").hidden = !c.fireServiceCar;
  renderCarPlaceholders();
  renderComplianceSummary();
}

// renderCarPlaceholders shows the typical car the checklist assumes for
// blank size fields (from the server's evaluation).
function renderCarPlaceholders() {
  const t = state.evaluation?.typicalCar;
  for (const [id, key] of [["carWidth", "widthMm"], ["carDepth", "depthMm"], ["carDoor", "doorMm"]]) {
    $(id).placeholder = t ? String(U.toDisplay("mm", t[key])) : "typical";
  }
}

function renderComplianceSummary() {
  if (!state.catalog) return;
  const c = comp();
  const info = codeInfo();
  const total = info.declarable.length;
  const answered = info.declarable.filter((d) => c.declared[d.name] !== undefined).length;
  const pill = $("declCount");
  pill.className = `pill ${answered === total ? "st-pass" : "st-input"}`;
  setText(pill, `${answered}/${total} declared`);
  setText($("declSummary"), `${answered} of ${total} answered`);

  const mm = (v) => U.fmt("mm", v);
  const car = c.car;
  const entered = car.widthMm > 0 && car.depthMm > 0;
  let carText = entered ? `${mm(car.widthMm)} × ${mm(car.depthMm)}` : "typical for the rated load";
  if (car.doorMm > 0) carText += `, door ${mm(car.doorMm)}`;
  else if (entered) carText += ", typical door";
  setText($("carSizeSummary"), carText);
  const fc = c.fireServiceCar;
  setText($("fireCarSummary"), fc ? `${fc.count || 1} separate, ${U.fmt("mass", fc.ratedLoadKg)}` : "the group's cars");
}

function onOptFieldInput(fd, el) {
  const box = el.closest(".input");
  const c = comp();
  if (el.value.trim() === "") {
    box.classList.toggle("invalid", !!fd.required);
    if (fd.required) return;
    fd.set(c, 0);
  } else {
    const raw = parseFloat(el.value);
    if (!isFinite(raw) || raw < parseFloat(el.min) || raw > parseFloat(el.max)) {
      box.classList.add("invalid");
      return;
    }
    box.classList.remove("invalid");
    const si = U.fromDisplay(fd.kind, raw);
    fd.set(c, fd.round ? Math.round(si * fd.round) / fd.round : Math.round(si));
  }
  onComplianceChanged();
}

function onComplianceChanged() {
  renderComplianceSummary();
  // Re-check only an up-to-date assessment; a stale one waits for the button.
  if (state.assessment && state.assessKey === designKey()) {
    clearTimeout(state.reassessTimer);
    state.reassessTimer = setTimeout(() => assess({ quiet: true }), 150);
  }
}

// openDeclaration reveals the input for a fact the checklist asked about.
function openDeclaration(name) {
  const row = $(`decl-${name}`);
  if (!row) return;
  $("declBox").open = true;
  row.scrollIntoView({ block: "center", behavior: "smooth" });
  row.classList.remove("flash");
  void row.offsetWidth; // restart the animation
  row.classList.add("flash");
  row.querySelector("button[aria-pressed='true'], input")?.focus({ preventScroll: true });
}

function wireCompliance() {
  $("codeSeg").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-code]");
    if (!b || b.dataset.code === comp().code) return;
    comp().code = b.dataset.code;
    renderCompliance();
    onComplianceChanged();
  });
  $("declList").addEventListener("click", (e) => {
    const b = e.target.closest(".seg[data-decl] button");
    if (!b) return;
    const name = b.parentElement.dataset.decl;
    if (b.dataset.v === "") delete comp().declared[name];
    else comp().declared[name] = +b.dataset.v;
    for (const x of b.parentElement.children) x.setAttribute("aria-pressed", String(x === b));
    onComplianceChanged();
  });
  $("declList").addEventListener("input", (e) => {
    const el = e.target.closest("input[data-decl-num]");
    if (!el) return;
    const name = el.dataset.declNum;
    const box = el.closest(".input");
    if (el.value.trim() === "") {
      box.classList.remove("invalid");
      delete comp().declared[name];
    } else {
      const v = parseFloat(el.value);
      if (!isFinite(v) || v < +el.min || v > +el.max) { box.classList.add("invalid"); return; }
      box.classList.remove("invalid");
      comp().declared[name] = v;
    }
    onComplianceChanged();
  });
  for (const fd of OPT_FIELDS) {
    const el = $(fd.id);
    el.addEventListener("input", () => onOptFieldInput(fd, el));
  }
  $("fireCarOn").addEventListener("change", (e) => {
    const c = comp();
    // IBC §3007.1 asks for two fire service access elevators; EN for one
    // firefighters lift per firefighting shaft.
    c.fireServiceCar = e.target.checked
      ? { count: c.code === "en81" ? 1 : 2, ratedLoadKg: 1600, speed: 0, size: { widthMm: 0, depthMm: 0, doorMm: 0 } }
      : undefined;
    renderCompliance();
    onComplianceChanged();
  });
  $("safetyOut").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-answer]");
    if (b) openDeclaration(b.dataset.answer);
  });
}

// ------------------------------------------------------------------- live

function connect() {
  const proto = location.protocol === "https:" ? "wss" : "ws";
  const ws = new WebSocket(`${proto}://${location.host}/api/live`);
  state.ws = ws;
  ws.onopen = () => {
    state.wsReady = true;
    state.retry = 0;
    send({ type: "speed", value: state.speed });
    startRun({ replay: true });
  };
  ws.onmessage = (ev) => {
    let m;
    try { m = JSON.parse(ev.data); } catch { return; }
    if (m.type === "started") onStarted(m);
    else if (m.type === "frame") onFrame(m);
    else if (m.type === "error") toast(m.message);
  };
  ws.onclose = () => {
    state.wsReady = false;
    const pill = $("runPill");
    pill.className = "pill st-fail";
    pill.textContent = "Disconnected, retrying…";
    const delay = Math.min(5000, 500 * 2 ** state.retry++);
    setTimeout(connect, delay);
  };
}

function send(msg) {
  if (state.wsReady) state.ws.send(JSON.stringify(msg));
}

// startRun (re)starts the live simulation with the current design. With
// replay, the what-ifs from the last run are applied again at the same ticks.
function startRun({ replay }) {
  const f = state.file;
  f.run = f.run || {};
  f.run.mode = currentMode();
  f.run.seed = Math.max(1, parseInt($("seed").value, 10) || 1);
  f.run.demandPercent = parseFloat($("demand").value) || 100;
  f.run.dispatch = currentDispatch();
  f.run.actions = replay ? (f.run.actions || state.actions || []) : [];
  state.liveKey = designKey();
  send({ type: "start", project: f });
  renderStale();
}

function currentDispatch() {
  return document.querySelector("[data-dispatch][aria-pressed='true']").dataset.dispatch;
}
function setDispatch(d) {
  for (const b of document.querySelectorAll("[data-dispatch]")) b.setAttribute("aria-pressed", String(b.dataset.dispatch === d));
}

function currentMode() {
  return document.querySelector("[data-mode][aria-pressed='true']").dataset.mode;
}

function onStarted(m) {
  state.started = m;
  state.live = null;
  state.shafts.setBuilding(m);
  closeMenu();
  const chips = $("carChips");
  chips.innerHTML = "";
  for (let i = 0; i < m.cars; i++) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "car-chip";
    b.dataset.car = i;
    b.innerHTML = `<span class="dot"></span>Car ${i + 1}<span class="meta"></span>`;
    b.addEventListener("click", () => {
      const r = b.getBoundingClientRect();
      openMenu(i, r.left, r.bottom + 6);
    });
    chips.appendChild(b);
  }
  $("demandBox").hidden = m.mode !== "upPeak";
  $("dispatchSeg").hidden = $("dispatchHelp").hidden = m.mode !== "evacuation";
  $("evacBox").hidden = m.mode !== "evacuation";
  $("liveWindow").textContent = m.mode === "evacuation" ? "whole run" : "rolling: last 5 min";
}

// setHTML replaces an element's content only when it changed. Replacing it
// every frame (30 times a second) swaps the element under the pointer
// between mouse-down and mouse-up, and the browser drops the click.
function setHTML(el, html) {
  if (el.dataset.html !== html) {
    el.dataset.html = html;
    el.innerHTML = html;
  }
}
function setText(el, text) {
  if (el.textContent !== text) el.textContent = text;
}

function onFrame(fr) {
  state.frame = fr;
  if (fr.actions) {
    state.actions = fr.actions;
    state.file.run.actions = fr.actions;
  }
  state.shafts.push(fr);
  setText($("clock"), clock(fr.seconds));

  const pill = $("runPill");
  if (fr.finished) {
    const evac = state.started && state.started.mode === "evacuation";
    pill.className = `pill ${evac ? "st-pass" : "st-na"}`;
    setHTML(pill, evac ? `${icon("check")}Evacuation complete` : "Time limit reached");
  } else if (fr.playing) {
    pill.className = "pill st-info";
    setHTML(pill, `Running ${fr.speed}×`);
  } else {
    pill.className = "pill st-na";
    setHTML(pill, "Paused");
  }
  const play = $("playBtn");
  setHTML(play, icon(fr.playing ? "pause" : "play"));
  const playLabel = fr.playing ? "Pause" : "Play";
  if (play.getAttribute("aria-label") !== playLabel) play.setAttribute("aria-label", playLabel);

  // Car chips.
  const capacity = state.started ? state.started.capacity : 0;
  for (const c of fr.cars) {
    const chip = document.querySelector(`.car-chip[data-car="${c.id}"]`);
    if (!chip) continue;
    const cls = `car-chip${c.stuck ? " stuck" : c.armed ? " armed" : c.recalled ? " recalled" : c.outOfService ? " oos" : ""}`;
    if (chip.className !== cls) chip.className = cls;
    const status = c.stuck ? "Stuck" : c.recalled ? "Recalled" : c.outOfService ? "Out of service"
      : c.direction > 0 ? `▲ ${c.target || ""}` : c.direction < 0 ? `▼ ${c.target || ""}` : `Floor ${c.floor}`;
    const text = `${status} · ${c.load}/${capacity}${c.armed && !c.stuck ? " · fault armed" : ""}`;
    const meta = chip.querySelector(".meta");
    if (meta.textContent !== text) meta.textContent = text;
  }

  // Fire recall banner.
  const rb = $("recallBanner");
  rb.hidden = !fr.recall;
  $("recallBtn").disabled = !!fr.recall;
  if (fr.recall) {
    const done = fr.cars.filter((c) => c.recalled).length;
    const stuck = fr.cars.filter((c) => c.stuck).length;
    let text = done === fr.cars.length
      ? "Fire recall complete: every car is at the lobby with its doors open, ready for firefighters (Phase II)."
      : `Fire recall: ${done} of ${fr.cars.length} cars at the lobby with doors open. Nobody else can board.`;
    if (stuck) text += ` ${stuck} car${stuck === 1 ? " is" : "s are"} stuck and cannot return.`;
    setText($("recallText"), text);
  }

  if (fr.live) renderLive(fr.live);
  if (state.menuCar >= 0) renderMenu();
}

function renderLive(l) {
  state.live = l;
  $("lArrived").textContent = l.arrived.toLocaleString();
  $("lDelivered").textContent = l.delivered.toLocaleString();
  $("lWaiting").textContent = l.waiting.toLocaleString();
  $("lRiding").textContent = l.riding.toLocaleString();
  $("lAvgWait").innerHTML = secs(l.avgWait);
  $("lMaxWait").innerHTML = secs(l.maxWait);
  $("lInterval").innerHTML = secs(l.interval);
  $("lHC5").textContent = l.hc5 > 0 ? Math.round(l.hc5).toLocaleString() : "–";
  if (state.started && state.started.mode === "evacuation") {
    $("lEvac").textContent = `${Math.floor(l.evacuated)}%`;
    $("lEvacBar").querySelector("i").style.width = `${l.evacuated}%`;
  }
}

function renderStale() {
  $("staleBanner").hidden = !state.liveKey || state.liveKey === designKey();
  const stale = state.assessment && state.assessKey !== designKey();
  $("safetyPill").hidden = !stale;
  $("safetyPill").className = "pill st-input";
  $("safetyOut").classList.toggle("stale", !!stale);
}

// ------------------------------------------------------------- car menu

function openMenu(car, x, y) {
  state.menuCar = car;
  state.shafts.select(car);
  const m = $("carMenu");
  m.hidden = false;
  renderMenu();
  const r = m.getBoundingClientRect();
  m.style.left = `${Math.max(16, Math.min(x, innerWidth - r.width - 16))}px`;
  m.style.top = `${Math.max(16, Math.min(y, innerHeight - r.height - 16))}px`;
  m.querySelector("button")?.focus({ preventScroll: true });
}

function closeMenu() {
  state.menuCar = -1;
  state.shafts?.select(-1);
  $("carMenu").hidden = true;
}

function renderMenu() {
  const i = state.menuCar;
  const c = state.frame?.cars?.[i];
  if (!c) return;
  const items = [
    c.outOfService
      ? ["inService", "check", "Return to service", "Takes hall calls and boards passengers again."]
      : ["outOfService", "ban", "Take out of service", "Boards nobody, delivers its riders, then parks. Like maintenance."],
    c.stuck || c.armed
      ? ["release", "check", "Release fault", c.stuck ? "Levels to the nearest floor and lets riders out." : "Cancels the armed fault."]
      : ["stick", "alert", "Stuck between floors", "Stops dead in the shaft with riders trapped until released. A parked car sticks as soon as it next moves."],
  ];
  const key = JSON.stringify([i, items.map((x) => x[0])]);
  const m = $("carMenu");
  if (m.dataset.key === key) return;
  m.dataset.key = key;
  m.innerHTML = `<h4>Car ${i + 1}</h4>` + items.map(([kind, ic, title, desc]) =>
    `<button type="button" role="menuitem" data-kind="${kind}">${icon(ic)}<span><b>${title}</b><small>${desc}</small></span></button>`).join("");
}

// ----------------------------------------------------------- safety check

// assess runs the safety check. quiet re-checks after a declaration change:
// the simulations are cached server-side, so it needs no spinner.
let assessSeq = 0;
async function assess({ quiet = false } = {}) {
  const seq = ++assessSeq;
  const btn = $("assessBtn");
  if (!quiet) {
    btn.disabled = true;
    btn.innerHTML = `<span class="spinner"></span>Simulating…`;
  }
  try {
    const key = designKey();
    const a = await api("/api/assess", state.file);
    if (seq !== assessSeq) return;
    state.assessment = a;
    state.assessKey = key;
    renderSafety();
    renderStale();
  } catch (e) {
    if (seq === assessSeq) toast(e.message);
  } finally {
    if (!quiet) {
      btn.disabled = false;
      btn.innerHTML = `${icon("shield")}Run safety check`;
    }
  }
}

const STATUS = {
  pass: ["st-pass", "check", "Pass"],
  fail: ["st-fail", "x", "Fail"],
  warn: ["st-warn", "alert", "Warn"],
  "needs-input": ["st-input", "q", "Input"],
  "not-applicable": ["st-na", "minus", "N/A"],
};

// firefighterText describes the evacuation with the fire service cars in
// firefighter use (only when they come out of the passenger group).
function firefighterText(s) {
  const ff = s.evacuationFirefighters;
  const n = s.firefighterCars;
  const cars = `${n} fire service car${n === 1 ? "" : "s"}`;
  return ff.complete
    ? ` With ${cars} in firefighter use from the start: everyone out in ${mins(ff.minutes100)}.`
    : ` With ${cars} in firefighter use, no car is left for occupants.`;
}

// itemStatus is how a checklist item is shown: a failed advisory (good
// practice the owner may accept) is a warning, not a failure.
function itemStatus(it) {
  return it.status === "fail" && it.advisory ? "warn" : it.status;
}

function statusPill(st, label) {
  const [cls, ic, text] = STATUS[st] || STATUS["not-applicable"];
  return `<span class="pill ${cls}">${icon(ic)}${label || text}</span>`;
}

function renderSafety() {
  const a = state.assessment;
  const out = $("safetyOut");
  if (!a) { out.innerHTML = ""; return; }
  const s = a.safety;
  const crit = a.criteria;

  const one = s.oneCarOut;
  let oneText;
  if (one.requirement) {
    oneText = `With ${one.carsInService} car${one.carsInService === 1 ? "" : "s"} left, interval ${one.requirement.interval.mean.toFixed(1)} s (target ${crit.maxInterval} s); carries ${Math.round(one.deliveredPercent)}% of the target demand.`;
  } else {
    oneText = cap((one.failures || [])[0] || "No car remains in service.") + ".";
  }
  if (!one.pass) oneText += " Add a car, or agree with the owner that service degrades during maintenance.";

  const fr = s.fireRecall;
  const frText = fr.complete
    ? `Every car back at the lobby with doors open in ${fr.allRecalled.mean.toFixed(0)} s on average (worst ${fr.worstRecalled.toFixed(0)} s). ${fr.returned.mean.toFixed(0)} riders brought down; ${fr.leftWaiting.mean.toFixed(0)} people at landings were left to use the stairs.`
    : "Not every car reached the lobby within 30 minutes.";

  const ev = s.evacuation;
  const col = s.evacuationCollective;
  const evText = ev.complete
    ? `${ev.people.toLocaleString()} people with all ${ev.cars} cars, upper floors first: top floor out in ${mins(ev.topFloor)}, half out in ${mins(ev.minutes50)}, everyone in ${mins(ev.minutes100)}. Longest wait ${mins(ev.maxWait / 60)}.`
      + (col.complete ? ` Collective control for comparison: top floor out in ${mins(col.topFloor)}, everyone in ${mins(col.minutes100)}.` : "")
      + (s.firefighterCars > 0 ? firefighterText(s) : "")
    : `Not finished within ${mins(ev.minutes100)}.`;

  const cl = a.checklist;
  const order = ["fail", "warn", "needs-input", "pass", "not-applicable"];
  const items = [...cl.items].sort((x, y) => order.indexOf(itemStatus(x)) - order.indexOf(itemStatus(y)));
  const sm = cl.summary;

  const sim = a.simulation;
  const rq = sim.requirement;
  const simText = `At the target demand (${Math.round(rq.arrivalsPer5m)} people per 5 min): interval ${rq.interval.mean.toFixed(1)} s (target ${crit.maxInterval} s), carries ${Math.round(rq.hc5.mean)} per 5 min, average wait ${rq.avgWait.mean.toFixed(0)} s.`
    + (sim.pass ? "" : " The formula is optimistic for this design: add a car, or use larger or faster cars.");

  out.innerHTML = `
    ${renderVerdict(a.verdict)}
    <h3>Scenarios (simulated)</h3>
    <div class="scenario"><div class="body">
      <div class="title"><span>Morning rush ${hb("simCheck")}</span>${statusPill(sim.pass ? "pass" : "fail")}</div><p>${esc(simText)}</p></div></div>
    <div class="scenario"><div class="body">
      <div class="title"><span>One car out of service ${hb("oneCarOut")}</span>${statusPill(one.pass ? "pass" : "warn")}</div><p>${esc(oneText)}</p></div></div>
    <div class="scenario"><div class="body">
      <div class="title"><span>Fire recall (Phase I) ${hb("recallScenario")}</span><span class="pill ${fr.complete ? "st-info" : "st-fail"}">${icon(fr.complete ? "fire" : "x")}${fr.complete ? "Measured" : "Fail"}</span></div><p>${esc(frText)}</p></div></div>
    <div class="scenario"><div class="body">
      <div class="title"><span>Evacuation by elevator ${hb("evacScenario")}</span><span class="pill ${ev.complete ? "st-info" : "st-fail"}">${icon(ev.complete ? "lift" : "x")}${ev.complete ? "Measured" : "Fail"}</span></div><p>${esc(evText)}</p></div></div>

    <h3>Code checklist ${hb("checklist")}</h3>
    <p class="sub">${esc(cl.codeName)}</p>
    <div class="summary-chips">
      ${statusPill("fail", `${sm.fail} fail`)}${sm.advisory ? statusPill("warn", `${sm.advisory} warn`) : ""}${statusPill("needs-input", `${sm.needsInput} need input`)}
      ${statusPill("pass", `${sm.pass} pass`)}${statusPill("not-applicable", `${sm.notApplicable} n/a`)}
    </div>
    ${items.map((it) => `
      <details class="check-item">
        <summary>${statusPill(itemStatus(it))}<span class="what"><b>${esc(it.topic)}</b><span>${esc(it.requirement)}</span></span></summary>
        <div class="check-detail">
          <div class="clause">${esc(it.clause)}<span class="unverified" data-help="unverified" tabindex="0">UNVERIFIED</span></div>
          <div>${esc(it.detail)}</div>
          ${it.assumed && it.assumed.length ? `<div class="clause">Assumed, not entered: ${esc(it.assumed.join("; "))}. ${hb("assumed")}</div>` : ""}
          ${fixOrAnswer(it)}
        </div>
      </details>`).join("")}
    <p class="disclaimer">${esc(cl.disclaimer)}</p>`;
}

const VERDICT = {
  "not-ready": ["fail", "Not ready"],
  incomplete: ["needs-input", "Open questions"],
  ready: ["pass", "Ready for review"],
};

// renderVerdict shows the one-line answer, the fixes that would change it
// and the report downloads.
function renderVerdict(v) {
  const [st, label] = VERDICT[v.status] || VERDICT.incomplete;
  const fixes = v.actions.filter((x) => x.kind === "fix");
  const shown = fixes.slice(0, 4);
  let list = shown.map((x) => `<li><b>${esc(x.area)}:</b> <span>${esc(x.do)}</span></li>`).join("");
  if (fixes.length > shown.length) list += `<li><span>${fixes.length - shown.length} more in the checklist below.</span></li>`;
  if (v.open) list += `<li><span>Answer ${v.open} question${v.open === 1 ? "" : "s"} in <b>Code &amp; fire strategy</b>.</span></li>`;
  if (v.advisories) list += `<li><span>${v.advisories} advisory warning${v.advisories === 1 ? "" : "s"} (good practice, not code): fix, or have the owner accept ${v.advisories === 1 ? "it" : "them"}.</span></li>`;
  return `<div class="overall ${esc(v.status)}">
    <div class="head"><span class="pill ${STATUS[st][0]}" title="${label}">${icon(STATUS[st][1])}</span><b>${esc(v.headline)}</b></div>
    ${list ? `<ol>${list}</ol>` : ""}
    <div class="dl">Architect report ${hb("report")}<button type="button" class="btn small" data-report="html">PDF</button><button type="button" class="btn small" data-report="csv">CSV</button><button type="button" class="btn small" data-report="json">JSON</button></div>
  </div>`;
}

// downloadReport fetches the architect report for the current project.
// CSV follows the units shown; JSON is SI.
async function downloadReport(format) {
  const f = projectForSave();
  // Open the tab now, inside the click, so popup blockers allow it.
  const tab = format === "html" ? window.open("", "_blank") : null;
  toast("Preparing the report…");
  try {
    const res = await fetch(`/api/report?format=${format}&units=${U.getSystem()}`, {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(f),
    });
    if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || `Report failed (${res.status})`);
    const blob = await res.blob();
    if (tab) {
      tab.location = URL.createObjectURL(blob);
      toast("Report opened in a new tab: use Print, then Save as PDF.");
      return;
    }
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = `${slug(f.name)}-report.${format}`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
    toast(format === "csv" ? `Report downloaded (CSV, ${U.getSystem()} units).` : "Report downloaded (JSON, SI units).");
  } catch (e) {
    tab?.close();
    toast(e.message);
  }
}

function openReportMenu() {
  const m = $("reportMenu");
  m.hidden = false;
  const b = $("exportBtn").getBoundingClientRect();
  const r = m.getBoundingClientRect();
  m.style.left = `${Math.max(16, Math.min(b.right - r.width, innerWidth - r.width - 16))}px`;
  m.style.top = `${b.bottom + 6}px`;
  m.querySelector("button")?.focus({ preventScroll: true });
}

// fixOrAnswer shows a failed item's fix, or for a needs-input item a button
// that opens the input it needs.
function fixOrAnswer(it) {
  if (it.status !== "needs-input") return it.fix ? `<div class="fix"><b>${it.advisory ? "Fix, or have the owner accept it" : "Fix"}:</b> ${esc(it.fix)}</div>` : "";
  const decl = new Set(codeInfo()?.declarable.map((d) => d.name));
  const names = (it.needs || []).filter((n) => decl.has(n));
  if (!names.length) return it.fix ? `<div class="fix">${esc(it.fix)}</div>` : "";
  return `<div class="fix answer"><span>Answer in <b>Code &amp; fire strategy</b>:</span>${names.map((n) => {
    const d = codeInfo().declarable.find((x) => x.name === n);
    return `<button type="button" class="btn small" data-answer="${esc(n)}">${esc(d.short)}</button>`;
  }).join("")}</div>`;
}

// ------------------------------------------------------- save, load, export

function projectForSave() {
  const f = structuredClone(state.file);
  f.version = 1;
  f.name = $("projectName").value.trim();
  f.run.actions = state.actions || [];
  return f;
}

function save() {
  const f = projectForSave();
  download(`${slug(f.name)}.elevatorsim.json`, f);
  toast(f.run.actions.length
    ? `Saved with ${f.run.actions.length} what-if${f.run.actions.length === 1 ? "" : "s"}; loading it replays the run exactly.`
    : "Saved. Loading it restores the design and replays the run.");
}

async function load(file) {
  let f;
  try {
    f = JSON.parse(await file.text());
  } catch {
    toast("That file isn't a valid project (not JSON).");
    return;
  }
  if (!f || f.version !== 1 || !f.building || !f.design || !f.criteria) {
    toast("That file isn't an ElevatorSim project (version 1).");
    return;
  }
  const base = structuredClone(state.defaults);
  state.file = { ...base, ...f, run: { ...base.run, ...(f.run || {}) }, compliance: { ...base.compliance, ...(f.compliance || {}) } };
  state.assessment = null;
  state.recommendation = null;
  renderSafety();
  renderTradeoff();
  renderInputs();
  renderCompliance();
  setMode(state.file.run.mode || "upPeak");
  setDispatch(state.file.run.dispatch || "collective"); // files from before the choice existed used collective
  $("seed").value = state.file.run.seed || 1;
  $("demand").value = state.file.run.demandPercent || 100;
  $("demandOut").textContent = `${$("demand").value}%`;
  await evaluate();
  startRun({ replay: true });
  const n = (state.file.run.actions || []).length;
  toast(`Loaded "${state.file.name || file.name}"${n ? `, replaying ${n} what-if${n === 1 ? "" : "s"}` : ""}.`);
}

function exportJSON() {
  const f = projectForSave();
  download(`${slug(f.name)}-results.json`, {
    exportedAt: new Date().toISOString(),
    units: "SI: m, m/s, kg, s",
    project: f,
    designCheck: state.evaluation,
    recommendation: state.recommendation,
    safetyAndCompliance: state.assessment && state.assessKey === designKey() ? state.assessment : null,
    live: state.frame ? { seconds: state.frame.seconds, metrics: state.live, actions: state.actions } : null,
    note: "Screening aid only, not a compliance certification. Code references are UNVERIFIED.",
  });
}

// ------------------------------------------------------------ theme, units

function effectiveTheme() {
  return document.documentElement.dataset.theme || (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
}
function renderThemeIcon() {
  $("themeBtn").innerHTML = icon(effectiveTheme() === "dark" ? "sun" : "moon");
}

function setUnits(sys) {
  U.setSystem(sys);
  pref.set("es-units", sys);
  for (const b of document.querySelectorAll("[data-units]")) b.setAttribute("aria-pressed", String(b.dataset.units === sys));
  renderInputs();
  renderCheck();
  renderTradeoff();
  renderCompliance();
  if (state.recommendation) {
    const d = state.recommendation.design;
    if ($("recNote").querySelector("b") && state.recommendation.pass) {
      $("recNote").innerHTML = `${icon("check")} <b>${esc(describeDesign({ cars: d.cars, ratedLoadKg: d.ratedLoadKg, speed: d.speed }, d.persons))}</b> is the smallest group that meets both targets.`;
    }
  }
}

function setMode(mode) {
  for (const b of document.querySelectorAll("[data-mode]")) b.setAttribute("aria-pressed", String(b.dataset.mode === mode));
}

// ------------------------------------------------------------------ wiring

function wire() {
  wireCompliance();
  for (const fd of FIELDS) {
    const el = $(fd.id);
    el.addEventListener("input", () => onFieldInput(fd, el));
    el.addEventListener("blur", () => { if (!el.closest(".input").classList.contains("invalid")) renderInputs(); });
  }
  for (const b of document.querySelectorAll("[data-step]")) {
    b.addEventListener("click", () => {
      const el = $("cars");
      el.value = Math.max(1, Math.min(8, (parseInt(el.value, 10) || 1) + parseInt(b.dataset.step, 10)));
      onFieldInput(FIELDS.find((f) => f.id === "cars"), el);
    });
  }
  $("projectName").addEventListener("input", (e) => { state.file.name = e.target.value; });
  $("preset").addEventListener("change", (e) => {
    const p = state.presets.find((x) => x.id === e.target.value);
    if (!p) return;
    const prevPreset = state.presets.find((x) => x.name === state.file.name);
    state.file.presetId = p.id;
    state.file.building = { floors: p.floors, floorHeight: p.floorHeight, population: p.population };
    state.file.criteria = { ...p.criteria };
    if (!state.file.name || prevPreset) state.file.name = p.name;
    renderInputs();
    recommend();
  });
  $("recommendBtn").addEventListener("click", () => recommend());
  $("tradeoffBody").addEventListener("click", (e) => {
    const row = e.target.closest("tr[data-i]");
    if (!row) return;
    const c = state.recommendation.perCarCount[+row.dataset.i];
    state.file.design = { cars: c.cars, ratedLoadKg: c.ratedLoadKg, speed: c.speed };
    renderInputs();
    onDesignChanged();
  });

  $("playBtn").addEventListener("click", () => {
    if (state.frame?.finished) startRun({ replay: false });
    else send({ type: state.frame?.playing ? "pause" : "play" });
  });
  $("stepBtn").addEventListener("click", () => send({ type: "step" }));
  for (const b of document.querySelectorAll("[data-speed]")) {
    b.addEventListener("click", () => {
      state.speed = +b.dataset.speed;
      for (const x of document.querySelectorAll("[data-speed]")) x.setAttribute("aria-pressed", String(x === b));
      send({ type: "speed", value: state.speed });
    });
  }
  for (const b of document.querySelectorAll("[data-mode]")) {
    b.addEventListener("click", () => {
      if (b.getAttribute("aria-pressed") === "true") return;
      setMode(b.dataset.mode);
      startRun({ replay: false });
    });
  }
  for (const b of document.querySelectorAll("[data-dispatch]")) {
    b.addEventListener("click", () => {
      if (b.getAttribute("aria-pressed") === "true") return;
      setDispatch(b.dataset.dispatch);
      startRun({ replay: false });
    });
  }
  $("demand").addEventListener("input", (e) => { $("demandOut").textContent = `${e.target.value}%`; });
  $("demand").addEventListener("change", () => startRun({ replay: false }));
  $("diceBtn").addEventListener("click", () => {
    $("seed").value = 1 + Math.floor(Math.random() * 99999);
    startRun({ replay: false });
  });
  $("restartBtn").addEventListener("click", () => startRun({ replay: false }));
  $("applyBtn").addEventListener("click", () => startRun({ replay: false }));
  $("replayBtn").addEventListener("click", () => {
    state.file.run.actions = state.actions || [];
    startRun({ replay: true });
  });
  $("recallBtn").addEventListener("click", () => send({ type: "action", kind: "recall" }));

  $("carMenu").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-kind]");
    if (!b) return;
    send({ type: "action", kind: b.dataset.kind, car: state.menuCar });
    closeMenu();
  });
  document.addEventListener("pointerdown", (e) => {
    if (state.menuCar < 0) return;
    if (e.target.closest("#carMenu, .car-chip, #shafts")) return;
    closeMenu();
  });

  $("assessBtn").addEventListener("click", () => assess());
  $("saveBtn").addEventListener("click", save);
  $("loadBtn").addEventListener("click", () => $("loadFile").click());
  $("loadFile").addEventListener("change", (e) => {
    const file = e.target.files[0];
    e.target.value = "";
    if (file) load(file);
  });
  $("exportBtn").addEventListener("click", () => {
    if ($("reportMenu").hidden) openReportMenu();
    else $("reportMenu").hidden = true;
  });
  document.addEventListener("click", (e) => {
    const b = e.target.closest("[data-report]");
    if (b) {
      $("reportMenu").hidden = true;
      if (b.dataset.report === "raw") exportJSON();
      else downloadReport(b.dataset.report);
      return;
    }
    if (!e.target.closest("#reportMenu, #exportBtn")) $("reportMenu").hidden = true;
  });

  for (const b of document.querySelectorAll("[data-units]")) b.addEventListener("click", () => setUnits(b.dataset.units));
  $("themeBtn").addEventListener("click", () => {
    const next = effectiveTheme() === "dark" ? "light" : "dark";
    document.documentElement.dataset.theme = next;
    pref.set("es-theme", next);
    renderThemeIcon();
    state.shafts.readColors();
  });
  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => {
    renderThemeIcon();
    state.shafts.readColors();
  });

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") { closeMenu(); $("reportMenu").hidden = true; return; }
    if (e.target.closest("input, select, textarea, button, summary") || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === " ") { e.preventDefault(); $("playBtn").click(); }
    else if (e.key === ".") send({ type: "step" });
  });
}

// -------------------------------------------------------------------- start

async function init() {
  U.setSystem(pref.get("es-units") || "metric");
  for (const b of document.querySelectorAll("[data-units]")) b.setAttribute("aria-pressed", String(b.dataset.units === U.getSystem()));
  renderThemeIcon();
  initHelp();
  state.shafts = new Shafts($("shafts"), $("canvasWrap"), (car, x, y) => openMenu(car, x + 8, y + 8));
  wire();
  try {
    const [presets, defaults, catalog] = await Promise.all([api("/api/presets"), api("/api/defaults"), api("/api/catalog")]);
    state.presets = presets;
    state.catalog = catalog;
    state.defaults = defaults;
    state.file = structuredClone(defaults);
    const p = presets.find((x) => x.id === defaults.presetId);
    if (p) state.file.name = p.name;
  } catch (e) {
    toast(`Could not reach the ElevatorSim server: ${e.message}`);
    return;
  }
  $("seed").value = state.file.run.seed;
  renderInputs();
  renderCompliance();
  await recommend({ restart: false });
  connect();
}

init();
