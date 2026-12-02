# ADR-0020: Slides as three panels on one time axis, with a key strip

- Status: Accepted
- Date: 2026-12-01
- Amends: ADR-0017 (the image and the legend; the store, viewer, probe and notes stay)
- Requested by the user: "the slides should be a different format with a new legend that is easier to digest and read"

## Context

An ADR-0017 slide packed five encodings into one picture:
- the car's height (position);
- the load (line thickness);
- the doors (a halo);
- the state (stuck, recalled and out of service as line colors);
- people waiting (an ochre shade behind the lines).

Every car had the same blue. So, in a busy run, the reader couldn't follow one car or tell a thick line from two lines crossing, and the waiting shade disappeared under the lines. The legend was a list in the side panel, away from the picture it explained.

## Options considered

1. **Restyle the one picture:** a color per car and a clearer legend, same layers. Rejected: load, doors, state and waiting still fight over the same pixels.
2. **Layers toggled in the viewer:** each encoding on its own tile layer, switched on and off. Rejected: it needs several pyramids and toggle controls, and the reader has to remember which layers are on.
3. **Three panels on one time axis (chosen).** Like a strip chart or a lab trace: one question per panel, all aligned in time, one pyramid.

## Decisions

- **Panels**, top to bottom, all sharing the time axis (1 px a tick):
  1. **Car paths**: each car's height over time, one 2.5 px line in its own color. A stop with the doors open is a 7 px dash, so the dwell shows as its length. The geometry is as before (40 px a floor, at the top of the image), so notes pinned on older slides still point at the same floor and moment.
  2. **Waiting**: people waiting on each floor, 12 px a floor, in **five labelled steps** (1–2, 3–5, 6–10, 11–19, 20+) of one hue. Steps instead of a continuous ramp, so a reader can match a cell to the key by eye.
  3. **Car load**: one 30 px lane per car, grouped by zone. The fill shows riders as a share of capacity (a full lane is a full car). Stuck is a red band, recalled an orange band, and out of service is hatched, so the state never depends on color alone. During those states, the riders show as a line so a full car can't hide the band.
- **Car colors**: a fixed categorical order of 8 hues, validated for color-vision deficiency and normal-vision separation on the light (`#ffffff`) and dark (`#112035`) papers. The reserved state hues (red, orange, gray) are left out. The order restarts in each zone: zones occupy different floors, and the key names each car under its zone.
- **The key is a strip above the slide**, one group per panel, numbered as the panels are on the axis. Its colors come from the server (`slideInfo.legend`: per-car colors, the waiting steps and the state colors), so the key and the tiles can't drift apart.
- **The axis gutter** (60 px) shows:
  - each panel's title, turned like an axis title, with a bracket;
  - floor labels for panels 1 and 2;
  - car labels with their color for panel 3.
- **The probe follows the panel clicked.** Panels 1 and 2 give that floor at that moment. Panel 3 gives that car, at the floor it was on. A click between panels counts for the nearer panel. Notes say "2:00, the lobby" or "car M2" depending on where they are pinned.
- `RenderVersion` 3: tiles get new URLs. Notes are checked against the image as rendered now, not the height stored at capture.

## Known limitations

- A zoned tower shows all its cars in one paths panel, with colors repeating across zones. The zones mostly sit on different floors, but the express runs overlap near the lobby. Small multiples (one paths panel per zone) would separate them, but they would change the note geometry.
- At the whole-run zoom of a tall building, the load lanes are a few pixels high and their labels hide until you zoom in.

## Consequences

- Tests:
  - `slide.TestGeometryAndTiles` checks the panel layout, the edge tiles and that every car has its own non-reserved color.
  - `slide.TestProbe` probes all three panels: a floor in panels 1 and 2, a car's lane in panel 3.
  - `server.TestSlideLifecycle` checks the new image height.
- Checked in Chrome with real clicks:
  - at 1500 px, in both themes, on a 20-floor run with a stuck car and a zoned 60-floor run with a car out of service;
  - at 390 px (iframe), in both themes;
  - no console errors.
