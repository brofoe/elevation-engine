# ADR-0008: Web UI as a tinkering sandbox

- Status: Accepted
- Date: 2026-11-30
- Implements: step 6 of the plan (first round), following ADR-0002

## Context

The product owner wants to use the tool directly to find what should be added next, and to let others run it from GitHub. Their answers to the planning questions set the scope:

- Purpose: a tinkering sandbox first; polish can follow.
- In the UI: sizing with Recommend and instant analytics; live animated shafts (car position and doors, load, waiting queues, live metrics); up-peak and evacuation traffic; one-click fire recall; failing a car, both as *out of service* and as *stuck between floors*; safety scenarios; a read-only compliance checklist.
- Controls: play, pause, step, 1×/10×/100×, restart with a seed.
- Extras: light and dark themes, a metric/imperial toggle, save/load of a project file that replays deterministically, JSON export.
- Every screen size, including phones. Delivery: `go run ./cmd/elevation-engine serve`, cloned from GitHub.
- Not in this round: declaration toggles and the ASME/EN switch, advanced timings, timeline scrubbing, Compare A/B, Report and Inspector tabs.

## Decisions

1. **Plain HTML/CSS/JS with a canvas, embedded with `go:embed`.** No Node and no build step, so cloning and `go run` is the whole setup. The JS only gathers inputs and presents results; every number comes from the server.
2. **JSON over HTTP for sizing, recommendation and assessment; one WebSocket per tab for the live run** (`github.com/coder/websocket`: small, maintained, context-aware, and it checks the browser's origin by default). The session's simulation is touched only by its own goroutine, and a reader goroutine just forwards messages, so no locks are needed. Frames go out at 30 Hz, live metrics at about 5 Hz.
3. **Project file = `scenario.File`** (new pure package `scenario`): building, targets, car design, compliance project, and a run (mode, seed, demand, what-if actions). Each action records the tick it was applied at, and loading the file replays it at the same tick. This is tested by comparing the event logs of a live run and its replay.
4. **Engine additions for what-ifs.** *Out of service*: the car boards nobody and takes no hall calls, delivers its riders, then parks; Phase I recall still overrides it. *Stuck*: a new state, `Halted`, stops the car dead in the hoistway with its riders trapped. On a car that isn't moving, the fault is armed and triggers when the car next moves. Release levels the car to the nearest floor. Collective control ignores hall-call claims from cars that aren't in service, so a stuck car can't strand a floor.
5. **Editing vs restarting.** Typing re-runs the instant analytics and shows a "design changed" banner over the live run. Explicit actions (preset, Recommend, mode, demand, Restart) restart it. That way a run you're watching isn't wiped mid-keystroke.
6. **Units are display only.** SI in the engine, files and JSON export. Imperial shows ft, lb and fpm (US elevator practice). Checklist text stays as written in the rules.
7. **Layout.** Three columns on desktop. Two columns below 1,180 px, with results underneath. One column on phones, ordered as an architect works: building, group, design check, simulation, live metrics, safety.
8. `design` types gain camelCase JSON tags, `design.Evaluate` is exported with a plain-language fix per failure, and `design.Presets()` provides six illustrative buildings. Only the supertall preset needs zoning, which a test enforces.

## Consequences

- `server` is the second package (after `main`) that does I/O.
- The go directive moves to 1.23 (required by the WebSocket library).
- The UI was checked in headless Chrome at desktop and phone widths, in both themes, through faults, recall, evacuation, the safety check and save/load replay.
- First finding from watching the animation: in evacuation, collective control empties the lowest floors first, so upper floors wait longest (16.6 min worst case for the 20-floor office). The total evacuation time barely depends on the order, but a real evacuation would serve the fire floor and the floors above first. Recorded as deferred: an evacuation dispatcher.
