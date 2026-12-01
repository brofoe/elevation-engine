# ADR-0015: three.js for the 3D view, vendored in the binary

- Status: Accepted
- Date: 2026-12-01
- Follows: ADR-0008 (web UI: one Go binary, plain JS, no build step)
- Step 2 of the UI plan in `docs/IDEAS.md`

## Context

The UI plan asks for a 3D view of the live run (ADR-0016): glass hoistways, moving cars with doors, people, lighting and a camera that orbits. The UI is plain HTML, CSS and JS with no build step, embedded in the Go binary, and the app must keep working offline as that one binary. Hand-written WebGL would be a renderer project of its own; the 2D canvas can't do perspective, lighting or transparency sorting.

## Decision

- **three.js r170**, the standard WebGL scene library (MIT), is the one third-party JS library in the UI.
  - It gives the scene graph, standard materials, transparency, instancing (hundreds of figures in one draw call), ray picking for clicks, and `OrbitControls` for orbit, zoom and pan with mouse and touch.
  - Alternatives: Babylon.js (larger, game-engine scope), raw WebGL (weeks of work), CSS 3D transforms (no lighting, poor with hundreds of objects).
- **Vendored, not from a CDN**, in `server/static/vendor/three/`, embedded with the rest of `static`:
  - `three.module.min.js` (`build/`), `OrbitControls.js` (`examples/jsm/controls/`) and `LICENSE`, unmodified from the npm package `three@0.170.0`.
  - SHA-256: `08fd7545…c39e7` (three.module.min.js), `80efaade…07f4e` (OrbitControls.js), `4c40a1ef…4454` (LICENSE).
  - r170 is the last release whose module build is a single file (r171 split it into `three.module.js` + `three.core.js`), which keeps the vendored set to three files.
- **An import map** in `index.html` maps `three` and `three/addons/` to the vendored files, so the modules import by their usual names and no bundler is needed.
- **Loaded only when needed.** `app.js` imports `view3d.js` (and so three.js, about 690 kB) dynamically the first time 3D is chosen. The 2D view, and phones, which start in 2D, never download it.
- If WebGL or the import fails, the UI says so and stays in 2D.

## Consequences

- The binary grows by about 0.7 MB. No network access is needed at run time.
- Upgrading means replacing the three files from a newer npm package (with r171+, adding `three.core.js`) and updating the hashes here.
- `TestVendoredThree` checks the files are served as JavaScript from the binary, the license is present and the page maps `three` to them, not to a CDN.
