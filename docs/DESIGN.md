# Elevation Engine design

This is the design document for the handoff. It explains what the tool is for, how each customer requirement is met and where the evidence is, how the system is built and why, and how it was built and tested. The decisions behind it are the 30 records in [docs/adr](adr). The assumptions and the code rules are in [ASSUMPTIONS.md](ASSUMPTIONS.md).

## 1. The product

An architect firm designing a high-rise needs to decide how many elevator cars the building needs, of what size and speed, and whether that design is safe and compliant. Elevation Engine answers that in one screen:

- It recommends a design from the textbook up-peak formulas.
- It checks the design by simulation.
- It runs the safety scenarios a fire engineer asks about.
- It checks a code checklist.
- It gives **one verdict** with the actions to take.

The verdict and the printed report are for the architect and the code official. The tool never presents itself as certification: every clause is marked UNVERIFIED, and every printed page carries a "not a compliance certification" stamp.

**The rule for every feature (ADR-0003, ADR-0006):** does it change what an architect can conclude about safety, compliance or capacity? Architect-facing output (recommendation, report, checklist) wins over visuals, dispatch sophistication and physics fidelity.

## 2. Requirements and where they are met

| Requirement | How it is met | Evidence |
|---|---|---|
| **R1 Code.** ASME A17.1 and IBC; configurable so another code can be swapped in; no certification claim. | ASME A17.1/IBC is the default code family. A code family is one JSON rules file whose header holds everything code-specific, so Go and JS never branch on a code. EN 81/ISO 8100 is the second family and proves the swap. A third is added with no Go change ([ADDING-A-CODE.md](ADDING-A-CODE.md)). Every item is `verified: false`, and every document is stamped "Screening aid, not a compliance certification". | ADR-0007, 0023; `TestRuleFilesAreWellFormed`, `TestRulesRefuseUnknownKeysAndCodes`, `TestEvaluateStatuses` |
| **R2 Traffic.** Size for morning up-peak, but model lunch and two-way; wait, travel time and peak throughput. | Sizing uses up-peak (CIBSE Guide D / Barney round trip with S-curve flight times), validated by Monte Carlo simulation. Every design is also simulated under the lunch peak and mid-day two-way traffic, reporting average and 95th-percentile wait, average travel (arrival to alighting) and people carried per 5 minutes. These are also live run modes. | ADR-0004, 0005, 0024; `TestTrafficProfiles`, `TestTwoWayTrips`, the report goldens |
| **R3 Deliverables.** A PDF report for the code official and a spreadsheet with the underlying numbers; energy use and operating cost. | The printable report (PDF via the browser) has a drawing-sheet title block, the verdict, capacity, traffic, safety, energy and the checklist. The Excel workbook (standard library, no dependency) has a sheet per part and every simulated run; CSV and JSON too. Units are metric or imperial. Energy comes from each simulated trip's physics, scaled to a year and priced with a tariff and maintenance. | ADR-0009, 0022, 0025; `TestReportGolden`, `TestWorkbook`, `TestHopConservesEnergy` |
| **R4 Done means.** A working, configurable simulator that compares at least two configurations (6 cars vs 8); a short doc of assumptions and modelled code rules. | Workspaces A and B, and "B is A with N cars" in one click. The comparison marks the better design only beyond simulation noise and lists the checklist items that differ. It is also a printable and CSV document. [ASSUMPTIONS.md](ASSUMPTIONS.md) lists every assumption; its rules table is generated from the rule files and locked by a test. The app shows it beside the report in the Report tab, printed with the same title block. | ADR-0013, 0018, 0021, 0030; `TestCompareGolden`, `TestAssumptionsDocListsTheRules`, `TestAssumptionsHTML` |
| **R5 Safety.** Fire recall with Phase II, power loss on standby power, evacuation by elevator; all three matter equally. | Each shows what our scenario email promised: simulated after up-peak, measured in the report and Compare, checked by a cited rule, and run live in one click with the same setup. **Fire recall:** every car recalled, people left at landings, then firefighters take the fire service cars (two under IBC) to the floor below the fire. **Power loss:** standby power lowers the cars in turn, then runs limited service; every supply is simulated, with its kW, the longest time trapped and the service it gives, which sizes the standby power. **Evacuation:** the fire floor and the floors near it first, two cars held for firefighters, 50%, 90% and 100% out against the target, on a chart. A missed target fails the design, also on standby power. Live, the recall and the power loss show these figures as they are reached and end with Reset fire alarm or Restore power. | ADR-0007, 0009, 0026, 0027, 0032; `TestFireRecallCompletes`, `TestFirefighterService`, `TestFireFloorFirst`, `TestPowerLoss`, `TestStandbyPowerRules`, `TestPowerLossAndPhaseIIReplay`, `TestEmergencyEndsAndReplays`, `TestEvacuationRunFinishes` |

The brief's other items and their state are tracked in [ROADMAP.md](ROADMAP.md). Dispatch comparison and physics beyond S-curve motion and energy are below the cut line, as the brief allows.

## 3. Tool choices

| Choice | Why |
|---|---|
| **Go, one binary** (required) | The engine, Monte Carlo runs, server, report and slide store compile into one executable that runs offline. Goroutines parallelize the seeds; results are stored by seed index, so output stays deterministic. |
| **Standard library first** | HTTP, JSON, templates, PNG tiles and the Excel workbook (`archive/zip` + XML) use only the standard library. |
| **Two dependencies** | `github.com/coder/websocket` streams the live run (small, maintained, origin checks by default; ADR-0008). `modernc.org/sqlite` is a pure-Go SQLite for captured runs (no cgo, so it still cross-compiles; ADR-0017). |
| **Plain HTML/CSS/JS, no build step** | The UI is a thin layer embedded with `go:embed`. It converts units for display but never computes an engine number: every number comes from the event log or a Go result (ADR-0008). |
| **Vendored three.js and OpenSeadragon** | Used for the 3D view and the slide viewer. Vendored unmodified, with tests that check the files, so the app works offline (ADR-0015, ADR-0017). |
| **Browser print for PDF** | The report is HTML with print CSS, a title block and page footers. A server-side PDF library would add weight for no better result (ADR-0009, ADR-0022). |
| **Rules as data** | Code rules are JSON that compare named facts with limits. The rule evaluator is about 400 lines of Go, and a new code family is a file, not a code change (ADR-0007, ADR-0023). |
| **No WASM** | Monte Carlo runs on the server across cores; the browser only renders. |

## 4. Architecture

```
            scenario.File (the project: building, design, targets, code answers, energy inputs, run + what-ifs)
                 │
                 ▼
 design ──► Plan (zones) ──► study ──────────────► compliance ──► report
 formulas,       │          Monte Carlo validation,  facts + JSON     verdict, actions,
 recommender     │          safety scenarios         rules → items    HTML / CSV / XLSX / JSON,
                 │          (seeds in parallel)                       Compare
                 │              │
                 │              ▼
                 │             sim ◄── metrics, energy (read the event log)
                 │              ▲
                 ▼              │
            scenario.Player ────┘  (live run: one sim per zone, what-ifs by tick, exact replay)
                 │
   server: HTTP JSON API, WebSocket live sessions, embedded UI, slides (slide + store)
```

- **`sim`, the engine.**
  - Time: a fixed 100 ms tick kept as integer ticks, with randomness only from a seeded PCG, so the same inputs and seed give identical output.
  - Motion: each hop is a jerk-limited S-curve, evaluated in closed form.
  - The car state machine: Idle → Moving → doors opening, open, closing.
  - Collective control runs behind a `Dispatcher` interface; an evacuation dispatcher clears the upper floors first.
  - The event log is the record of a run: metrics, energy, replay and slides read it, never car state.
  - What-ifs: out of service, stuck, fire recall, Phase II firefighter service, and power failure with standby power.
- **`design`** computes the up-peak round trip, interval, handling capacity and waits. The recommender sweeps car count × rated load × speed (up to 8 cars a group) and ranks passing designs by fewest cars, then smallest, then slowest. Buildings one group can't serve are split into up to 4 zones by dynamic programming (ADR-0011). Analysis and simulation share one motion model and one set of door timings.
- **`study`**:
  - validates a design over many seeds and reports means with 95% confidence intervals;
  - runs the safety scenarios and the lunch and two-way traffic;
  - combines zones for the building.
- **`compliance`** turns a design, its simulated safety results and the architect's declarations into facts. The rules give pass, fail, needs-input, not-applicable or an advisory warning, each with a plain-language fix, and often a one-click remedy (ADR-0012). Declarations are tri-state: not answering is never "no".
- **`report`** builds one verdict and the action list, then writes HTML, CSV, XLSX and JSON in the chosen units, plus the A/B comparison and the assumptions as a printed page.
- **`scenario`** is the project file and the deterministic `Player`. What-ifs are recorded by tick, so a saved project replays the run exactly.
- **`slide`** and **`store`** capture a run as an immutable "slide": accession number, SHA-256, a tile pyramid viewed in OpenSeadragon, probes and notes (ADR-0017, ADR-0020). It mirrors how a pathology image system handles scans.
- **`server`** serves the API, one goroutine per live session, and the embedded UI. It caches simulations by design, so answering a code question re-checks the checklist instantly.

Only `main`, `server` and `store` do I/O; `report` and `slide` write to a passed `io.Writer`.

## 5. Modelling choices that matter for a verdict

- **The verdict uses the simulation, not the formula.** Simulated round trips run about 13% above the formula, mainly from minimum door dwell (ADR-0005). The formula recommends; the simulation decides.
- **Advisories never fail a design.** Redundancy (one car out) is good practice, not code: it warns, and the owner can accept it (ADR-0010). Evacuation is judged with the fire service cars held for firefighters, with full power and on standby power, against the target the fire engineer agrees: all three scenarios matter equally (ADR-0027).
- **Assumed values are labelled.** A car size not entered is assumed from ISO 4190-1 typical sizes. Standby cars not declared are assumed to be the fire service cars of the group. Each is marked "assumed" in the UI and the report.
- **The energy estimate is information for the owner,** never part of the verdict (ADR-0025).
- Everything numeric that isn't measured is a typical value written down in [ASSUMPTIONS.md](ASSUMPTIONS.md) and marked UNVERIFIED.

## 6. How it was built (SDLC)

- **Thin end to end first** (ADR-0001). Each step left the product usable and demoable: engine → sizing → simulation validation → safety and compliance → report → UI → zoning → compare → customer requirements R1–R5.
- **A decision record for every real choice.** 33 ADRs, each with the options considered and the one chosen. Recent ones compare at least three genuinely different approaches.
- **A fix log** ([FIXES.md](FIXES.md)). Each entry gives the symptom, cause, fix and the guard that stops a repeat. Its lessons are condensed into the project instructions, for example: never rewrite a clickable element every frame; a nil slice encodes as `null`; a needs-input fix must only ask for declarable facts.
- **Tests sized to the risk** (103 test functions):
  - **unit tests** on each package's main path and its safety-critical edges;
  - **determinism tests**: the same seed replays identically, a saved run with what-ifs replays exactly, and a captured slide hashes the same twice;
  - **golden files** lock the architect-facing output: `size`, `validate` and `check` text, and the report's HTML, CSV, workbook and verdict;
  - **generated documentation** (the rules table) is checked by a test.
- **Before every commit:** `go vet ./...`, `gofmt -l .` (empty) and `go test ./...`. Commits are split by part: engine, scenarios, report, UI, docs.
- **UI changes are checked in a real browser with real mouse clicks**, at 1500 px and at 390 px (phone, in an iframe), in both themes, with the console read for errors. Several bugs were caught only this way and logged.

## 7. Adapting to change

- **Reprioritized when the product drifted** (ADR-0003, ADR-0006). The first steps went deep on formula accuracy and tick timing. The plan was reordered around what an architect concludes (safety, compliance, capacity), and precision work was cut unless it could flip a verdict.
- **Zoning when a preset couldn't be served** (ADR-0011). The 60-floor preset had no single-group answer, so the recommender learned to split the building into zones instead of returning "nothing passes".
- **The customer's requirements R1–R5 drove the final iterations.**
  - Every task was traced to one of them; anything else was deferred.
  - "Configurable code" became code families as data (ADR-0023).
  - "Lunch and two-way" became simulated traffic profiles (ADR-0024).
  - "Energy and operating cost" became a per-trip physics estimate (ADR-0025).
  - "All three safety scenarios matter equally" brought Phase II and power loss up to the level of recall and evacuation (ADR-0026).
  - Our own description of the scenarios (email 3) became the acceptance test: a fire floor, two cars to the floor below it, two cars held in the evacuation, 50/90/100% against the target, limited service and the standby power in kW (ADR-0027). The gaps were listed against the email first, then closed.
- **Risks and their mitigations:**
  - **Code text not verified:** every clause is marked UNVERIFIED, and every document is stamped.
  - **Formula optimism:** the simulation decides the verdict.
  - **Nondeterminism:** a seeded RNG, integer ticks, and golden and replay tests.
  - **UI timing bugs:** real-click browser tests and the fix log.

## 8. Limits and what's next

The known limits are listed per area in [ASSUMPTIONS.md](ASSUMPTIONS.md) and in each ADR's consequences. The main ones:

- no down-peak;
- collective control only (no destination dispatch or comparison);
- no firefighters' response time or smoke spread;
- standby power is the cars' peak demand only (no starting current, other loads or load shedding);
- no door, sensor or overload faults;
- no stair evacuation.

[ROADMAP.md](ROADMAP.md) ranks what to build next.

## 9. Decision records

| ADR | Decision |
|---|---|
| [0001](adr/0001-build-order-thin-end-to-end.md) | Build a thin end-to-end slice first |
| [0002](adr/0002-ui-delivery-go-server-websocket.md) | The UI is served by Go and streamed over WebSocket |
| [0003](adr/0003-architect-product-first.md) | Architect product first: reorder the plan |
| [0004](adr/0004-analytical-sizing-method.md) | Up-peak formulas with S-curve flight times and an exhaustive search |
| [0005](adr/0005-passengers-dispatch-and-validation.md) | Passengers, the dispatcher interface, door dwell and simulation validation |
| [0006](adr/0006-focus-on-safety-and-compliance.md) | Focus on safety and compliance over detail |
| [0007](adr/0007-safety-and-compliance-core.md) | A data-driven checklist and three safety simulations |
| [0008](adr/0008-web-ui-sandbox.md) | The web UI as a sandbox |
| [0009](adr/0009-decisive-ui-report-and-evacuation-dispatch.md) | One verdict, the architect report and evacuation dispatch |
| [0010](adr/0010-checklist-audit-advisories-and-firefighter-evacuation.md) | Checklist audit, advisories and the firefighter evacuation |
| [0011](adr/0011-zoned-buildings.md) | Zoned buildings |
| [0012](adr/0012-one-click-car-choices.md) | One-click car choices and checklist remedies |
| [0013](adr/0013-workspaces-and-compare.md) | Workspaces A and B, and the comparison |
| [0014](adr/0014-tabs-and-architectural-style.md) | Tabs and the presentation style |
| [0015](adr/0015-threejs-for-the-3d-view.md) | three.js for the 3D view, vendored |
| [0016](adr/0016-3d-view-of-the-live-run.md) | The 3D view of the live run |
| [0017](adr/0017-runs-as-slides.md) | Captured runs as slides, a slide store and the Inspector |
| [0018](adr/0018-quick-comparison-and-comparison-documents.md) | One-click car-count comparison, and comparison documents |
| [0019](adr/0019-blueprint-style.md) | The blueprint style |
| [0020](adr/0020-slide-panels-and-key.md) | Slides as three panels with a key |
| [0021](adr/0021-assumptions-doc-and-generated-rules.md) | The assumptions document and its generated rules table |
| [0022](adr/0022-title-block-and-workbook.md) | A title block on printed documents, and the Excel workbook |
| [0023](adr/0023-code-families-as-data.md) | Code families as data |
| [0024](adr/0024-lunch-and-two-way-traffic.md) | Lunch and two-way traffic |
| [0025](adr/0025-energy-and-operating-cost.md) | Energy use and operating cost |
| [0026](adr/0026-phase-ii-and-power-loss.md) | Phase II firefighter service and power loss on standby power |
| [0027](adr/0027-the-safety-scenarios-as-promised.md) | The safety scenarios as our email promised: fire floor, fire cars held, standby power sized in kW |
| [0028](adr/0028-guided-tour.md) | A guided tour that drives the app, offered on the first visit |
| [0029](adr/0029-two-ways-to-get-fire-service-cars.md) | Two ways to get fire service cars, offered with the recommendation |
| [0030](adr/0030-the-assumptions-in-the-app.md) | The assumptions document in the app, as a printed page |
| [0031](adr/0031-a-compact-workspace.md) | A compact workspace: folding cards, sliding panels and a check bar |
| [0032](adr/0032-ending-an-emergency.md) | Ending an emergency in the live run, with its figures |
| [0033](adr/0033-car-type-and-chosen-fire-service-cars.md) | Car type and the fire service cars, chosen where the cars are |
