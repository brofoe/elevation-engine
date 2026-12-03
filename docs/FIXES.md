# Fix log

Bugs worth remembering: what went wrong, why, how it was fixed, and what now stops it coming back. Add an entry whenever a fix is user-visible, could change a safety or compliance result, or is a trap likely to recur. Newest first. Keep each entry short.

Format:

```
## YYYY-MM-DD: Short title
- Symptom: what the user or a test saw.
- Cause: the actual reason.
- Fix: what changed (files).
- Guard: the test, rule or check that prevents a repeat.
```

---

## 2026-12-03: The 3D view went blank when zoomed in
- Symptom: scrolling in on the tower turned the 3D view into an empty teal wash; the building only came back with the fit button.
- Cause: two things. The fog was measured from the orbit centre (near = 1.05 x the camera's distance to it), so close up everything a few metres past the centre was fogged out. And zoom-to-cursor carried the camera through the glass hoistways, where nothing faces it.
- Fix: the fog is measured from the building's bounding sphere, so the building is never fogged; the orbit centre stays on the tower's axis and the camera outside its footprint (`minDistance`); zooming in moves the view toward the height under the pointer instead of into it; + and − buttons beside Fit (`server/static/view3d.js`, `index.html`, `app.js`).
- Guard: checked in Chrome with 30 wheel notches in, toward the top and the lobby, in both themes. Fog and limits come from `this.box`, never from the orbit distance.

## 2026-12-03: The tour told the ASME story on an EN 81 project
- Symptom: with EN 81 chosen before pressing Tour, the tour said "ASME A17.1 and IBC by default" while the project stayed on EN 81; its verdict read "No problems found", and the one-click fire service car fix it goes on to show doesn't exist under EN 81.
- Cause: the first step chose the preset, which sets the building and targets but keeps the visitor's code answers (code, declarations, separate fire service cars).
- Fix: the first step starts from the default code answers, then chooses the preset (`server/static/tour.js`); "Back to my design" still gives the visitor's back.
- Guard: comment at the step. A scripted walkthrough must set every input its captions depend on, not only the ones it changes; run it from a non-default project.

## 2026-12-03: The fire service ways stayed up after a switch to EN 81
- Symptom: after Recommend under ASME/IBC and a switch to EN 81, the panel under Recommend still said "ASME A17.1 / IBC asks for 2 fire service cars of at least 1,600 kg" and offered them, while the verdict, now under EN 81, asked for one 1,000 kg firefighters lift.
- Cause: the panel hides itself when the recommendation was made for another building or code (`recKey`), but the code switch never redrew it. The recommendation note took its code name from the project, so a later redraw (units) would name a code the recommendation wasn't made for.
- Fix: the code switch redraws the panel, which hides it until Recommend is pressed again; the note names the code the recommendation was made for (`server/static/app.js`).
- Guard: comments at both. Anything drawn from the recommendation must be redrawn on every change to `recKey`'s inputs: building, criteria and code.

## 2026-12-03: Opening the Report tab on a phone raised ResizeObserver errors
- Symptom: at 390 px, the first visit to the Report tab (and to the assumptions) fired "ResizeObserver loop completed with undelivered notifications" on the window. The printed documents also pushed the phone page sideways: the report's 7-column traffic table was 16 px wider than the screen.
- Cause: the observer that fits a document frame to its content set the frame's height inside its own callback; the taller page gained a scrollbar, which changed the observed width in the same frame. The tables had no way to be narrower than their content.
- Fix: the fit waits for the next animation frame (`server/static/app.js`); under 520 px a printed document's tables scroll sideways on their own, not the page (`report/common.tmpl`).
- Guard: comment at the observer. An observer callback must not change the size of what it, or the page around it, observes; defer the change. Listen for window `error` events when testing at 390 px: this error may not show in the console.

## 2026-12-03: The assumptions page's rules table ran off the page
- Symptom: in the Report tab at 958 px, the code rules table of the assumptions page was 1,024 px wide in an 886 px frame; it would also overflow the printed A4 page (about 673 px inside the margins) and a phone.
- Cause: the page's style kept the Clause column on one line (`white-space: nowrap`), so a clause such as "Design guidance: CIBSE Guide D (not a code requirement)" held the column at 324 px.
- Fix: clauses wrap with a minimum width; under 520 px long words may break and the table is smaller (`report/assumptions.html.tmpl`). The page is also a third shorter.
- Guard: comment at the rule. Check every printed document for `scrollWidth` > `clientWidth` at 673 px and 390 px, not only at desktop width.

## 2026-12-03: The tour's dim layer vanished around big targets
- Symptom: while building the guided tour, the page was dimmed around small targets but not around the live run card (725 × 761 px).
- Cause: the dim was the spotlight's `box-shadow` with a 100vmax spread; Chrome doesn't paint a shadow that large around a large element.
- Fix: an SVG covering the screen with an even-odd hole over the target, eased toward it each frame (`server/static/tour.js`).
- Guard: comment at the dim layer. Never dim the page with a huge box-shadow or outline.

## 2026-12-03: Primary buttons unreadable on hover in the dark theme
- Symptom: in the dark theme, hovering Recommend, Compare, Print or any primary button showed white text on pale blue.
- Cause: `.btn.primary:hover` used `--accent-strong`, which the dark theme sets to a light blue because it is a text color there.
- Fix: a separate `--accent-hover` token, darker than the accent in both themes (`server/static/style.css`).
- Guard: comments at the tokens. A token that is a text color in one theme can't be a background behind `--on-accent`; check hover states in both themes.

## 2026-12-03: Standby power left out the separate fire service cars
- Symptom: with separate fire service cars, the standby power table (the answer to "how big should the generator be") counted only the passenger cars: 138 kW for one car of each group in the 30-floor check, about 113 kW short.
- Cause: the power options are computed per group in `study`, which knows nothing of separate fire service cars; compliance only replaced their Phase II figures.
- Fix: `AddSeparateFireCar` adds their peak demand (`PowerLoss.FireCarKW`) to every supply, since fire service elevators run on standby power (IBC §3007.8), and re-selects the project's (`compliance/facts.go`); the UI, report and CSV say it is included.
- Guard: `TestFireFloor` checks every option is cars × peak + the fire cars' kW; the `check` golden.

## 2026-12-03: A live recall ignored the fire floor just entered
- Symptom: with the fire floor set to 14 while the run played, Fire recall sent the crews to floor 19, below the top floor.
- Cause: a live session builds its `scenario.Player` from the project once, at start; changes in Code & fire strategy never reached it (the standby cars of a power loss had the same gap).
- Fix: the UI sends a `project` message on every compliance change; `Player.SetCompliance` updates the fire and standby cars for later what-ifs, and the session's file, which a capture saves (`server/live.go`, `scenario/scenario.go`, `server/static/app.js`). An evacuation fire floor first restarts instead, as its fire is built in.
- Guard: `TestPowerLossAndPhaseIIReplay` sets the fire floor mid-run, then replays from a file without it: the recorded actions carry the floor. State a live session reads from the project must be updated, or recorded in the action.

## 2026-12-03: The report said everyone was out in 360 minutes
- Symptom: with the assumed standby power (the two fire service cars, both held for firefighters), the report's evacuation on standby power read "0 cars: … everyone in 360.0 min".
- Cause: an evacuation that never finishes reports the time limit for every milestone not reached, and the template printed them as results.
- Fix: the report says "no car is left for occupants" (no car) or "not everyone out within N min"; the CSV keeps the numbers and explains them in the note (`report/report.html.tmpl`, `report/csv.go`). The UI shows "no car" and "not finished", and its chart stops a run at the last share it reached. Compare had the same trap ("360.0 min" against "360.0 min"): its rows carry the reason (`CompareRow.TextA`/`TextB`), and a finished evacuation is better than an unfinished one (`report/compare.go`).
- Guard: the report and comparison goldens (`office20_asme_*`, `office20_6v8_*`) and `TestCompare`. A value that is a time limit must never be shown as a result.

## 2026-12-03: The standby table ran off the card on phones
- Symptom: at 390 px the standby power table was wider than its card; the Use buttons were cut off.
- Cause: `.standby-table thead th { text-transform: none }` lost to `.cmp-table thead th`, declared later in `style.css` with the same specificity, so the headers stayed uppercase and wide.
- Fix: compound selectors (`.cmp-table.standby-table …`), shorter headers and units in the headers (`server/static/style.css`, `app.js`).
- Guard: a rule that refines a shared class must out-rank it, not rely on order; check new tables at 390 px for horizontal overflow (`scrollWidth` equals the viewport).

## 2026-12-02: A needs-input item asked the architect to declare a simulated result
- Symptom: with standby cars not declared, the new evacuation-on-standby item's fix said "Declare: Cars on standby power at once; simulated time to evacuate everyone by elevator on standby power…". The second part is not something the architect can declare; the same trap was waiting for the evacuation time in the evacuation items.
- Cause: `needsInput` listed every missing fact of the rule in its fix, declared or simulated.
- Fix: the fix lists only facts marked `Declared` in the catalog; when none is missing it says "Run the safety check, which simulates it." (`compliance/rules.go`).
- Guard: `TestStandbyPowerRules` and the report goldens (the action list in `office20_asme_*`).

## 2026-12-02: A new card jumped to the top on phones
- Symptom: on a phone, the new Energy & cost card showed first, above Building.
- Cause: the phone layout flattens the columns (`display: contents`) and places each card with an `order` by its position in its column. A fourth card in the inputs column had no rule, so it took the default order 0, ahead of everything.
- Fix: the code and energy cards share order 6, just before the results they feed (`server/static/style.css`).
- Guard: comment at the rule. Any card added to a column needs an `order` rule; check phones at 390 px.

## 2026-12-02: The printed report called an advisory a failure
- Symptom: for a single group, the report's safety table showed "One car out of service" as **Fail**, and the CSV and workbook marked its rows `fail`, while the checklist, the verdict and the UI called it an advisory warning. A code official reading the PDF would see a failure the design doesn't have.
- Cause: the single-group template branch and `report/csv.go` used pass/fail; only the zoned branch had been changed to pass/warn when redundancy became advisory (ADR-0010).
- Fix: both show Warn / `warn` (`report/report.html.tmpl`, `report/csv.go`).
- Guard: the report golden files (`office20_asme_metric.*`).

## 2026-12-02: The live controls moved when the run status changed
- Symptom: with Lunch and Two-way added to the traffic switch, the first row of the live run was exactly full at 1500 px. When the status went from "Running 1×" to "Running 100×", its help button wrapped onto a new line and every control below moved down, between a screenshot and a click.
- Cause: the status pill's width followed its text, so live text re-wrapped the layout above the controls (the trap in CLAUDE.md).
- Fix: the pill has a fixed width with shorter long texts ("Evacuated", "Time limit", "Reconnecting…"); the card title is "Live run"; each switch and its help button wrap together, and switch labels never break at a hyphen (`server/static/index.html`, `style.css`, `app.js`).
- Guard: comment at the CSS rule; checked in Chrome at 1500 px and 390 px.

## 2026-12-01: A slide opened short of the stage on a phone
- Symptom: at 390 px, the Inspector's slide filled about 80% of the stage height, with an empty band above the time axis, until Fit was pressed.
- Cause: OpenSeadragon learns its container's size in its next frame. The first fit, made when the slide opened as the tab appeared, used the old size, and `preserveImageSizeOnResize` then kept that wrong zoom.
- Fix: the viewer refits on its `resize` event until the user presses, scrolls or pinches the slide, or uses a zoom button (`server/static/inspector.js`). This also refits a phone that is turned.
- Guard: comment at the handler; checked in Chrome at 390 px on first load.
- Trap while testing tiles: slide tiles are served `immutable`, so the browser keeps the old drawing for an unchanged `RenderVersion`. While iterating on the renderer, bump the version (or use a fresh port) and reload the page. A same-URL navigation that only changes the hash doesn't reload it.

## 2026-12-01: 3D zoom ignored the mouse
- Symptom: in the 3D view, scrolling always zoomed toward the middle of the tower, so a car or floor near the edge slid out of view instead of coming closer (reported by the user).
- Cause: OrbitControls dollies toward its orbit target by default; `zoomToCursor` was off. Each wheel notch also zoomed only 5%, so a close-up took about 60 notches.
- Fix: `zoomToCursor = true` and `zoomSpeed = 2`, and the closest distance went from 6 m to 4 m (`server/static/view3d.js`). The orbit centre follows the zoom; the fit button brings the whole building back, and the hint and its help say so.
- Guard: comment at the option; checked in Chrome by zooming on the lobby cars and on the top floor (each stays under the pointer), then fitting.

## 2026-12-01: Slide colors were wrong in the viewer
- Symptom: in the Inspector, a lightly used floor's ochre shade showed as bright lemon yellow, door halos as cyan, and the floor grid vanished on the light theme, though the tiles' pixels were right (checked by reading a tile back).
- Cause: OpenSeadragon 5 draws with WebGL by default, and its drawer treated the tiles' non-premultiplied translucent pixels as premultiplied, brightening every partly transparent color.
- Fix: the viewer uses OpenSeadragon's canvas drawer (`drawer: "canvas"` in `server/static/inspector.js`).
- Guard: comment at the option; ADR-0017. When upgrading OpenSeadragon, compare a translucent tile pixel in the viewer with the PNG.

## 2026-12-01: The live view jumped up and down during a zoned run
- Symptom: in the 60-floor tower, a click on the 3D view's Camera tour button did nothing: between the screenshot and the click the button had moved 30 px.
- Cause: the car chips' status text changes length every frame ("L · 0", "▲ 44 · 12"), so the chip rows re-wrapped and the view below them moved up and down by a row.
- Fix: during a run the chip area's height only grows (reset on each start and on a window resize), so a re-wrap moves the view at most once, in the first seconds (`server/static/app.js`). Fixed chip widths were tried first and cost a row per zone.
- Guard: comment at the code; checked in Chrome by sampling the view's position for 20 s at 10×.

## 2026-12-01: The report overflowed a phone screen
- Symptom: in the Report tab at 390 px, the report was 389 px wide inside a 343 px frame and scrolled sideways.
- Cause: the print-oriented template kept 24 px page padding and did not let numbers wrap, so the four-column design table could not shrink.
- Fix: below 520 px the template tightens its padding and lets numbers wrap (`report/report.html.tmpl`); the Report tab refits the frame when its width changes.
- Guard: the HTML golden has the rule; checked in Chrome at 390 px.

## 2026-12-01: Comparing two identical designs failed
- Symptom: "Make B a copy of A" then Compare showed "Cannot read properties of null (reading 'length')".
- Cause: with no differing checklist items, `Comparison.Items` was a nil slice, which JSON encodes as `null`; the UI read `.length`.
- Fix: `report.Compare` returns `[]` (`report/compare.go`).
- Guard: `TestCompare` checks that `"items":[]` is encoded for a design compared with itself.

## 2026-12-01: A deep stretcher car failed the ADA car size
- Symptom: a 1,400 × 2,400 mm car (the usual stretcher car) failed "Accessible passenger cars are at least 68 × 51 in", although the rule's own text says Table 407.4.1 also allows 54 × 80 in.
- Cause: the rule engine could only AND conditions (or OR single ones), so the rule checked the side-door size alone. Its text promised more than it checked, the reverse of the IBC two-car trap.
- Fix: rules can list alternative groups (`or`); `a117-car-size` accepts 54 × 80 in and 60 × 60 in with any door (`compliance/rules.go`, `compliance/rules/asme-ibc.json`). The centered-door size needs the door position and is still not checked; the text says so.
- Guard: `TestCarOptions` (the deep car passes); `TestRuleFilesAreWellFormed` checks the facts in `or`.

## 2026-12-01: Four-digit sizes were clipped in the compact fields
- Symptom: car width "1200 mm" showed as "120" in the three-across fields (desktop and phone).
- Cause: Chrome reserves room for the number spinner, leaving about 39 px for the text.
- Fix: no spinner in `.grid3` fields (`server/static/style.css`).
- Guard: checked in Chrome at 1500 px and 390 px.

## 2026-11-30: The lobby scrolled out of view after the car chips re-wrapped
- Symptom: choosing the 60-floor preset (three zones, three rows of car chips) opened the shaft view with the lobby hidden below the fold (`scrollTop` 306 of 362).
- Cause: `resize()` scrolled to the bottom, then the new chips shrank the view before the browser fired the resulting scroll event. The listener saw "not at the bottom", decided the user had scrolled away and stopped following the lobby. The earlier fix (follow after every resize) didn't cover a scroll event arriving late.
- Fix: the view remembers the scroll position it set and ignores the event for it; only the user's own scrolling stops following the lobby (`server/static/shafts.js`).
- Guard: comment at the listener; checked in Chrome with the zoned preset at desktop and 390 px.

## 2026-11-30: A fresh Windows checkout failed the report test
- Symptom: in a new worktree (Windows, `core.autocrlf=true`), `TestReportGolden` failed on the HTML report, and `gofmt -l` listed unchanged Go files.
- Cause: Git checked text files out with CRLF. The embedded report template then rendered CRLF lines, unlike its LF golden file; gofmt wants LF. The main working tree happened to have LF, so the problem only showed in fresh checkouts.
- Fix: `.gitattributes` checks out every text file with LF (`* text=auto eol=lf`); golden files stay byte for byte (`-text`).
- Guard: commits are verified in a fresh worktree; a clean checkout must pass `go test ./...` and `gofmt -l .`.

## 2026-11-30: Stretcher rule ignored deep passenger cars
- Symptom: found in a rule audit. With a deep passenger group (1,400 × 2,400 mm) and a smaller separate fire service car, IBC §3002.4 (one car that takes a stretcher) failed.
- Cause: the rule read the fire service car's dimensions, but the code asks for any one elevator.
- Fix: facts `stretcherLongSideMm`/`stretcherShortSideMm` take the car with the longest interior (`compliance/facts.go`, `rules/asme-ibc.json`).
- Guard: `TestKeyVerdicts` (deep group car with a small fire car passes).

## 2026-11-30: One fire service car passed IBC's two-car requirement
- Symptom: found in a rule audit. A 30-floor building with one separate 1,600 kg fire service car passed "fire service access elevators", although IBC §3007.1 requires two (or every elevator, if fewer). This could change the verdict and the core layout.
- Cause: the rule's requirement text said "at least two", but its conditions only checked the rated load; no fact counted the cars.
- Fix: `FireCar.Count`, facts `fireCarCount` and `fireCarsRequired`, rule `ibc-fsae-count`; the UI asks how many separate fire cars (default two under ASME).
- Guard: `TestKeyVerdicts` (one separate car fails, two pass, four group cars pass). Lesson: a rule's requirement text must not promise more than its conditions check.

## 2026-11-30: Shaft view flashed blank when the layout changed
- Symptom: a screenshot during a 100× evacuation caught the shaft canvas empty; it came back on the next frame.
- Cause: setting a canvas's size clears it, and `ResizeObserver` callbacks run after that frame's `requestAnimationFrame` draw. When the car chips re-wrapped (shorter status text), the canvas was resized and painted blank for one frame.
- Fix: `resize()` redraws immediately after resizing (`server/static/shafts.js`).
- Guard: comment at the redraw; any canvas resized from a `ResizeObserver` must redraw in the same callback.

## 2026-11-30: Verdict box laid out as a row of columns
- Symptom: the new overall verdict in the safety card showed its headline, action list and buttons side by side in narrow columns.
- Cause: a stale `.verdict { display: flex }` rule, left over from the design check's pill (which now uses the id `#verdict`), matched the new class.
- Fix: removed the dead rule; the box uses the class `.overall` (`server/static/style.css`, `app.js`).
- Guard: grep `style.css` for a class name before reusing it; delete CSS when its markup goes.

## 2026-11-30: Scripted edits lost backslashes
- Symptom: Python heredoc edits run through the Bash tool failed to match (or would have written wrong code) wherever the Go source had `\n` inside a string.
- Cause: the shell layer collapsed `\\` to `\`, so the Python search string held a real newline instead of backslash-n.
- Fix: made those edits with the Edit tool.
- Guard: for text containing backslashes, use the Edit tool rather than a scripted replace. Long heredoc scripts also failed on quoting; put scripted edits in a .py file written with the Write tool and run that.

## 2026-11-30: UI buttons needed several clicks
- Symptom: Play/pause and other live controls often ignored a click; the UI felt slow. Measured with real mouse presses: 0 of 6 clicks on Play registered.
- Cause: every simulation frame (30 per second) rewrote the button's `innerHTML`, replacing the icon under the pointer between mouse-down and mouse-up, so the browser dropped the click. The car menu did the same whenever a car started or stopped moving.
- Fix: `setHTML`/`setText` in `server/static/app.js` only touch the DOM when content changes; icons have `pointer-events: none` (`style.css`); car menu text no longer depends on per-frame state.
- Guard: rule in CLAUDE.md (never rewrite clickable DOM every frame). Verified 6 of 6 clicks register and responses take 1–6 ms.

## 2026-11-30: A stuck car stranded a floor's hall call
- Symptom: found in review. A car stuck between floors still "claimed" the hall call it was heading to, so no other car would ever serve that floor.
- Cause: collective control treated any car with a target and a service direction as claiming that call, including cars that can no longer move or serve.
- Fix: `CarView.InService` (false when out of service or `Halted`); `Collective` ignores claims from cars not in service (`sim/dispatch.go`, `sim/sim.go`).
- Guard: `TestStuckAndRelease` checks another car serves the call while one is stuck.

## 2026-11-30: Restart did not clear the what-if list in the browser
- Symptom: found in review. After Restart the server had no actions, but the browser kept the old list, so Save/Replay would have replayed stale what-ifs.
- Cause: `Actions []Action` with `json:",omitempty"` drops an empty slice, so "now empty" was never sent.
- Fix: the field is a pointer (`*[]scenario.Action`), so an empty list is sent as `[]` (`server/live.go`).
- Guard: remember that `omitempty` cannot express "empty" vs "unchanged"; use a pointer when the difference matters.

## 2026-11-30: Imperial inputs used metric limits
- Symptom: found in review. In imperial mode the spinner steps and min/max of floor height, rated load and speed were the metric numbers (e.g. a 10 m limit applied to feet).
- Cause: `min`/`max`/`step` attributes were fixed in metric in the HTML.
- Fix: fields carry SI bounds and convert them per unit system in `renderInputs` (`server/static/app.js`); validation compares against the displayed bounds.
- Guard: any new unit-converted field must declare `si: [min, max, step]`.

## 2026-11-30: Tall buildings hid the lobby
- Symptom: on the 60-floor preset the shaft view opened scrolled away from the lobby, so the cars were off-screen.
- Cause: the canvas scrolled to the bottom once, before later layout changes (more car chips, banners) resized it.
- Fix: the view follows the lobby after every resize unless the user has scrolled away (`followLobby` in `server/static/shafts.js`).
- Guard: checked with the supertall preset in a headless browser.

## 2026-11-30: Phone layout stacked cards in the wrong order
- Symptom: on a phone the results column (design check, live metrics, safety) appeared above the building inputs.
- Cause: CSS specificity. The tablet rule `.col.results { display: grid }` beat the phone rule `.col { display: contents }`, so the results column stayed one block and kept its default order.
- Fix: the phone rule is `.col, .col.results { display: contents }`, and each card gets an explicit `order` (`server/static/style.css`).
- Guard: check phone width (390 px) after any layout change; when overriding a rule inside a media query, match its specificity.

## 2026-11-30: A stuck fault on a parked car stuck it at the floor
- Symptom: `TestStickArmsIdleCar` failed: a car armed to stick "stuck" at exactly 0.00 m instead of between floors.
- Cause: the armed fault fired before the car's position was updated on its first moving tick.
- Fix: check the armed fault after the position update (`sim/elevator.go`).
- Guard: `TestStickArmsIdleCar`.

## 2026-11-30: Evacuation live metrics went blank after five minutes
- Symptom: found in review. Live average and maximum wait use a rolling 5-minute window, but in an evacuation everyone arrives at tick 0, so after five minutes the window would hold nobody.
- Cause: one window definition for two traffic modes.
- Fix: evacuation measures over the whole run (`scenario.LiveMetrics`); the UI labels the window ("whole run" vs "rolling: last 5 min").
- Guard: `TestEvacuationRunFinishes` checks the final live metrics.

## 2026-11-30: Checklist dropped the "assumed car size" flag
- Symptom: `TestKeyVerdicts` failed: items using a defaulted car size didn't say the size was assumed.
- Cause: a `defer` in `evalRule` appended to a local copy of the result after it had already been returned by value.
- Fix: a named result `(it Item)`, so the deferred code modifies what is returned (`compliance/rules.go`).
- Guard: `TestKeyVerdicts` checks `Assumed` is set.

## 2026-11-30: Infinity would have broken the assessment JSON
- Symptom: found in review before shipping. An unfinished evacuation set a fact to `+Inf`, and `encoding/json` refuses to encode `Inf` and `NaN`.
- Cause: using `math.Inf` as a "never finished" marker.
- Fix: use the scenario's time limit (`Minutes100` reports the limit when evacuation doesn't finish) (`compliance/facts.go`).
- Guard: never put `Inf`/`NaN` in a JSON-tagged result; use a finite cap plus a `Complete` flag.

## 2026-11-30: Edited Go files were written as cp1252 with CRLF
- Symptom: `illegal UTF-8 encoding` compile errors and `gofmt -l` listing files after a scripted edit.
- Cause: Python on Windows defaults to the system code page and CRLF line endings when writing text files.
- Fix: scripted edits open files with `encoding="utf-8", newline=""` and write LF.
- Guard: `gofmt -l .` must print nothing before committing (CLAUDE.md commands).
