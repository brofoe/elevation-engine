// Inspector: captured runs as slides (ADR-0017). The list is the slide
// store; the viewer is OpenSeadragon on the server's Deep Zoom pyramid
// (time across, floors up), with an axis overlay, what-if markers, notes
// pinned to points, and a probe that asks the server what happened where
// you click. JS computes no engine numbers: every figure comes from
// /api/slides.

const OSD_SRC = "./vendor/openseadragon/openseadragon.min.js";
let osdLoading;
function loadOSD() {
  if (window.OpenSeadragon) return Promise.resolve(window.OpenSeadragon);
  osdLoading ??= new Promise((resolve, reject) => {
    const s = document.createElement("script");
    s.src = OSD_SRC;
    s.onload = () => resolve(window.OpenSeadragon);
    s.onerror = () => { osdLoading = null; reject(new Error("could not load the slide viewer")); };
    document.head.appendChild(s);
  });
  return osdLoading;
}

const reduced = () => matchMedia("(prefers-reduced-motion: reduce)").matches;

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}
// t: m:ss under an hour, h:mm:ss above; tenths when asked.
function t(sec, tenths = false) {
  const neg = sec < 0;
  sec = Math.abs(sec);
  const h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60);
  const s = sec % 60;
  const ss = tenths ? s.toFixed(1).padStart(4, "0") : String(Math.floor(s)).padStart(2, "0");
  return (neg ? "−" : "") + (h ? `${h}:${String(m).padStart(2, "0")}:${ss}` : `${m}:${ss}`);
}
function dur(sec) {
  if (sec < 60) return `${Math.round(sec)} s`;
  return `${Math.floor(sec / 60)} min${sec % 60 >= 1 ? ` ${Math.round(sec % 60)} s` : ""}`;
}
const floorName = (f) => (f === 1 ? "Lobby" : `Floor ${f}`);
const ACTION_TEXT = { recall: "Fire recall", outOfService: "out of service", inService: "back in service", stick: "stuck", release: "released" };

async function req(path, opts) {
  const res = await fetch(path, opts);
  if (res.status === 204) return null;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `Request failed (${res.status})`);
  return data;
}

export class Inspector {
  // els: the panel's elements; hooks: { toast, replay(projectJSON, accession), carLabel }
  constructor(els, hooks) {
    this.els = els;
    this.hooks = hooks;
    this.slides = [];
    this.info = null;     // the open slide
    this.viewer = null;
    this.probe = null;    // last probe result, with its point
    this.journey = null;  // passenger path shown
    this.pins = [];
    els.list.addEventListener("click", (e) => {
      const card = e.target.closest("[data-acc]");
      if (card) this.open(card.dataset.acc);
    });
    els.list.addEventListener("keydown", (e) => {
      if (!["ArrowDown", "ArrowUp"].includes(e.key)) return;
      const cards = [...els.list.querySelectorAll("[data-acc]")];
      const i = cards.indexOf(document.activeElement);
      if (i < 0) return;
      e.preventDefault();
      cards[Math.max(0, Math.min(cards.length - 1, i + (e.key === "ArrowDown" ? 1 : -1)))].focus();
    });
    els.probe.addEventListener("click", (e) => this.onProbeClick(e));
    els.probe.addEventListener("submit", (e) => this.onNoteSubmit(e));
    els.props.addEventListener("click", (e) => this.onPropsClick(e));
    els.tools.addEventListener("click", (e) => {
      const b = e.target.closest("[data-slide]");
      if (!b || !this.viewer) return;
      const vp = this.viewer.viewport;
      if (b.dataset.slide === "in") vp.zoomBy(2);
      else if (b.dataset.slide === "out") vp.zoomBy(0.5);
      else if (b.dataset.slide === "whole") this.fitWhole();
      else if (b.dataset.slide === "start") this.fitFloors();
      else if (b.dataset.slide === "floors") this.fitFloors();
      vp.applyConstraints();
    });
    els.head.addEventListener("click", (e) => {
      const b = e.target.closest("[data-act]");
      if (!b || !this.info) return;
      if (b.dataset.act === "replay") this.replay();
      else if (b.dataset.act === "delete") this.askDelete(b);
    });
    // The overlay follows the stage's size; redraw in the same callback.
    new ResizeObserver(() => this.draw()).observe(els.stage);
  }

  // refresh reloads the slide list; opens the first slide if none is open.
  async refresh({ openAcc } = {}) {
    let data;
    try {
      data = await req("/api/slides");
    } catch (e) {
      this.renderList(null, e.message);
      return;
    }
    this.available = data.available;
    this.slides = data.slides;
    this.renderList();
    const want = openAcc || this.info?.accession || this.slides[0]?.accession;
    if (want && this.slides.some((s) => s.accession === want)) {
      if (want !== this.info?.accession) await this.open(want);
    } else {
      this.close();
    }
  }

  renderList(_, error) {
    const { list } = this.els;
    if (error || this.available === false) {
      list.innerHTML = `<div class="insp-empty">${esc(error || "Slides are off: the server was started without a slide store (-data).")}</div>`;
      this.els.empty.hidden = false;
      return;
    }
    this.els.empty.hidden = this.slides.length > 0;
    list.innerHTML = this.slides.map((s) => `
      <button type="button" class="slide-card" data-acc="${esc(s.accession)}" aria-pressed="${s.accession === this.info?.accession}">
        <span class="slide-label">
          <img src="/api/slides/${encodeURIComponent(s.accession)}/thumbnail.png" alt="" loading="lazy" width="180" height="60">
        </span>
        <span class="slide-meta">
          <b>${esc(s.accession)}</b>
          <span>${esc(s.title)}</span>
          <small>${s.mode === "evacuation" ? "Evacuation" : "Up-peak"} · ${dur(s.seconds)} · ${s.floors} floors · ${s.cars} cars</small>
          <small>${new Date(s.created).toLocaleString([], { dateStyle: "medium", timeStyle: "short" })}</small>
        </span>
      </button>`).join("");
  }

  close() {
    this.info = null;
    this.viewer?.close();
    this.els.main.hidden = true;
    this.els.props.innerHTML = "";
    for (const c of this.els.list.querySelectorAll("[data-acc]")) c.setAttribute("aria-pressed", "false");
  }

  async open(acc) {
    let info;
    try {
      info = await req(`/api/slides/${encodeURIComponent(acc)}`);
    } catch (e) {
      this.hooks.toast(e.message);
      return;
    }
    let OSD;
    try {
      OSD = await loadOSD();
    } catch (e) {
      this.hooks.toast(e.message);
      return;
    }
    this.info = info;
    this.probe = null;
    this.journey = null;
    this.els.main.hidden = false;
    for (const c of this.els.list.querySelectorAll("[data-acc]")) c.setAttribute("aria-pressed", String(c.dataset.acc === acc));
    this.renderHead();
    this.renderProps();
    this.renderProbe();
    if (!this.viewer) this.makeViewer(OSD);
    this.viewer.open(info.image);
  }

  makeViewer(OSD) {
    const v = OSD({
      element: this.els.osd,
      // The canvas drawer: OSD 5's default WebGL drawer brightened the
      // tiles' translucent pixels (alpha treated as premultiplied).
      drawer: "canvas",
      showNavigationControl: false,
      showNavigator: true,
      navigatorId: "slideNav", // the whole run as a strip under the slide
      navigatorAutoFade: false,
      navigatorAutoResize: true,
      navigatorBackground: "transparent",
      navigatorBorderColor: "transparent",
      animationTime: reduced() ? 0 : 0.7,
      springStiffness: 9,
      visibilityRatio: 0.9,
      constrainDuringPan: true,
      minZoomImageRatio: 0.9,
      maxZoomPixelRatio: 6,
      preserveImageSizeOnResize: true,
      gestureSettingsMouse: { clickToZoom: false, dblClickToZoom: true },
      gestureSettingsTouch: { clickToZoom: false, dblClickToZoom: true, pinchRotate: false },
      gestureSettingsPen: { clickToZoom: false },
    });
    this.viewer = v;
    v.addHandler("open", () => { this.fitFloors(true); this.draw(); });
    v.addHandler("update-viewport", () => this.draw());
    v.addHandler("canvas-click", (e) => {
      if (!e.quick || !this.info) return;
      const p = v.viewport.viewerElementToImageCoordinates(e.position);
      const g = this.info.geometry;
      if (p.x < 0 || p.y < 0 || p.x > g.width || p.y > g.height) return; // off the slide
      this.probeAt(p.x, p.y);
    });
    v.addHandler("open-failed", () => this.hooks.toast("Could not open the slide."));
  }

  // fitFloors: every floor fills the height; starts at the beginning.
  fitFloors(immediately = false) {
    const g = this.info.geometry;
    const el = this.els.osd;
    const w = Math.min(g.width, g.height * (el.clientWidth / Math.max(1, el.clientHeight)));
    this.viewer.viewport.fitBounds(this.viewer.viewport.imageToViewportRectangle(0, 0, w, g.height), immediately || reduced());
  }

  fitWhole() {
    this.viewer.viewport.goHome(reduced());
  }

  // ------------------------------------------------------------ overlay

  // img → stage pixel coordinates (the viewer sits inside the axis gutters).
  px(x, y) {
    const p = this.viewer.viewport.imageToViewerElementCoordinates(new window.OpenSeadragon.Point(x, y));
    return [p.x + this.els.osd.offsetLeft, p.y + this.els.osd.offsetTop];
  }
  // y of a height in floors above the lobby, in image pixels.
  yOf(floors) {
    const g = this.info.geometry;
    return g.height - g.floorPx / 2 - floors * g.floorPx;
  }

  draw() {
    const cv = this.els.axes;
    const el = this.els.stage;
    const dpr = window.devicePixelRatio || 1;
    const W = el.clientWidth, H = el.clientHeight;
    if (cv.width !== Math.round(W * dpr) || cv.height !== Math.round(H * dpr)) {
      cv.width = Math.round(W * dpr);
      cv.height = Math.round(H * dpr);
      cv.style.width = `${W}px`;
      cv.style.height = `${H}px`;
    }
    const ctx = cv.getContext("2d");
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, W, H);
    if (!this.viewer?.world.getItemCount() || !this.info) { this.placePins(); return; }
    const css = getComputedStyle(document.documentElement);
    const ink = css.getPropertyValue("--ink-2").trim() || "#555";
    const strong = css.getPropertyValue("--ink").trim() || "#222";
    const paper = css.getPropertyValue("--surface").trim() || "#fff";
    const accent = css.getPropertyValue("--accent").trim() || "#2b6a9e";
    const critical = css.getPropertyValue("--critical").trim() || "#cf3f3a";
    const serious = css.getPropertyValue("--serious").trim() || "#e5804f";
    const g = this.info.geometry, ts = this.info.tickSeconds;
    const [x0] = this.px(0, 0), [x1] = this.px(g.width, 0);
    const pxPerSec = (x1 - x0) / (g.width * ts);
    const [, yTop] = this.px(0, 0), [, yBot] = this.px(0, g.height);
    const floorPx = (yBot - yTop) / this.info.floors;
    ctx.font = "11px system-ui, sans-serif";
    ctx.textBaseline = "middle";
    const gutter = this.els.osd.offsetLeft, foot = H - this.els.osd.offsetTop - this.els.osd.clientHeight;
    ctx.save();
    ctx.beginPath(); ctx.rect(gutter, 0, W - gutter, H - foot); ctx.clip(); // marks stay on the image

    // What-if markers: a dashed line and a tag at the top.
    ctx.save();
    for (const a of this.info.actions) {
      const [x] = this.px(a.tick, 0);
      if (x < 0 || x > W) continue;
      const col = a.kind === "recall" ? serious : a.kind === "stick" ? critical : ink;
      ctx.strokeStyle = col;
      ctx.globalAlpha = 0.8;
      ctx.setLineDash([4, 4]);
      ctx.beginPath(); ctx.moveTo(x + 0.5, Math.max(0, yTop)); ctx.lineTo(x + 0.5, yBot); ctx.stroke();
      ctx.setLineDash([]);
      const label = a.kind === "recall" ? ACTION_TEXT.recall : `Car ${this.info.cars[a.car]?.label} ${ACTION_TEXT[a.kind]}`;
      const tw = ctx.measureText(label).width + 10;
      ctx.globalAlpha = 0.95;
      ctx.fillStyle = paper;
      ctx.fillRect(x + 2, 6, tw, 18);
      ctx.fillStyle = col;
      ctx.fillText(label, x + 7, 15);
    }
    ctx.restore();

    // The passenger trip being shown.
    if (this.journey) {
      const pts = this.journey.path.map(([tick, fl]) => this.px(tick, this.yOf(fl)));
      ctx.save();
      ctx.lineJoin = ctx.lineCap = "round";
      ctx.strokeStyle = paper; ctx.lineWidth = 7; ctx.globalAlpha = 0.8;
      this.poly(ctx, pts);
      ctx.globalAlpha = 1; ctx.strokeStyle = strong; ctx.lineWidth = 3; // ink: cars are already blue
      ctx.setLineDash([2, 5]);
      this.poly(ctx, pts.slice(0, 2)); // the wait
      ctx.setLineDash([]);
      this.poly(ctx, pts.slice(1));    // the ride
      for (const p of [pts[0], pts[pts.length - 1]]) {
        ctx.beginPath(); ctx.arc(p[0], p[1], 5, 0, 7); ctx.fillStyle = strong; ctx.fill();
        ctx.lineWidth = 2; ctx.strokeStyle = paper; ctx.stroke();
      }
      ctx.restore();
    }

    // The probed point.
    if (this.probe) {
      const [x, y] = this.px(this.probe.x, this.probe.y);
      ctx.save();
      ctx.strokeStyle = accent; ctx.lineWidth = 1.5;
      ctx.beginPath(); ctx.arc(x, y, 9, 0, 7); ctx.stroke();
      ctx.globalAlpha = 0.5; ctx.setLineDash([3, 3]);
      ctx.beginPath(); ctx.moveTo(x, Math.max(0, yTop)); ctx.lineTo(x, Math.min(H, yBot)); ctx.stroke();
      ctx.restore();
    }
    ctx.restore(); // the clip

    // Floor labels in the left gutter, thinned so they never collide.
    ctx.save();
    ctx.fillStyle = ink; ctx.textAlign = "right";
    const every = [1, 2, 5, 10, 20, 50].find((n) => n * floorPx >= 15) || 100;
    for (let f = 1; f <= this.info.floors; f++) {
      if (f !== 1 && f % every) continue;
      const y = yBot - (f - 0.5) * floorPx;
      if (y < 6 || y > H - foot - 4) continue;
      ctx.fillText(f === 1 ? "L" : String(f), gutter - 7, y);
    }
    ctx.restore();

    // Time along the bottom: the step that keeps labels about 80 px apart.
    const steps = [0.5, 1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200];
    const step = steps.find((s) => s * pxPerSec >= 80) || 7200;
    ctx.save();
    ctx.fillStyle = ink; ctx.textAlign = "center";
    const from = Math.max(0, Math.ceil((-x0 / pxPerSec) / step) * step);
    const end = g.width * ts;
    for (let s = from; s <= end; s += step) {
      const x = x0 + s * pxPerSec;
      if (x > W) break;
      if (x < gutter + 12 || x > W - 16) continue;
      ctx.fillText(t(s, step < 1), x, H - foot / 2);
    }
    ctx.restore();

    this.placePins();
  }

  poly(ctx, pts) {
    if (pts.length < 2) return;
    ctx.beginPath();
    ctx.moveTo(pts[0][0], pts[0][1]);
    for (const p of pts.slice(1)) ctx.lineTo(p[0], p[1]);
    ctx.stroke();
  }

  // Notes are buttons over the slide, so they can be focused and clicked.
  placePins() {
    const layer = this.els.pins;
    const notes = this.info?.notes || [];
    if (layer.childElementCount !== notes.length || [...layer.children].some((b, i) => b.dataset.note !== String(notes[i].id))) {
      layer.innerHTML = notes.map((n, i) => `<button type="button" class="note-pin" data-note="${n.id}" title="${esc(n.text)}" aria-label="Note ${i + 1}: ${esc(n.text)}">${i + 1}</button>`).join("");
      for (const b of layer.children) b.addEventListener("click", () => this.focusNote(+b.dataset.note));
    }
    if (!this.viewer?.world.getItemCount()) { layer.hidden = true; return; }
    layer.hidden = false;
    const W = this.els.stage.clientWidth, H = this.els.stage.clientHeight;
    notes.forEach((n, i) => {
      const [x, y] = this.px(n.x, n.y);
      const b = layer.children[i];
      b.style.transform = `translate(${Math.round(x)}px, ${Math.round(y)}px)`;
      b.hidden = x < 0 || y < 0 || x > W || y > H;
    });
  }

  focusNote(id) {
    const n = this.info.notes.find((x) => x.id === id);
    if (!n) return;
    this.zoomTo(n.x, n.y);
    this.probeAt(n.x, n.y);
  }

  // zoomTo centers a point at a zoom where a floor is about 28 px tall.
  zoomTo(x, y) {
    const vp = this.viewer.viewport;
    const g = this.info.geometry;
    const H = this.els.osd.clientHeight;
    const hImg = Math.min(g.height, (H / 28) * g.floorPx);
    const wImg = hImg * (this.els.osd.clientWidth / Math.max(1, H));
    const left = Math.max(0, Math.min(x - wImg / 2, g.width - wImg));
    const top = Math.max(0, Math.min(y - hImg / 2, g.height - hImg)); // stay on the slide
    vp.fitBounds(vp.imageToViewportRectangle(left, top, wImg, hImg), reduced());
  }

  // ------------------------------------------------------------- probe

  async probeAt(x, y) {
    const acc = this.info.accession;
    try {
      const p = await req(`/api/slides/${encodeURIComponent(acc)}/probe?x=${x.toFixed(1)}&y=${y.toFixed(1)}`);
      if (acc !== this.info?.accession) return;
      this.probe = { ...p, x, y };
      this.journey = null;
      this.renderProbe();
      this.draw();
    } catch (e) {
      this.hooks.toast(e.message);
    }
  }

  renderProbe() {
    const out = this.els.probe;
    const p = this.probe;
    if (!p) {
      out.innerHTML = `<p class="probe-hint">Click anywhere on the slide to see that floor and moment: who was waiting, the nearest car and its stops. Double-click or scroll to zoom.</p>`;
      return;
    }
    const stopRow = (s, cls) => `<tr class="${cls}"><td>${floorName(s.floor)}</td><td>${t(s.open, true)}</td><td>${dur(Math.max(0, s.close - s.open))}</td><td>${s.boarded}</td><td>${s.alighted}</td></tr>`;
    const c = p.car;
    const car = c ? `
      <div class="probe-block">
        <h4>Car ${esc(c.label)}${c.zone ? ` <small>${esc(c.zone)}</small>` : ""}</h4>
        <p><b>${esc(c.state)}</b> at ${c.position < 0.05 ? "the lobby" : `floor ${(c.position + 1).toFixed(1)}`} · ${c.load} of ${c.capacity} aboard</p>
        ${c.before.length || c.current || c.after.length ? `
        <table class="stops"><thead><tr><th>Stop</th><th>Doors open</th><th>Dwell</th><th>In</th><th>Out</th></tr></thead>
        <tbody>${c.before.map((s) => stopRow(s, "past")).join("")}${c.current ? stopRow(c.current, "now") : `<tr class="now-line"><td colspan="5">${t(p.seconds, true)}</td></tr>`}${c.after.map((s) => stopRow(s, "")).join("")}</tbody></table>` : "<p class=\"muted\">No stops in this run.</p>"}
      </div>` : `<div class="probe-block"><p class="muted">No car near this point. Click on a car's line to see its stops.</p></div>`;
    const waiting = p.waiting.length ? `
      <ul class="trips">${p.waiting.map((w) => `
        <li><button type="button" class="trip" data-pid="${w.id}" aria-pressed="${this.journey?.id === w.id}">
          <b>#${w.id}</b> to ${w.dest === 1 ? "the lobby" : `floor ${w.dest}`}
          <small>arrived ${t(w.arrive)} · ${w.board ? `waited ${dur(w.wait)}, took car ${esc(w.car)}` : `still waiting (${dur(w.wait)})`}${w.alight ? `, out at ${t(w.alight)}` : ""}</small>
        </button></li>`).join("")}</ul>${p.moreWaiting ? `<p class="muted">and ${p.moreWaiting} more</p>` : ""}` : "";
    out.innerHTML = `
      <div class="probe-head">
        <h3>${floorName(p.floor)} <span class="muted">at ${t(p.seconds, true)}</span></h3>
        <button type="button" class="btn small" data-probe="note"><svg class="i"><use href="#i-pin"/></svg>Pin a note here</button>
      </div>
      <form class="note-form" hidden><label class="sr-only" for="noteText">Note</label>
        <input id="noteText" maxlength="500" placeholder="What happens here?" autocomplete="off">
        <button class="btn small primary">Pin</button><button type="button" class="btn small" data-probe="cancel">Cancel</button></form>
      <div class="probe-grid">
        <div class="probe-block">
          <h4>Waiting here</h4>
          <p><b>${p.waitingUp + p.waitingDown}</b> waiting (${p.waitingUp} up, ${p.waitingDown} down)</p>
          <p class="muted">${p.peakWaiting ? `Most at once: ${p.peakWaiting} at ${t(p.peakSeconds)}` : "Nobody waited here in this run"}${p.servedHere ? ` · ${p.servedHere} picked up here, average wait ${dur(p.avgWaitHere)}` : ""}</p>
          ${waiting}
        </div>
        ${car}
      </div>`;
  }

  async onProbeClick(e) {
    const b = e.target.closest("[data-pid], [data-probe]");
    if (!b || !this.info) return;
    if (b.dataset.probe === "note") {
      const f = this.els.probe.querySelector(".note-form");
      f.hidden = false;
      f.querySelector("input").focus();
      return;
    }
    if (b.dataset.probe === "cancel") {
      this.els.probe.querySelector(".note-form").hidden = true;
      return;
    }
    const id = +b.dataset.pid;
    if (this.journey?.id === id) {
      this.journey = null;
    } else {
      try {
        this.journey = await req(`/api/slides/${encodeURIComponent(this.info.accession)}/passengers/${id}`);
      } catch (err) {
        this.hooks.toast(err.message);
        return;
      }
    }
    for (const x of this.els.probe.querySelectorAll("[data-pid]")) x.setAttribute("aria-pressed", String(+x.dataset.pid === this.journey?.id));
    this.draw();
  }

  async onNoteSubmit(e) {
    e.preventDefault();
    const input = e.target.querySelector("input");
    const text = input.value.trim();
    if (!text || !this.probe) return;
    try {
      const n = await req(`/api/slides/${encodeURIComponent(this.info.accession)}/notes`, {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ x: this.probe.x, y: this.probe.y, text }),
      });
      this.info.notes.push(n);
      e.target.hidden = true;
      input.value = "";
      this.renderProps();
      this.draw();
    } catch (err) {
      this.hooks.toast(err.message);
    }
  }

  // ------------------------------------------------------ head, props

  renderHead() {
    const i = this.info;
    this.els.head.innerHTML = `
      <div class="slide-title"><b>${esc(i.accession)}</b><span>${esc(i.title)}</span></div>
      <span class="spacer"></span>
      <button type="button" class="btn small" data-act="replay" title="Load this run's project into the active workspace and replay it live"><svg class="i"><use href="#i-replay"/></svg>Replay in Simulate</button>
      <button type="button" class="btn small danger" data-act="delete" title="Delete this slide and its notes"><svg class="i"><use href="#i-x"/></svg>Delete</button>`;
  }

  renderProps() {
    const i = this.info, g = i.geometry, s = i.summary;
    const created = new Date(i.created).toLocaleString([], { dateStyle: "medium", timeStyle: "medium" });
    const zones = i.zones.filter(Boolean);
    const row = (k, v, title = "") => `<tr${title ? ` title="${esc(title)}"` : ""}><th>${k}</th><td>${v}</td></tr>`;
    const evac = i.mode === "evacuation";
    this.els.props.innerHTML = `
      <section>
        <h4>Slide</h4>
        <table class="props">
          ${row("Accession", esc(i.accession))}
          ${row("Captured", esc(created))}
          ${row("Run", `${evac ? "Evacuation" : "Up-peak"}, first ${dur(i.seconds)}`)}
          ${row("Building", `${i.floors} floors, ${i.floorHeight} m apart`)}
          ${row("Cars", `${i.cars.length}${zones.length ? ` in ${zones.length} zones` : ""}`)}
          ${row("Passengers", i.passengers)}
          ${row("What-ifs", i.actions.length ? i.actions.map((a) => `${t(a.tick * i.tickSeconds)} ${a.kind === "recall" ? "fire recall" : `car ${esc(i.cars[a.car]?.label)} ${ACTION_TEXT[a.kind]}`}`).join("<br>") : "none")}
          ${row("Image", `${g.width.toLocaleString()} × ${g.height.toLocaleString()} px, ${g.maxLevel + 1} levels`, "Full resolution: 1 px per 0.1 s across, 40 px per floor")}
          ${row("Scan", `${(i.scanBytes / 1024).toFixed(0)} kB`)}
          ${row("SHA-256", `<code>${esc(i.hash.slice(0, 16))}…</code>`, i.hash)}
        </table>
      </section>
      <section>
        <h4>At the end of the slide${evac ? "" : " <small class=\"muted\">last 5 min</small>"}</h4>
        <table class="props">
          ${evac ? row("Evacuated", `${s.evacuated.toFixed(0)} %`) : ""}
          ${row("Average wait", s.avgWait ? dur(s.avgWait) : "nobody boarded")}
          ${row("Longest wait", s.maxWait ? dur(s.maxWait) : "–")}
          ${evac ? "" : row("Interval", s.interval ? dur(s.interval) : "no departures")}
          ${row("Delivered", `${s.delivered} of ${s.arrived}`)}
        </table>
      </section>
      <section>
        <h4>Legend</h4>
        <ul class="slide-legend">
          ${zones.length ? zones.map((z, k) => `<li><i class="sw zone${k}"></i><span>${esc(z)} cars</span></li>`).join("") : `<li><i class="sw car"></i><span>Car path: height over time</span></li>`}
          <li><i class="sw thick"></i><span>Thicker line: more riders</span></li>
          <li><i class="sw halo"></i><span>Halo: doors open at a stop</span></li>
          <li><i class="sw stuck"></i><span>Stuck</span><i class="sw recalled"></i><span>Recalled</span><i class="sw oos"></i><span>Out of service</span></li>
          <li><i class="sw heat"></i><span>Shading: people waiting on the floor (darkest at ${i.heatFull}+)</span></li>
        </ul>
      </section>
      <section>
        <h4>Notes <small class="muted">${i.notes.length || ""}</small></h4>
        ${i.notes.length ? `<ol class="notes">${i.notes.map((n) => `
          <li><button type="button" class="note-go" data-go="${n.id}">${esc(n.text)}<small>${t(n.x * i.tickSeconds)}, ${floorName(Math.max(1, Math.min(i.floors, Math.round((g.height - n.y) / g.floorPx + 0.5))))}</small></button>
          <button type="button" class="btn icon small" data-del="${n.id}" aria-label="Delete note"><svg class="i"><use href="#i-x"/></svg></button></li>`).join("")}</ol>`
          : `<p class="muted">Click a point on the slide, then Pin a note here.</p>`}
      </section>`;
  }

  async onPropsClick(e) {
    const go = e.target.closest("[data-go]");
    if (go) { this.focusNote(+go.dataset.go); return; }
    const del = e.target.closest("[data-del]");
    if (!del) return;
    const id = +del.dataset.del;
    try {
      await req(`/api/slides/${encodeURIComponent(this.info.accession)}/notes/${id}`, { method: "DELETE" });
      this.info.notes = this.info.notes.filter((n) => n.id !== id);
      this.renderProps();
      this.draw();
    } catch (err) {
      this.hooks.toast(err.message);
    }
  }

  async replay() {
    try {
      const res = await fetch(`/api/slides/${encodeURIComponent(this.info.accession)}/scenario`);
      if (!res.ok) throw new Error("Could not load the run's project.");
      this.hooks.replay(await res.text(), this.info.accession);
    } catch (e) {
      this.hooks.toast(e.message);
    }
  }

  // Delete asks first, in place: the button turns into a confirm.
  async askDelete(b) {
    if (b.dataset.confirm !== "1") {
      b.dataset.confirm = "1";
      b.lastChild.textContent = "Delete for good?";
      setTimeout(() => { if (b.isConnected) { b.dataset.confirm = ""; b.lastChild.textContent = "Delete"; } }, 4000);
      return;
    }
    const acc = this.info.accession;
    try {
      await req(`/api/slides/${encodeURIComponent(acc)}`, { method: "DELETE" });
      this.hooks.toast(`Deleted ${acc}.`);
      this.info = null;
      await this.refresh();
    } catch (e) {
      this.hooks.toast(e.message);
    }
  }
}
