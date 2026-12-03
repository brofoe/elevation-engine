// The 3D view of the live run (ADR-0016). It shows the same frames as the
// 2D shafts (shafts.js) and has the same interface: setBuilding, push,
// select, readColors and an onPick callback. Like the 2D view it computes
// no engine numbers: car positions and doors are interpolated between the
// last two frames for smooth motion, and the people are a visual reading of
// each car's load and each floor's waiting counts.
//
// Units are meters, Y up, the lobby floor at y = 0. Shafts stand side by
// side along X, grouped by zone; the landing halls (where people queue) are
// in front of the core, toward +Z.

import * as THREE from "three";
import { OrbitControls } from "three/addons/OrbitControls.js";

const SHAFT_W = 2.7; // hoistway, center to center within a group
const SHAFT_D = 3.0;
const ZONE_GAP = 2.2; // between zones' groups
const CAR_W = 2.0;
const CAR_D = 1.7;
const HALL_D = 10; // floor plate in front of the core (the landing hall)
const SHELL_SIDE = 7; // building beyond the core at each end
const SHELL_BACK = 9;
const MAX_RIDERS = 20; // figures drawn in one car
const MAX_QUEUE = 12; // figures drawn per floor and direction (lobby: 4x)
const MAX_FIGURES = 4000;

// Zone hoistway tints: clear of the status colors (blue in service, red
// stuck, orange recalled, grey out of service).
const ZONE_COLORS = ["#2f8f83", "#7a5fb3", "#6f8f3a", "#b0507f"];
// Clothing for the figures: muted, varied.
const CLOTHES = ["#5b6770", "#8a6d55", "#46617a", "#7d5a6b", "#6b7a56", "#a08a62", "#4f4a5e", "#93705a", "#5f7f86", "#7a6a5a"];

export class View3D {
  constructor(wrap, { onPick, carLabel }) {
    this.wrap = wrap;
    this.onPick = onPick;
    this.carLabel = carLabel || ((i) => `Car ${i + 1}`);
    this.info = null;
    this.prev = this.curr = null;
    this.tPrev = this.tCurr = 0;
    this.selected = -1;
    this.dirty = true;
    this.active = false; // shown and on screen
    this.shown = false;
    this.onScreen = false;
    this.reduced = matchMedia("(prefers-reduced-motion: reduce)");
    this.touring = false;
    this.tourT = 0;

    const r = (this.renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true, powerPreference: "high-performance" }));
    r.setPixelRatio(Math.min(2, window.devicePixelRatio || 1));
    r.toneMapping = THREE.ACESFilmicToneMapping;
    r.toneMappingExposure = 1.05;
    r.domElement.className = "view3d-canvas";
    wrap.prepend(r.domElement);

    this.scene = new THREE.Scene();
    this.camera = new THREE.PerspectiveCamera(38, 1, 0.3, 6000);
    this.controls = new OrbitControls(this.camera, r.domElement);
    this.controls.enableDamping = true;
    this.controls.dampingFactor = 0.08;
    this.controls.maxPolarAngle = Math.PI * 0.495; // stay above the ground
    // The camera orbits the tower's vertical axis and stays outside it
    // (keepInBounds, fit). Zooming toward the pointer flew the camera
    // through the glass hoistways, where the view showed nothing
    // (docs/FIXES.md). Zooming in also moves the view up or down toward
    // the height under the pointer (onWheel), and a right-drag moves up and
    // down the tower.
    this.controls.zoomSpeed = 1.6;
    this.controls.screenSpacePanning = true;
    this.controls.addEventListener("change", () => { this.dirty = true; if (this.scene.fog) this.fog(); });
    this.controls.addEventListener("start", () => this.setTour(false));
    // On touch screens a vertical swipe must still scroll the page (the
    // view is most of a phone's height); sideways drags orbit, pinch zooms.
    r.domElement.style.touchAction = "pan-y";

    this.lights();
    this.building = new THREE.Group();
    this.scene.add(this.building);
    this.figures = this.makeFigures();
    this.scene.add(this.figures.body, this.figures.head);
    this.leaving = []; // riders stepping out of a car: {from, to, t0, color}
    this.rider = []; // per car: appearance times of the figures inside
    this.readColors();

    // Click (not drag) on a car or its shaft opens the car menu.
    let down = null;
    r.domElement.addEventListener("pointerdown", (e) => { down = { x: e.clientX, y: e.clientY, t: performance.now() }; });
    r.domElement.addEventListener("pointerup", (e) => {
      if (!down || Math.hypot(e.clientX - down.x, e.clientY - down.y) > 6 || performance.now() - down.t > 600) return;
      this.pick(e);
    });
    r.domElement.addEventListener("wheel", (e) => this.onWheel(e), { passive: true });

    new ResizeObserver(() => this.resize()).observe(wrap);
    // Render only while shown and on screen (another tab hides the panel).
    new IntersectionObserver(([e]) => { this.onScreen = e.isIntersecting; this.update(); }).observe(wrap);
    document.addEventListener("visibilitychange", () => this.update());
    this.loop = this.loop.bind(this);
  }

  // show is called by the 2D | 3D switch.
  show(on) {
    this.shown = on;
    if (on && this.reduced.matches) this.setTour(false);
    this.update();
  }

  update() {
    const active = this.shown && this.onScreen && document.visibilityState === "visible";
    if (active === this.active) return;
    this.active = active;
    if (active) {
      this.resize();
      this.last = performance.now();
      requestAnimationFrame(this.loop);
    }
  }

  loop(now) {
    if (!this.active) return;
    const dt = Math.min(0.1, (now - this.last) / 1000);
    this.last = now;
    if (this.touring) { this.tourT += dt; this.tourStep(); }
    const moved = this.controls.update();
    if (moved) this.keepInBounds();
    const animating = (this.prev && now - this.tCurr < 150) || this.leaving.length || this.boarding(now) ||
      (!this.reduced.matches && this.curr && (this.curr.recall || this.curr.fire || this.curr.cars.some((c) => c.stuck)));
    if (this.dirty || moved || animating || this.touring) {
      this.dirty = false;
      this.render(now);
    }
    requestAnimationFrame(this.loop);
  }

  resize() {
    const w = this.wrap.clientWidth, h = this.wrap.clientHeight;
    if (!w || !h) return;
    this.renderer.setSize(w, h);
    this.camera.aspect = w / h;
    this.camera.updateProjectionMatrix();
    // Resizing clears the canvas; draw now so it doesn't flash blank.
    this.render(performance.now());
  }

  // ------------------------------------------------------------ colors

  readColors() {
    const s = getComputedStyle(document.documentElement);
    const v = (n) => s.getPropertyValue(n).trim();
    const c = (n) => new THREE.Color(v(n));
    this.dark = new THREE.Color(v("--surface")).getHSL({}).l < 0.4;
    this.steel = new THREE.Color(this.dark ? "#9aa3ab" : "#e4e8ec");
    this.col = {
      accent: c("--accent"), critical: c("--critical"), serious: c("--serious"), oos: c("--ink-3"),
      ink: c("--ink"), ink2: c("--ink-2"), surface: c("--surface"), shaft: c("--shaft"),
      inkCss: v("--ink"), surfaceCss: v("--surface"), ink2Css: v("--ink-2"),
    };
    this.hemi.color.set(this.dark ? "#cfdcf0" : "#f7faff");
    this.hemi.groundColor.set(this.dark ? "#1a2a42" : "#aeb8c6");
    this.hemi.intensity = this.dark ? 1.0 : 1.5;
    this.sun.intensity = this.dark ? 1.3 : 2.2;
    if (this.info) this.build({ keepCamera: true }); // materials follow the theme
    this.dirty = true;
  }

  lights() {
    this.hemi = new THREE.HemisphereLight("#f7faff", "#aeb8c6", 1.5);
    this.sun = new THREE.DirectionalLight("#fff3e0", 2.2);
    this.sun.position.set(-0.6, 1, 0.8);
    this.fill = new THREE.DirectionalLight("#dfe8f2", 0.6);
    this.fill.position.set(0.8, 0.3, -0.6);
    this.scene.add(this.hemi, this.sun, this.fill);
    // Fire alarm: red lights that pulse during a recall.
    this.alarm = [];
    for (let k = 0; k < 2; k++) {
      const l = new THREE.PointLight("#ff3b2f", 0, 0, 1.2);
      this.alarm.push(l);
      this.scene.add(l);
    }
    // The fire (ADR-0027): a warm, flickering light on the fire floor.
    this.fireLight = new THREE.PointLight("#ff7a2a", 0, 0, 1.2);
    this.scene.add(this.fireLight);
  }

  // ------------------------------------------------------------ building

  setBuilding(info) {
    // A restart of the same building keeps the camera where the user put it.
    const shape = JSON.stringify([info.floors, info.floorHeight, info.zones]);
    const same = shape === this.shape;
    this.shape = shape;
    this.info = info;
    this.prev = this.curr = null;
    this.leaving = [];
    this.rider = [];
    this.build({ keepCamera: same });
    this.frame(true);
  }

  build({ keepCamera = false } = {}) {
    const info = this.info;
    disposeTree(this.building);
    this.building.clear();
    const fh = info.floorHeight;
    const floors = info.floors;
    const zones = info.zones && info.zones.length ? info.zones : [{ name: "", cars: info.cars, lowest: 2, top: floors }];
    this.zones = zones;

    // Shaft centers, grouped by zone.
    const xs = [], zoneOf = [];
    let x = 0;
    zones.forEach((z, zi) => {
      if (zi > 0) x += ZONE_GAP;
      for (let k = 0; k < z.cars; k++) {
        xs.push(x + SHAFT_W / 2);
        zoneOf.push(zi);
        x += SHAFT_W;
      }
    });
    const coreW = x;
    const shift = -coreW / 2; // center the core on X = 0
    for (let i = 0; i < xs.length; i++) xs[i] += shift;
    this.xs = xs;
    this.zoneOf = zoneOf;
    this.coreW = coreW;
    this.H = floors * fh;
    const left = shift - SHELL_SIDE, right = -shift + SHELL_SIDE;
    const back = -SHAFT_D / 2 - SHELL_BACK, front = SHAFT_D / 2 + HALL_D;
    this.box = { left, right, back, front };
    const dark = this.dark;
    const B = this.building;

    // Ground: a paper plaza with a faint drafting grid.
    const span = Math.max(right - left, this.H) * 8;
    const ground = new THREE.Mesh(new THREE.CircleGeometry(span / 2, 64).rotateX(-Math.PI / 2),
      new THREE.MeshStandardMaterial({ color: dark ? "#0f1d31" : "#e3e8ef", roughness: 1 }));
    ground.position.y = -0.02;
    B.add(ground);
    const grid = new THREE.GridHelper(span, Math.round(span / 8), dark ? "#243a5a" : "#cfd7e2", dark ? "#1a2c47" : "#dbe1ea");
    grid.material.transparent = true;
    grid.material.opacity = 0.7;
    grid.position.y = -0.01;
    B.add(grid);
    // A soft contact shadow under the building.
    const sh = new THREE.Mesh(new THREE.PlaneGeometry(1, 1).rotateX(-Math.PI / 2),
      new THREE.MeshBasicMaterial({ map: shadowTexture(), transparent: true, depthWrite: false, opacity: dark ? 0.7 : 0.45 }));
    sh.scale.set((right - left) * 1.9, 1, (front - back) * 2.4);
    sh.position.set((left + right) / 2, 0.005, (front + back) / 2);
    B.add(sh);

    // Floor slabs around the core, four pieces per floor (one instanced
    // box). Upper floors are translucent, like an acrylic section model, so
    // the floors below stay visible from above; the ground slab is solid.
    const ground0 = new THREE.Mesh(new THREE.BoxGeometry(right - left, 0.6, front - back),
      new THREE.MeshStandardMaterial({ color: dark ? "#3d4d66" : "#f3f6fa", roughness: 0.9 }));
    ground0.position.set((left + right) / 2, -0.3, (front + back) / 2);
    B.add(ground0);
    const slabMat = new THREE.MeshStandardMaterial({ color: dark ? "#9fb0c8" : "#f8fafc", roughness: 0.6,
      transparent: true, opacity: dark ? 0.16 : 0.34, depthWrite: false });
    const slabs = new THREE.InstancedMesh(new THREE.BoxGeometry(1, 1, 1), slabMat, floors * 4);
    slabs.renderOrder = 1;
    const m = new THREE.Matrix4();
    const coreL = shift - 0.3, coreR = -shift + 0.3, coreB = -SHAFT_D / 2 - 0.3, coreF = SHAFT_D / 2 + 0.05;
    const piece = (k, x0, x1, z0, z1, y, t) => {
      m.compose(new THREE.Vector3((x0 + x1) / 2, y - t / 2, (z0 + z1) / 2), new THREE.Quaternion(), new THREE.Vector3(x1 - x0, t, z1 - z0));
      slabs.setMatrixAt(k, m);
    };
    for (let f = 1; f <= floors; f++) {
      const y = f * fh, t = 0.25, k = 4 * (f - 1);
      piece(k, left, right, coreF, front, y, t);
      piece(k + 1, left, right, back, coreB, y, t);
      piece(k + 2, left, coreL, coreB, coreF, y, t);
      piece(k + 3, coreR, right, coreB, coreF, y, t);
    }
    slabs.instanceMatrix.needsUpdate = true;
    B.add(slabs);
    // Slab edges read as floor lines on the facade.
    const edgePts = [];
    for (let f = 0; f <= floors; f++) {
      const y = f * fh + 0.01;
      edgePts.push(left, y, front, right, y, front, right, y, front, right, y, back,
        right, y, back, left, y, back, left, y, back, left, y, front);
    }
    B.add(lines(edgePts, dark ? "#7d8fab" : "#a3afbf", 0.75));

    // The building shell: translucent glass with mullions.
    const shellH = this.H + fh * 0.6;
    const shell = new THREE.Mesh(new THREE.BoxGeometry(right - left, shellH, front - back),
      new THREE.MeshStandardMaterial({ color: dark ? "#7f98ad" : "#b8cfe0", transparent: true, opacity: dark ? 0.07 : 0.1,
        roughness: 0.15, metalness: 0.1, depthWrite: false, side: THREE.DoubleSide }));
    shell.position.set((left + right) / 2, shellH / 2, (front + back) / 2);
    shell.renderOrder = 2;
    B.add(shell);
    const mull = [];
    const step = 6;
    for (let mx = left; mx <= right + 0.01; mx += (right - left) / Math.max(1, Math.round((right - left) / step))) {
      mull.push(mx, 0, front, mx, shellH, front, mx, 0, back, mx, shellH, back);
    }
    for (let mz = back; mz <= front + 0.01; mz += (front - back) / Math.max(1, Math.round((front - back) / step))) {
      mull.push(left, 0, mz, left, shellH, mz, right, 0, mz, right, shellH, mz);
    }
    B.add(lines(mull, dark ? "#55606a" : "#a9b6c0", 0.22));
    const outline = new THREE.LineSegments(new THREE.EdgesGeometry(shell.geometry),
      new THREE.LineBasicMaterial({ color: dark ? "#8c97a0" : "#8696a3", transparent: true, opacity: 0.8 }));
    outline.position.copy(shell.position);
    B.add(outline);

    // Core back wall (concrete), behind every zone's hoistways.
    const wallMat = new THREE.MeshStandardMaterial({ color: dark ? "#2c3a52" : "#d3dae4", roughness: 0.95 });
    zones.forEach((z, zi) => {
      const ids = xs.map((_, i) => i).filter((i) => zoneOf[i] === zi);
      const x0 = xs[ids[0]] - SHAFT_W / 2, x1 = xs[ids[ids.length - 1]] + SHAFT_W / 2;
      const topY = z.top * fh + 1.2;
      const color = new THREE.Color(ZONE_COLORS[zi % ZONE_COLORS.length]);
      const wall = new THREE.Mesh(new THREE.BoxGeometry(x1 - x0, topY + 1.5, 0.3), wallMat);
      wall.position.set((x0 + x1) / 2, (topY - 1.5) / 2, -SHAFT_D / 2 - 0.15);
      B.add(wall);
      // Glass hoistway in the zone's color.
      const glass = new THREE.Mesh(new THREE.BoxGeometry(x1 - x0, topY + 1.5, SHAFT_D),
        new THREE.MeshStandardMaterial({ color, transparent: true, opacity: dark ? 0.2 : 0.1, roughness: 0.1,
          depthWrite: false, side: THREE.DoubleSide }));
      glass.position.set((x0 + x1) / 2, (topY - 1.5) / 2, 0);
      glass.renderOrder = 1;
      B.add(glass);
      const edge = new THREE.LineSegments(new THREE.EdgesGeometry(glass.geometry),
        new THREE.LineBasicMaterial({ color, transparent: true, opacity: 0.9 }));
      edge.position.copy(glass.position);
      B.add(edge);
      // Machine room on top.
      const mr = new THREE.Mesh(new THREE.BoxGeometry(x1 - x0, 1.6, SHAFT_D + 0.4),
        new THREE.MeshStandardMaterial({ color: color.clone().lerp(new THREE.Color(dark ? "#121a26" : "#2f3742"), 0.55), roughness: 0.7 }));
      mr.position.set((x0 + x1) / 2, topY + 0.8, 0);
      B.add(mr);
      // Express zone: a hoistway with no landings, shaded and hatched.
      if (z.lowest > 2) {
        const y0 = fh, y1 = (z.lowest - 1) * fh;
        const ex = new THREE.Mesh(new THREE.PlaneGeometry(x1 - x0, y1 - y0),
          new THREE.MeshStandardMaterial({ map: hatchTexture(color, (x1 - x0) / 2, (y1 - y0) / 2, dark), transparent: true,
            opacity: 0.55, depthWrite: false, roughness: 0.9 }));
        ex.position.set((x0 + x1) / 2, (y0 + y1) / 2, SHAFT_D / 2 + 0.02);
        ex.renderOrder = 3;
        B.add(ex);
      }
      // Zone name above its group.
      if (z.name) {
        const label = textSprite(`${z.name} · ${z.lowest}–${z.top}`, { color: "#ffffff", bg: ZONE_COLORS[zi % ZONE_COLORS.length], height: 1.5 });
        label.position.set((x0 + x1) / 2, topY + 3.2, 0);
        B.add(label);
      }
    });

    // Landing sills and guide rails, per shaft.
    const sills = [];
    const rails = [];
    for (let i = 0; i < xs.length; i++) {
      const z = zones[zoneOf[i]];
      for (let f = 1; f <= z.top; f++) {
        if (f !== 1 && f < z.lowest) continue;
        const y = (f - 1) * fh + 0.02;
        sills.push(xs[i] - CAR_W / 2, y, SHAFT_D / 2 + 0.05, xs[i] + CAR_W / 2, y, SHAFT_D / 2 + 0.05);
      }
      const topY = z.top * fh + 1.2;
      for (const dx of [-CAR_W / 2 - 0.15, CAR_W / 2 + 0.15]) rails.push(xs[i] + dx, -1, 0, xs[i] + dx, topY, 0);
    }
    B.add(lines(sills, dark ? "#9eacc2" : "#5d6878", 0.9));
    B.add(lines(rails, dark ? "#5c6c86" : "#8b96a6", 0.6));

    // Floor numbers, left of the building.
    const every = floors <= 25 ? 1 : floors <= 50 ? 5 : 10;
    for (let f = 1; f <= floors; f++) {
      if (!(f === 1 || f === floors || f % every === 0)) continue;
      const s = textSprite(f === 1 ? "L" : String(f), { color: this.col.ink2Css, height: 1.4 });
      s.position.set(left - 2.2, (f - 1) * fh + fh / 2, front);
      B.add(s);
    }

    // Cars, counterweights and ropes.
    this.cars = xs.map((cx, i) => this.makeCar(cx, i));
    this.ropes = new THREE.LineSegments(new THREE.BufferGeometry(),
      new THREE.LineBasicMaterial({ color: dark ? "#8494ad" : "#434c59", transparent: true, opacity: 0.7 }));
    this.ropes.geometry.setAttribute("position", new THREE.BufferAttribute(new Float32Array(xs.length * 12), 3));
    this.ropes.frustumCulled = false;
    B.add(this.ropes);

    // Fire alarm beacons on each machine room.
    this.beacons = zones.map((z, zi) => {
      const ids = xs.map((_, i) => i).filter((i) => zoneOf[i] === zi);
      const b = new THREE.Mesh(new THREE.SphereGeometry(0.45, 16, 12),
        new THREE.MeshStandardMaterial({ color: "#5a1d1a", emissive: "#ff2a1f", emissiveIntensity: 0 }));
      b.position.set((xs[ids[0]] + xs[ids[ids.length - 1]]) / 2, z.top * fh + 2.1, SHAFT_D / 2);
      B.add(b);
      return b;
    });
    // Recall floor glow, placed when a recall starts.
    this.recallBand = new THREE.Mesh(new THREE.BoxGeometry(right - left + 0.2, 0.35, front - back + 0.2),
      new THREE.MeshBasicMaterial({ color: "#ff4a2a", transparent: true, opacity: 0.0, depthWrite: false }));
    this.recallBand.position.set((left + right) / 2, 0, (front + back) / 2);
    this.recallBand.visible = false;
    B.add(this.recallBand);
    // The fire floor fills with a flickering glow; the floor below it, where
    // firefighters stage, gets a band in the accent color (as in 2D).
    this.fireBox = new THREE.Mesh(new THREE.BoxGeometry(right - left + 0.6, fh * 0.8, front - back + 0.6),
      new THREE.MeshBasicMaterial({ color: "#ff5a1f", transparent: true, opacity: 0, depthWrite: false }));
    this.fireBox.position.set((left + right) / 2, 0, (front + back) / 2);
    this.fireBox.visible = false;
    this.crewBand = new THREE.Mesh(new THREE.BoxGeometry(right - left + 0.3, 0.25, front - back + 0.3),
      new THREE.MeshBasicMaterial({ color: this.col.accent.clone(), transparent: true, opacity: 0.55, depthWrite: false }));
    this.crewBand.position.set((left + right) / 2, 0, (front + back) / 2);
    this.crewBand.visible = false;
    B.add(this.fireBox, this.crewBand);

    // Fog in the page's paper color fades the ground into the background.
    const bg = this.col.surface;
    this.scene.fog = new THREE.Fog(bg, 1, 2);
    if (!keepCamera) this.fit();
    else this.fog();
    this.dirty = true;
  }

  // fog keeps the building clear and fades the ground beyond it. It is
  // measured from the building's bounds, not from the orbit target: zoomed
  // in, the target is a few metres away, and fog from there hid the rest of
  // the tower (docs/FIXES.md).
  fog() {
    if (!this.box) return;
    const { left, right, back, front } = this.box;
    const c = new THREE.Vector3((left + right) / 2, this.H / 2, (back + front) / 2);
    const R = 0.5 * Math.hypot(right - left, this.H, front - back);
    const near = this.camera.position.distanceTo(c) + R * 1.05;
    this.scene.fog.near = near;
    this.scene.fog.far = near + Math.max(R * 2.5, this.fitDist || 0);
  }

  // keepInBounds keeps the orbit centre on the tower's axis between the
  // lobby and the roof, and the camera above the ground: panning or a
  // zoom can't leave the view looking at nothing.
  keepInBounds() {
    if (!this.box) return;
    const t = this.controls.target, cam = this.camera.position;
    const clamped = new THREE.Vector3(0, Math.min(this.H, Math.max(1, t.y)), 0);
    if (!clamped.equals(t)) {
      cam.add(clamped.clone().sub(t));
      t.copy(clamped);
    }
    if (cam.y < 0.6) cam.y = 0.6;
  }

  // onWheel: zooming in moves the view part of the way toward the height
  // under the pointer, read where the pointer's ray meets the vertical
  // plane through the tower's axis that faces the camera (no geometry in
  // the way); the controls do the zoom itself.
  onWheel(e) {
    if (!this.info || e.deltaY >= 0) return;
    const rect = this.renderer.domElement.getBoundingClientRect();
    const ray = new THREE.Raycaster();
    ray.setFromCamera(new THREE.Vector2(((e.clientX - rect.left) / rect.width) * 2 - 1, -((e.clientY - rect.top) / rect.height) * 2 + 1), this.camera);
    const n = this.camera.position.clone().setY(0).normalize();
    if (!n.lengthSq()) return;
    const p = ray.ray.intersectPlane(new THREE.Plane(n, 0), new THREE.Vector3());
    if (!p) return;
    const t = this.controls.target;
    // A quarter of the way per wheel notch (about 100 in deltaY); browsers
    // batch fast scrolling into one larger event.
    const share = 1 - Math.pow(0.75, Math.min(10, -e.deltaY / 100));
    const dy = (Math.min(this.H, Math.max(1, p.y)) - t.y) * share;
    t.y += dy;
    this.camera.position.y += dy;
    this.dirty = true;
  }

  // zoom moves the camera toward (factor < 1) or away from the orbit
  // centre, within the controls' limits: the + and − buttons.
  zoom(factor) {
    this.setTour(false);
    const off = this.camera.position.clone().sub(this.controls.target);
    const len = Math.min(this.controls.maxDistance, Math.max(this.controls.minDistance, off.length() * factor));
    this.camera.position.copy(this.controls.target).addScaledVector(off.normalize(), len);
    this.controls.update();
    this.fog();
    this.dirty = true;
  }

  makeCar(cx, i) {
    const fh = this.info.floorHeight;
    const h = Math.min(2.5, fh - 0.7);
    const g = new THREE.Group();
    g.position.x = cx;
    const frameMat = new THREE.MeshStandardMaterial({ color: this.col.accent, roughness: 0.45, metalness: 0.2 });
    const add = (geo, mat, x, y, z) => { const o = new THREE.Mesh(geo, mat); o.position.set(x, y, z); g.add(o); return o; };
    const t = 0.08;
    add(new THREE.BoxGeometry(CAR_W, t, CAR_D), frameMat, 0, t / 2, 0); // floor
    add(new THREE.BoxGeometry(CAR_W, t, CAR_D), frameMat, 0, h - t / 2, 0); // roof
    add(new THREE.BoxGeometry(CAR_W, h, t), frameMat, 0, h / 2, -CAR_D / 2 + t / 2); // back
    for (const sx of [-1, 1]) {
      add(new THREE.BoxGeometry(t, h, t), frameMat, sx * (CAR_W / 2 - t / 2), h / 2, CAR_D / 2 - t / 2); // front posts
      const side = add(new THREE.BoxGeometry(0.03, h - 2 * t, CAR_D - 2 * t),
        new THREE.MeshStandardMaterial({ color: "#cfe3f0", transparent: true, opacity: 0.25, roughness: 0.05, depthWrite: false }),
        sx * (CAR_W / 2 - 0.02), h / 2, 0);
      side.renderOrder = 4;
    }
    // Interior light.
    add(new THREE.PlaneGeometry(CAR_W * 0.7, CAR_D * 0.6).rotateX(Math.PI / 2),
      new THREE.MeshBasicMaterial({ color: "#fff6dd" }), 0, h - t - 0.01, 0);
    const doorMat = new THREE.MeshStandardMaterial({ color: this.dark ? "#9aa3ab" : "#c9ced3", roughness: 0.3, metalness: 0.6 });
    const dw = CAR_W / 2 - t;
    const doors = [-1, 1].map((sx) => add(new THREE.BoxGeometry(dw, h - 2 * t, 0.05), doorMat, sx * dw / 2, h / 2, CAR_D / 2 - 0.03));
    this.building.add(g);
    // Selection outline.
    const sel = new THREE.LineSegments(new THREE.EdgesGeometry(new THREE.BoxGeometry(CAR_W + 0.4, h + 0.4, CAR_D + 0.4)),
      new THREE.LineBasicMaterial({ color: this.col.ink, transparent: true, opacity: 0.95 }));
    sel.position.y = h / 2;
    sel.visible = false;
    g.add(sel);
    // Click target: the whole shaft, so a car is easy to hit when small.
    const z = this.zones[this.zoneOf[i]];
    const topY = z.top * fh + 1.2;
    const hit = new THREE.Mesh(new THREE.BoxGeometry(SHAFT_W, topY + 1.5, SHAFT_D), new THREE.MeshBasicMaterial({ visible: false }));
    hit.position.set(cx, (topY - 1.5) / 2, 0);
    hit.userData.car = i;
    this.building.add(hit);
    // Counterweight at the back of the shaft.
    const cw = new THREE.Mesh(new THREE.BoxGeometry(1.1, 1.8, 0.28),
      new THREE.MeshStandardMaterial({ color: this.dark ? "#4a5568" : "#566070", roughness: 0.6, metalness: 0.4 }));
    cw.position.set(cx + 0.35, 0, -SHAFT_D / 2 + 0.35);
    this.building.add(cw);
    const label = textSprite("", { height: 1.0 });
    label.position.set(0, h + 0.85, 0);
    g.add(label);
    return { group: g, frameMat, doorMat, doors, dw, h, sel, cw, label, labelKey: "", travel: (z.top - 1) * fh, topY, hit };
  }

  // fit frames the whole building from a three-quarter view.
  fit() {
    const { left, right, front } = this.box;
    const W = right - left, H = this.H;
    const vfov = (this.camera.fov * Math.PI) / 180;
    const aspect = Math.max(0.4, this.camera.aspect || 1);
    const dist = Math.max((H * 1.15) / (2 * Math.tan(vfov / 2)), (W * 1.25) / (2 * Math.tan(vfov / 2) * aspect));
    this.fitDist = dist;
    const target = new THREE.Vector3(0, H * 0.46, 0);
    this.controls.target.copy(target);
    const dir = new THREE.Vector3(0.42, 0.26, 1).normalize();
    this.camera.position.copy(target).addScaledVector(dir, dist + front);
    // Outside the building's footprint from any side, near enough to see
    // riders in the cars at the front.
    const { back } = this.box;
    this.controls.minDistance = Math.hypot(Math.max(-left, right), Math.max(-back, front)) + 1.5;
    this.controls.maxDistance = dist * 3;
    this.camera.far = dist * 8;
    this.camera.updateProjectionMatrix();
    this.controls.update();
    this.fog();
    this.dirty = true;
  }

  // ------------------------------------------------------------ camera tour

  setTour(on) {
    if (on === this.touring) return;
    this.touring = on;
    if (on) {
      // Start from the current view so the tour doesn't jump.
      const off = this.camera.position.clone().sub(this.controls.target);
      this.tourT = 0;
      this.tour0 = { angle: Math.atan2(off.x, off.z), target: this.controls.target.clone(), dist: off.length() };
    }
    this.onTour?.(on);
    this.dirty = true;
  }

  // tourStep moves the camera on a slow, smooth path: swinging across the
  // front (the hoistways face front; side-on they hide each other), from
  // the lobby up to the top and back, closing in and pulling back.
  tourStep() {
    const t = this.tourT, H = this.H, d = this.fitDist;
    const ease = Math.min(1, t / 4); // blend in from where the camera was
    const swing = 0.95 * Math.sin(t * 0.07);
    const angle = swing * ease + this.tour0.angle * (1 - ease);
    const level = 0.5 - 0.42 * Math.cos(t * 0.055); // lobby first
    const dist = d * (0.45 - 0.3 * Math.cos(t * 0.09));
    const target = new THREE.Vector3(0, H * level, 0).lerp(this.tour0.target, 1 - ease);
    const r = Math.max(this.controls.minDistance, dist * ease + this.tour0.dist * (1 - ease)); // stay outside the building
    const elev = 0.18 + 0.1 * Math.sin(t * 0.07);
    this.controls.target.copy(target);
    this.camera.position.set(target.x + r * Math.sin(angle), target.y + r * elev, target.z + r * Math.cos(angle));
  }

  // ------------------------------------------------------------ frames

  push(frame) {
    const now = performance.now();
    const continuous = this.curr && frame.playing && frame.tick > this.curr.tick;
    // Riders who stepped out: start them walking onto the landing.
    if (this.curr && this.cars && this.info) {
      for (let i = 0; i < frame.cars.length; i++) {
        const a = this.curr.cars[i], b = frame.cars[i];
        if (!a || !b || !this.cars[i]) continue;
        const was = Math.min(a.load, MAX_RIDERS), is = Math.min(b.load, MAX_RIDERS);
        const slots = (this.rider[i] ||= []);
        if (is > was) for (let k = was; k < is; k++) slots[k] = now;
        if (is < was && !this.reduced.matches) {
          for (let k = is; k < was && this.leaving.length < 200; k++) {
            const p = riderSlot(k);
            const x = this.xs[i] + p.x, y = b.position;
            this.leaving.push({ x0: x, z0: p.z, x1: x + (Math.random() - 0.5) * 3, z1: SHAFT_D / 2 + 2 + Math.random() * 3, y, t0: now, k });
          }
        }
        slots.length = is;
      }
    }
    this.prev = continuous ? this.curr : null;
    this.tPrev = this.tCurr;
    this.curr = frame;
    this.tCurr = now;
    this.dirty = true;
  }

  select(car) { this.selected = car; this.dirty = true; }

  boarding(now) {
    return this.rider.some((s) => s && s.some((t) => now - t < 700));
  }

  interp(i, now, key) {
    const c = this.curr.cars[i];
    if (!this.prev || !this.prev.cars[i]) return c[key];
    const span = Math.max(16, this.tCurr - this.tPrev);
    const a = Math.min(1, Math.max(0, (now - this.tCurr) / span));
    const p = this.prev.cars[i][key];
    return p + (c[key] - p) * a;
  }

  frame(force) { if (force) this.dirty = true; }

  render(now) {
    if (!this.info || !this.cars) { this.renderer.render(this.scene, this.camera); return; }
    const f = this.curr;
    const pulse = this.reduced.matches ? 1 : 0.5 + 0.5 * Math.sin(now / 180);
    if (f) {
      const ropes = this.ropes.geometry.attributes.position.array;
      for (let i = 0; i < this.cars.length; i++) {
        const c = f.cars[i], k = this.cars[i];
        if (!c) continue;
        const y = this.interp(i, now, "position");
        const doors = Math.max(0, Math.min(1, this.interp(i, now, "doors") || 0));
        k.group.position.y = y;
        const open = doors * k.dw * 0.92;
        k.doors[0].position.x = -k.dw / 2 - open;
        k.doors[1].position.x = k.dw / 2 + open;
        const col = c.stuck ? this.col.critical : c.recalled ? this.col.serious : c.outOfService ? this.col.oos : this.col.accent;
        k.frameMat.color.copy(col);
        // Doors in a lighter tint of the state color, so the state reads
        // from the front, where the doors cover most of the car.
        k.doorMat.color.copy(col).lerp(this.steel, 0.45);
        k.frameMat.emissive.copy(c.stuck ? this.col.critical : c.recalled ? this.col.serious : new THREE.Color(0));
        k.frameMat.emissiveIntensity = c.stuck ? 0.25 + 0.6 * pulse : c.recalled ? 0.25 : 0;
        k.sel.visible = i === this.selected || c.armed;
        k.sel.material.color.copy(i === this.selected ? this.col.ink : this.col.critical);
        // Counterweight: travels opposite the car.
        k.cw.position.y = Math.max(0.2, k.travel - y) + 0.9;
        const cx = this.xs[i];
        ropes.set([cx, y + k.h, 0, cx, k.topY, 0, cx + 0.35, k.cw.position.y + 0.9, -SHAFT_D / 2 + 0.35, cx + 0.35, k.topY, -SHAFT_D / 2 + 0.35], i * 12);
        // Label: car name, floor and direction.
        const arrow = c.stuck ? "■" : c.direction > 0 ? "▲" : c.direction < 0 ? "▼" : "";
        const fs = f.fireService?.includes(i) ? "FS " : ""; // a fire service car (ADR-0033)
        const text = `${fs}${this.carLabel(i).replace("Car ", "")} · ${c.floor === 1 ? "L" : c.floor}${arrow ? " " + arrow : ""}`;
        const key = text + "|" + col.getHexString();
        if (key !== k.labelKey) {
          k.labelKey = key;
          drawSprite(k.label, text, { color: "#ffffff", bg: "#" + col.getHexString(), height: 1.0 });
        }
      }
      this.ropes.geometry.attributes.position.needsUpdate = true;

      // Fire recall: alarm lights, beacons and the recall floor glowing.
      const recall = f.recall || 0;
      const a = recall ? pulse : 0;
      for (const b of this.beacons) b.material.emissiveIntensity = recall ? 0.4 + 2.2 * a : 0;
      this.recallBand.visible = !!recall;
      if (recall) {
        this.recallBand.position.y = (recall - 1) * this.info.floorHeight + 0.1;
        this.recallBand.material.opacity = 0.12 + 0.22 * a;
      }
      const H = this.H;
      this.alarm[0].position.set(this.box.left - 4, recall ? (recall - 1) * this.info.floorHeight + 6 : 0, this.box.front + 6);
      this.alarm[1].position.set(this.box.right + 4, H * 0.6, this.box.front + 8);
      const strength = this.fitDist * this.fitDist * 0.9;
      this.alarm[0].intensity = recall ? strength * (0.2 + 0.5 * a) * 0.04 : 0;
      this.alarm[1].intensity = recall ? strength * (0.2 + 0.5 * a) * 0.025 : 0;
      this.hemi.color.set(recall ? (this.dark ? "#d6b8b2" : "#ffe9e2") : this.dark ? "#cfdcf0" : "#f7faff");
      // The fire, while the live run has one (a recall, or an evacuation
      // fire floor first): the floor flickers, the crews' floor is marked.
      const fire = f.fire || 0, fh = this.info.floorHeight;
      const flicker = this.reduced.matches ? 0.6 : 0.55 + 0.25 * Math.sin(now / 83) + 0.2 * Math.sin(now / 31 + 1.7);
      this.fireBox.visible = !!fire;
      this.crewBand.visible = !!(fire && f.staging);
      if (fire) {
        this.fireBox.position.y = (fire - 1) * fh + fh * 0.45;
        this.fireBox.material.opacity = 0.16 + 0.16 * flicker;
        this.fireLight.position.set((this.box.left + this.box.right) / 2, (fire - 1) * fh + fh * 0.5, this.box.front + 3);
      }
      if (fire && f.staging) this.crewBand.position.y = (f.staging - 1) * fh + 0.15;
      this.fireLight.intensity = fire ? strength * 0.02 * flicker : 0;
      this.placeFigures(now);
    }
    this.renderer.render(this.scene, this.camera);
  }

  // ------------------------------------------------------------ people

  makeFigures() {
    const mat = new THREE.MeshStandardMaterial({ roughness: 0.8 });
    const body = new THREE.InstancedMesh(new THREE.CapsuleGeometry(0.2, 0.85, 3, 8).translate(0, 0.62, 0), mat, MAX_FIGURES);
    const head = new THREE.InstancedMesh(new THREE.SphereGeometry(0.15, 10, 8).translate(0, 1.5, 0),
      new THREE.MeshStandardMaterial({ color: "#e0c1a3", roughness: 0.7 }), MAX_FIGURES);
    const color = new THREE.Color();
    for (let k = 0; k < MAX_FIGURES; k++) body.setColorAt(k, color.set(CLOTHES[(k * 7) % CLOTHES.length]));
    for (const m of [body, head]) { m.count = 0; m.frustumCulled = false; }
    return { body, head };
  }

  placeFigures(now) {
    const { body, head } = this.figures;
    const f = this.curr, fh = this.info.floorHeight;
    const m = new THREE.Matrix4(), q = new THREE.Quaternion(), one = new THREE.Vector3(1, 1, 1), p = new THREE.Vector3();
    let n = 0;
    const put = (x, y, z, s = 1) => {
      if (n >= MAX_FIGURES) return;
      m.compose(p.set(x, y, z), q, s === 1 ? one : new THREE.Vector3(s, s, s));
      body.setMatrixAt(n, m);
      head.setMatrixAt(n, m);
      n++;
    };
    // Riders, walking in from the doors when they just boarded.
    for (let i = 0; i < this.cars.length; i++) {
      const c = f.cars[i];
      if (!c) continue;
      const y = this.cars[i].group.position.y + 0.08;
      const slots = this.rider[i] || [];
      const shown = Math.min(c.load, MAX_RIDERS);
      for (let k = 0; k < shown; k++) {
        const s = riderSlot(k);
        const t = this.reduced.matches ? 1 : Math.min(1, (now - (slots[k] || 0)) / 700);
        const e = 1 - (1 - t) * (1 - t);
        put(this.xs[i] + s.x, y, SHAFT_D / 2 + 1.6 + (s.z - SHAFT_D / 2 - 1.6) * e);
      }
    }
    // Riders stepping out onto the landing, then gone.
    this.leaving = this.leaving.filter((w) => now - w.t0 < 1100);
    for (const w of this.leaving) {
      const t = Math.min(1, (now - w.t0) / 1100);
      put(w.x0 + (w.x1 - w.x0) * t, w.y + 0.08, w.z0 + (w.z1 - w.z0) * t, 1 - 0.6 * Math.max(0, t - 0.6) / 0.4);
    }
    // Waiting passengers queue in the landing hall in front of their zone:
    // up-bound on the left, down-bound on the right.
    for (let fl = 1; fl <= this.info.floors; fl++) {
      const [up, down] = f.waiting[fl - 1] || [0, 0];
      if (!up && !down) continue;
      const [x0, x1] = this.hallSpan(fl);
      const mid = (x0 + x1) / 2;
      const y = (fl - 1) * fh + 0.01;
      const cap = fl === 1 ? MAX_QUEUE * 4 : MAX_QUEUE;
      // Compact clusters, rows stepping back from the doors.
      const perRow = Math.max(3, Math.min(fl === 1 ? 10 : 6, Math.floor((x1 - x0) / 2 / 0.6) - 1));
      const queue = (count, side) => {
        for (let k = 0; k < Math.min(count, cap); k++) {
          const col = k % perRow, row = Math.floor(k / perRow);
          const jitter = ((k * 37) % 11) / 11 - 0.5;
          put(mid + side * (0.7 + col * 0.6) + jitter * 0.12, y, SHAFT_D / 2 + 1.3 + row * 0.62 + jitter * 0.15);
        }
      };
      queue(up, -1);
      queue(down, 1);
    }
    body.count = head.count = n;
    body.instanceMatrix.needsUpdate = head.instanceMatrix.needsUpdate = true;
  }

  // hallSpan is the stretch of hall in front of the zone that serves a
  // floor; the lobby serves every zone.
  hallSpan(fl) {
    if (fl === 1 || this.zones.length === 1) return [this.xs[0] - SHAFT_W / 2, this.xs[this.xs.length - 1] + SHAFT_W / 2];
    const zi = this.zones.findIndex((z) => fl >= z.lowest && fl <= z.top);
    const ids = this.xs.map((_, i) => i).filter((i) => this.zoneOf[i] === Math.max(0, zi));
    return [this.xs[ids[0]] - SHAFT_W / 2, this.xs[ids[ids.length - 1]] + SHAFT_W / 2];
  }

  // ------------------------------------------------------------ picking

  pick(e) {
    if (!this.cars) return;
    const r = this.renderer.domElement.getBoundingClientRect();
    const ndc = new THREE.Vector2(((e.clientX - r.left) / r.width) * 2 - 1, -((e.clientY - r.top) / r.height) * 2 + 1);
    const ray = new THREE.Raycaster();
    ray.setFromCamera(ndc, this.camera);
    const hits = ray.intersectObjects(this.cars.map((k) => k.hit), false);
    if (hits.length) this.onPick(hits[0].object.userData.car, e.clientX, e.clientY);
  }
}

// riderSlot places the k-th rider on the car floor, front rows first.
function riderSlot(k) {
  const cols = 4;
  const col = k % cols, row = Math.floor(k / cols) % 5;
  return { x: (col - (cols - 1) / 2) * 0.42, z: CAR_D / 2 - 0.3 - row * 0.3 };
}

function lines(pts, color, opacity) {
  const g = new THREE.BufferGeometry();
  g.setAttribute("position", new THREE.Float32BufferAttribute(pts, 3));
  return new THREE.LineSegments(g, new THREE.LineBasicMaterial({ color, transparent: opacity < 1, opacity }));
}

function shadowTexture() {
  const c = document.createElement("canvas");
  c.width = c.height = 128;
  const x = c.getContext("2d");
  const g = x.createRadialGradient(64, 64, 8, 64, 64, 64);
  g.addColorStop(0, "rgba(40,32,24,0.55)");
  g.addColorStop(0.5, "rgba(40,32,24,0.25)");
  g.addColorStop(1, "rgba(40,32,24,0)");
  x.fillStyle = g;
  x.fillRect(0, 0, 128, 128);
  return new THREE.CanvasTexture(c);
}

function hatchTexture(color, repX, repY, dark) {
  const c = document.createElement("canvas");
  c.width = c.height = 64;
  const x = c.getContext("2d");
  x.fillStyle = dark ? "#1a2b45" : "#e1e7ef";
  x.fillRect(0, 0, 64, 64);
  x.strokeStyle = "#" + color.getHexString();
  x.globalAlpha = 0.55;
  x.lineWidth = 5;
  x.beginPath();
  for (let k = -64; k <= 64; k += 21) { x.moveTo(k, 64); x.lineTo(k + 64, 0); }
  x.stroke();
  const t = new THREE.CanvasTexture(c);
  t.wrapS = t.wrapT = THREE.RepeatWrapping;
  t.repeat.set(Math.max(1, repX), Math.max(1, repY));
  t.colorSpace = THREE.SRGBColorSpace;
  return t;
}

// textSprite is a label that always faces the camera; height in meters.
function textSprite(text, opts) {
  const s = new THREE.Sprite(new THREE.SpriteMaterial({ transparent: true, depthWrite: false }));
  s.renderOrder = 10;
  drawSprite(s, text, opts);
  return s;
}

function drawSprite(s, text, { color = "#ffffff", bg = "", height = 1 }) {
  const px = 64, font = `700 ${px * 0.62}px system-ui, -apple-system, "Segoe UI", sans-serif`;
  const c = document.createElement("canvas");
  const x = c.getContext("2d");
  x.font = font;
  const w = Math.max(px, Math.ceil(x.measureText(text).width + (bg ? px * 0.6 : 8)));
  c.width = w;
  c.height = px;
  x.font = font;
  x.textAlign = "center";
  x.textBaseline = "middle";
  if (bg) {
    x.fillStyle = bg;
    const r = px * 0.3;
    x.beginPath();
    x.roundRect(1, 4, w - 2, px - 8, r);
    x.fill();
  }
  x.fillStyle = color;
  x.fillText(text, w / 2, px / 2 + 2);
  s.material.map?.dispose();
  s.material.map = new THREE.CanvasTexture(c);
  s.material.map.colorSpace = THREE.SRGBColorSpace;
  s.material.needsUpdate = true;
  s.visible = !!text;
  s.scale.set((height * w) / px, height, 1);
}

function disposeTree(o) {
  o.traverse((n) => {
    n.geometry?.dispose();
    const ms = Array.isArray(n.material) ? n.material : n.material ? [n.material] : [];
    for (const m of ms) { m.map?.dispose(); m.dispose(); }
  });
}
