// Draws the shafts, cars and waiting passengers on a canvas. It only draws
// what the server sends (frames from the simulation); the one thing it adds
// is smoothing: car positions are interpolated between the last two frames
// so motion looks continuous at 1x, where the engine moves in 0.1 s ticks.

const MIN_FLOOR_PX = 14;
const MAX_FLOOR_PX = 44;
const PAD = 14;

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
    wrap.addEventListener("scroll", () => {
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
    };
    this.dirty = true;
  }

  setBuilding(info) {
    this.info = info;
    this.prev = this.curr = null;
    this.followLobby = true;
    this.resize();
  }

  // Tall buildings scroll; show the lobby unless the user scrolled away.
  scrollToLobby() {
    if (this.followLobby) this.wrap.scrollTop = this.wrap.scrollHeight;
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
    const avail = Math.max(200, this.wrap.clientHeight - 2 * PAD);
    const fh = Math.min(MAX_FLOOR_PX, Math.max(MIN_FLOOR_PX, avail / floors));
    const h = Math.round(floors * fh + 2 * PAD);
    const cars = this.info.cars;
    const labelW = 34;
    const queueW = Math.min(150, Math.max(78, w * 0.24));
    const gap = cars > 6 ? 6 : 10;
    const room = w - labelW - queueW - 2 * PAD - 12;
    const shaftW = Math.max(22, Math.min(78, (room - gap * (cars - 1)) / cars));
    this.g = { w, h, fh, labelW, queueW, gap, shaftW, x0: PAD + labelW, qx: PAD + labelW + cars * shaftW + (cars - 1) * gap + 14 };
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
  shaftX(i) { return this.g.x0 + i * (this.g.shaftW + this.g.gap); }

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

    // Floor lines and labels.
    const every = g.fh >= 17 ? 1 : g.fh >= 12 ? 2 : 5;
    ctx.font = "600 11px system-ui, -apple-system, Segoe UI, sans-serif";
    ctx.textBaseline = "middle";
    ctx.textAlign = "right";
    for (let fl = 1; fl <= info.floors; fl++) {
      const y = this.floorBottom(fl);
      ctx.fillStyle = col.grid;
      ctx.fillRect(PAD + g.labelW - 4, Math.round(y) - 0.5, g.w - 2 * PAD - g.labelW + 4, 1);
      if (fl === 1 || fl === info.floors || fl % every === 0) {
        ctx.fillStyle = fl === 1 ? col.ink2 : col.ink3;
        ctx.fillText(fl === 1 ? "L" : String(fl), PAD + g.labelW - 10, y - g.fh / 2);
      }
    }

    // Shafts.
    for (let i = 0; i < info.cars; i++) {
      ctx.fillStyle = col.shaft;
      roundRect(ctx, this.shaftX(i), PAD - 4, g.shaftW, g.h - 2 * PAD + 8, 6);
      ctx.fill();
    }

    // Cars.
    const carH = Math.max(10, g.fh - 4);
    for (let i = 0; i < f.cars.length; i++) {
      const c = f.cars[i];
      const pos = this.carPosition(i, now);
      const x = this.shaftX(i) + 3;
      const w = g.shaftW - 6;
      const y = g.h - PAD - (pos / info.floorHeight) * g.fh - carH - 2;
      const body = c.stuck ? col.critical : c.recalled ? col.serious : c.outOfService ? col.ink3 : col.accent;

      ctx.fillStyle = body;
      roundRect(ctx, x, y, w, carH, 4);
      ctx.fill();
      // Interior seen through the doors, then the two door panels.
      const ix = x + 3, iy = y + 3, iw = w - 6, ih = carH - 6;
      if (ih > 2) {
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
