// The guided tour (ADR-0028): a captioned walk from a preset to a verdict,
// the fire engineer's three safety scenarios, one-click fixes, a comparison
// the report and the assumptions. It drives the app's own controls and spotlights what each
// step changed; every number in a caption comes from the server's results
// on screen, never from the tour. It can play itself (for a first look or a
// recording) or be stepped through, and gives the visitor's design back at
// the end.

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// until polls fn until it returns true or ms pass.
async function until(fn, ms = 30000) {
  const t0 = performance.now();
  while (performance.now() - t0 < ms) {
    try { if (fn()) return true; } catch { /* not there yet */ }
    await sleep(100);
  }
  return false;
}

const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
const one = (v) => (Math.round(v * 10) / 10).toFixed(1);
const whole = (v) => Math.round(v).toLocaleString();
const words = ["no", "one", "two", "three", "four", "five", "six", "seven", "eight"];
const count = (n, what) => `${words[n] ?? n} ${what}${n === 1 ? "" : "s"}`;
const list = (xs) => (xs.length < 2 ? xs.join("") : `${xs.slice(0, -1).join(", ")} and ${xs[xs.length - 1]}`);
const reduced = () => matchMedia("(prefers-reduced-motion: reduce)").matches;

export function createTour(app) {
  const { $, state } = app;
  const S = () => state.assessment?.safety;
  const target = () => state.file.compliance.declared?.evacuationTargetMin;
  const scenario = (title) => [...document.querySelectorAll("#safetyOut .scenario")].find((x) => x.querySelector(".title")?.textContent.includes(title));
  const card = (el) => el?.closest("section.card");
  // reassessed waits for the quiet re-check a declaration or a fix starts.
  let compared = [0, 0]; // the cars in A and B of the comparison step
  const reassessed = (prev) => until(() => state.assessment !== prev && !$("safetyOut").classList.contains("busy"));

  // The script. Each step: a title, an optional action (before) with what
  // to say while it runs (busy), what to spotlight, and the caption, read
  // from the results once the action is done.
  const steps = [
    {
      key: "preset",
      title: "Start from a preset",
      busy: "Loading the 20-floor office…",
      before: async () => {
        // The story (ASME/IBC, then a fix that adds separate fire service
        // cars) starts from the default code answers, whatever the visitor
        // set before; "Back to my design" gives theirs back.
        state.file.compliance = structuredClone(state.defaults.compliance);
        app.renderCompliance();
        await app.choosePreset(state.defaults.presetId);
      },
      target: () => card($("preset")),
      text: () => {
        const b = state.file.building, c = state.file.criteria;
        return `Never a blank form: six buildings from 12 to 60 floors, wide and slim. Here, ${b.population.toLocaleString()} people above the lobby on ${b.floors} floors. The targets: a car leaves the lobby at least every ${c.maxInterval} s, and ${c.minHC5Percent}% of the people are carried in 5 minutes.`;
      },
    },
    {
      key: "recommend",
      title: "Recommend a design",
      busy: "Sweeping every car count, size and speed…",
      busyTarget: () => $("recommendBtn"),
      before: () => app.recommend(),
      // The fire service ways when shown, else the instant design check.
      target: () => ($("fireWays").hidden ? card($("checkTitle")) : $("fireWays")),
      text: () => {
        const fs = !$("fireWays").hidden && state.recommendation?.fireService;
        const ways = fs?.group ? ` Those cars are too small to be the code's fire service cars, so it offers both ways to get them: ${fs.separate.hoistways} hoistways with separate fire service cars, or ${fs.group.hoistways} with stretcher cars that serve as them.` : "";
        return `Recommend sweeps every car count, size and speed with the up-peak formulas and picks the smallest group that meets the targets: ${$("designLine").textContent.trim()}.${ways} Every number updates as you type.`;
      },
    },
    {
      key: "live",
      title: "Watch it run",
      before: async () => {
        document.querySelector('[data-speed="10"]')?.click();
        if ($("playBtn").getAttribute("aria-label") === "Play") $("playBtn").click();
      },
      target: () => card($("liveTitle")),
      text: () => "The simulation itself, ten times faster: S-curve motion, doors and every passenger, and the same seed always gives the same run. Lunch and two-way traffic run here too.",
    },
    {
      key: "code",
      title: "The code and the fire",
      busy: "Setting the fire floor and the evacuation target…",
      before: async () => {
        const floor = Math.min(14, state.file.building.floors - 1);
        const ff = $("fireFloor");
        ff.value = String(floor);
        ff.dispatchEvent(new Event("input", { bubbles: true }));
        app.openDeclaration("evacuationTargetMin");
        await sleep(300);
        const el = document.querySelector('input[data-decl-num="evacuationTargetMin"]');
        if (el) {
          el.value = "30";
          el.dispatchEvent(new Event("input", { bubbles: true }));
        }
      },
      target: () => $("codeCard"),
      text: () => `ASME A17.1 and IBC by default. EN 81 is a second rules file, and another code is another file, not a code change. These are the questions only the architect can answer. Here the fire is on floor ${state.file.compliance.fireFloor}, and the fire engineer's evacuation target is ${target()} minutes.`,
    },
    {
      key: "check",
      title: "One verdict",
      busy: "Simulating the morning rush, lunch, one car out, fire recall, evacuation and a power loss, ten runs each…",
      busyTarget: () => $("assessBtn"),
      before: () => app.assess(),
      target: () => $("safetyOut").querySelector(".overall"),
      text: () => `${state.assessment.verdict.headline} Each problem comes with what to do about it. First, the fire engineer's three safety scenarios, all simulated, exactly as we described them.`,
    },
    {
      key: "recall",
      title: "Fire recall and firefighters",
      target: () => scenario("Fire recall"),
      text: () => {
        const fr = S().fireRecall;
        return `The alarm sends every car to the lobby: all are back ${whole(fr.allRecalled.mean)} s after it, and ${whole(fr.leftWaiting.mean)} people are left at landings for the stairs. Firefighters take ${count(fr.fireCars, "car")} to floor ${fr.stagingFloor}, below the fire: crews are there ${whole(fr.crewsUp.mean)} s after the alarm.`;
      },
    },
    {
      key: "liveRecall",
      title: "The same fire, live",
      busy: "Fire recall: the cars return to the lobby, then firefighters take theirs…",
      busyTarget: () => card($("liveTitle")),
      before: async () => {
        // On a desktop the fire is shown in 3D: the burning floor, and the
        // firefighters' cars rising to the floor below it.
        if (innerWidth > 760 && state.view !== "3d") {
          await app.setView("3d", { remember: false });
          if (state.view === "3d") view = "2d";
        }
        if (!$("recallBtn").disabled) $("recallBtn").click();
        await until(() => /every crew is there/.test($("recallText").textContent), 25000);
        await sleep(800);
      },
      target: () => card($("liveTitle")),
      text: () => {
        const cars = (state.frame?.fireCars || []).map((i) => app.carLabel(i));
        const [fire, staging] = [state.file.compliance.fireFloor, S()?.fireRecall.stagingFloor];
        const where = state.view === "3d" ? "glows in 3D (drag to orbit)" : "is marked on the shafts";
        return `Every scenario is also a one-click what-if on the live run. The fire on floor ${fire} ${where}${cars.length ? `; firefighters ride ${list(cars)} to floor ${staging}${state.view === "3d" ? ", the blue band below it" : ", just below it"}` : ""}, and the other cars wait at the lobby.`;
      },
    },
    {
      key: "evacuation",
      title: "Evacuation by elevator",
      target: () => scenario("Evacuation by elevator"),
      text: () => {
        const ev = S().evacuation, all = S().evacuationAllCars;
        const held = ev.held ? `, with ${count(ev.held, "car")} held for firefighters` : "";
        return `The fire floor and the floors near it empty first${held}: half the occupants are out in ${one(ev.minutes50)} min, 90% in ${one(ev.minutes90)} and everyone in ${one(ev.minutes100)}, against the ${target()}-minute target. With every car it would be ${one(all.minutes100)}. Hover the chart to read any share.`;
      },
    },
    {
      key: "power",
      title: "Power loss on standby power",
      target: () => scenario("Power loss"),
      text: () => {
        const pl = S().powerLoss;
        const evac = pl.evacuation.cars === 0
          ? `Assumed to run only the ${count(pl.standbyCars, "fire service car")}, which firefighters hold, it evacuates nobody by elevator.`
          : `With ${count(pl.standbyCars, "car")} of each group it evacuates everyone in ${one(pl.evacuation.minutes100)} min.`;
        return `The power fails with about ${whole(pl.trapped.mean)} people in the cars. Standby power lowers the cars in turn (everyone is out within ${one(pl.worstReleased / 60)} min), then runs a limited service. ${evac} The table answers how big the standby power must be.`;
      },
    },
    {
      key: "fix",
      title: "Fix it in one click",
      busy: "Applying the fix and checking again…",
      busyTarget: () => $("safetyOut").querySelector(".overall"),
      before: async () => {
        const btn = $("safetyOut").querySelector(".overall button[data-remedy]");
        if (!btn) return;
        const prev = state.assessment;
        btn.click();
        await reassessed(prev);
      },
      target: () => $("safetyOut").querySelector(".overall"),
      text: () => {
        const fc = state.file.compliance.fireServiceCar;
        const what = fc ? `One click adds ${count(fc.count || 1, "separate fire service car")} of ${whole(fc.ratedLoadKg)} kg, the code minimum, so firefighters no longer take passenger cars` : "One click applies the fix";
        return `${what}, and the checklist re-checks at once: ${state.assessment.verdict.headline}`;
      },
    },
    {
      key: "standby",
      title: "Size the standby power",
      busy: "Declaring the standby power…",
      before: async () => {
        const pl = S().powerLoss;
        const btn = pl.recommended && pl.recommended !== pl.standbyCars && $("safetyOut").querySelector(`button[data-standby="${pl.recommended}"]`);
        if (!btn) return;
        const prev = state.assessment;
        btn.click();
        await reassessed(prev);
      },
      target: () => scenario("Power loss")?.querySelector(".standby-table") || scenario("Power loss"),
      text: () => {
        const pl = S().powerLoss;
        if (!target() || !pl.recommended) return "Declare an evacuation target, and the table marks the smallest standby power that meets it.";
        const fire = pl.fireCarKW ? ", the fire service cars included" : "";
        return `The fewest that evacuate everyone within ${target()} minutes: ${count(pl.recommended, "car")} of each group, about ${whole(pl.options[pl.recommended].powerKW)} kW${fire}. One click declared it. That is the number to take to the electrical engineer.`;
      },
    },
    {
      key: "compare",
      title: "Compare two designs",
      busy: "Making B the same design with two more cars and checking both…",
      before: async () => {
        app.setTab("compare");
        const d = state.file.design;
        const zones = d.zones || [];
        const cars = zones.length > 1 ? zones[0].cars : d.cars;
        compared = [cars, cars + 2 <= 8 ? cars + 2 : cars - 1];
        await app.compareWithCars(compared[1], 0);
        await until(() => $("compareOut").querySelector(".cmp-summary"));
      },
      target: () => $("compareOut").querySelector(".cmp-sides"),
      text: () => {
        const c = state.comparison, [a, b] = compared;
        return `The engineer's example: ${count(a, "car")} against ${words[b] ?? b}, the same building, both fully simulated and checked. ${c?.summary?.[1] || ""} The comparison prints, or exports as CSV.`;
      },
    },
    {
      key: "report",
      title: "The report for the code official",
      busy: "Preparing the report…",
      before: async () => {
        app.showDoc("report");
        app.setTab("report");
        await until(() => $("reportStatus").hidden && $("reportFrame").contentDocument?.body?.childElementCount > 0);
        await sleep(300);
      },
      target: () => $("reportFrame"),
      text: () => "A drawing-sheet title block, the verdict, capacity, traffic, the three safety scenarios, energy and operating cost, and the checklist with every clause cited and marked unverified. Print it to PDF, or take the Excel workbook with every simulated run.",
    },
    {
      key: "assumptions",
      title: "The assumptions and the code rules modelled",
      busy: "Opening the assumptions…",
      before: async () => {
        app.showDoc("assumptions");
        await until(() => $("assumFrame").contentDocument?.querySelector(".tb-cell"));
        await sleep(300);
      },
      target: () => $("assumFrame"),
      text: () => {
        // The rule counts are the page's own title block.
        const cell = [...($("assumFrame").contentDocument?.querySelectorAll(".tb-cell") || [])].find((c) => c.querySelector("span")?.textContent === "Rules modelled");
        const rules = cell?.querySelector("b")?.textContent;
        return `The short document the engineer asked for, one click from the report: what the simulator assumes, and every code rule it checks${rules ? ` (${esc(rules)})` : ""}, each with its clause. The rules table is generated from the rule files the checklist runs, and a test fails if they drift apart.`;
      },
    },
  ];

  // ---- the engine
  let root = null, dim = null, spot = null, box = null;
  let i = -1, auto = false, paused = false, busy = false, token = 0;
  let el = null, left = 0, dwell = 0, last = 0, raf = 0, saved = null, ran = false;
  let cur = null; // the hole in the dim layer as drawn, easing toward the target
  let view = ""; // the view to go back to, if the tour switched to 3D

  function mount() {
    if (root) return;
    root = document.createElement("div");
    root.className = "tour";
    // The dim layer is the screen with a hole cut around the target (SVG,
    // even-odd fill): a box-shadow that large isn't painted around big
    // targets.
    root.innerHTML = `<div class="tour-block"></div>
      <svg class="tour-dim" aria-hidden="true"><path fill-rule="evenodd"/></svg><div class="tour-spot"></div>
      <div class="tour-card" role="dialog" aria-label="Guided tour" aria-live="polite"></div>`;
    [, dim, spot, box] = root.children;
    dim = dim.firstElementChild;
    cur = null;
    document.body.append(root);
    document.body.classList.add("touring");
    box.addEventListener("click", onClick);
    addEventListener("keydown", onKey, true);
    last = performance.now();
    raf = requestAnimationFrame(frame);
  }

  function unmount() {
    token++;
    cancelAnimationFrame(raf);
    removeEventListener("keydown", onKey, true);
    root?.remove();
    root = el = null;
    document.body.classList.remove("touring");
  }

  // frame keeps the spotlight and the card on the target as the page
  // scrolls or re-lays out, and counts down an auto-play step.
  function frame(now) {
    raf = requestAnimationFrame(frame);
    const dt = now - last;
    last = now;
    place(dt);
    if (auto && !paused && !busy && dwell > 0) {
      left -= dt;
      const bar = box.querySelector(".bar i");
      if (bar) bar.style.width = `${Math.min(100, 100 * (1 - left / dwell))}%`;
      if (left <= 0) { dwell = 0; next(); }
    }
  }

  // hole draws the dim layer with a rounded hole, eased toward want.
  function hole(want, dt) {
    const k = !cur || reduced() ? 1 : 1 - Math.exp(-(dt || 16) / 70);
    cur = cur ? cur.map((v, j) => v + (want[j] - v) * k) : want.slice();
    const [x, y, w, h] = cur, vw = innerWidth, vh = innerHeight;
    const R = Math.max(0, Math.min(12, w / 2, h / 2));
    const cut = w > 1 && h > 1
      ? `M${x + R} ${y}H${x + w - R}A${R} ${R} 0 0 1 ${x + w} ${y + R}V${y + h - R}A${R} ${R} 0 0 1 ${x + w - R} ${y + h}H${x + R}A${R} ${R} 0 0 1 ${x} ${y + h - R}V${y + R}A${R} ${R} 0 0 1 ${x + R} ${y}Z`
      : "";
    dim.setAttribute("d", `M0 0H${vw}V${vh}H0Z${cut}`);
    spot.hidden = !cut;
    Object.assign(spot.style, { left: `${x}px`, top: `${y}px`, width: `${w}px`, height: `${h}px` });
  }

  function place(dt) {
    const vw = innerWidth, vh = innerHeight;
    if (!el || !el.isConnected) {
      hole([vw / 2, vh / 2, 0, 0], dt);
      box.classList.add("center");
      box.style.left = box.style.top = "";
      return;
    }
    box.classList.remove("center");
    const r = el.getBoundingClientRect(), pad = 6;
    // The tab bar sticks to the top: the hole starts below it.
    const top = Math.max(4, (document.querySelector(".tabbar")?.getBoundingClientRect().bottom ?? 0) + 2);
    const x0 = Math.max(4, r.left - pad), y0 = Math.max(top, r.top - pad);
    const x1 = Math.min(vw - 4, r.right + pad), y1 = Math.min(vh - 4, r.bottom + pad);
    hole([x0, y0, Math.max(0, x1 - x0), Math.max(0, y1 - y0)], dt);
    const W = box.offsetWidth, H = box.offsetHeight, gap = 18;
    let x, y;
    if (vw > 760 && vw - r.right >= W + 2 * gap) x = r.right + gap;
    else if (vw > 760 && r.left >= W + 2 * gap) x = r.left - W - gap;
    if (x === undefined) { // no room beside it: along the bottom, like a caption
      x = (vw - W) / 2;
      y = vh - H - 12;
    } else {
      y = Math.min(Math.max(12, r.top), vh - H - 12);
    }
    box.style.left = `${Math.round(x)}px`;
    box.style.top = `${Math.round(y)}px`;
  }

  function show(target) {
    el = target || null;
    if (!el) return;
    app.reveal?.(el); // unfold its card, show its panel
    const phone = innerWidth <= 760;
    const tall = el.getBoundingClientRect().height > innerHeight * 0.55;
    el.style.scrollMarginTop = `${(document.querySelector(".tabbar")?.offsetHeight ?? 0) + 12}px`; // clear the sticky tab bar
    el.scrollIntoView({ block: phone || tall ? "start" : "center", behavior: reduced() ? "auto" : "smooth" });
  }

  function controls() {
    const last = i === steps.length - 1;
    return `<div class="row">
      ${auto ? `<button type="button" class="btn small" data-t="pause">${paused ? "Play" : "Pause"}</button>` : "<span></span>"}
      <button type="button" class="btn small primary" data-t="next"${busy ? " disabled" : ""}>${last ? "Finish" : "Next"}</button>
    </div>`;
  }

  function render(step, text) {
    box.innerHTML = `<div class="k"><span>Step ${i + 1} of ${steps.length}</span><button type="button" class="tour-x" data-t="close" aria-label="End the tour">×</button></div>
      <h3>${esc(step.title)}</h3>
      ${busy ? `<p class="busy"><span class="spinner"></span>${esc(step.busy || "Working…")}</p>` : `<p>${esc(text)}</p>`}
      ${auto ? `<div class="bar"><i></i></div>` : ""}
      ${controls()}`;
    place();
  }

  async function go(n) {
    const tok = ++token;
    i = n;
    const step = steps[i];
    dwell = 0;
    busy = !!step.before;
    ran = true;
    if (busy) {
      show(step.busyTarget?.() || step.target?.());
      render(step, "");
      try {
        await step.before();
      } catch (e) {
        console.warn("tour step", step.key, e);
      }
      if (tok !== token) return;
      busy = false;
      await sleep(250); // let the result render
      if (tok !== token) return;
    }
    show(step.target?.());
    let text;
    try {
      text = step.text();
    } catch (e) {
      console.warn("tour caption", step.key, e);
      text = "";
    }
    render(step, text);
    box.querySelector('[data-t="next"]')?.focus({ preventScroll: true });
    // Reading time: about 16 characters a second, 6 to 16 s.
    dwell = left = Math.min(16000, Math.max(6000, text.length * 60));
  }

  function next() {
    if (busy) return;
    if (i + 1 < steps.length) go(i + 1);
    else finish();
  }

  function welcome() {
    mount();
    i = -1;
    el = null;
    box.innerHTML = `<div class="k"><span>Guided tour · about 3 minutes</span><button type="button" class="tour-x" data-t="close" aria-label="Close">×</button></div>
      <h3>From a preset to a defensible design</h3>
      <p>Elevation Engine answers the architect's question: how many elevators, how big and how fast, and is that design safe and compliant? The tour drives the app for you: a preset, Recommend, the fire engineer's three safety scenarios, one-click fixes, a comparison, the report and its assumptions.</p>
      <p class="sub">It works in workspace A; at the end you can go back to your own design.</p>
      <div class="row">
        <button type="button" class="btn small" data-t="steps">Step through</button>
        <button type="button" class="btn primary" data-t="play">Play the tour</button>
      </div>`;
    place();
    box.querySelector('[data-t="play"]').focus({ preventScroll: true });
  }

  async function begin(play) {
    auto = play;
    paused = false;
    app.pref.set("es-guided", "1");
    if (state.active !== "a") await app.switchWorkspace("a");
    saved = { a: app.snapshot(), b: state.workspaces.b ? structuredClone(state.workspaces.b) : null, tab: state.tab };
    view = "";
    go(0);
  }

  function finish() {
    token++;
    busy = false;
    i = steps.length;
    el = null;
    box.innerHTML = `<div class="k"><span>The end</span><button type="button" class="tour-x" data-t="close" aria-label="Close">×</button></div>
      <h3>That is the whole path</h3>
      <p>A preset, a recommended design, the three safety scenarios, two one-click fixes, a comparison, and the report and assumptions for the code official. Every number came from the simulation or the formulas, and every clause is marked unverified: a screening aid, not a certification.</p>
      <p class="sub">Take the tour again from the Tour button at the top.</p>
      <div class="row">
        <button type="button" class="btn small" data-t="restore">Back to my design</button>
        <button type="button" class="btn primary" data-t="keep">Keep this design</button>
      </div>`;
    place();
    box.querySelector('[data-t="keep"]').focus({ preventScroll: true });
  }

  async function restoreSaved() {
    unmount();
    if (!saved) return;
    app.restore(saved.a);
    state.workspaces.b = saved.b;
    state.comparison = null;
    state.compareKey = "";
    app.showDoc("report");
    app.setTab("simulate");
    if (view) await app.setView(view, { remember: false });
    await app.showProject();
    app.renderWorkspaces();
    app.toast("Back to your design.");
  }

  function onClick(e) {
    const b = e.target.closest("button[data-t]");
    if (!b) return;
    switch (b.dataset.t) {
      case "play": begin(true); break;
      case "steps": begin(false); break;
      case "next": next(); break;
      case "pause": paused = !paused; b.textContent = paused ? "Play" : "Pause"; break;
      case "keep": unmount(); break;
      case "restore": restoreSaved(); break;
      case "close":
        // Once the tour has changed the design, closing offers it back.
        if (ran && i < steps.length) finish();
        else unmount();
        app.pref.set("es-guided", "1");
        break;
    }
  }

  function onKey(e) {
    if (e.key === "Escape") {
      e.stopPropagation();
      box.querySelector('[data-t="close"]')?.click();
    } else if (e.key === "ArrowRight" && i >= 0 && i < steps.length) {
      e.stopPropagation();
      e.preventDefault();
      next();
    }
  }

  return {
    // start opens the welcome card; offer does so only on a first visit.
    start() { ran = false; saved = null; welcome(); },
    offer() { if (!app.pref.get("es-guided")) { ran = false; welcome(); } },
  };
}
