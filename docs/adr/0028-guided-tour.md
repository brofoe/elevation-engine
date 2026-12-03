# ADR-0028: A guided tour that drives the app

- Status: Accepted
- Date: 2026-12-03
- Amends: ADR-0014 (tabs and style; UI plan item 4, first run and tour)
- Requirement: the brief's "an architect should get from opening it to a defensible design without reading docs", and the review itself: the engineer opens the app cold.

## Context

Opened cold, the app shows a running simulation and "Meets targets". What answers the architect's question, and what our scenario email promised, is the verdict, the three safety scenario cards, the evacuation chart, the standby power table, the one-click fixes, Compare and the report. All of it is one scroll and one click away, below the fold of the right column or on other tabs. A visitor who doesn't know where to look sees a simulator, not the product.

## Options considered

1. **A tour engine of our own (chosen).** A spotlight, a caption card and a script of steps. Each step runs an action through the app's own functions (`choosePreset`, `recommend`, `assess`, the remedy and standby buttons, `compareWithCars`, `setTab`) and waits for its result. About 450 lines of JS and CSS, no dependency.
2. **A tour library (driver.js, Shepherd).** It handles the spotlight and positioning, but the hard part is the actions and waiting for asynchronous results (a safety check, a comparison, the live recall), which would still be our code. It adds a vendored dependency to an app that has two.
3. **Captions over a replayed scenario file.** Deterministic and cheap, but limited to the live view: it can't show the safety check, the fixes, Compare or the report, which are the product.

## Decisions

- **The story** follows the architect's path and our email's promises, in 13 steps: a preset, Recommend, the live run, the code and the fire (fire floor 14, a 30-minute evacuation target), the verdict, fire recall and firefighters, the same fire live, evacuation, power loss, a one-click fix (separate fire service cars), sizing the standby power in one click, Compare six cars against eight, and the report.
- **Captions read the results on screen** (the assessment, the comparison, the live frame), so every number is the server's, and they stay true if the defaults change.
- **Play or step.** Play advances after a reading time (about 16 characters a second, 6 to 16 s), with a progress bar and Pause. That is good for a first look and for recording the demo. Step through waits for Next. Escape or × ends it; once it has changed anything, ending offers "Back to my design", which restores workspaces A and B from a snapshot taken at the start.
- **Offered once.** The welcome card opens on the first visit (`es-guided` in `localStorage`); the Tour button in the header opens it again.
- **Look.** A transparent layer takes clicks while the tour drives the app. An SVG dims the page around a hole over the target (a large box-shadow isn't painted around big elements, `docs/FIXES.md`), eased toward each new target. The card sits beside the target when there is room, else along the bottom like a caption (phones). The hole starts below the sticky tab bar. Toasts move to the top while the tour runs.

## Consequences

- The first visit leads straight to the verdict, the three safety scenarios as promised, the fixes, the comparison and the report, in about three minutes, without docs.
- The demo video can be recorded from Play the tour.
- The tour uses workspace A and the live run; it gives them back on request. It is a walkthrough, not a test: the captions are checked by the headless browser run, not by `go test`.
- On a desktop, the live fire step shows the 3D view, where the burning floor and the crews' floor read at a glance; finishing gives the 2D view back without changing the saved preference. Phones stay in 2D.
- Amended by ADR-0030: a 14th step ends the tour on the assumptions and code rules, beside the report.
- Not built from the UI plan: opening on the 60-floor showcase in 3D, and first-visit hints on single controls.
