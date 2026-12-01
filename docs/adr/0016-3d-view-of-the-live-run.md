# ADR-0016: The 3D view of the live run

- Status: Accepted
- Date: 2026-12-01
- Follows: ADR-0008 (live view), ADR-0011 (zones), ADR-0015 (three.js)
- Step 2 of the UI plan in `docs/IDEAS.md`

## Context

The audience is mainly the NovoPath review and the demo video. The 2D shaft view is exact but flat; the plan asks for a 3D view of the same run that reads as a building, with a camera tour for the video. The 2D view stays the working view.

## Decisions

- **A 2D | 3D switch** on the live view. Both views take the same WebSocket frames through the same interface (`setBuilding`, `push`, `select`, `readColors`, `onPick`), so what-ifs, recall, restarts and themes reach both.
  - The choice is remembered. Phones (≤ 760 px) start in 2D even if 3D was used last; 3D stays one tap away.
- **No engine numbers in JS.** Car positions and doors are interpolated between the last two frames, as in 2D. The people are a visual reading of each car's `load` and each floor's `waiting` (capped at 20 per car and 12 per floor and direction, 48 at the lobby); the 2D view and the chips keep the exact counts, and the help text says so.
- **The building, in meters, Y up.** Floors at `(floor − 1) × floorHeight` from the `started` message.
  - **Core in one row:** shafts side by side along X, grouped by zone with a gap. Real cores often face banks across a lobby, but one row keeps every car visible from the front, which matters more here.
  - **Glass hoistways** in zone colors chosen clear of the status colors (teal, violet, green, rose; blue is in service, red stuck, orange recalled, grey out of service). Express sections carry a hatched panel in the zone color, like the 2D hatch, translucent so express cars still show.
  - **Floor plates** about 10 m deep in front of and behind the core, so the building has an office-like plate rather than a wafer. They are translucent, like an acrylic section model, with crisp edges: opaque slabs hid every floor below from an elevated camera (found in the first look). The ground slab is solid. A translucent curtain wall with mullions, a soft contact shadow, a drafting grid on the ground, and fog in the page's paper color that fades the ground.
- **Cars:** panoramic, so riders show from a three-quarter view: a frame in the state color, glass sides, doors in a lighter tint of the state color (steel-only doors made every car look grey from the front), an interior light, a label above (`H2 · 37 ▲`), counterweights at the back moving opposite, and ropes. Stuck cars pulse; an armed fault and the selected car get an outline.
- **People:** instanced figures in muted clothing colors. Waiting passengers queue on the landing in front of their zone (up on the left, down on the right; the lobby in front of the whole core). New riders walk in from the doors; riders who leave step out onto the landing and fade.
- **Fire recall:** red alarm lights, beacons on the machine rooms and the recall floor glowing, pulsing unless reduced motion is set.
- **Camera:** opens framing the whole building. Orbit, zoom and pan by hand (`OrbitControls`); a Fit button. **Camera tour** for the video: starts close at the lobby and swings across the front (±55°, because side-on the hoistways hide each other) while rising to the top and back, closing in and pulling back. Dragging stops it. A restart of the same building keeps the camera.
- **Clicking a car** (or anywhere in its shaft, so small cars are easy to hit) opens the same car menu as 2D. A drag is not a click.
- **Rendering only when needed:** the loop runs only while the 3D view is shown, on screen (`IntersectionObserver`, so other tabs stop it) and the page is visible, and draws only when something moved. A `ResizeObserver` resizes and redraws in the same callback. Reduced motion: no tour on show, no pulsing, no walking. On touch screens vertical swipes still scroll the page (`touch-action: pan-y`).

## Known limitations

- People are capped per car and per floor, and their walk is decorative; the lobby crowd isn't split by zone (the frame doesn't say which zone a lobby passenger is for).
- One car size per building is drawn; the car's rated size isn't shown to scale.
- The tour is a fixed path; it doesn't follow events (a later step may script it, ADR for the tour).

## Consequences

- No engine or API change.
- Found during the build: the car chips re-wrapped as their text changed length and moved the view below them (`docs/FIXES.md`).
- Verified in Chrome at 1500 px and 390 px (iframe), light and dark, with real clicks: the switch, a car menu from a 3D click, out of service, fire recall, the tour, and no rendering on other tabs or in 2D; no console errors.
