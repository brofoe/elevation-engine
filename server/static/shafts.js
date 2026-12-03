// Draws the shafts, cars and waiting passengers on a canvas. It only draws
// what the server sends (frames from the simulation); the one thing it adds
// is smoothing: car positions are interpolated between the last two frames
// so motion looks continuous at 1x, where the engine moves in 0.1 s ticks.

const MIN_FLOOR_PX = 14;
const MAX_FLOOR_PX = 44;
const PAD = 14;
const LABEL_H = 20; // zone names above the shafts, in a zoned building

export class Shafts {
  constructor(canvas, wrap, onPick) {
    this.canvas = canvas;
    this.wrap = wrap;
    this.ctx = canvas.getContext("2d");
    this.onPick = onPick;
    this.info = null;
    this.prev = null;
    this.curr = null;
    this.tPrev = 0;
    this.tCurr = 0;
    this.selected = -1;
    this.dirty = true;
    this.followLobby = true; // keep the lobby in view until the user scrolls
    this.autoTop = -1; // scroll position this code last set
    wrap.addEventListener("scroll", () => {
      // Only the user's own scrolling stops following the lobby. The event
      // for a scroll this code made can arrive after the layout changed
      // (e.g. the car chips re-wrapped), when it no longer looks like the
      // bottom; ignore it.
      if (Math.abs(wrap.scrollTop - this.autoTop) < 2) return;
      this.followLobby = wrap.scrollTop + wrap.clientHeight >= wrap.scrollHeight - 4;
    });
    this.readColors();
    new ResizeObserver(() => this.resize()).observe(wrap);
    canvas.addEventListener("click", (e) => this.click(e));
    const loop = (now) => { this.draw(now); requestAnimationFrame(loop); };
    requestAnimationFrame(loop);
  }

  // readColors picks up the theme's tokens; call after a theme change.
  readColors() {
    const s = getComputedStyle(document.documentElement);
    const v = (n) => s.getPropertyValue(n).trim();
    this.col = {
      surface: v("--surface"), shaft: v("--shaft"), grid: v("--grid"), lobby: v("--lobby"),
      ink: v("--ink"), ink2: v("--ink-2"), ink3: v("--ink-3"),
      accent: v("--accent"), interior: v("--car-interior"),
      critical: v("--critical"), serious: v("--serious"), seriousSoft: v("--serious-soft"),
      criticalSoft: v("--critical-soft"), criticalInk: v("--critical-ink"),
    };
    this.express = this.hatch(this.col.shaft, this.col.ink3);
    this.dirty = true;
  }

  // hatch is the pattern for an express zone: hoistway with no landings.
  hatch(bg, line) {
    const c = document.createElement("canvas");
    c.width = c.height = 8;
    const x = c.getContext("2d");
    x.fillStyle = bg;
    x.fillRect(0, 0, 8, 8);
    x.strokeStyle = line;
    x.globalAlpha = 0.45;
    x.lineWidth = 1.2;
    x.beginPath();
    x.moveTo(-2, 10); x.lineTo(10, -2);
    x.moveTo(-2, 2); x.lineTo(2, -2);
    x.moveTo(6, 10); x.lineTo(10, 6);
    x.stroke();
    return this.ctx.createPattern(c, "repeat");
  }

  setBuilding(info) {
    this.info = info;
    this.prev = this.curr = null;
    this.followLobby = true;
    this.resize();
  }

  // Tall buildings scroll; show the lobby unless the user scrolled away.
  scrollToLobby() {
    if (!this.followLobby) return;
    this.wrap.scrollTop = this.wrap.scrollHeight;
    this.autoTop = this.wrap.scrollTop;
  }

  push(frame) {
    const now = performance.now();
    const continuous = this.curr && frame.playing && frame.tick > this.curr.tick;
    this.prev = continuous ? this.curr : null;
    this.tPrev = this.tCurr;
    this.curr = frame;
    this.tCurr = now;
    this.dirty = true;
  }

  select(car) { this.selected = car; this.dirty = true; }

  resize() {
    if (!this.info) return;
    const w = this.wrap.clientWidth;
    const floors = this.info.floors;
    const zones = this.info.zones || [{ name: "", cars: this.info.cars, lowest: 2, top: floors }];
    const top = zones.length > 1 ? LABEL_H : 0;
    const avail = Math.max(200, this.wrap.clientHeight - 2 * PAD - top);
    const fh = Math.min(MAX_FLOOR_PX, Math.max(MIN_FLOOR_PX, avail / floors));
    const h = Math.round(floors * fh + 2 * PAD + top);
    const cars = this.info.cars;
    const labelW = 34;
    let queueW = Math.min(150, Math.max(78, w * 0.24));
    let room = w - labelW - queueW - 2 * PAD - 12;
    let gap = cars > 6 ? 6 : 10;
    let zoneGap = zones.length > 1 ? Math.max(20, 3 * gap) : gap; // between zones' groups
    const fit = () => (room - (cars - zones.length) * gap - (zones.length - 1) * zoneGap) / cars;
    if (fit() < 14) { // narrow screen, many cars: tighten the gaps before the shafts
      gap = 3;
      zoneGap = zones.length > 1 ? 10 : gap;
    }
    if (fit() < 10) { // still too tight (a zoned tower on a phone): narrower queue and gaps
      room += queueW - 60;
      queueW = 60;
      gap = 2;
      zoneGap = zones.length > 1 ? 8 : gap;
    }
    const shaftW = Math.max(7, Math.min(78, fit()));
    const inset = shaftW < 14 ? 1 : 3; // car inside its shaft
    // Shaft positions, grouped by zone.
    const xs = [], zoneOf = [];
    let x = PAD + labelW;
    zones.forEach((z, zi) => {
      if (zi > 0) x += zoneGap - gap;
      for (let k = 0; k < z.cars; k++) {
        xs.push(x);
        zoneOf.push(zi);
        x += shaftW + gap;
      }
    });
    this.zones = zones;
    this.xs = xs;
    this.zoneOf = zoneOf;
    this.g = { w, h, fh, labelW, queueW, gap, shaftW, inset, top, x0: PAD + labelW, qx: x - gap + 14 };
    const dpr = window.devicePixelRatio || 1;
    this.canvas.style.height = h + "px";
    this.canvas.width = Math.round(w * dpr);
    this.canvas.height = Math.round(h * dpr);
    this.ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    // Setting the canvas size clears it, and ResizeObserver runs after this
    // frame's draw, so redraw now or the shafts flash blank for a frame.
    this.dirty = true;
    this.draw(performance.now());
    this.scrollToLobby();
    requestAnimationFrame(() => this.scrollToLobby());
  }

  floorBottom(f) { return this.g.h - PAD - (f - 1) * this.g.fh; }
  shaftX(i) { return this.xs[i]; }

  click(e) {
    if (!this.info || !this.g) return;
    const r = this.canvas.getBoundingClientRect();
    const x = e.clientX - r.left;
    for (let i = 0; i < this.info.cars; i++) {
      const sx = this.shaftX(i);
      if (x >= sx - this.g.gap / 2 && x <= sx + this.g.shaftW + this.g.gap / 2) {
        this.onPick(i, e.clientX, e.clientY);
        return;
      }
    }
  }

  // carPosition interpolates between the last two frames.
  carPosition(i, now) {
    const c = this.curr.cars[i];
    if (!this.prev || !this.prev.cars[i]) return c.position;
    const span = Math.max(16, this.tCurr - this.tPrev);
    const a = Math.min(1, Math.max(0, (now - this.tCurr) / span));
    const p = this.prev.cars[i].position;
    return p + (c.position - p) * a;
  }

  draw(now) {
    if (!this.info || !this.curr || !this.g) return;
    const animating = this.prev && now - this.tCurr < 120;
    const pulsing = this.curr.cars.some((c) => c.stuck);
    if (!this.dirty && !animating && !pulsing) return;
    this.dirty = false;

    const { ctx, g, col, info } = this;
    const f = this.curr;
    ctx.clearRect(0, 0, g.w, g.h);
    ctx.fillStyle = col.surface;
    ctx.fillRect(0, 0, g.w, g.h);

    // Lobby and recall floor bands.
    const band = (floor, color) => {
      ctx.fillStyle = color;
      ctx.fillRect(PAD, this.floorBottom(floor) - g.fh, g.w - 2 * PAD, g.fh);
    };
    band(1, col.lobby);
    if (f.recall) band(f.recall, col.seriousSoft);
    if (f.fire) band(f.fire, col.criticalSoft); // ADR-0027: the fire floor

    // Floor lines and labels.
    const every = g.fh >= 17 ? 1 : g.fh >= 12 ? 2 : 5;
    ctx.font = "600 11px system-ui, -apple-system, Segoe UI, sans-serif";
    ctx.textBaseline = "middle";
    ctx.textAlign = "right";
    for (let fl = 1; fl <= info.floors; fl++) {
      const y = this.floorBottom(fl);
      ctx.fillStyle = col.grid;
      ctx.fillRect(PAD + g.labelW - 4, Math.round(y) - 0.5, g.w - 2 * PAD - g.labelW + 4, 1);
      if (fl === 1 || fl === info.floors || fl % every === 0 || fl === f.fire || fl === f.staging) {
        ctx.fillStyle = fl === f.fire ? col.criticalInk : fl === 1 || fl === f.staging ? col.ink2 : col.ink3;
        ctx.fillText(fl === 1 ? "L" : String(fl), PAD + g.labelW - 10, y - g.fh / 2);
      }
    }
    // The fire and the crews' floor below it: a mark beside the number.
    const mark = (fl, color, ring) => {
      const y = this.floorBottom(fl) - g.fh / 2;
      ctx.beginPath();
      ctx.arc(PAD + 5, y, 3.5, 0, Math.PI * 2);
      if (ring) { ctx.strokeStyle = color; ctx.lineWidth = 1.5; ctx.stroke(); } else { ctx.fillStyle = color; ctx.fill(); }
    };
    if (f.fire) mark(f.fire, col.critical, false);
    if (f.staging && f.staging !== f.fire) mark(f.staging, col.criticalInk, true);

    // Shafts: each rises from the lobby to its zone's top floor; an express
    // zone (no landings) is hatched.
    for (let i = 0; i < info.cars; i++) {
      const z = this.zones[this.zoneOf[i]];
      const yTop = this.floorBottom(z.top) - g.fh - 4;
      const x = this.shaftX(i);
      ctx.fillStyle = col.shaft;
      roundRect(ctx, x, yTop, g.shaftW, g.h - PAD + 4 - yTop, 6);
      ctx.fill();
      if (z.lowest > 2) {
        ctx.fillStyle = this.express;
        const y0 = this.floorBottom(z.lowest - 1) - g.fh, y1 = this.floorBottom(2);
        ctx.fillRect(x + g.inset, y0, g.shaftW - 2 * g.inset, y1 - y0);
      }
    }
    // Fire service cars (ADR-0033): a red edge and FS over the shaft.
    for (const i of f.fireService || []) {
      if (i >= info.cars) continue;
      const z = this.zones[this.zoneOf[i]];
      const yTop = this.floorBottom(z.top) - g.fh - 4;
      const x = this.shaftX(i);
      ctx.strokeStyle = col.critical;
      ctx.globalAlpha = 0.55;
      ctx.lineWidth = 1.5;
      roundRect(ctx, x + 0.75, yTop + 0.75, g.shaftW - 1.5, g.h - PAD + 4 - yTop - 1.5, 6);
      ctx.stroke();
      ctx.globalAlpha = 1;
      if (g.shaftW >= 14) {
        ctx.font = "700 9px system-ui, -apple-system, Segoe UI, sans-serif";
        ctx.textAlign = "center";
        ctx.textBaseline = "middle";
        ctx.fillStyle = col.critical;
        ctx.fillText("FS", x + g.shaftW / 2, yTop - 5);
      }
    }
    // Zone names over their groups.
    if (this.zones.length > 1) {
      ctx.font = "600 11px system-ui, -apple-system, Segoe UI, sans-serif";
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      ctx.fillStyle = col.ink2;
      let i = 0;
      for (const z of this.zones) {
        const x0 = this.shaftX(i), x1 = this.shaftX(i + z.cars - 1) + g.shaftW;
        const long = `${z.name} ${z.lowest}–${z.top}`;
        const short = `${z.name.split(" ").map((p) => /^\d/.test(p) ? p : p[0]).join("")} ${z.lowest}–${z.top}`;
        const text = ctx.measureText(long).width <= x1 - x0 + 8 ? long : short;
        ctx.fillText(text, (x0 + x1) / 2, PAD - 4 + g.top / 2 - 2);
        i += z.cars;
      }
      ctx.textBaseline = "middle";
    }

    // Cars.
    const carH = Math.max(10, g.fh - 4);
    for (let i = 0; i < f.cars.length; i++) {
      const c = f.cars[i];
      const pos = this.carPosition(i, now);
      const x = this.shaftX(i) + g.inset;
      const w = g.shaftW - 2 * g.inset;
      const y = g.h - PAD - (pos / info.floorHeight) * g.fh - carH - 2;
      const body = c.stuck ? col.critical : c.recalled ? col.serious : c.outOfService ? col.ink3 : col.accent;

      ctx.fillStyle = body;
      roundRect(ctx, x, y, w, carH, 4);
      ctx.fill();
      // Interior seen through the doors, then the two door panels.
      const ix = x + 3, iy = y + 3, iw = w - 6, ih = carH - 6;
      if (ih > 2 && iw > 2) {
        ctx.fillStyle = col.interior;
        ctx.fillRect(ix, iy, iw, ih);
        const open = (c.doors || 0) * iw * 0.9;
        const panel = (iw - open) / 2;
        ctx.fillStyle = body;
        ctx.globalAlpha = 0.82;
        ctx.fillRect(ix, iy, panel, ih);
        ctx.fillRect(ix + iw - panel, iy, panel, ih);
        ctx.globalAlpha = 1;
        if (c.doors === 0 && !(c.load > 0 && carH >= 14 && w >= 20)) {
          ctx.fillStyle = col.surface;
          ctx.globalAlpha = 0.5;
          ctx.fillRect(ix + iw / 2 - 0.5, iy, 1, ih);
          ctx.globalAlpha = 1;
        }
      }
      // Riders.
      if (carH >= 14 && w >= 20 && c.load > 0) {
        ctx.font = "700 11px system-ui, -apple-system, Segoe UI, sans-serif";
        ctx.textAlign = "center";
        ctx.fillStyle = c.doors > 0.5 ? col.ink : "#ffffff";
        ctx.fillText(String(c.load), x + w / 2, y + carH / 2 + 0.5);
      }
      // Direction of travel.
      if (c.direction !== 0 && !c.stuck && g.fh >= 16) {
        ctx.fillStyle = body;
        const cx = x + w / 2;
        const ty = c.direction > 0 ? y - 4 : y + carH + 4;
        ctx.beginPath();
        ctx.moveTo(cx - 4, ty + (c.direction > 0 ? 0 : 0));
        ctx.lineTo(cx + 4, ty);
        ctx.lineTo(cx, ty - 4 * c.direction);
        ctx.closePath();
        ctx.fill();
      }
      // Fault rings.
      if (c.stuck) {
        const a = 0.45 + 0.45 * Math.sin(now / 220);
        ctx.strokeStyle = col.critical;
        ctx.globalAlpha = a;
        ctx.lineWidth = 3;
        roundRect(ctx, x - 3, y - 3, w + 6, carH + 6, 6);
        ctx.stroke();
        ctx.globalAlpha = 1;
      } else if (c.armed) {
        ctx.strokeStyle = col.critical;
        ctx.setLineDash([3, 3]);
        ctx.lineWidth = 1.5;
        roundRect(ctx, x - 2, y - 2, w + 4, carH + 4, 5);
        ctx.stroke();
        ctx.setLineDash([]);
      }
      if (i === this.selected) {
        ctx.strokeStyle = col.ink;
        ctx.lineWidth = 2;
        roundRect(ctx, x - 4, y - 4, w + 8, carH + 8, 7);
        ctx.stroke();
      }
    }

    // Waiting passengers: dots for a quick read, the count for precision.
    ctx.font = "600 11px system-ui, -apple-system, Segoe UI, sans-serif";
    ctx.textAlign = "left";
    const qRight = g.w - PAD;
    const maxDots = Math.max(0, Math.floor((qRight - g.qx - 34) / 7));
    for (let fl = 1; fl <= info.floors; fl++) {
      const [up, down] = f.waiting[fl - 1] || [0, 0];
      if (!up && !down) continue;
      const yMid = this.floorBottom(fl) - g.fh / 2;
      const rows = up && down && g.fh >= 24 ? [[up, 1, -5], [down, -1, 5]] : [[up || down, up ? 1 : -1, 0]];
      if (up && down && g.fh < 24) rows[0] = [up + down, 0, 0];
      for (const [n, dir, dy] of rows) {
        const yy = yMid + dy;
        let x = g.qx;
        ctx.fillStyle = col.ink2;
        if (dir !== 0) {
          ctx.beginPath();
          ctx.moveTo(x, yy + 3 * dir);
          ctx.lineTo(x + 7, yy + 3 * dir);
          ctx.lineTo(x + 3.5, yy - 3 * dir);
          ctx.closePath();
          ctx.fill();
        }
        x += 12;
        const dots = Math.min(n, maxDots);
        for (let k = 0; k < dots; k++) {
          ctx.beginPath();
          ctx.arc(x + k * 7 + 2.5, yy, 2.5, 0, Math.PI * 2);
          ctx.fill();
        }
        ctx.fillStyle = col.ink;
        ctx.fillText(String(n), x + dots * 7 + 4, yy + 0.5);
      }
    }
  }
}

function roundRect(ctx, x, y, w, h, r) {
  r = Math.min(r, w / 2, h / 2);
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + w, y, x + w, y + h, r);
  ctx.arcTo(x + w, y + h, x, y + h, r);
  ctx.arcTo(x, y + h, x, y, r);
  ctx.arcTo(x, y, x + w, y, r);
  ctx.closePath();
}
