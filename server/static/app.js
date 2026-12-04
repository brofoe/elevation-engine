// Elevation Engine UI. All numbers come from the Go server (design results,
// simulation frames, assessments); this file only collects inputs, sends
// them and presents what comes back.
import { Shafts } from "./shafts.js";
import * as U from "./units.js";
import { initHelp, helpButton as hb, HELP } from "./help.js";
import { createTour } from "./tour.js";

const $ = (id) => document.getElementById(id);
const LOADS = [630, 800, 1000, 1250, 1600];
const SPEEDS = [1.0, 1.6, 2.5, 3.5, 5.0, 6.0];

const state = {
  presets: [],
  catalog: null,       // code families and their declarable facts
  file: null,          // the project (scenario.File), always SI units
  evaluation: null,    // design.Plan (every zone) for the current inputs, plus typicalCar and relevant
  recommendation: null,
  recKey: "",          // building and code the recommendation was made for
  zoneSel: 0,          // zone the car inputs edit, in a zoned design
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

// ------------------------------------------------------------------ zones
//
// A design is one group, or zones (ADR-0011): state.file.design.zones,
// lowest first, each { top, cars, ratedLoadKg, speed }. The last zone's top
// is 0, meaning the building's top floor, so it follows the floor count.
// The car inputs edit the selected zone.

function zoned() { return (state.file.design.zones || []).length > 1; }
function zoneCount() { return zoned() ? state.file.design.zones.length : 1; }
function curDesign() {
  const d = state.file.design;
  if (!zoned()) return d;
  state.zoneSel = Math.min(state.zoneSel, d.zones.length - 1);
  return d.zones[state.zoneSel];
}
// zoneTag is a zone's short name for car labels: L, M, M1, H.
function zoneTag(name) {
  if (!name) return "";
  const [word, n] = name.split(" ");
  return word[0] + (n || "");
}
// carLabel names car i (numbered across zones): "Car 3", or "Car H2".
function carLabel(i) {
  const zs = state.started?.zones || [];
  let n = i;
  for (const z of zs) {
    if (n < z.cars) {
      const tag = z.name ? zoneTag(z.name) : "";
      return `Car ${tag}${/\d$/.test(tag) ? "-" : ""}${n + 1}`; // M1-2, not M12
    }
    n -= z.cars;
  }
  return `Car ${i + 1}`;
}
function carZone(i) {
  let n = i;
  for (const z of state.started?.zones || []) {
    if (n < z.cars) return z;
    n -= z.cars;
  }
  return null;
}
// firstFloor is the lowest floor zone i of the file's design serves.
function firstFloor(i) {
  return i === 0 ? 2 : state.file.design.zones[i - 1].top + 1;
}
function topFloor(i) {
  const zs = state.file.design.zones;
  return i === zs.length - 1 || !zs[i].top ? state.file.building.floors : zs[i].top;
}
// planToDesign turns a design.Plan from the server into the file's design.
function planToDesign(plan) {
  const zs = plan.zones.map((z, i) => ({
    top: i === plan.zones.length - 1 ? 0 : z.floors, cars: z.cars, ratedLoadKg: z.ratedLoadKg, speed: z.speed,
  }));
  if (zs.length === 1) return { cars: zs[0].cars, ratedLoadKg: zs[0].ratedLoadKg, speed: zs[0].speed };
  return { cars: zs[0].cars, ratedLoadKg: zs[0].ratedLoadKg, speed: zs[0].speed, zones: zs };
}
function describePlan(plan) {
  if (plan.zones.length === 1) return describeDesign(plan.zones[0], plan.zones[0].persons);
  return `${plan.zones.length} zones, ${plan.cars} cars`;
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
  // The car inputs edit the single group, or the selected zone.
  { id: "cars", get: () => curDesign().cars, set: (f, v) => { curDesign().cars = Math.round(v); } },
  { id: "ratedLoad", kind: "mass", si: [100, 5000, 50], imperialStep: 100, get: () => curDesign().ratedLoadKg, set: (f, v) => { curDesign().ratedLoadKg = Math.round(v); } },
  { id: "speed", kind: "speed", si: [0.25, 12, 0.1], imperialStep: 10, get: () => curDesign().speed, set: (f, v) => { curDesign().speed = Math.round(v * 1000) / 1000; } },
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
  renderZones();
  renderWorkspaces();
}

// renderZones shows the zone count, the zone list (with each zone's
// result once evaluated) and the selected zone's top floor.
function renderZones() {
  const n = zoneCount();
  const floors = state.file.building.floors;
  const avail = state.recommendation && state.recKey === recKey() ? state.recommendation.byZones.length : 4;
  for (const b of $("zoneSeg").children) {
    const k = +b.dataset.zones;
    b.setAttribute("aria-pressed", String(k === n));
    b.disabled = k > 1 && (k > avail || floors - 1 < 2 * k);
  }
  const list = $("zoneList");
  list.hidden = $("zoneTopBox").hidden = !zoned();
  $("carsTotal").hidden = !zoned();
  if (!zoned()) return;
  const d = state.file.design;
  curDesign(); // clamps the selection
  const ev = state.evaluation && state.evaluation.zones.length === n ? state.evaluation : null;
  setText($("carsTotal"), `${d.zones.reduce((s, z) => s + z.cars, 0)} cars`);
  list.innerHTML = d.zones.map((z, i) => {
    const r = ev?.zones[i];
    const pill = r ? passIcon(r.pass) : "";
    return `<button type="button" class="zone-row" data-zone="${i}" aria-pressed="${i === state.zoneSel}">
      <span class="zone-name">${esc(zoneName(i, n))} <span class="zone-floors">floors ${firstFloor(i)}–${topFloor(i)}</span></span>
      <span class="zone-design">${z.cars} × ${esc(U.fmt("mass", z.ratedLoadKg))} · ${esc(U.fmt("speed", z.speed))}</span>${pill}</button>`;
  }).join("");
  const last = state.zoneSel === d.zones.length - 1;
  const el = $("zoneTop");
  el.disabled = last;
  el.value = topFloor(state.zoneSel);
  el.min = firstFloor(state.zoneSel);
  el.max = last ? floors : topFloor(state.zoneSel + 1) - 1;
  el.closest(".input").classList.remove("invalid");
  setText($("zoneTopUnit"), last ? "the top floor" : `from floor ${firstFloor(state.zoneSel)}`);
}

// zoneName mirrors design.ZoneName.
function zoneName(i, n) {
  if (n <= 1) return "";
  if (i === 0) return "Low-rise";
  if (i === n - 1) return "High-rise";
  return n === 3 ? "Mid-rise" : `Mid-rise ${i}`;
}

function passIcon(pass) {
  return pass
    ? `<span class="pill st-pass" title="Meets targets">${icon("check")}</span>`
    : `<span class="pill st-fail" title="Misses targets">${icon("x")}</span>`;
}

function selectZone(i) {
  state.zoneSel = i;
  renderInputs();
  renderCheck();
}

function recKey() {
  const f = state.file;
  return JSON.stringify([f.building, f.criteria, comp().code]);
}

// setZoneCount fills the design with the best plan for k zones (one group
// when k is 1), asking the server for the plans if they are out of date.
async function setZoneCount(k) {
  if (state.recommendation?.byZones && state.recKey === recKey()) {
    const plan = state.recommendation.byZones[k - 1];
    if (!plan) return;
    state.file.design = planToDesign(plan);
    state.zoneSel = 0;
    renderInputs();
    renderRecNote(plan);
    renderTradeoff();
    await evaluate();
    startRun({ replay: false });
    return;
  }
  await recommend({ restart: false, apply: false });
  if (state.recommendation) await setZoneCount(k);
}

function renderPresetSelect() {
  const sel = $("preset");
  const id = state.file.presetId || "custom";
  sel.innerHTML = state.presets.map((p) => `<option value="${esc(p.id)}">${esc(p.name)} · ${p.floors} floors</option>`).join("")
    + `<option value="custom">Custom building</option>`;
  sel.value = state.presets.some((p) => p.id === id) ? id : "custom";
  const p = state.presets.find((x) => x.id === sel.value);
  $("presetDesc").textContent = p ? p.description : "Your own building. Pick a preset to start over.";
  $("customBuilding").hidden = !!p;
  $("customizeBtn").hidden = !p;
  renderSummaries();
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
    renderFireFloor();
    renderCheck();
    renderZones();
    renderCarPlaceholders();
    renderCarChoices();
    renderDeclarations();
    renderComplianceSummary();
  } catch (e) {
    if (seq !== evalSeq) return;
    state.evaluation = null;
    const v = $("verdict");
    v.className = "pill st-input";
    v.innerHTML = `${icon("alert")}Check inputs`;
    $("designLine").textContent = e.message;
    renderSummaries();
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
  const plan = state.evaluation;
  if (!plan) return;
  const crit = state.file.criteria;
  const v = $("verdict");
  v.className = `pill ${plan.pass ? "st-pass" : "st-fail"}`;
  v.innerHTML = plan.pass ? `${icon("check")}Meets targets` : `${icon("x")}Misses targets`;
  const many = plan.zones.length > 1;
  const sel = many ? Math.min(state.zoneSel, plan.zones.length - 1) : 0;
  const c = plan.zones[sel];
  $("designLine").textContent = describePlan(plan);

  // Zoned: one row per zone (click to show its numbers below).
  $("zoneCheck").hidden = $("meterZone").hidden = !many;
  if (many) {
    $("zoneCheckBody").innerHTML = plan.zones.map((z, i) => `<tr class="pick${i === sel ? " current" : ""}" data-zone="${i}" title="Show this zone">
      <td>${esc(z.name)}</td><td>${Math.max(2, z.lowestServed || 2)}–${z.floors}</td>
      <td>${z.interval.toFixed(1)} s</td><td>${z.hc5Percent.toFixed(1)}%</td><td>${passIcon(z.pass)}</td></tr>`).join("");
    $("meterZone").textContent = `${c.name}: ${describeDesign(c, c.persons)}, ${c.population.toLocaleString()} people`;
  }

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
  const items = (plan.failures || []).map((f, i) => {
    const fix = (plan.fixes || [])[i];
    return `<li>${icon("alert")}<span>${esc(cap(f))}${fix ? `: ${esc(fix)}.` : "."}</span></li>`;
  });
  for (const extra of (plan.fixes || []).slice((plan.failures || []).length)) {
    items.push(`<li>${icon("alert")}<span>${esc(cap(extra))}.</span></li>`);
  }
  fixes.innerHTML = items.join("");
  fixes.hidden = items.length === 0;
  renderSummaries();
}
function cap(s) { return s ? s[0].toUpperCase() + s.slice(1) : s; }

// --------------------------------------------------------------- recommend

// recommend asks for the recommended design and, unless apply is false,
// fills it in: one group when that meets the targets, otherwise the fewest
// zones that do.
// choosePreset loads a preset building and its targets, then recommends a
// design for it.
async function choosePreset(id) {
  if (id === "custom") {
    state.file.presetId = "";
    renderPresetSelect();
    $("customBuilding").querySelector("input")?.focus();
    return;
  }
  const p = state.presets.find((x) => x.id === id);
  if (!p) return;
  const prevPreset = state.presets.find((x) => x.name === state.file.name);
  state.file.presetId = p.id;
  state.file.building = { floors: p.floors, floorHeight: p.floorHeight, population: p.population };
  state.file.criteria = { ...p.criteria };
  if (p.usage) Object.assign(energyIn(), p.usage);
  renderEnergy();
  if (!state.file.name || prevPreset) state.file.name = p.name;
  state.zoneSel = 0;
  renderInputs();
  await recommend();
}

async function recommend({ restart = true, apply = true } = {}) {
  const btn = $("recommendBtn");
  btn.disabled = true;
  try {
    const key = recKey();
    const rec = await api("/api/recommend", state.file);
    state.recommendation = rec;
    state.recKey = key;
    if (apply) {
      state.file.design = planToDesign(rec.design);
      state.zoneSel = 0;
      renderRecNote(rec.design);
    }
    renderInputs();
    renderTradeoff();
    if (apply) {
      await evaluate();
      if (restart) startRun({ replay: false });
    }
  } catch (e) {
    toast(e.message);
  } finally {
    btn.disabled = false;
  }
}

// renderRecNote explains the plan just filled in from the recommendation.
function renderRecNote(plan) {
  const rec = state.recommendation;
  if (!rec) return;
  // The code the recommendation was made for, which may no longer be the
  // project's: the note stays true after a code switch.
  const madeFor = JSON.parse(state.recKey || "[]")[2];
  const code = (state.catalog?.codes.find((x) => x.id === madeFor) || codeInfo())?.short || "the code";
  $("recNote").title = `Only car sizes that meet ${code} accessibility minimums are considered.`;
  const best = rec.pass && rec.design.zones.length === plan.zones.length;
  let html;
  const k = plan.zones.length;
  if (!plan.pass && rec.pass) {
    const need = rec.design.zones.length;
    html = `${icon("alert")} The closest ${k === 1 ? "single group" : `${k}-zone plan`} misses the targets; ${need === 1 ? "one group" : `${need} zones`} can meet them.`;
  } else if (!plan.pass) {
    html = `${icon("alert")} <b>No plan of up to 4 zones meets the targets.</b> The closest is filled in; revisit the population or the targets (sky lobbies are not modelled).`;
  } else if (plan.zones.length === 1) {
    html = `${icon("check")} The smallest group that meets both targets.`;
  } else if (best) {
    html = `${icon("check")} One group of up to 8 cars can't serve this building: ${k} zones, each serving the lobby and its own floors, with the fewest cars.`;
  } else {
    const more = plan.cars - rec.design.cars;
    const than = rec.design.zones.length === 1 ? "one group" : `${rec.design.zones.length} zones`;
    html = `${icon("check")} The best ${k === 1 ? "single group" : `${k}-zone plan`}`
      + (more > 0 ? `: ${more} more car${more === 1 ? "" : "s"} than ${than} (${rec.design.cars}).` : ".");
  }
  $("recNote").innerHTML = html;
}

// renderFireWays offers the two ways to get the fire service cars the code
// asks for when the recommended cars can't be them (ADR-0029): separate
// fire service cars, or the group's cars as stretcher cars that serve as
// fire service cars, with the hoistways each takes and a one-click
// comparison. Every number comes from /api/recommend.
function renderFireWays() {
  const box = $("fireWays");
  const fs = state.recommendation?.fireService;
  if (!fs || state.recKey !== recKey()) { box.hidden = true; return; }
  const sep = fs.separate, grp = fs.group, fc = sep.fireCar, n = fc.count || 1;
  const code = codeInfo()?.short || "The code";
  const inUse = fireWayInUse();
  const opt = (way, title, line) => `<div class="fw-opt${inUse === way ? " current" : ""}">
      <b>${title}</b><span>${line}</span>
      ${inUse === way ? `<span class="fw-in">In use</span>` : `<button type="button" class="btn small" data-fireway="${way}">Use</button>`}
    </div>`;
  const hoist = (h) => `<strong>${h}&nbsp;hoistways</strong>`;
  const status = inUse ? `<small class="fw-state ok">${icon("check")}${inUse === "separate" ? "separate cars" : "stretcher cars"}</small>` : `<small class="fw-state">${grp ? "choose 1 of 2" : "add cars"}</small>`;
  let html = `<summary><span>Fire service cars</span> <button class="help" data-help="fireWays"></button>${status}</summary>
    <p>${esc(code)} needs ${n === 1 ? "a fire service car" : `${n} fire service cars`} of at least ${U.fmt("mass", fc.ratedLoadKg)} that take${n === 1 ? "s" : ""} a stretcher; these cars are too small.${grp ? "" : " Each zone's cars serve only their own floors."}</p>`;
  html += opt("separate", `Add ${n} separate fire service car${n === 1 ? "" : "s"}`,
    `${sep.design.cars} + ${n} cars, ${hoist(sep.hoistways)}`);
  if (grp) {
    const z = grp.design.zones[0];
    html += opt("group", `Make the group's cars stretcher cars`,
      `${z.cars} × ${U.fmt("mass", z.ratedLoadKg)} at ${U.fmt("speed", z.speed)}, ${hoist(grp.hoistways)}; firefighters take ${n} of them in a fire`);
    html += `<button type="button" class="btn block" data-fireway="compare">${icon("compare")}Compare both in A·B</button>`;
  }
  setHTML(box, html);
  box.hidden = false;
}

// fireWayInUse names the way the project follows now, if either.
function fireWayInUse() {
  const fs = state.recommendation?.fireService;
  const c = state.file.compliance || {};
  const same = (plan) => JSON.stringify(planToDesign(plan)) === JSON.stringify(planToDesign(designPlan(state.file.design)));
  if (fs && same(fs.separate.design) && sameFireCar(c.fireServiceCar, fs.separate.fireCar)) return "separate";
  if (fs?.group && same(fs.group.design) && !c.fireServiceCar && sameSize(c.car, fs.group.car)) return "group";
  return "";
}

// designPlan turns the file's design into the plan shape planToDesign reads.
function designPlan(d) {
  const zs = d.zones && d.zones.length ? d.zones : [d];
  return { zones: zs.map((z, i) => ({ floors: z.top, cars: z.cars, ratedLoadKg: z.ratedLoadKg, speed: z.speed, last: i === zs.length - 1 })) };
}

// withFireWay returns a copy of a project file that follows one way.
function withFireWay(file, way) {
  const fs = state.recommendation.fireService;
  const f = structuredClone(file);
  const c = f.compliance ||= {};
  const w = fs[way];
  f.design = planToDesign(w.design);
  if (way === "separate") {
    c.fireServiceCar = structuredClone(w.fireCar);
    c.car = { widthMm: 0, depthMm: 0, doorMm: 0 };
  } else {
    c.fireServiceCar = undefined;
    c.car = { ...w.car };
  }
  return f;
}

async function useFireWay(way) {
  const fs = state.recommendation?.fireService;
  if (!fs?.[way]) return;
  const before = JSON.stringify(state.file.design);
  const f = withFireWay(state.file, way);
  state.file.design = f.design;
  state.file.compliance = f.compliance;
  state.customCar = false;
  renderInputs();
  renderCompliance();
  renderTradeoff();
  toast(way === "separate"
    ? `Separate fire service cars: ${fireCarText(fs.separate.fireCar)}.`
    : `The group's cars are stretcher cars, ${sizeText(fs.group.car)}, and serve as fire service cars.`);
  if (JSON.stringify(state.file.design) !== before) {
    await evaluate();
    startRun({ replay: false });
  }
  onComplianceChanged();
}

// compareFireWays puts one way in each workspace, A separate fire service
// cars and B the group's stretcher cars, and opens the comparison.
async function compareFireWays() {
  if (!state.recommendation?.fireService?.group) return;
  const w = snapshot();
  const name = w.file.name || "Untitled";
  const make = (way, label) => {
    const x = structuredClone(w);
    x.file = withFireWay(w.file, way);
    x.file.name = `${name}, ${label}`;
    x.file.run.actions = [];
    x.actions = [];
    x.assessment = null;
    x.assessKey = "";
    x.customCar = false;
    return x;
  };
  state.workspaces.a = make("separate", "separate fire service cars");
  state.workspaces.b = make("group", "stretcher cars as fire service");
  restore(state.workspaces[state.active]);
  await showProject();
  renderWorkspaces();
  toast("A has separate fire service cars, B the group's stretcher cars. Checking both…");
  setTab("compare");
}

function renderTradeoff() {
  renderFireWays();
  const rec = state.recommendation;
  const box = $("tradeoff");
  if (!rec) { box.hidden = true; return; }
  box.hidden = false;
  const n = zoneCount();
  const zoning = rec.byZones.length > 1;
  $("zoningTable").hidden = !zoning;
  $("carCountTable").hidden = n > 1;
  $("tradeoffTitle").textContent = zoning ? "Compare zoning and car counts" : "Compare car counts";
  if (n > 1) $("tradeoffTitle").textContent = "Compare zoning";
  $("zoningBody").innerHTML = rec.byZones.map((p, i) => {
    const splits = p.zones.map((z) => `${Math.max(2, z.lowestServed || 2)}–${z.floors}`).join(", ");
    return `<tr class="pick${i + 1 === n ? " current" : ""}" data-zones="${i + 1}" title="Use this plan">
      <td>${i === 0 ? "One group" : i + 1}</td><td>${p.cars}</td><td>${splits}</td><td>${passIcon(p.pass)}</td></tr>`;
  }).join("");
  const cur = state.file.design;
  $("tradeoffBody").innerHTML = rec.perCarCount.map((c, i) => {
    const current = n === 1 && c.cars === cur.cars && c.ratedLoadKg === cur.ratedLoadKg && c.speed === cur.speed;
    const status = c.pass ? `<span class="pill st-pass" title="Meets targets">${icon("check")}</span>` : `<span class="pill st-fail" title="Misses targets">${icon("x")}</span>`;
    return `<tr class="pick${current ? " current" : ""}" data-i="${i}" title="Use this design">
      <td>${c.cars}</td><td>${U.toDisplay("mass", c.ratedLoadKg).toLocaleString()}</td><td>${U.toDisplay("speed", c.speed)}</td>
      <td>${c.interval.toFixed(1)} s</td><td>${c.hc5Percent.toFixed(1)}%</td><td>${status}</td></tr>`;
  }).join("");
  $("carCountTable").querySelector("thead").innerHTML = `<tr><th>Cars</th><th>${U.label("mass")}</th><th>${U.label("speed")}</th><th>Interval</th><th>HC5</th><th></th></tr>`;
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
  c.code ||= state.catalog?.codes[0]?.id || "asme-ibc"; // the first code is the default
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

// renderFireFloor shows the fire floor the scenarios use: the one entered,
// else the top floor (the placeholder). One above a lowered building's top
// shows blank, as the server then uses the top floor.
function renderFireFloor() {
  const el = $("fireFloor");
  const top = state.file.building.floors;
  const ff = comp().fireFloor || 0;
  if (document.activeElement !== el) {
    el.value = ff > 1 && ff <= top ? String(ff) : "";
    el.closest(".input").classList.remove("invalid");
  }
  el.placeholder = `${top} (top)`;
  el.max = String(top);
}

function codeInfo() {
  return state.catalog?.codes.find((x) => x.id === comp().code) || state.catalog?.codes[0];
}

// renderCompliance redraws the whole card: on start, load, code or unit change.
// ------------------------------------------------------------------ energy
//
// Energy & cost inputs (ADR-0025): a tariff, maintenance, the drives and
// the building's usage. Amounts are in the chosen currency, with no unit
// conversion; the estimate itself comes from the server.

function energyIn() {
  state.file.energy ||= structuredClone(state.defaults.energy);
  return state.file.energy;
}

function renderEnergy() {
  const e = energyIn();
  const put = (id, v) => { const el = $(id); if (document.activeElement !== el) { el.value = v; el.closest(".input").classList.remove("invalid"); } };
  put("enPrice", e.pricePerKWh);
  put("enMaint", e.maintenancePerCar);
  put("enTrips", e.tripsPerPerson);
  put("enDays", e.daysPerYear);
  put("enCur", e.currency);
  for (const b of $("regenSeg").querySelectorAll("button")) b.setAttribute("aria-pressed", String((b.dataset.regen === "1") === !!e.regenerative));
  renderEnergyLabels();
}

function renderEnergyLabels() {
  const e = energyIn();
  setText($("enPriceUnit"), `${e.currency} per kWh`);
  setText($("enMaintUnit"), `${e.currency} per car a year`);
  setText($("usageSummary"), `${e.maintenancePerCar.toLocaleString()} ${e.currency} a car, ${e.tripsPerPerson} trips a day`);
  renderSummaries();
}

function wireEnergy() {
  const num = (id, key, min, max, whole) => $(id).addEventListener("input", (ev) => {
    const v = parseFloat(ev.target.value);
    const box = ev.target.closest(".input");
    const ok = Number.isFinite(v) && v >= min && v <= max && (!whole || Number.isInteger(v));
    box.classList.toggle("invalid", !ok);
    if (!ok) return;
    energyIn()[key] = v;
    renderEnergyLabels();
    onComplianceChanged();
  });
  num("enPrice", "pricePerKWh", 0, 10);
  num("enMaint", "maintenancePerCar", 0, 1e6);
  num("enTrips", "tripsPerPerson", 0.1, 50);
  num("enDays", "daysPerYear", 1, 366, true);
  $("enCur").addEventListener("input", (ev) => {
    const c = ev.target.value.trim();
    if (!c) return;
    energyIn().currency = c.slice(0, 8);
    renderEnergyLabels();
    onComplianceChanged();
  });
  $("regenSeg").addEventListener("click", (ev) => {
    const b = ev.target.closest("button[data-regen]");
    if (!b) return;
    energyIn().regenerative = b.dataset.regen === "1";
    renderEnergy();
    onComplianceChanged();
  });
}

// renderEnergyResult shows the assessment's yearly estimate.
function renderEnergyResult(en) {
  if (!en || !en.zones) return "";
  const e = en.inputs, cur = e.currency;
  const n = (v) => Math.round(v).toLocaleString();
  const perTrip = en.zones.length === 1 ? `${en.zones[0].whPerTrip.toFixed(1)} Wh per passenger trip` : en.zones.map((z) => `${z.name.toLowerCase()} ${z.whPerTrip.toFixed(1)} Wh`).join(", ") + " per passenger trip";
  const regen = e.regenerative
    ? `Regenerative drives return ${n(en.returnKWh)} kWh a year (${Math.round(100 * en.returnKWh / Math.max(1, en.runningKWh))}% of the running energy), already subtracted.`
    : `Regenerative drives would return about ${n(en.returnKWh)} kWh a year (${Math.round(100 * en.returnKWh / Math.max(1, en.runningKWh))}% of the running energy).`;
  return `
    <h3>Energy and operating cost ${hb("energyResult")}</h3>
    <div class="tiles energy-tiles">
      <div class="tile"><span>Energy a year</span><strong>${n(en.totalKWh)}<small>kWh</small></strong><small class="sub">${n(en.kWhPerCar)} kWh a car, ${en.cars} car${en.cars === 1 ? "" : "s"}</small></div>
      <div class="tile"><span>Operating cost a year</span><strong>${n(en.operatingCost)}<small>${esc(cur)}</small></strong><small class="sub">energy ${n(en.energyCost)} + maintenance ${n(en.maintenanceCost)}</small></div>
    </div>
    <p class="sub energy-note">Estimate: ${esc(perTrip)}, ${n(en.runningKWh)} kWh running and ${n(en.standbyKWh)} kWh standby a year. ${esc(regen)}</p>`;
}

function renderCompliance() {
  if (!state.catalog) return;
  const c = comp();
  const seg = $("codeSeg");
  if (!seg.children.length) {
    seg.innerHTML = state.catalog.codes.map((x) =>
      `<button type="button" data-code="${esc(x.id)}" title="${esc(x.name)}">${esc(x.short)}</button>`).join("");
  }
  for (const b of seg.children) b.setAttribute("aria-pressed", String(b.dataset.code === c.code));

  $("declList").dataset.key = ""; // answers may have changed (load)
  renderDeclarations();
  $("carSizeZones").hidden = !zoned();
  renderEnergy();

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
  $("fireCarFields").hidden = !c.fireServiceCar;
  renderFireFloor();
  renderCarPlaceholders();
  renderCarChoices();
  renderComplianceSummary();
}

// carOptions are the server's ready-made cars for this building and code:
// a stretcher shape for the group's load and the code-minimum fire service
// car (compliance.CarOptions). After a safety check, the assessment's.
function carOptions() {
  return state.evaluation?.options || state.assessment?.options;
}

const sameSize = (a, b) => !!a && !!b && a.widthMm === b.widthMm && a.depthMm === b.depthMm && a.doorMm === b.doorMm;
const dims = (w, d) => `${U.toDisplay("mm", w).toLocaleString()} × ${U.fmt("mm", d)}`;
const sizeText = (s) => `${dims(s.widthMm, s.depthMm)}, door ${U.fmt("mm", s.doorMm)}`;
function fireCarText(fc) {
  const n = fc.count || 1;
  return `${n} × ${U.fmt("mass", fc.ratedLoadKg)}, ${sizeText(fc.size)}`;
}
function sameFireCar(a, b) {
  return !!a && !!b && (a.count || 1) === (b.count || 1) && a.ratedLoadKg === b.ratedLoadKg && (a.speed || 0) === (b.speed || 0) && sameSize(a.size, b.size);
}

// carShape names the car size choice: typical (nothing entered), the
// stretcher option, or custom.
function carShape() {
  const car = comp().car;
  if (!car.widthMm && !car.depthMm && !car.doorMm) return "typical";
  return !state.customCar && sameSize(car, carOptions()?.stretcher) ? "stretcher" : "custom";
}

// renderCarChoices shows which car shape and fire service option is chosen,
// and what each one-click choice is.
function renderCarChoices() {
  const c = comp();
  const opt = carOptions();
  const shape = carShape();
  for (const b of $("carShapeSeg").children) b.setAttribute("aria-pressed", String(b.dataset.shape === shape));
  $("carShapeSeg").querySelector("[data-shape=stretcher]").disabled = !opt?.stretcher;
  const load = opt ? U.fmt("mass", opt.ratedLoadKg) : "";
  const code = codeInfo()?.short || "";
  let hint = "";
  if (!opt) hint = "";
  else if (opt.stretcher) hint = `Stretcher: a deep car, ${sizeText(opt.stretcher)}. It takes an ambulance stretcher lying flat and meets the ${code} accessibility and area limits for ${load}.`;
  else hint = `No standard stretcher car fits ${load} under ${code}: a deep car is narrower than the accessibility minimum, and a wider one is too large for its load. Use separate fire service cars, or a larger rated load.`;
  if (shape === "typical") hint = `Typical: the ISO 4190-1 car for ${load}, assumed until you enter a size. ` + hint;
  setText($("carShapeHint"), hint);

  const fc = c.fireServiceCar;
  for (const b of $("fireCarSeg").children) b.setAttribute("aria-pressed", String(b.dataset.fc === (fc ? "separate" : "group")));
  const min = opt?.fireCar;
  setText($("fireCarHint"), fc
    ? (min && sameFireCar(fc, min) ? `The ${code} minimum: ${fireCarText(min)}, taking a stretcher. Edit below if yours differ.` : "Your fire service cars, outside the passenger group.")
    : `The passenger cars are the fire service cars${codeInfo()?.fireService ? ` (${codeInfo().fireService.basis})` : ""}, so they must meet the fire service size and serve every floor.${min ? ` Separate cars start at the ${code} minimum: ${fireCarText(min)}.` : ""}`);
  $("fcMinimum").hidden = !fc || !min || sameFireCar(fc, min);

  // The Elevators card's quick switches (ADR-0033).
  for (const b of $("carTypeSeg").children) b.setAttribute("aria-pressed", String((b.dataset.type === "stretcher") === (shape === "stretcher")));
  const st = $("carTypeSeg").querySelector("[data-type=stretcher]");
  st.disabled = !opt?.stretcher && shape !== "stretcher";
  st.title = st.disabled ? `No standard stretcher car fits ${load} under ${code}` : "";
  for (const b of $("fsSeg").children) b.setAttribute("aria-pressed", String(b.dataset.fs === (fc ? "separate" : "group")));
  const n = fireServiceCount();
  setText($("fsGroupBtn"), n ? `${n} of these` : "From these");
  renderCarKindHint();
}

// fireServiceCount is how many of the group's cars the code makes fire
// service cars (its rules file's header).
function fireServiceCount() {
  const n = codeInfo()?.fireService?.cars || 0;
  return Math.min(n, state.started?.cars || n);
}

// renderCarKindHint says, under the Elevators card's switches, which cars
// are the fire service cars and how to change them.
function renderCarKindHint() {
  const fc = comp().fireServiceCar;
  const ids = state.frame?.fireService || [];
  let hint = "";
  if (fc) hint = `${fc.count || 1} separate fire service car${(fc.count || 1) === 1 ? "" : "s"} of ${U.fmt("mass", fc.ratedLoadKg)}, set under Code & fire.`;
  else if (ids.length) hint = `Fire service: ${ids.map(carLabel).join(" and ")}. Click another car in the run to swap.`;
  setText($("carKindHint"), hint);
  const key = $("fsKey");
  key.hidden = !ids.length;
}

// zoneStart is the across-zone number of the first car of car i's zone.
function zoneStart(i) {
  let first = 0;
  for (const z of state.started?.zones || []) {
    if (i < first + z.cars) return first;
    first += z.cars;
  }
  return first;
}

// fireServiceSwap is what making car i a fire service car would do: the
// group's chosen cars (numbered from 1 in their group, oldest choice first,
// as compliance.Project.FireCars) and the car it replaces; null when car i
// can't be one (separate fire service cars, already one, another zone).
function fireServiceSwap(i) {
  const ids = state.frame?.fireService || [];
  if (comp().fireServiceCar || !ids.length || ids.includes(i)) return null;
  const first = zoneStart(ids[0]);
  if (zoneStart(i) !== first) return null;
  const base = comp().fireCars?.length ? comp().fireCars.filter((n) => ids.includes(first + n - 1)) : ids.map((id) => id - first + 1);
  const next = [...base, i - first + 1].slice(-ids.length);
  const dropped = first + base.find((n) => !next.includes(n)) - 1;
  return { next, dropped };
}

// makeFireCar makes car i one of the project's fire service cars in place
// of the oldest choice: the live run takes it after a recall from now on.
function makeFireCar(i) {
  const swap = fireServiceSwap(i);
  if (!swap) return;
  comp().fireCars = swap.next;
  toast(`${carLabel(i)} is now a fire service car, in place of ${carLabel(swap.dropped)}.`);
  onComplianceChanged();
  // An evacuation holds its fire service cars from the start: run it again.
  if (currentMode() === "evacuation" && currentDispatch() === "fire") startRun({ replay: false });
}

// setFireCarMode switches between the group's cars as fire service cars
// and separate ones, which start from the code minimum (its rules file:
// IBC §3007 two 1,600 kg cars; EN 81-72 one stretcher lift).
function setFireCarMode(separate) {
  const c = comp();
  if (separate === !!c.fireServiceCar) return;
  if (!separate) c.fireServiceCar = undefined;
  else {
    const min = carOptions()?.fireCar;
    const fs = codeInfo()?.fireService;
    c.fireServiceCar = min ? structuredClone(min)
      : { count: fs?.cars || 1, ratedLoadKg: fs?.ratedLoadKg || 1600, speed: 0, size: { widthMm: 0, depthMm: 0, doorMm: 0 } };
  }
  renderCompliance();
  onComplianceChanged();
}

// setCarShape picks the car size: typical, the stretcher option or custom.
function setCarShape(shape) {
  if (shape === carShape()) return;
  const c = comp();
  state.customCar = shape === "custom";
  if (shape === "typical") c.car = { widthMm: 0, depthMm: 0, doorMm: 0 };
  else if (shape === "stretcher") c.car = { ...carOptions().stretcher };
  else if (!c.car.widthMm && state.evaluation?.typicalCar) c.car = { ...state.evaluation.typicalCar }; // start from the car assumed now
  renderCompliance();
  onComplianceChanged();
}

// applyRemedy makes a one-click change from the car options: the stretcher
// car size, the code-minimum fire service cars, or the typical car.
function applyRemedy(id) {
  const c = comp();
  const opt = carOptions();
  state.customCar = false;
  if (id === "stretcherCar" && opt?.stretcher) {
    c.car = { ...opt.stretcher };
    toast(`Passenger cars: stretcher size, ${sizeText(opt.stretcher)}.`);
  } else if (id === "fireCar" && opt?.fireCar) {
    c.fireServiceCar = structuredClone(opt.fireCar);
    toast(`Separate fire service cars: ${fireCarText(opt.fireCar)}.`);
  } else if (id === "typicalCar") {
    c.car = { widthMm: 0, depthMm: 0, doorMm: 0 };
    toast("Passenger cars: the typical size for the rated load.");
  } else if (id === "standbyCars" && standbyFix()) {
    declareStandby(standbyFix().cars);
    return;
  } else return;
  renderCompliance();
  onComplianceChanged();
}

// remedyLabel is the button text for a one-click fix.
function remedyLabel(id) {
  const opt = carOptions();
  const c = comp();
  if (id === "stretcherCar") return `Use stretcher cars (${dims(opt.stretcher.widthMm, opt.stretcher.depthMm)})`;
  if (id === "fireCar") {
    const n = opt.fireCar.count || 1;
    return c.fireServiceCar ? "Use the code-minimum fire service cars" : `Add ${n} fire service car${n === 1 ? "" : "s"} (${U.fmt("mass", opt.fireCar.ratedLoadKg)}, stretcher)`;
  }
  if (id === "typicalCar") return "Use the typical car";
  if (id === "standbyCars") {
    const o = standbyFix();
    return `Run ${carsText(o.cars)} of each group on standby power (${Math.round(o.powerKW).toLocaleString()} kW)`;
  }
  return id;
}

// standbyFix is the fewest standby cars that meet the evacuation target.
function standbyFix() {
  const pl = state.assessment?.safety.powerLoss;
  return pl?.recommended ? pl.options[pl.recommended] : null;
}

function remedyButtons(ids) {
  const opt = carOptions();
  const ok = (id) => id === "typicalCar" || (id === "standbyCars" ? !!standbyFix() : id === "stretcherCar" ? !!opt?.stretcher : !!opt?.fireCar);
  return (ids || []).filter(ok).map((id) =>
    `<button type="button" class="btn small" data-remedy="${esc(id)}">${icon("check")}${esc(remedyLabel(id))}</button>`).join("");
}

// relevantDeclarations splits the code's questions into those that matter
// for this building (from the server's evaluation) and the rest, e.g. the
// extra exit stair below 128 m, or express hoistways for a single group.
function relevantDeclarations() {
  const info = codeInfo();
  const rel = state.evaluation?.relevant;
  if (!rel) return [info.declarable, []];
  const set = new Set(rel);
  return [info.declarable.filter((d) => set.has(d.name)), info.declarable.filter((d) => !set.has(d.name))];
}

// renderDeclarations redraws the questions when the code or the set of
// relevant ones changes (not on every evaluation, so focus isn't lost).
function renderDeclarations() {
  const info = codeInfo();
  const [main, more] = relevantDeclarations();
  const key = JSON.stringify([info.id, main.map((d) => d.name)]);
  if ($("declList").dataset.key === key) return;
  $("declList").dataset.key = key;
  for (const d of info.declarable) HELP[`decl:${d.name}`] = [d.short, `${cap(d.label)}.${d.unit ? ` In ${d.unit}.` : ""}`];
  $("declList").innerHTML = main.map(declRow).join("");
  $("declListMore").innerHTML = more.map(declRow).join("");
  $("declMore").hidden = !more.length;
  $("declMoreTitle").textContent = `Not needed for this building (${more.length})`;
}

// declRow is one question: yes / no / not declared, or a number.
function declRow(d) {
  const v = comp().declared[d.name];
  const help = `<button class="help" data-help="decl:${esc(d.name)}"></button>`;
  if (!d.yesNo) {
    const val = v === undefined ? "" : v;
    return `<div class="decl-row" id="decl-${esc(d.name)}"><span class="decl-label">${esc(d.short)} ${help}</span>
      <div class="input num"><input type="number" min="1" max="${d.whole ? 50 : 600}" step="1" inputmode="${d.whole ? "numeric" : "decimal"}" data-decl-num="${esc(d.name)}"${d.whole ? " data-whole" : ""} value="${val}" placeholder="not set" aria-label="${esc(d.short)}"><span class="unit">${esc(d.unit)}</span></div></div>`;
  }
  const opt = (val, text, label) => `<button type="button" data-v="${val}" aria-pressed="${String(v === undefined ? val === "" : String(v) === val)}" aria-label="${label}">${text}</button>`;
  return `<div class="decl-row" id="decl-${esc(d.name)}"><span class="decl-label">${esc(d.short)} ${help}</span>
    <div class="seg tri" role="group" aria-label="${esc(d.short)}" data-decl="${esc(d.name)}">${opt("", "–", "Not declared")}${opt("1", "Yes", "Yes")}${opt("0", "No", "No")}</div></div>`;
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
  const [main] = relevantDeclarations();
  const total = main.length;
  const answered = main.filter((d) => c.declared[d.name] !== undefined).length;
  const pill = $("declCount");
  pill.className = `pill ${answered === total ? "st-pass" : "st-input"}`;
  setText(pill, `${answered}/${total} declared`);
  setText($("declSummary"), `${answered} of ${total} answered`);
  renderSummaries();

  const mm = (v) => U.fmt("mm", v);
  const car = c.car;
  const entered = car.widthMm > 0 && car.depthMm > 0;
  let carText = entered ? dims(car.widthMm, car.depthMm) : "typical for the rated load";
  if (car.doorMm > 0) carText += `, door ${mm(car.doorMm)}`;
  else if (entered) carText += ", typical door";
  setText($("carSizeSummary"), carText);
  const fc = c.fireServiceCar;
  setText($("fireCarSummary"), fc ? `${fc.count || 1} separate, ${U.fmt("mass", fc.ratedLoadKg)}` : "the group's cars");
  if (carShape() === "stretcher") setText($("carSizeSummary"), `stretcher, ${dims(car.widthMm, car.depthMm)}`);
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
  renderCarChoices();
  renderComplianceSummary();
  // The live run reads the fire floor and standby cars for later what-ifs.
  if (state.wsReady && state.started) send({ type: "project", project: state.file });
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
  if (row.closest("#declMore")) $("declMore").open = true;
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
    renderTradeoff(); // the fire service ways were for the old code: hide them
    onComplianceChanged();
    evaluate(); // which questions apply depends on the code
  });
  $("declBox").addEventListener("click", (e) => {
    const b = e.target.closest(".seg[data-decl] button");
    if (!b) return;
    const name = b.parentElement.dataset.decl;
    if (b.dataset.v === "") delete comp().declared[name];
    else comp().declared[name] = +b.dataset.v;
    for (const x of b.parentElement.children) x.setAttribute("aria-pressed", String(x === b));
    onComplianceChanged();
  });
  $("declBox").addEventListener("input", (e) => {
    const el = e.target.closest("input[data-decl-num]");
    if (!el) return;
    const name = el.dataset.declNum;
    const box = el.closest(".input");
    if (el.value.trim() === "") {
      box.classList.remove("invalid");
      delete comp().declared[name];
    } else {
      const v = parseFloat(el.value);
      if (!isFinite(v) || v < +el.min || v > +el.max || (el.dataset.whole !== undefined && !Number.isInteger(v))) { box.classList.add("invalid"); return; }
      box.classList.remove("invalid");
      comp().declared[name] = v;
    }
    onComplianceChanged();
  });
  for (const fd of OPT_FIELDS) {
    const el = $(fd.id);
    el.addEventListener("input", () => onOptFieldInput(fd, el));
  }
  $("fireCarSeg").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-fc]");
    if (b) setFireCarMode(b.dataset.fc === "separate");
  });
  $("fsSeg").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-fs]");
    if (b) setFireCarMode(b.dataset.fs === "separate");
  });
  $("carTypeSeg").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-type]");
    if (!b || b.disabled) return;
    if (b.dataset.type === "stretcher") setCarShape("stretcher");
    else if (carShape() === "stretcher") setCarShape("typical");
  });
  $("fcMinimum").addEventListener("click", () => applyRemedy("fireCar"));
  $("carShapeSeg").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-shape]");
    if (!b || b.disabled) return;
    setCarShape(b.dataset.shape);
    if (b.dataset.shape === "custom") $("carWidth").focus();
  });
  $("safetyOut").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-answer]");
    if (b) openDeclaration(b.dataset.answer);
    const r = e.target.closest("button[data-remedy]");
    if (r) applyRemedy(r.dataset.remedy);
    const sb = e.target.closest("button[data-standby]");
    if (sb) declareStandby(+sb.dataset.standby);
  });
  $("fireFloor").addEventListener("input", (e) => {
    const el = e.target, box = el.closest(".input"), c = comp();
    const raw = el.value.trim();
    if (raw === "") delete c.fireFloor;
    else {
      const v = Number(raw);
      if (!Number.isInteger(v) || v < 2 || v > state.file.building.floors) { box.classList.add("invalid"); return; }
      c.fireFloor = v;
    }
    box.classList.remove("invalid");
    onComplianceChanged();
    // An evacuation fire floor first starts from its fire: run it again.
    if (currentMode() === "evacuation" && currentDispatch() === "fire") startRun({ replay: false });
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
    else if (m.type === "capture") onCapture(m);
    else if (m.type === "error") toast(m.message);
  };
  ws.onclose = () => {
    state.wsReady = false;
    const pill = $("runPill");
    pill.className = "pill st-fail";
    pill.textContent = "Reconnecting…";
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
  state.view3d?.setBuilding(m);
  closeMenu();
  const chips = $("carChips");
  chips.innerHTML = "";
  chips.style.minHeight = "";
  state.chipsH = 0;
  chips.classList.toggle("compact", m.cars > 10); // many cars: short chips, so the shafts keep their room
  let i = 0;
  for (const z of m.zones) {
    let row = chips;
    if (z.name) { // a zone's cars on their own row, after its name
      row = document.createElement("div");
      row.className = "zone-group";
      const label = document.createElement("span");
      label.className = "zone-label";
      label.textContent = `${z.name} · ${z.lowest}–${z.top}`;
      row.appendChild(label);
      chips.appendChild(row);
    }
    for (let k = 0; k < z.cars; k++, i++) {
      const car = i;
      const b = document.createElement("button");
      b.type = "button";
      b.className = "car-chip";
      b.dataset.car = car;
      b.innerHTML = `<span class="dot"></span>${esc(m.cars > 10 ? carLabel(car).replace("Car ", "") : carLabel(car))}<b class="fs-tag" hidden title="Fire service car">FS</b><span class="meta"></span>`;
      b.setAttribute("aria-label", carLabel(car));
      b.addEventListener("click", () => {
        const r = b.getBoundingClientRect();
        openMenu(car, r.left, r.bottom + 6);
      });
      row.appendChild(b);
    }
  }
  $("demandBox").hidden = m.mode === "evacuation";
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
  state.view3d?.push(fr);
  setText($("clock"), clock(fr.seconds));

  const pill = $("runPill");
  if (fr.finished) {
    const evac = state.started && state.started.mode === "evacuation";
    pill.className = `pill ${evac ? "st-pass" : "st-na"}`;
    setHTML(pill, evac ? `${icon("check")}Evacuated` : "Time limit");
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
  for (const c of fr.cars) {
    const capacity = state.started?.zones[c.zone]?.capacity || 0;
    const chip = document.querySelector(`.car-chip[data-car="${c.id}"]`);
    if (!chip) continue;
    const cls = `car-chip${c.stuck ? " stuck" : c.armed ? " armed" : c.recalled ? " recalled" : c.outOfService ? " oos" : ""}`;
    if (chip.className !== cls) chip.className = cls;
    const status = c.noPower ? "No power" : c.stuck ? "Stuck" : c.recalled ? "Recalled"
      : c.phaseII ? (c.direction ? `Firefighters ▲ ${c.phaseII}` : `Firefighters · ${c.floor}`)
      : c.outOfService ? (fr.fire && fr.fireCars?.includes(c.id) ? "Held for firefighters" : "Out of service")
      : c.direction > 0 ? `▲ ${c.target || ""}` : c.direction < 0 ? `▼ ${c.target || ""}` : `Floor ${c.floor}`;
    const compact = fr.cars.length > 10;
    // Compact chips keep the state short; the dot's colour shows recall.
    const status2 = c.noPower ? "no power" : c.stuck ? "stuck" : c.outOfService && !c.recalled ? "off"
      : c.direction > 0 ? `▲ ${c.target || ""}` : c.direction < 0 ? `▼ ${c.target || ""}` : `${c.floor === 1 ? "L" : c.floor}`;
    const text = compact ? `${status2} · ${c.load}` : `${status} · ${c.load}/${capacity}${c.armed && !c.stuck ? " · fault armed" : ""}`;
    const meta = chip.querySelector(".meta");
    if (meta.textContent !== text) meta.textContent = text;
    const fsTag = chip.querySelector(".fs-tag");
    const notFS = !fr.fireService?.includes(c.id);
    if (fsTag.hidden !== notFS) fsTag.hidden = notFS;
  }
  const fsKey = JSON.stringify(fr.fireService || []);
  if (fsKey !== state.fsKey) {
    state.fsKey = fsKey;
    renderCarKindHint();
  }
  // The chips re-wrap as their text changes length. Let their area only
  // grow during a run, so the view below doesn't jump up and down (a
  // button there would move out from under the pointer).
  const chipsEl = $("carChips");
  const chipsH = chipsEl.offsetHeight;
  if (chipsH > (state.chipsH || 0)) {
    state.chipsH = chipsH;
    chipsEl.style.minHeight = `${chipsH}px`;
  }

  // Emergency figures (ADR-0032) come with the live metrics.
  if (fr.live) state.emergency = fr.emergency || null;
  const em = state.emergency;

  // Fire recall banner.
  const rb = $("recallBanner");
  rb.hidden = !fr.recall;
  $("recallBtn").disabled = !!fr.recall;
  if (fr.recall) {
    const recalled = fr.cars.filter((c) => c.recalled).length;
    const ff = fr.cars.filter((c) => c.phaseII);
    const stuck = fr.cars.filter((c) => c.stuck).length;
    const taken = ff.length ? ` Firefighters have ${ff.map((c) => carLabel(c.id)).join(" and ")} (Phase II).` : "";
    let text = recalled + ff.length === fr.cars.length
      ? (ff.length
        ? `Fire recall complete.${taken}${recalled ? ` The other cars wait at the lobby with their doors open.` : ""}`
        : "Fire recall complete: every car is at the lobby with its doors open, ready for firefighters (Phase II).")
      : `Fire recall: ${recalled} of ${fr.cars.length} cars at the lobby with doors open. Nobody else can board.${taken}`;
    if (stuck) text += ` ${stuck} car${stuck === 1 ? " is" : "s are"} stuck and cannot return.`;
    if (fr.fire && fr.fireCars?.length) {
      // ADR-0027: firefighters take the fire service cars as each is back.
      const crews = fr.cars.filter((c) => c.phaseII === fr.staging && c.floor === fr.staging && c.doors > 0.5).length;
      const names = fr.fireCars.map(carLabel).join(" and ");
      text = `Fire on floor ${fr.fire}. Every car returns nonstop to the lobby and opens; nobody else can board. Firefighters take ${names} as each is back and ride to floor ${fr.staging}, below the fire: `
        + (crews === fr.fireCars.length ? `every crew is there.` : `${crews} of ${fr.fireCars.length} crews there.`)
        + ` ${recalled} car${recalled === 1 ? "" : "s"} wait${recalled === 1 ? "s" : ""} at the lobby.`
        + (stuck ? ` ${stuck} car${stuck === 1 ? " is" : "s are"} stuck and cannot return.` : "");
    } else if (!ff.length && recalled > 0) text += " Click a recalled car for firefighter service.";
    setText($("recallText"), text);
    // The scenario's figures, as email 3 promised them, once each is reached.
    const figsR = em?.recall ? [
      ["All cars recalled", em.allBack ? durText(em.allBack) : "…"],
      ["Left at landings", `${em.atLandings ?? 0}`],
      ...(em.stagingFloor ? [[`Crews at floor ${em.stagingFloor}`, em.crewsUp ? durText(em.crewsUp) : "…"]] : []),
    ] : [];
    setHTML($("recallFigs"), emFigs(figsR));
  }

  // Power loss banner (ADR-0026).
  const pb = $("powerBanner");
  pb.hidden = !fr.power;
  $("powerBtn").disabled = !!fr.power;
  if (fr.power) {
    const trapped = fr.cars.filter((c) => !c.recalled && !c.phaseII).reduce((n, c) => n + c.load, 0);
    const down = fr.cars.filter((c) => c.recalled || c.phaseII).length;
    const per = `${fr.standbyCars} car${fr.standbyCars === 1 ? "" : "s"} of each group at a time`;
    let text;
    if (fr.power === "out") {
      text = fr.standbyCars
        ? `Power failure: every car stopped where it is, ${trapped} people trapped. Standby power starts within 60 s.`
        : `Power failure with no standby power: every car stays where it stopped, ${trapped} people trapped.`;
    } else if (down === fr.cars.length) {
      const ff = fr.cars.filter((c) => c.phaseII).map((c) => carLabel(c.id));
      text = `On standby power, everyone is out of the cars: ${ff.length
        ? `firefighters have ${ff.join(" and ")}${ff.length < fr.cars.length ? ", the other cars wait at the lobby with their doors open" : ""}`
        : "every car is at the lobby with its doors open"}. Standby power runs ${per}.`;
    } else {
      text = `On standby power, ${per}: ${down} of ${fr.cars.length} cars lowered to the lobby, ${trapped} people still in cars.`;
    }
    setText($("powerText"), text);
    const figsP = em?.power ? [
      ["Trapped at the failure", `${em.trapped ?? 0}`],
      ["Longest trapped", em.longestTrapped ? durText(em.longestTrapped) + (em.allOut ? "" : " so far") : "–"],
      ["Everyone out", em.allOut ? durText(em.allOut) : em.trapped ? "…" : "–"],
    ] : [];
    setHTML($("powerFigs"), emFigs(figsP));
  }

  $("fireKey").hidden = !fr.fire;
  $("crewKey").hidden = !fr.staging;
  const evNote = $("evacNote");
  if (evNote) {
    const held = fr.fireCars?.length ? ` ${fr.fireCars.map(carLabel).join(" and ")} ${fr.fireCars.length === 1 ? "is" : "are"} held for firefighters.` : "";
    setText(evNote, fr.fire && !fr.recall ? `Fire on floor ${fr.fire}: it empties first, then the floors above it, then those below.${held}` : "");
  }
  if (fr.live) renderLive(fr.live);
  if (state.menuCar >= 0) renderMenu();
}

// emFigs is the row of figures under an emergency banner: [label, value].
function emFigs(list) {
  return list.map(([k, v]) => `<span class="em-fig"><small>${esc(k)}</small><b>${esc(v)}</b></span>`).join("");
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
  setText($("metricsSum"), `${l.waiting.toLocaleString()} waiting, ${l.riding.toLocaleString()} riding${l.avgWait > 0 ? `, average wait ${Math.round(l.avgWait)} s` : ""}`);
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
  renderCheckBar();
}

// ------------------------------------------------------------- car menu

function openMenu(car, x, y) {
  state.menuCar = car;
  state.shafts.select(car);
  state.view3d?.select(car);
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
  state.view3d?.select(-1);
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
  ];
  if (!c.noPower) {
    items.push(c.stuck || c.armed
      ? ["release", "check", "Release fault", c.stuck ? "Levels to the nearest floor and lets riders out." : "Cancels the armed fault."]
      : ["stick", "alert", "Stuck between floors", "Stops dead in the shaft with riders trapped until released. A parked car sticks as soon as it next moves."]);
  }
  const fsSwap = fireServiceSwap(i);
  if (fsSwap) items.push(["makeFireCar", "fire", "Make it a fire service car", `Firefighters take it in a fire, in place of ${carLabel(fsSwap.dropped)}. Changes the project.`]);
  if (c.recalled) {
    const below = state.frame?.staging;
    items.unshift(["firefighter", "fire", "Firefighter service (Phase II)", below
      ? `Firefighters take the car nonstop to floor ${below}, below the fire; its doors stay open there.`
      : "Firefighters take the car nonstop to the floor below the fire (the project's fire floor); its doors stay open there."]);
  }
  const key = JSON.stringify([i, items.map((x) => x[0])]);
  const m = $("carMenu");
  if (m.dataset.key === key) return;
  m.dataset.key = key;
  const z = carZone(i);
  m.innerHTML = `<h4>${esc(carLabel(i))}${z?.name ? ` <small>${esc(z.name)} zone</small>` : ""}</h4>` + items.map(([kind, ic, title, desc]) =>
    `<button type="button" role="menuitem" data-kind="${kind}">${icon(ic)}<span><b>${title}</b><small>${desc}</small></span></button>`).join("");
}

// ----------------------------------------------------------- safety check

// assess runs the safety check. quiet re-checks after a declaration change:
// the simulations are cached server-side, so it needs no spinner.
let assessSeq = 0;
async function assess({ quiet = false } = {}) {
  const seq = ++assessSeq;
  const btns = [$("assessBtn"), $("cbAssess")];
  $("safetyOut").classList.toggle("busy", quiet);
  if (!quiet) {
    for (const b of btns) {
      b.disabled = true;
      b.innerHTML = `<span class="spinner"></span><span>Simulating…</span>`;
    }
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
    if (seq === assessSeq) $("safetyOut").classList.remove("busy");
    if (!quiet) {
      for (const b of btns) {
        b.disabled = false;
        b.innerHTML = `${icon("shield")}<span>Run safety check</span>`;
      }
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

const carsText = (n) => `${n} car${n === 1 ? "" : "s"}`;

// dur splits seconds into a figure's number and unit: seconds below two
// minutes, else minutes.
function dur(sec) {
  return sec < 120 ? [sec.toFixed(0), "s"] : [(sec / 60).toFixed(1), "min"];
}
const durText = (sec) => dur(sec).join(" ");

// figs is a row of figures: [label, [value, unit], note].
function figs(list) {
  return `<div class="tiles figs">${list.map(([label, [v, unit], sub]) =>
    `<div class="tile"><span>${esc(label)}</span><strong>${esc(String(v))}${unit ? `<small>${esc(unit)}</small>` : ""}</strong>${sub ? `<small class="sub">${esc(sub)}</small>` : ""}</div>`).join("")}</div>`;
}

// evacChart draws the share of occupants out against minutes for each
// evacuation run (ADR-0027), with the target, and a table of the same
// numbers. The curves are the server's: the minutes until each further 5%
// is out. wireEvacChart adds the hover readout.
const EVAC = { W: 320, H: 184, L: 34, R: 12, T: 22, B: 22 };
function evacChart(series, target, fireFloor) {
  const { W, H, L, R, T, B } = EVAC;
  const pw = W - L - R, ph = H - T - B;
  const ends = series.filter((x) => x.ev.complete).map((x) => x.ev.minutes100);
  const top = Math.max(1, target || 0, ...(ends.length ? ends : series.map((x) => x.ev.minutes100)));
  const raw = top / 4, mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 5, 10].map((k) => k * mag).find((v) => v >= raw);
  const xmax = Math.ceil((top * 1.04) / step) * step;
  const x = (m) => L + (Math.min(m, xmax * 1.5) / xmax) * pw;
  const y = (p) => T + ph - (p / 100) * ph;
  const f = (v) => v.toFixed(1);
  let g = "";
  for (const p of [50, 90, 100]) {
    g += `<line class="gl" x1="${L}" x2="${W - R}" y1="${f(y(p))}" y2="${f(y(p))}"/><text class="tick" x="${L - 6}" y="${f(y(p) + 3.5)}" text-anchor="end">${p}%</text>`;
  }
  g += `<line class="ax" x1="${L}" x2="${W - R}" y1="${f(y(0))}" y2="${f(y(0))}"/>`;
  for (let m = 0; m <= xmax + 1e-9; m += step) {
    const last = m + step > xmax + 1e-9;
    g += `<text class="tick" x="${f(x(m))}" y="${H - 6}" text-anchor="${m === 0 ? "start" : last ? "end" : "middle"}">${+m.toFixed(1)}${last ? " min" : ""}</text>`;
  }
  if (target) {
    const at = target / xmax;
    g += `<line class="tg" x1="${f(x(target))}" x2="${f(x(target))}" y1="${T - 6}" y2="${f(y(0))}"/><text class="tl" x="${f(x(target))}" y="${T - 10}" text-anchor="${at > 0.8 ? "end" : at < 0.2 ? "start" : "middle"}">Target ${target} min</text>`;
  }
  const lines = [...series].reverse().map((sr) => {
    // A run that never finishes stays flat after the last share it reached.
    const pts = [[0, 0]];
    for (const [i, m] of sr.ev.curve.entries()) {
      if (!sr.ev.complete && m >= sr.ev.minutes100) { pts.push([xmax, pts.at(-1)[1]]); break; }
      pts.push([m, 5 * (i + 1)]);
    }
    const dots = sr.ev.complete ? (sr.key === 1 ? [50, 90, 100] : [100])
      .map((p) => `<circle cx="${f(x(sr.ev.curve[p / 5 - 1]))}" cy="${f(y(p))}" r="4"/>`).join("") : "";
    return `<g class="s${sr.key}"><polyline points="${pts.map(([m, p]) => `${f(x(m))},${f(y(p))}`).join(" ")}"/>${dots}</g>`;
  }).join("");
  const label = series.map((sr) => `${sr.name}: everyone out ${sr.ev.complete ? `in ${mins(sr.ev.minutes100)}` : "not reached"}`).join("; ");
  const row = (name, fn) => `<tr><th>${esc(name)}</th>${series.map((sr) => `<td class="v">${esc(fn(sr.ev))}</td>`).join("")}</tr>`;
  const reached = (e, m) => (e.complete || m < e.minutes100 ? mins(m) : "not reached");
  return `<div class="evac-chart">
    <ul class="chart-legend">${series.map((sr) => `<li><i class="lk s${sr.key}"></i><span>${esc(sr.name)}</span><b>${sr.ev.complete ? mins(sr.ev.minutes100) : sr.ev.cars === 0 ? "no car for occupants" : "not finished"}</b></li>`).join("")}</ul>
    <svg viewBox="0 0 ${W} ${H}" role="img" tabindex="0" aria-label="Share of occupants out against minutes. ${esc(label)}${target ? `. Target ${target} min` : ""}">
      <defs><clipPath id="evacClip"><rect x="${L - 6}" y="0" width="${pw + 12}" height="${H}"/></clipPath></defs>
      ${g}<g clip-path="url(#evacClip)">${lines}</g>
      <line class="xh" x1="${L}" x2="${W - R}" y1="0" y2="0" visibility="hidden"/>
      <rect class="hit" x="${L}" y="${T - 6}" width="${pw}" height="${ph + 12}"/>
    </svg>
    <div class="chart-tip" hidden></div>
    <details class="chart-table"><summary>Table</summary>
      <table class="cmp-table"><thead><tr><th></th>${series.map((sr) => `<th class="v"><i class="lk s${sr.key}"></i>${esc(sr.short)}</th>`).join("")}</tr></thead><tbody>
        ${row("50% out", (e) => reached(e, e.minutes50))}${row("90% out", (e) => reached(e, e.minutes90))}${row("Everyone out", (e) => reached(e, e.minutes100))}
        ${row(`Fire floor (${fireFloor}) out`, (e) => reached(e, e.fireFloorOut))}${row("Top floor out", (e) => reached(e, e.topFloor))}
      </tbody></table></details>
  </div>`;
}

// wireEvacChart adds the readout: a horizontal crosshair snaps to the
// nearest 5% and lists every run's minutes until that share is out (the
// server's numbers, read, not interpolated). Arrow keys do the same.
function wireEvacChart(box, series) {
  if (!box) return;
  const svg = box.querySelector("svg"), tip = box.querySelector(".chart-tip"), xh = svg.querySelector(".xh");
  const { W, H, T, B } = EVAC;
  const ph = H - T - B;
  let cur = 0;
  const hide = () => { tip.hidden = true; xh.setAttribute("visibility", "hidden"); };
  const show = (p, px) => {
    cur = p;
    const yy = T + ph - (p / 100) * ph;
    xh.setAttribute("y1", yy);
    xh.setAttribute("y2", yy);
    xh.setAttribute("visibility", "visible");
    const head = document.createElement("div");
    head.className = "th";
    head.textContent = p === 100 ? "Everyone out" : `${p}% out`;
    const rows = series.map((sr) => {
      const m = sr.ev.curve[p / 5 - 1];
      const r = document.createElement("div");
      r.className = "tr";
      const k = document.createElement("i");
      k.className = `lk s${sr.key}`;
      const b = document.createElement("b");
      b.textContent = sr.ev.complete || m < sr.ev.minutes100 ? mins(m) : "not reached";
      const n = document.createElement("span");
      n.textContent = sr.short;
      r.append(k, b, n);
      return r;
    });
    tip.replaceChildren(head, ...rows);
    tip.hidden = false;
    const rect = svg.getBoundingClientRect();
    const scale = rect.width / W;
    const lineY = svg.offsetTop + yy * scale;
    const above = lineY - tip.offsetHeight - 8;
    tip.style.top = `${above >= svg.offsetTop ? above : lineY + 8}px`;
    const right = px === undefined || px < rect.width / 2;
    tip.style.left = right ? `${rect.width - tip.offsetWidth - 2}px` : `${EVAC.L * scale + 2}px`;
  };
  const fromPointer = (e) => {
    const rect = svg.getBoundingClientRect();
    const vy = (e.clientY - rect.top) * (H / rect.height);
    const p = Math.min(20, Math.max(1, Math.round(((T + ph - vy) / ph) * 20))) * 5;
    show(p, e.clientX - rect.left);
  };
  svg.addEventListener("pointermove", fromPointer);
  svg.addEventListener("pointerdown", fromPointer);
  svg.addEventListener("pointerleave", hide);
  svg.addEventListener("focus", () => show(cur || 50));
  svg.addEventListener("blur", hide);
  svg.addEventListener("keydown", (e) => {
    const d = { ArrowUp: 5, ArrowRight: 5, ArrowDown: -5, ArrowLeft: -5 }[e.key];
    if (d) { e.preventDefault(); show(Math.min(100, Math.max(5, (cur || 50) + d))); }
    else if (e.key === "Escape") hide();
  });
}

// standbyTable answers how big the standby power must be (ADR-0027): one
// row per number of cars of each group it runs at once, with the server's
// figures for each, and a button that declares that row.
function standbyTable(pl, target) {
  const one = (v) => v.toFixed(1);
  const rows = pl.options.slice(1).map((o) => {
    const sel = o.cars === pl.standbyCars;
    const e = o.evacuation;
    const ok = e.complete && target && e.minutes100 <= target;
    const mark = target ? `<span class="okmark ${ok ? "ok" : "no"}" title="${ok ? "Meets" : "Misses"} the ${target} min target">${icon(ok ? "check" : "x")}</span>` : "";
    return `<tr${sel ? ' class="sel"' : ""}>
      <td>${o.cars}</td>
      <td class="v">${Math.round(o.powerKW).toLocaleString()}</td>
      <td class="v">${o.complete ? one(o.worstReleased / 60) : `>${Math.round(o.worstReleased / 60)}`}</td>
      <td class="v">${Math.round(o.servicePercent)}%</td>
      <td class="v">${mark}${e.complete ? one(e.minutes100) : e.cars === 0 ? "no car" : `>${Math.round(e.minutes100)}`}</td>
      <td class="act">${sel ? `<small>${pl.assumed ? "assumed" : "declared"}</small>` : `<button type="button" class="btn small" data-standby="${o.cars}" aria-label="Declare standby power for ${carsText(o.cars)} of each group">Use</button>`}</td></tr>`;
  }).join("");
  const rec = pl.recommended ? pl.options[pl.recommended] : null;
  const answer = !target ? "Declare the evacuation target to find the smallest standby power that meets it."
    : rec ? `The smallest that evacuates within ${target} min: <b>${carsText(rec.cars)} of each group, ${Math.round(rec.powerKW).toLocaleString()} kW</b>.`
      : `No standby power evacuates the building within ${target} min, even running every car: add cars or speed, or agree a longer target.`;
  return `<p class="answer">${answer}</p>
    <table class="cmp-table standby-table">
    <thead><tr><th>Cars</th><th class="v">Power<small>kW</small></th><th class="v">Trapped<small>min</small></th><th class="v">Service<small>demand</small></th><th class="v">Evac.<small>min</small></th><th></th></tr></thead>
    <tbody>${rows}</tbody></table>
    <p class="sub">Cars of each group running at once on standby power. Power is their peak demand (${Math.round(pl.peakKWPerCar)} kW a car, UNVERIFIED${pl.fireCarKW ? `, plus ${Math.round(pl.fireCarKW)} kW for the separate fire service cars` : ""}), before starting current, other loads and margins; trapped is the longest anyone waits in a car (worst run); service is the share of the morning demand they carry; "no car" means firefighters hold every car that runs.</p>`;
}

// declareStandby declares how many cars of each group standby power runs.
function declareStandby(n) {
  comp().declared.standbyCars = n;
  toast(`Standby power runs ${carsText(n)} of each group at once.`);
  renderCompliance();
  onComplianceChanged();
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
  const oneLine = (o) => o.requirement
    ? `with ${o.carsInService} car${o.carsInService === 1 ? "" : "s"} left, interval ${o.requirement.interval.mean.toFixed(1)} s (target ${crit.maxInterval} s); carries ${Math.round(o.deliveredPercent)}% of the target demand`
    : (o.failures || [])[0] || "no car remains in service";
  let oneText;
  if (s.zones?.length) {
    oneText = s.zones.map((z) => `${z.name}: ${oneLine(z.oneCarOut)}.`).join(" ");
  } else {
    oneText = cap(oneLine(one)) + ".";
  }
  const onePass = s.zones?.length ? s.zones.every((z) => z.oneCarOut.pass) : one.pass;
  if (!onePass) oneText += " Add a car, or agree with the owner that service degrades during maintenance.";

  // Fire recall, evacuation and power loss show what our scenario email
  // promised (ADR-0027) as figures first, then the detail. Every number is
  // the server's; the pills repeat the checklist's verdict.
  const item = (id) => a.checklist.items.find((it) => it.id === id);
  const judged = (id, ok, ic) => {
    const it = item(id);
    if (!ok) return statusPill("fail");
    if (it && it.status !== "not-applicable") return statusPill(itemStatus(it));
    return `<span class="pill st-info">${icon(ic)}Measured</span>`;
  };
  const target = comp().declared.evacuationTargetMin;
  const fireFloor = s.fire.floor;

  const fr = s.fireRecall;
  const crewCars = fr.separateFireCar
    ? `the ${carsText(fr.fireCars)} kept for firefighters`
    : `${fr.fireCars} of the passenger cars`;
  const frFigs = figs([
    ["All cars recalled", fr.complete ? dur(fr.allRecalled.mean) : ["–", ""], fr.complete ? `worst ${durText(fr.worstRecalled)}` : "not within 30 min"],
    ["Left at landings", [fr.leftWaiting.mean.toFixed(0), "people"], "to use the stairs"],
    [`Crews at floor ${fr.stagingFloor}`, fr.phaseIIComplete ? dur(fr.crewsUp.mean) : ["–", ""], fr.phaseIIComplete ? "after the alarm" : "not within 30 min"],
  ]);
  const frText = `Alarm ${fr.alarmMinute} minutes into the morning rush, fire on floor ${fireFloor}. Phase I: every car returns nonstop to the lobby and opens, bringing ${fr.returned.mean.toFixed(0)} riders down; nobody else can board.`
    + (fr.phaseIIComplete
      ? ` Phase II: firefighters take ${crewCars} as each is back (the last ${durText(fr.fireCarsReady.mean)} after the alarm) and ride to floor ${fr.stagingFloor}, below the fire, in ${durText(fr.phaseIIRide)}. Their own time to reach the building comes on top.`
      : ` Phase II: firefighters could not reach floor ${fr.stagingFloor} within 30 minutes.`);

  const ev = s.evacuation;
  const col = s.evacuationCollective;
  const pl = s.powerLoss;
  // Series keep their color whichever are shown (color follows the run).
  const evSeries = [{ key: 1, ev, name: ev.held ? `${ev.held} held for firefighters, ${ev.cars} carrying` : `Every car (${ev.cars})`, short: ev.held ? `${ev.held} held` : "Every car" }];
  if (ev.held && s.evacuationAllCars) evSeries.push({ key: 2, ev: s.evacuationAllCars, name: `Every car (${s.evacuationAllCars.cars})`, short: "Every car" });
  if (pl.standbyCars) evSeries.push({ key: 3, ev: pl.evacuation, name: `Standby power, ${carsText(pl.standbyCars)} of each group`, short: "Standby" });
  const evFigs = figs([
    ["50% out", [ev.minutes50.toFixed(1), "min"], ""],
    ["90% out", [ev.minutes90.toFixed(1), "min"], ""],
    ["100% out", ev.complete ? [ev.minutes100.toFixed(1), "min"] : ["–", ""], target ? `target ${target} min` : "no target declared"],
  ]);
  const evText = (ev.complete
    ? `${ev.people.toLocaleString()} people, everyone ready at once. The cars empty the fire floor (${fireFloor}) first, clear in ${mins(ev.fireFloorOut)}, then the floors above it nearest first, then those below; the top floor is clear in ${mins(ev.topFloor)}.`
    : `Not everyone is out within ${mins(ev.minutes100)}.`)
    + (ev.held ? ` ${cap(carsText(ev.held))} ${ev.held === 1 ? "is" : "are"} held for firefighters from the start, the conservative case the checklist judges.` : "")
    + (col.complete ? ` Ordinary collective control would leave the top floor until ${mins(col.topFloor)}.` : "")
    + (s.zones?.length ? ` By zone, everyone out in: ${s.zones.map((z) => `${z.name.toLowerCase()} ${mins(z.evacuation.minutes100)}`).join(", ")}.` : "")
    + (target ? "" : " Declare the evacuation target agreed with the fire engineer to judge it.");

  // Power loss on standby power (ADR-0026, ADR-0027).
  const plFigs = figs([
    ["Longest trapped", pl.complete ? dur(pl.worstReleased) : [">60", "min"], `${pl.trapped.mean.toFixed(0)} people in the cars`],
    ["Service on standby", [Math.round(pl.servicePercent), "%"], `of the morning demand, interval ${pl.serviceInterval.toFixed(0)} s`],
    ["Standby power", [Math.round(pl.powerKW).toLocaleString(), "kW"], `${carsText(pl.standbyCars)} of each group at once`],
  ]);
  const plText = `The power fails ${pl.failMinute} minutes into the morning rush. Standby power starts within ${pl.startSeconds.toFixed(0)} s and lowers ${carsText(pl.standbyCars)} of each group at a time to the lobby, fullest first: everyone is out of the cars in ${durText(pl.allReleased.mean)} on average. Then those cars run a limited service.`
    + (pl.assumed ? ` ${cap(carsText(pl.standbyCars))} ${pl.standbyCars === 1 ? "is" : "are"} assumed (the fire service cars); choose your standby power below.` : "");

  const cl = a.checklist;
  const order = ["fail", "warn", "needs-input", "pass", "not-applicable"];
  const items = [...cl.items].sort((x, y) => order.indexOf(itemStatus(x)) - order.indexOf(itemStatus(y)));
  const sm = cl.summary;

  const sim = a.simulation;
  const simLine = (z) => {
    const rq = z.requirement;
    return `interval ${rq.interval.mean.toFixed(1)} s, carries ${Math.round(rq.hc5.mean)} of ${Math.round(rq.arrivalsPer5m)} people per 5 min, average wait ${rq.avgWait.mean.toFixed(0)} s`;
  };
  const simText = (sim.zones.length > 1
    ? `At the target demand (interval target ${crit.maxInterval} s): ` + sim.zones.map((z) => `${z.name}, ${simLine(z)}${z.pass ? "" : " (misses)"}.`).join(" ")
    : `At the target demand (${Math.round(sim.zones[0].requirement.arrivalsPer5m)} people per 5 min): ${simLine(sim.zones[0])}; target interval ${crit.maxInterval} s.`)
    + (sim.pass ? "" : " The formula is optimistic for this design: add a car, or use larger or faster cars.");

  // Two-way traffic (ADR-0024): wait, travel and throughput per profile.
  const zoned = sim.zones.length > 1;
  const traffic = sim.zones.flatMap((z) => (z.traffic || []).map((t) => ({ z, t })));
  const trafficOK = traffic.every(({ t }) => t.deliveredOk);
  const trafficLines = traffic.map(({ z, t }) => {
    const ch = t.check;
    const name = zoned ? `${z.name} zone, ${t.profile.name.toLowerCase()}` : t.profile.name;
    return `<p><b>${esc(name)}</b> (${esc(t.mix)}): carries ${Math.round(ch.hc5.mean)} of ${Math.round(ch.arrivalsPer5m)} people per 5 min${t.deliveredOk ? "" : " and falls behind"}; average wait ${ch.avgWait.mean.toFixed(0)} s, average travel ${ch.avgTravel.mean.toFixed(0)} s.</p>`;
  }).join("");

  out.innerHTML = `
    ${renderVerdict(a.verdict)}
    <h3>Scenarios (simulated)</h3>
    <div class="scenario"><div class="body">
      <div class="title"><span>Morning rush ${hb("simCheck")}</span>${statusPill(sim.pass ? "pass" : "fail")}</div><p>${esc(simText)}</p></div></div>
    ${traffic.length ? `<div class="scenario"><div class="body">
      <div class="title"><span>Lunch and two-way traffic ${hb("trafficScenario")}</span>${statusPill(trafficOK ? "pass" : "warn")}</div>${trafficLines}${trafficOK ? "" : "<p>The design is sized for the morning rush; if this traffic matters to the owner, add a car or use larger cars.</p>"}</div></div>` : ""}
    <div class="scenario"><div class="body">
      <div class="title"><span>One car out of service ${hb("oneCarOut")}</span>${statusPill(onePass ? "pass" : "warn")}</div><p>${esc(oneText)}</p></div></div>
    <div class="scenario"><div class="body">
      <div class="title"><span>Fire recall and firefighter service ${hb("recallScenario")}</span>${fr.complete && fr.phaseIIComplete ? `<span class="pill st-info">${icon("fire")}Measured</span>` : statusPill("fail")}</div>
      ${frFigs}<p>${esc(frText)}</p></div></div>
    <div class="scenario"><div class="body">
      <div class="title"><span>Evacuation by elevator ${hb("evacScenario")}</span>${judged("guide-evacuation-time", ev.complete, "lift")}</div>
      ${evFigs}${evacChart(evSeries, target, fireFloor)}<p>${esc(evText)}</p></div></div>
    <div class="scenario"><div class="body">
      <div class="title"><span>Power loss on standby power ${hb("powerScenario")}</span>${judged("guide-evacuation-standby", pl.complete, "bolt")}</div>
      ${plFigs}<p>${esc(plText)}</p>
      <h4 class="mini">How big the standby power must be ${hb("standbyTable")}</h4>
      ${standbyTable(pl, target)}</div></div>

    ${renderEnergyResult(a.energy)}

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
  wireEvacChart(out.querySelector(".evac-chart"), evSeries);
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
  const offered = new Set(); // one change often fixes several items: offer it once
  let list = shown.map((x) => {
    const ids = x.remedies || [];
    const fresh = ids.filter((id) => !offered.has(id));
    fresh.forEach((id) => offered.add(id));
    const btns = remedyButtons(fresh);
    const same = !btns && remedyButtons(ids) ? `<div class="remedies"><small>The one-click change above fixes this too.</small></div>` : "";
    return `<li><b>${esc(x.area)}:</b> <span>${esc(x.do)}</span>${btns ? `<div class="remedies">${btns}</div>` : same}</li>`;
  }).join("");
  if (fixes.length > shown.length) list += `<li><span>${fixes.length - shown.length} more in the checklist below.</span></li>`;
  if (v.open) list += `<li><span>Answer ${v.open} question${v.open === 1 ? "" : "s"} in <b>Code &amp; fire</b>.</span></li>`;
  if (v.advisories) list += `<li><span>${v.advisories} advisory warning${v.advisories === 1 ? "" : "s"} (good practice, not code): fix, or have the owner accept ${v.advisories === 1 ? "it" : "them"}.</span></li>`;
  return `<div class="overall ${esc(v.status)}">
    <div class="head"><span class="pill ${STATUS[st][0]}" title="${label}">${icon(STATUS[st][1])}</span><b>${esc(v.headline)}</b></div>
    ${list ? `<ol>${list}</ol>` : ""}
    <div class="dl">Report ${hb("report")}<button type="button" class="btn small" data-report="html">PDF</button><button type="button" class="btn small" data-report="xlsx">Excel</button><button type="button" class="btn small" data-report="csv">CSV</button><button type="button" class="btn small" data-report="json">JSON</button></div>
  </div>`;
}

// downloadReport fetches the architect report for the current project.
// CSV follows the units shown; JSON is SI.
function downloadReport(format) {
  const f = projectForSave();
  fetchDoc(`/api/report?format=${format}&units=${U.getSystem()}`, f, format, `${slug(f.name)}-report`, "Report");
}

// fetchDoc fetches a document from the server: html opens in a new tab
// (Print → Save as PDF there), csv and json download.
async function fetchDoc(url, body, format, name, what) {
  // Open the tab now, inside the click, so popup blockers allow it.
  const tab = format === "html" ? window.open("", "_blank") : null;
  toast(`Preparing the ${what.toLowerCase()}…`);
  try {
    const res = await fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
    if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || `${what} failed (${res.status})`);
    const blob = await res.blob();
    if (tab) {
      tab.location = URL.createObjectURL(blob);
      toast(`${what} opened in a new tab: use Print, then Save as PDF.`);
      return;
    }
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = `${name}.${format}`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
    toast(format === "json" ? `${what} downloaded (JSON, SI units).` : `${what} downloaded (${format === "xlsx" ? "Excel workbook" : "CSV"}, ${U.getSystem()} units).`);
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
  if (it.status !== "needs-input") {
    const btns = remedyButtons(it.remedies);
    return (it.fix ? `<div class="fix"><b>${it.advisory ? "Fix, or have the owner accept it" : "Fix"}:</b> ${esc(it.fix)}</div>` : "")
      + (btns ? `<div class="fix answer remedies"><span>One click:</span>${btns}</div>` : "");
  }
  const decl = new Set(codeInfo()?.declarable.map((d) => d.name));
  const names = (it.needs || []).filter((n) => decl.has(n));
  if (!names.length) return it.fix ? `<div class="fix">${esc(it.fix)}</div>` : "";
  return `<div class="fix answer"><span>Answer in <b>Code &amp; fire</b>:</span>${names.map((n) => {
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
  download(`${slug(f.name)}.elevation-engine.json`, f);
  toast(f.run.actions.length
    ? `Saved with ${f.run.actions.length} what-if${f.run.actions.length === 1 ? "" : "s"}; loading it replays the run exactly.`
    : "Saved. Loading it restores the design and replays the run.");
}

async function load(file) {
  state.customCar = false;
  let f;
  try {
    f = JSON.parse(await file.text());
  } catch {
    toast("That file isn't a valid project (not JSON).");
    return;
  }
  if (!f || f.version !== 1 || !f.building || !f.design || !f.criteria) {
    toast("That file isn't an Elevation Engine project (version 1).");
    return;
  }
  const base = structuredClone(state.defaults);
  state.file = { ...base, ...f, run: { ...base.run, ...(f.run || {}) }, compliance: { ...base.compliance, ...(f.compliance || {}) } };
  state.assessment = null;
  state.recommendation = null;
  state.zoneSel = 0;
  await showProject();
  const n = (state.file.run.actions || []).length;
  toast(`Loaded "${state.file.name || file.name}"${n ? `, replaying ${n} what-if${n === 1 ? "" : "s"}` : ""}.`);
}

// showProject redraws everything for state.file (after a load or a
// workspace switch), re-evaluates it and replays its run.
async function showProject() {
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
}

// ------------------------------------------------------------- workspaces
//
// Two workspaces (ADR-0013): A and B each hold a whole project and what the
// server returned for it. The active one lives in state (state.file and its
// results); the other is a snapshot. B starts as a copy of A, so the usual
// question is "what if I change this?". Compare sends both to the server.

const WS_FIELDS = ["file", "evaluation", "recommendation", "recKey", "zoneSel", "assessment", "assessKey", "customCar", "actions"];
state.active = "a";
state.workspaces = { a: null, b: null };
let compareSeq = 0;

function snapshot() {
  const w = {};
  for (const k of WS_FIELDS) w[k] = state[k];
  w.file = projectForSave(); // with its name and the run's what-ifs
  return w;
}

function restore(w) {
  for (const k of WS_FIELDS) state[k] = w[k];
  state.file = structuredClone(w.file);
}

function wsName(key) {
  if (key === state.active) return $("projectName").value.trim() || "Untitled";
  return state.workspaces[key]?.file.name || "Untitled";
}

function renderWorkspaces() {
  for (const b of $("wsSeg").children) {
    const key = b.dataset.ws;
    const empty = key === "b" && !state.workspaces.b && state.active === "a";
    b.setAttribute("aria-pressed", String(key === state.active));
    b.classList.toggle("empty", empty);
    const name = empty ? "copy of A" : wsName(key);
    setText(b.querySelector(".ws-name"), name);
    b.title = empty ? "Workspace B: starts as a copy of A" : `Workspace ${key.toUpperCase()}: ${name}`;
  }
}

async function switchWorkspace(key) {
  if (key === state.active) return;
  state.workspaces[state.active] = snapshot();
  const fresh = !state.workspaces[key];
  const w = fresh ? structuredClone(state.workspaces[state.active]) : state.workspaces[key];
  state.active = key;
  restore(w);
  renderWorkspaces();
  await showProject();
  renderWorkspaces();
  if (fresh) toast("Workspace B starts as a copy of A. Change anything, then open Compare.");
  else toast(`Workspace ${key.toUpperCase()}: ${wsName(key)}.`);
  if (state.tab !== "simulate") setTab(state.tab, { push: false }); // refresh Compare or Report
}

// copyAToB replaces workspace B with a copy of A.
async function copyAToB() {
  const a = state.active === "a" ? snapshot() : state.workspaces.a;
  const b = structuredClone(a);
  if (state.active === "b") {
    restore(b);
    await showProject();
  } else {
    state.workspaces.b = b;
  }
  renderWorkspaces();
}

// wsFile is a workspace's project as it stands (the active one from the
// screen, the other from its snapshot).
function wsFile(key) {
  if (key === state.active) return projectForSave();
  return state.workspaces[key]?.file;
}

// renderVariant fills the quick comparison (R4: "6 cars vs. 8"): B is A
// with another number of cars. It suggests two more cars (up to the
// 8-car group limit) whenever A's design changes, and keeps what the
// architect typed otherwise.
function renderVariant() {
  const a = wsFile("a");
  if (!a) return;
  const zs = a.design.zones || [];
  const wrap = $("cmpZoneWrap"), sel = $("cmpZone");
  const ev = state.active === "a" ? state.evaluation : state.workspaces.a?.evaluation;
  wrap.hidden = zs.length < 2;
  const key = JSON.stringify(a.design);
  if (state.variantKey === key) return;
  state.variantKey = key;
  if (zs.length > 1) {
    sel.innerHTML = zs.map((z, i) => `<option value="${i}">${esc(ev?.zones?.[i]?.name?.toLowerCase() || `zone ${i + 1}`)} zone (${z.cars} cars)</option>`).join("");
    sel.value = String(Math.min(state.zoneSel || 0, zs.length - 1));
  }
  setVariantDefault();
}

function setVariantDefault() {
  const a = wsFile("a");
  const zs = a.design.zones || [];
  const n = zs.length > 1 ? zs[+$("cmpZone").value || 0].cars : a.design.cars;
  $("cmpCars").value = n + 2 <= 8 ? n + 2 : n + 1 <= 8 ? n + 1 : n - 1;
}

// compareWithCars makes B a copy of A with n cars (in one zone of a zoned
// design), the same car size and speed and none of A's what-ifs, and
// opens the comparison.
async function compareWithCars(n, zone) {
  const a = state.active === "a" ? snapshot() : state.workspaces.a;
  const zs = a.file.design.zones || [];
  const was = zs.length > 1 ? zs[zone].cars : a.file.design.cars;
  if (!(n >= 1 && n <= 8)) { toast("A group has 1 to 8 cars."); return; }
  if (n === was) { toast(`A already has ${n} car${n === 1 ? "" : "s"} there; pick another number.`); return; }
  const b = structuredClone(a);
  if (zs.length > 1) b.file.design.zones[zone].cars = n;
  else b.file.design.cars = n;
  b.file.run.actions = [];
  b.actions = [];
  const zname = zs.length > 1 ? ` in the ${$("cmpZone").selectedOptions[0].textContent.replace(/ \(.*/, "")}` : "";
  b.file.name = `${a.file.name || "Untitled"}, ${n} cars${zname}`;
  if (state.active === "b") {
    restore(b);
    await showProject();
  } else {
    state.workspaces.b = b;
  }
  renderWorkspaces();
  toast(`B is now A with ${n} cars${zname}. Checking both…`);
  refreshCompare();
}

// compareDoc opens the comparison as a printable page or downloads it as a
// CSV (ADR-0018), in the units shown.
function compareDoc(format) {
  if (!state.workspaces.b && state.active === "a") { toast("Make workspace B first: use the quick comparison above."); return; }
  const a = wsFile("a"), b = wsFile("b");
  fetchDoc(`/api/compare?format=${format}&units=${U.getSystem()}`, { a, b }, format, `${slug(a.name)}-vs-${slug(b.name)}`, "Comparison");
}

// refreshCompare fills the Compare tab: an invitation to start B, or the
// comparison of both workspaces, fetched again only when either project
// changed (the live run's what-ifs don't change it).
async function refreshCompare() {
  const out = $("compareOut");
  renderVariant();
  const noB = !state.workspaces.b && state.active === "a";
  for (const b of $("cmpDocs").querySelectorAll("button")) b.disabled = noB;
  if (noB) {
    state.compareKey = "";
    out.innerHTML = `<div class="empty-state">
      <div class="empty-art" aria-hidden="true"><span class="a">A</span><span class="b">B</span></div>
      <h3>Workspace B doesn't exist yet</h3>
      <p>Use the quick comparison above to try another number of cars in one click, or start B as a copy of A and change anything (car size, zoning, separate fire service cars).</p>
      <button type="button" class="btn" data-start-b>Start B as a copy of A</button>
    </div>`;
    return;
  }
  state.workspaces[state.active] = snapshot();
  const strip = (f) => ({ ...f, run: undefined });
  const a = state.workspaces.a.file, b = state.workspaces.b.file;
  const key = JSON.stringify([strip(a), strip(b)]);
  if (state.comparison && state.compareKey === key) { renderCompare(); return; }
  out.innerHTML = `<div class="cmp-loading"><span class="spinner"></span>Checking both designs: morning rush, one car out, fire recall, evacuation and the checklist…</div>`;
  const seq = ++compareSeq;
  try {
    const c = await api("/api/compare", { a, b });
    if (seq !== compareSeq) return;
    state.comparison = c;
    state.compareKey = key;
    if (state.tab === "compare") renderCompare();
  } catch (e) {
    if (seq === compareSeq) out.innerHTML = `<p class="cmp-note">${esc(e.message)}</p>`;
  }
}

// refreshReport shows the printable report for the active workspace in
// the Report tab, fetched again when the project or the units change.
let reportSeq = 0;
async function refreshReport() {
  const f = projectForSave();
  if (reportDoc() === "report") setText($("reportSub"), `The report for workspace ${state.active.toUpperCase()}, ${wsName(state.active)}, as it prints. It follows the design and the units.`);
  const key = JSON.stringify([{ ...f, run: undefined }, U.getSystem()]);
  if (state.reportKey === key) return;
  const seq = ++reportSeq;
  const status = $("reportStatus");
  status.hidden = false;
  status.innerHTML = `<span class="spinner"></span>Preparing the report: simulating the design and checking the code…`;
  try {
    const res = await fetch(`/api/report?format=html&units=${U.getSystem()}`, {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(f),
    });
    if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || `Report failed (${res.status})`);
    const html = await res.text();
    if (seq !== reportSeq) return;
    $("reportFrame").srcdoc = html;
    state.reportKey = key;
    status.hidden = true;
  } catch (e) {
    if (seq === reportSeq) status.textContent = e.message;
  }
}

// The Report tab shows one of two printed documents (ADR-0030): the
// architect report for the active workspace, or the assumptions and code
// rules modelled (R4), the same for every design. The panel's data-doc
// attribute picks the frame, status and downloads shown (style.css).
function reportDoc() {
  return $("panel-report").dataset.doc || "report";
}

function showDoc(name) {
  const panel = $("panel-report");
  panel.dataset.doc = name;
  for (const b of $("docSeg").children) b.setAttribute("aria-pressed", String(b.dataset.doc === name));
  setText($("reportTitle"), name === "assumptions" ? "Assumptions" : "Architect report");
  if (name === "assumptions") {
    setText($("reportSub"), "What the simulator assumes and every code rule it checks, cited and marked unverified. The same for every design; print it with the report for the code official.");
    const fr = $("assumFrame");
    if (!fr.getAttribute("src")) fr.src = "/api/assumptions";
    else fitReportFrame(fr);
  } else {
    if (state.tab === "report") refreshReport();
    fitReportFrame();
  }
}

// fitReportFrame sizes a document to its content, so the tab scrolls as
// one page instead of a frame inside a page.
function fitReportFrame(fr = $("reportFrame")) {
  const doc = fr.contentDocument;
  if (!doc?.documentElement) return;
  // The panel has its own Print button; the report's floating one would
  // be a second.
  if (!doc.getElementById("es-fit")) {
    const st = doc.createElement("style");
    st.id = "es-fit";
    st.textContent = ".print { display: none !important; }";
    doc.head?.appendChild(st);
  }
  fr.style.height = `${doc.documentElement.scrollHeight + 4}px`;
}

// --------------------------------------------------------------- 2D | 3D
//
// The 3D view (ADR-0016) loads three.js (ADR-0015) only when first chosen, so the 2D
// view (and phones, which start in 2D) never pay for it.

state.view = "2d";
let view3dLoading = null;

async function setView(v, { remember = true } = {}) {
  if (v === "3d" && !state.view3d) {
    $("view3d").hidden = false;
    $("canvasWrap").hidden = true;
    $("view3dLoading").hidden = false;
    try {
      view3dLoading ||= import("./view3d.js");
      const { View3D } = await view3dLoading;
      if (!state.view3d) {
        state.view3d = new View3D($("view3d"), { onPick: (car, x, y) => openMenu(car, x + 8, y + 8), carLabel });
        state.view3d.onTour = (on) => {
          $("tourBtn").setAttribute("aria-pressed", String(on));
          $("tourBtn").querySelector("use").setAttribute("href", on ? "#i-pause" : "#i-play");
        };
        if (state.started) state.view3d.setBuilding(state.started);
        if (state.frame) state.view3d.push(state.frame);
        if (state.menuCar >= 0) state.view3d.select(state.menuCar);
      }
    } catch (e) {
      view3dLoading = null;
      toast(`The 3D view could not start (${e.message}). Showing 2D.`);
      v = "2d";
    } finally {
      $("view3dLoading").hidden = true;
    }
  }
  state.view = v;
  for (const b of document.querySelectorAll("[data-view]")) b.setAttribute("aria-pressed", String(b.dataset.view === v));
  $("canvasWrap").hidden = v !== "2d";
  $("view3d").hidden = v !== "3d";
  state.view3d?.show(v === "3d");
  if (remember) pref.set("es-view", v);
}

function wireView() {
  for (const b of document.querySelectorAll("[data-view]")) b.addEventListener("click", () => setView(b.dataset.view));
  $("tourBtn").addEventListener("click", () => state.view3d?.setTour(!state.view3d.touring));
  $("fitBtn").addEventListener("click", () => { state.view3d?.setTour(false); state.view3d?.fit(); });
  $("zoomInBtn").addEventListener("click", () => state.view3d?.zoom(0.7));
  $("zoomOutBtn").addEventListener("click", () => state.view3d?.zoom(1 / 0.7));
  if (matchMedia("(pointer: coarse)").matches) $("view3dHint").textContent = "Swipe sideways to orbit · pinch to zoom · tap a car";
  // The controls hint goes after the first drag or zoom.
  const gone = () => $("view3dHint").classList.add("gone");
  $("view3d").addEventListener("pointerdown", gone, { once: true });
  $("view3d").addEventListener("wheel", gone, { once: true, passive: true });
  // A new width may need fewer chip rows: let the chip area shrink again.
  window.addEventListener("resize", () => { $("carChips").style.minHeight = ""; state.chipsH = 0; });
}

// ------------------------------------------------------------------- tabs
//
// Simulate, Compare and Report (ADR-0014). The tab is in the URL hash, so
// reload and Back keep it. The live run keeps going on other tabs.

const TABS = ["simulate", "compare", "report", "inspector"];
state.tab = "simulate";

function setTab(name, { focus = false, push = true } = {}) {
  if (!TABS.includes(name)) name = "simulate";
  const changed = name !== state.tab;
  state.tab = name;
  for (const b of $("tabs").children) {
    const on = b.dataset.tab === name;
    b.setAttribute("aria-selected", String(on));
    b.tabIndex = on ? 0 : -1;
    if (on && focus) b.focus();
  }
  for (const t of TABS) $(`panel-${t}`).hidden = t !== name;
  const hash = name === "simulate" ? "" : `#${name}`;
  if (push && changed && location.hash !== hash) history.pushState(null, "", hash || location.pathname);
  if (changed) window.scrollTo(0, 0);
  if (name === "compare") refreshCompare();
  if (name === "report") refreshReport();
  if (name === "inspector") { refreshInspector({ openAcc: state.inspectorOpen }); state.inspectorOpen = null; }
}

// ------------------------------------------------------- Inspector, slides

// The Inspector module (and its viewer) loads the first time it's opened.
async function getInspector() {
  if (!state.inspector) {
    const { Inspector } = await import("./inspector.js");
    state.inspector = new Inspector({
      list: $("slideList"), empty: $("slideEmpty"), main: $("slideMain"), head: $("slideHead"), key: $("slideKey"),
      stage: $("slideStage"), osd: $("osd"), axes: $("slideAxes"), pins: $("notePins"),
      tools: $("slideTools"), probe: $("slideProbe"), props: $("slideProps"),
    }, {
      toast,
      replay: async (json, acc) => {
        await load({ text: async () => json, name: acc });
        setTab("simulate");
      },
    });
  }
  return state.inspector;
}

async function refreshInspector(opts) {
  try {
    const ins = await getInspector();
    await ins.refresh(opts);
    renderSlideCount(ins.slides.length);
  } catch (e) {
    toast(`Inspector: ${e.message}`);
  }
}

function renderSlideCount(n) {
  const c = $("slideCount");
  c.hidden = !n;
  c.textContent = n || "";
}

// capture asks the live session for its project as it runs (what-ifs
// included) and the current tick; onCapture stores that as a slide.
function capture() {
  if (!state.frame || state.frame.tick < 1) {
    toast("Let the run play first: a slide records the run so far.");
    return;
  }
  $("captureBtn").disabled = true;
  send({ type: "capture" });
  setTimeout(() => { $("captureBtn").disabled = false; }, 8000); // if the reply never comes
}

// MODE_NAMES name the live run's modes in slide titles.
const MODE_NAMES = { upPeak: "up-peak", lunch: "lunch peak", twoWay: "two-way", evacuation: "evacuation" };

async function onCapture(m) {
  const mode = MODE_NAMES[m.project.run.mode] || "up-peak";
  try {
    const sl = await api("/api/slides", { title: `${m.project.name || "Run"}, ${mode}`, ticks: m.ticks, project: m.project });
    toast(`Captured ${sl.accession}: the first ${clock(sl.seconds)} of the run. Open the Inspector to view it.`);
    if (state.tab === "inspector") await refreshInspector({ openAcc: sl.accession });
    else {
      state.inspectorOpen = sl.accession;
      const n = parseInt($("slideCount").textContent, 10) || 0;
      renderSlideCount(n + 1);
    }
  } catch (e) {
    toast(`Could not capture: ${e.message}`);
  } finally {
    $("captureBtn").disabled = false;
  }
}

function wireTabs() {
  const tabs = $("tabs");
  tabs.addEventListener("click", (e) => {
    const b = e.target.closest("[data-tab]");
    if (b) setTab(b.dataset.tab);
  });
  tabs.addEventListener("keydown", (e) => {
    const i = TABS.indexOf(state.tab);
    const to = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: TABS.length - 1 }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    setTab(TABS[(to + TABS.length) % TABS.length], { focus: true });
  });
  window.addEventListener("popstate", () => setTab(location.hash.slice(1), { push: false }));
  // A document reflows when the panel's width changes: fit it again. A
  // hidden frame reports width 0 and is fitted when shown. The fit waits
  // for the next frame: resizing the frame inside the observer's callback
  // can add the page's scrollbar, change the width it observes, and raise
  // "ResizeObserver loop completed with undelivered notifications".
  for (const id of ["reportFrame", "assumFrame"]) {
    const fr = $(id);
    fr.addEventListener("load", () => fitReportFrame(fr));
    let frameW = 0;
    new ResizeObserver(([e]) => {
      const w = Math.round(e.contentRect.width);
      if (w && w !== frameW) { frameW = w; requestAnimationFrame(() => fitReportFrame(fr)); }
    }).observe(fr);
  }
  $("docSeg").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-doc]");
    if (b) showDoc(b.dataset.doc);
  });
  $("reportPrint").addEventListener("click", () => {
    if (reportDoc() === "assumptions") {
      const fr = $("assumFrame");
      if (fr.contentDocument?.body?.childElementCount) fr.contentWindow.print();
      else toast("The assumptions are still loading.");
    } else if (state.reportKey) $("reportFrame").contentWindow.print();
    else toast("The report is still being prepared.");
  });
  $("panel-compare").addEventListener("click", async (e) => {
    const ed = e.target.closest("button[data-edit]");
    if (ed) { setTab("simulate"); await switchWorkspace(ed.dataset.edit); return; }
    if (e.target.closest("button[data-start-b]")) { setTab("simulate"); await switchWorkspace("b"); return; }
    if (e.target.closest("button[data-copy-ab]")) { await copyAToB(); refreshCompare(); return; }
    const doc = e.target.closest("button[data-cmp-doc]");
    if (doc) compareDoc(doc.dataset.cmpDoc);
  });
  $("cmpVariant").addEventListener("submit", (e) => {
    e.preventDefault();
    compareWithCars(parseInt($("cmpCars").value, 10), +$("cmpZone").value || 0);
  });
  $("cmpZone").addEventListener("change", setVariantDefault);
}

// cmpValue shows a comparison value by its kind (SI from the server).
function cmpValue(kind, v, unit) {
  switch (kind) {
    case "wh": return `${v.toFixed(1)} Wh`;
    case "kwh": return `${Math.round(v).toLocaleString()} kWh`;
    case "kw": return `${Math.round(v).toLocaleString()} kW`;
    case "money": return `${unit} ${Math.round(v).toLocaleString()}`;
    case "count": return String(Math.round(v));
    case "s": return `${v.toFixed(1)} s`;
    case "min": return mins(v);
    case "pct": return `${v.toFixed(1)}%`;
    case "length": return `${Math.round(U.toDisplay("length", v)).toLocaleString()} ${U.label("length")}`;
    default: return U.fmt(kind, v);
  }
}

function planLines(plan) {
  if (plan.zones.length === 1) return esc(describeDesign(plan.zones[0], plan.zones[0].persons));
  return plan.zones.map((z) => `${esc(z.name)}: ${esc(describeDesign(z))}`).join("<br>");
}

function renderCompare() {
  const c = state.comparison;
  if (!c) return;
  const side = (key, sd) => {
    const p = sd.project;
    const code = state.catalog?.codes.find((x) => x.id === (p.compliance.code || "asme-ibc"));
    const fc = p.compliance.fireServiceCar;
    const [st, label] = VERDICT[sd.verdict.status] || VERDICT.incomplete;
    return `<div class="cmp-side ${key}">
      <div class="who"><b>${key.toUpperCase()}</b><span>${esc(sd.title || "Untitled")}</span></div>
      <p>${p.building.floors} floors, ${p.building.population.toLocaleString()} people · ${esc(code?.short || "")}</p>
      <p>${planLines(sd.design)}${fc ? `<br>+ ${fc.count || 1} separate fire service car${(fc.count || 1) === 1 ? "" : "s"}, ${esc(U.fmt("mass", fc.ratedLoadKg))}` : ""}</p>
      <div>${statusPill(st, label)}</div>
      <p>${esc(sd.verdict.headline)}</p>
      <button type="button" class="btn small" data-edit="${key}">Edit ${key.toUpperCase()}</button>
    </div>`;
  };
  let rows = "", group = "";
  for (const r of c.rows) {
    if (r.group !== group) {
      group = r.group;
      rows += `<tr class="group"><th colspan="3">${esc(group)}</th></tr>`;
    }
    // textA/textB replace a value that is only a time limit ("no car").
    const cell = (k, v) => `<td class="v${r.better === k ? " better" : ""}">${r.better === k ? icon("check") : ""}${esc((k === "a" ? r.textA : r.textB) || cmpValue(r.kind, v, r.unit))}</td>`;
    rows += `<tr><td>${esc(r.label)}${r.note ? `<small>${esc(r.note)}</small>` : ""}</td>${cell("a", r.a)}${cell("b", r.b)}</tr>`;
  }
  const pill = (st) => (st ? statusPill(st) : `<span class="pill st-na">–</span>`);
  const items = c.items.length
    ? `<table class="cmp-table"><thead><tr><th>Item</th><th class="v">A</th><th class="v">B</th></tr></thead><tbody>${c.items.map((d) =>
      `<tr><td><b>${esc(d.topic)}</b><small>${esc(d.requirement)}</small></td><td class="st">${pill(d.a)}</td><td class="st">${pill(d.b)}</td></tr>`).join("")}</tbody></table>`
    : `<p class="sub">A and B get the same result on every checklist item.</p>`;
  $("compareOut").innerHTML = `
    ${c.sameBuilding ? "" : `<p class="cmp-note">A and B are different buildings or targets, so this compares two projects rather than two designs for one building.</p>`}
    <div class="cmp-sides">${side("a", c.a)}${side("b", c.b)}</div>
    <div class="paper">
    <div class="cmp-summary"><b>Bottom line</b><ul>${c.summary.map((x) => `<li>${esc(x)}</li>`).join("")}</ul></div>
    <table class="cmp-table">
      <thead><tr><th>Measure</th><th class="v">A</th><th class="v">B</th></tr></thead>
      <tbody>${rows}</tbody>
    </table>
    <h3 class="cmp-h3">Checklist items that differ${c.items.length ? ` (${c.items.length})` : ""}</h3>
    ${items}
    <div class="cmp-foot">
      <button type="button" class="btn small" data-copy-ab>Make B a copy of A</button>
      <small>A tick marks the better value; differences within simulation noise or rounding get none. Workspaces last until the page is reloaded; Save keeps the active one as a file.</small>
    </div>
    </div>`;
}

function wireWorkspaces() {
  $("wsSeg").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-ws]");
    if (b) switchWorkspace(b.dataset.ws);
  });
  $("projectName").addEventListener("input", renderWorkspaces);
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
  if (state.recommendation && state.evaluation && $("recNote").querySelector("b")) renderRecNote(state.evaluation);
  renderCheck();
  if (state.assessment) renderSafety();
  if (state.tab === "compare" && state.comparison) renderCompare();
  if (state.tab === "report") refreshReport();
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
  wireEnergy();
  $("projectName").addEventListener("input", (e) => { state.file.name = e.target.value; });
  $("preset").addEventListener("change", (e) => choosePreset(e.target.value));
  $("recommendBtn").addEventListener("click", () => recommend());
  $("fireWays").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-fireway]");
    if (!b) return;
    if (b.dataset.fireway === "compare") compareFireWays();
    else useFireWay(b.dataset.fireway);
  });
  $("tradeoffBody").addEventListener("click", (e) => {
    const row = e.target.closest("tr[data-i]");
    if (!row) return;
    const c = state.recommendation.perCarCount[+row.dataset.i];
    const wasZoned = zoned();
    state.file.design = { cars: c.cars, ratedLoadKg: c.ratedLoadKg, speed: c.speed };
    renderInputs();
    renderTradeoff();
    if (wasZoned) { evaluate(); startRun({ replay: false }); } else onDesignChanged();
  });
  $("zoningBody").addEventListener("click", (e) => {
    const row = e.target.closest("tr[data-zones]");
    if (row) setZoneCount(+row.dataset.zones);
  });
  $("zoneSeg").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-zones]");
    if (b && !b.disabled && +b.dataset.zones !== zoneCount()) setZoneCount(+b.dataset.zones);
  });
  $("zoneList").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-zone]");
    if (b) selectZone(+b.dataset.zone);
  });
  $("zoneCheckBody").addEventListener("click", (e) => {
    const row = e.target.closest("tr[data-zone]");
    if (row) selectZone(+row.dataset.zone);
  });
  $("zoneTop").addEventListener("input", () => {
    const el = $("zoneTop");
    const v = parseInt(el.value, 10);
    const box = el.closest(".input");
    if (!zoned() || !isFinite(v) || v < +el.min || v > +el.max) { box.classList.add("invalid"); return; }
    box.classList.remove("invalid");
    state.file.design.zones[state.zoneSel].top = v;
    onDesignChanged(); // the evaluation redraws the zone list
  });
  $("zoneTop").addEventListener("blur", () => renderZones());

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
  $("powerBtn").addEventListener("click", () => send({ type: "action", kind: "powerLoss" }));
  $("resetAlarmBtn").addEventListener("click", () => send({ type: "action", kind: "resetAlarm" }));
  $("restorePowerBtn").addEventListener("click", () => send({ type: "action", kind: "restorePower" }));

  $("carMenu").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-kind]");
    if (!b) return;
    if (b.dataset.kind === "makeFireCar") makeFireCar(state.menuCar);
    else send({ type: "action", kind: b.dataset.kind, car: state.menuCar });
    closeMenu();
  });
  document.addEventListener("pointerdown", (e) => {
    if (state.menuCar < 0) return;
    if (e.target.closest("#carMenu, .car-chip, #shafts")) return;
    closeMenu();
  });

  $("assessBtn").addEventListener("click", () => assess());
  $("captureBtn").addEventListener("click", capture);
  document.addEventListener("click", (e) => {
    const b = e.target.closest("[data-tab-go]");
    if (b) setTab(b.dataset.tabGo);
  });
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
    if (!e.target.closest("#reportMenu, #exportBtn") || e.target.closest("#reportMenu a")) $("reportMenu").hidden = true;
  });

  for (const b of document.querySelectorAll("[data-units]")) b.addEventListener("click", () => setUnits(b.dataset.units));
  $("themeBtn").addEventListener("click", () => {
    const next = effectiveTheme() === "dark" ? "light" : "dark";
    document.documentElement.dataset.theme = next;
    pref.set("es-theme", next);
    renderThemeIcon();
    state.shafts.readColors();
    state.view3d?.readColors();
    state.inspector?.draw();
  });
  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => {
    renderThemeIcon();
    state.shafts.readColors();
    state.view3d?.readColors();
  });

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") { closeMenu(); $("reportMenu").hidden = true; return; }
    if (state.tab !== "simulate") return; // the run's shortcuts belong to the Simulate tab
    if (e.target.closest("input, select, textarea, button, summary") || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === " ") { e.preventDefault(); $("playBtn").click(); }
    else if (e.key === ".") send({ type: "step" });
  });
}

// -------------------------------------------------------------------- start

// ----------------------------------------------------------------- layout
//
// The side cards fold to a title and a one-line summary, the side panels
// slide away on wide screens, and the check bar keeps the design check and
// the safety check in reach from anywhere. Folds and panels are remembered.

const FOLDED_FIRST = ["codeCard", "energyCard", "metricsCard"]; // a first visit sees every section

function foldCards() { return [...document.querySelectorAll(".col.inputs > .card, .col.results > .card")]; }

function setFold(card, folded, { save = true } = {}) {
  card.classList.toggle("folded", folded);
  card.querySelector(".card-head .fold")?.setAttribute("aria-expanded", String(!folded));
  if (save) pref.set("es-folded", JSON.stringify(foldCards().filter((c) => c.classList.contains("folded")).map((c) => c.id)));
}

function setPanel(side, open, { save = true } = {}) {
  $("panel-simulate").classList.toggle(side === "left" ? "no-left" : "no-right", !open);
  const b = $(side === "left" ? "leftToggle" : "rightToggle");
  b.setAttribute("aria-pressed", String(open));
  b.setAttribute("aria-label", `${open ? "Hide" : "Show"} the ${side === "left" ? "settings" : "results"} panel`);
  if (save) pref.set(`es-${side}`, open ? "" : "hidden");
}

// reveal makes el visible: its panel shown, its card unfolded, the details
// around it open. The tour and the check bar use it.
function reveal(el) {
  if (!el) return;
  if (el.closest(".col.inputs")) setPanel("left", true);
  if (el.closest(".col.results")) setPanel("right", true);
  const card = el.closest(".card.foldable");
  if (card?.classList.contains("folded")) setFold(card, false);
  for (let d = el.closest("details"); d; d = d.parentElement?.closest("details")) d.open = true;
  if (el.closest("#runDrawer")) setDrawer(true);
}

function setDrawer(open) {
  $("runDrawer").hidden = !open;
  $("runSettingsBtn").setAttribute("aria-expanded", String(open));
}

// showCard brings a results card into view from the check bar.
function showCard(id) {
  if (state.tab !== "simulate") setTab("simulate");
  const el = $(id);
  reveal(el);
  requestAnimationFrame(() => el.scrollIntoView({ block: "nearest", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" }));
}

function wireLayout() {
  let saved = null;
  try { saved = JSON.parse(pref.get("es-folded")); } catch { /* first visit */ }
  const folded = new Set(Array.isArray(saved) ? saved : FOLDED_FIRST);
  for (const card of foldCards()) {
    card.classList.add("foldable");
    const head = card.querySelector(".card-head");
    const b = document.createElement("button");
    b.type = "button";
    b.className = "fold";
    b.setAttribute("aria-label", `Fold or unfold ${head.querySelector("h2").firstChild.textContent.trim()}`);
    b.innerHTML = icon("chev");
    head.append(b);
    head.addEventListener("click", (e) => {
      if (e.target.closest(".help")) return;
      setFold(card, !card.classList.contains("folded"));
    });
    setFold(card, folded.has(card.id), { save: false });
  }
  setPanel("left", pref.get("es-left") !== "hidden", { save: false });
  setPanel("right", pref.get("es-right") !== "hidden", { save: false });
  $("leftToggle").addEventListener("click", () => setPanel("left", $("panel-simulate").classList.contains("no-left")));
  $("rightToggle").addEventListener("click", () => setPanel("right", $("panel-simulate").classList.contains("no-right")));
  $("runSettingsBtn").addEventListener("click", () => setDrawer($("runDrawer").hidden));
  $("customizeBtn").addEventListener("click", () => { $("preset").value = "custom"; choosePreset("custom"); });
  $("cbDesign").addEventListener("click", () => showCard("checkCard"));
  $("cbSafety").addEventListener("click", () => showCard("safetyCard"));
  $("cbAssess").addEventListener("click", () => {
    if (matchMedia("(min-width: 1181px)").matches) showCard("safetyCard");
    assess();
  });
}

// renderSummaries writes each folded card's one-line summary and the
// design half of the check bar, from what the cards already show.
function renderSummaries() {
  const f = state.file;
  if (!f) return;
  const b = f.building, c = f.criteria;
  const preset = state.presets.find((x) => x.id === f.presetId);
  setText($("buildingSum"), `${preset ? `${preset.name}: ` : ""}${b.floors} floors, ${U.fmt("length", b.floorHeight)} each, ${b.population.toLocaleString()} people`);
  setText($("targetsSummary"), `≤ ${c.maxInterval} s · ≥ ${c.minHC5Percent}%`);
  const plan = state.evaluation;
  const kind = [carShape() === "stretcher" ? "stretcher cars" : "", comp().fireServiceCar ? "separate fire service cars" : ""].filter(Boolean).join(", ");
  setText($("elevatorsSum"), plan ? describePlan(plan) + (kind ? `; ${kind}` : "") : "");
  if (state.catalog) {
    const code = state.catalog.codes?.find((x) => x.id === comp().code);
    const ff = comp().fireFloor > 1 && comp().fireFloor <= b.floors ? comp().fireFloor : b.floors;
    setText($("codeSum"), `${code?.short || comp().code}, fire on floor ${ff}${comp().fireServiceCar ? ", separate fire service cars" : ""}`);
  }
  const e = f.energy || state.defaults?.energy;
  if (e) setText($("energySum"), `${e.pricePerKWh} ${e.currency} per kWh, ${e.regenerative ? "regenerative" : "standard"} drives`);
  setText($("checkSum"), plan ? $("designLine").textContent : "");
  renderCheckBar();
}

function renderCheckBar() {
  const plan = state.evaluation;
  const v = $("cbVerdict");
  if (plan) {
    v.className = `pill ${plan.pass ? "st-pass" : "st-fail"}`;
    setHTML(v, plan.pass ? `${icon("check")}<span class="t">Meets targets</span>` : `${icon("x")}<span class="t">Misses targets</span>`);
    const z = plan.zones;
    setText($("cbNums"), z.length === 1
      ? `${z[0].interval.toFixed(1)} s · ${z[0].hc5Percent.toFixed(1)}%`
      : `${z.length} zones, ${plan.cars} cars`);
  } else {
    v.className = "pill st-input";
    setHTML(v, `${icon("alert")}<span class="t">Check inputs</span>`);
    setText($("cbNums"), "");
  }
  const sp = $("cbSafetyPill");
  const a = state.assessment;
  let cls = "st-na", html = `${icon("minus")}<span class="t">Not run</span>`, sum = "Not run yet: press Run safety check.";
  if (a?.verdict) {
    const [st, label] = VERDICT[a.verdict.status] || VERDICT.incomplete;
    const stale = state.assessKey !== designKey();
    cls = stale ? "st-input" : STATUS[st][0];
    html = stale ? `${icon("restart")}<span class="t">Out of date</span>` : `${icon(STATUS[st][1])}<span class="t">${label}</span>`;
    sum = stale ? `Out of date: the design changed since the check (${label.toLowerCase()}).` : a.verdict.headline;
  }
  sp.className = `pill ${cls}`;
  setHTML(sp, html);
  $("cbSafety").title = sum;
  setText($("safetySum"), sum);
}

async function init() {
  U.setSystem(pref.get("es-units") || "metric");
  for (const b of document.querySelectorAll("[data-units]")) b.setAttribute("aria-pressed", String(b.dataset.units === U.getSystem()));
  renderThemeIcon();
  initHelp();
  state.shafts = new Shafts($("shafts"), $("canvasWrap"), (car, x, y) => openMenu(car, x + 8, y + 8));
  wire();
  wireWorkspaces();
  wireTabs();
  wireView();
  wireLayout();
  try {
    const [presets, defaults, catalog] = await Promise.all([api("/api/presets"), api("/api/defaults"), api("/api/catalog")]);
    state.presets = presets;
    state.catalog = catalog;
    state.defaults = defaults;
    state.file = structuredClone(defaults);
    const p = presets.find((x) => x.id === defaults.presetId);
    if (p) state.file.name = p.name;
  } catch (e) {
    toast(`Could not reach the Elevation Engine server: ${e.message}`);
    return;
  }
  $("seed").value = state.file.run.seed;
  renderInputs();
  renderCompliance();
  await recommend({ restart: false });
  connect();
  setTab(location.hash.slice(1), { push: false });
  if (state.tab !== "inspector") api("/api/slides").then((d) => renderSlideCount(d.slides.length)).catch(() => {});
  // Phones start in 2D; otherwise reopen the view used last.
  const phone = matchMedia("(max-width: 760px)").matches;
  if (pref.get("es-view") === "3d" && !phone) setView("3d", { remember: false });
  // The guided tour (ADR-0028) drives the app through the functions the
  // buttons use; it is offered once, on the first visit.
  const tour = createTour({
    $, state, pref, toast, carLabel, choosePreset, recommend, assess, setTab, setView, compareWithCars,
    openDeclaration, snapshot, restore, showProject, renderWorkspaces, switchWorkspace, showDoc, renderCompliance, reveal,
  });
  $("guideBtn").addEventListener("click", () => tour.start());
  if (state.tab === "simulate") tour.offer();
}

init();
