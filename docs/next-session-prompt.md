# Prompt for the next session (written 2026-12-01)

Paste everything below the line into a new session.

---

We're continuing ElevatorSim, the Go elevator simulator for architects (due 2026-12-04). Before doing anything, read:
- `CLAUDE.md`, especially "Focus", "Fix log" and the plan steps 8–11;
- `docs/IDEAS.md`, especially "UI plan (decided with the user, 2026-12-01)";
- `docs/FIXES.md`;
- ADR-0011 to ADR-0014 in `docs/adr/`.

## Where we are

Everything is committed and pushed on `main`. The web UI (`go run . serve`) has:
- tabs (Simulate, Compare A·B, Report) under the header, with the workspace switch A/B;
- the architectural presentation style (warm paper and charcoal tokens, a faint drafting grid, title-block card heads);
- zoned buildings, one-click car choices and checklist remedies;
- the Compare tab (`report.Compare`, `POST /api/compare`);
- the printable report shown inside the Report tab.

Step 1 of the UI plan is done (ADR-0014). Your job is steps 2, 3 and 4, in that order. The audience is mainly the NovoPath reviewers and the demo video, so first impressions count. The UI is desktop first, but phones must keep working.

## Step 2: a 3D view of the live run (the centerpiece)

A **2D | 3D switch** on the live view. 2D (`server/static/shafts.js`) stays the exact working view. 3D shows the same run and reacts to the same frames, what-ifs and fire recall. The user wants a great-looking animation with all three levels of detail:

1. **Core and cars:**
   - floor slabs, and glass hoistways grouped by zone in zone colors, with express sections shaded;
   - cars moving smoothly, with doors opening and closing, and a floor label or indicator on each car.
2. **People:**
   - small figures queuing in the lobby, boarding and riding;
   - counterweights moving opposite their cars;
   - cars colored by state: stuck red, recalled orange, out of service grey.
3. **The building:**
   - a translucent building shell around the core, and good lighting;
   - the fire recall shown as alarm lighting;
   - an automatic camera tour for the demo video, plus orbit and zoom by hand.

Technical constraints:
- **three.js is bundled in the binary**, not loaded from a CDN, so the app works offline as one Go binary. Vendor a pinned ES-module build under `server/static/vendor/` with its license file, and write an ADR for this third-party library.
- **Data comes only from the WebSocket messages** (`server/live.go`):
  - `started` gives `floors`, `floorHeight`, `cars` and `zones[{name, cars, capacity, lowest, top}]`;
  - each `frame` gives `cars[{id, zone, position (m above the lobby), floor, target, state, direction, doors 0..1, load, outOfService, stuck, armed, recalled}]`, `waiting[floor][up, down]` and `recall`.

  JS must not compute engine numbers. Interpolating between frames for smooth display is fine; the people figures are a visual reading of `load` and `waiting`.
- Clicking a car in 3D should open the same car menu as 2D (out of service or stuck).
- The renderer must pause when the 3D view is hidden or its tab isn't visible. It must respect `prefers-reduced-motion` and size to its container through a `ResizeObserver` that redraws in the same callback.
- Phones get 2D by default, with 3D optional.

## Step 3: the Report and Inspector tabs

**Report tab.** A dashboard above the full report that is already there:
- a large verdict, with key numbers as tiles: cars, interval, handling capacity, evacuation time, recall time, checklist counts;
- simple charts: waiting time by floor, the evacuation curve, the checklist by status;
- a Compare section when workspace B exists.

Charts may use canvas or SVG written by hand. Every number comes from `/api/assess` or `/api/report`.

**Inspector tab.** Add it only now, when it has content:
- **one car's log:** pick a car and see its timeline of moves, stops, door cycles, load and what-ifs;
- **one passenger's trip:** arrival, wait, car, ride and arrival floor, with times;
- **floors at a glance:** a heat map of waiting time and queue length by floor over the run.

The data comes from the event log (`sim.Event`) and the passengers. Add a server endpoint or WebSocket message for it, and keep the analysis in Go (the `metrics` package), not JS.

## Step 4: first impression, the tour and hints

- **Showcase on first visit:** the 60-floor zoned tower in 3D, playing. Later visits reopen on what was used last. Remember the workspaces in `localStorage`, every access in try/catch, and the app must still work without it.
- **Take the tour.** A scripted story with a caption per step: preset → Recommend → safety check → one-click fix → zoned tower in 3D → Compare → fire recall → report. The viewer chooses **auto-play** (pausable, with Back, Next and Exit; good for recording) or **click-through**.
- **First-visit hints** (coach marks, dismissible, remembered) for three less obvious features:
  - what-ifs on cars (click a car or chip);
  - zones and splits;
  - declarations and the ASME/EN code switch.

## How to work (the user's standing rules)

- **Reassess yourself at every small step.** After each change, look at it in the real browser and ask whether it is the best you can do before moving on.
- **Before each step,** give a short plan with a recommendation, and ask only the questions that are genuinely the user's.
- **Test with `/chrome`, using real clicks, not `element.click()`:**
  - desktop (1500 px) and phone (390 px, in an iframe on a localhost page; see CLAUDE.md);
  - both themes, and metric and imperial;
  - check the console for errors.
- **Proportionate tests:** Go tests for anything in Go, golden files for architect-facing output, and `go vet ./...`, `gofmt -l .` (must print nothing) and `go test ./...` before each commit.
- **Records:**
  - an entry in `docs/FIXES.md` for every notable fix;
  - an ADR for each real decision (three.js, the 3D design, the Inspector data, the tour);
  - updates to CLAUDE.md, and to the plan in `docs/IDEAS.md`, as steps finish.
- **Commits:** split by part, professional messages, each commit passing on its own. **No AI attribution anywhere: no `Co-Authored-By`, no session links, no "Generated with" lines** in commits, PRs or files.
- **Don't push unless asked.** Don't commit `docs/next-chat-prompt.md` (the user's own file).
- The wrap-up (README, design doc, demo video) comes after these steps, in a later session.
