# ADR-0009: A decisive UI: checklist inputs, one verdict, the architect report and evacuation dispatch

- Status: Accepted
- Date: 2026-11-30
- Implements: step 5 (architect report) and the next round of step 6; closes three items from CLAUDE.md "Deferred" (UI declaration toggles and the ASME/EN switch, the Report output, an evacuation dispatcher)

## Context

After the first UI round (ADR-0008), using the tool showed it couldn't give an architect a verdict. The checklist was read-only, so 7–8 items stayed at "needs input". There was no code switch and no way to enter the real car size or a separate fire service car. The results existed as separate panels with no combined report. And evacuation used ordinary collective control, which empties the lowest floors first.

## Decisions

1. **Declarations are tri-state: Not declared / Yes / No.** A two-state toggle would turn "not answered yet" into "No", which reports Fail where the truth is "needs input". Only a declared fact enters `compliance.Project.Declared`.
2. **The questions come from the rules.** `compliance.Declarable(code)` lists the declared facts the code's rule files (plus guidance) read, in rule order, and `GET /api/catalog` serves them with short labels (`FactInfo.Short`). So ASME shows 9 questions and EN 8, and a new rule's question appears without UI changes. Each needs-input item carries `Needs` (the fact names), which the UI turns into "answer" buttons that open the right control.
3. **Progressive disclosure:** a "Code & fire strategy" card in the inputs column. The code switch and an "n/m declared" count stay visible. Declarations, the car size and the separate fire service car are collapsed. Blank car size fields show the ISO 4190-1 typical size the checklist assumes (sent by `/api/evaluate` as `typicalCar`, so the JS computes nothing).
4. **Server-side simulation cache.** Safety scenarios and the Monte Carlo validation depend only on the design and the targets, never on the code, declarations or car size, and they are deterministic. The server caches them by design (bounded, cleared when full). After the first safety check, every declaration change re-checks the checklist in milliseconds.
5. **One verdict, computed once.** `report.Build` derives the verdict and an action list (fixes first, then questions):
   - **Not ready** if the formula, the simulation at the target demand or any checklist item fails.
   - **Open questions** if nothing fails but answers are missing.
   - **Ready for review** otherwise.

   No status says "compliant". The safety check now also runs the validation (about 2 s more the first time), so the UI and the report show the same verdict.
6. **Architect report.** The new pure package `report` serves three formats from `POST /api/report?format=…&units=…`:
   - **JSON** in SI.
   - **CSV**, one flat row per result, in the units shown (the brief: the unit toggle affects display and exports).
   - **Printable HTML** (`html/template`): the browser's Print → Save as PDF produces the PDF, as the product owner chose over a Go PDF library. That adds no dependency, and screen and paper share one layout.

   The report covers the design, not an exploratory live run. Golden files lock the CSV (metric/ASME and imperial/EN), the verdict JSON and the HTML.
7. **Evacuation dispatcher** (`sim.Evacuation{FireFloor}`).
   - **Cars with riders** behave as under collective control: they sweep down, pick up while they have room, and skip floors when full.
   - **An empty car** goes to the highest-risk waiting floor not yet covered: the fire floor, then the floors above it from the bottom up, then the rest from the top down (top-down when there is no fire floor). A floor counts as covered once the spare room of cars heading there covers everyone waiting, so a crowded floor draws several cars.
   - **What the checklist judges:** the evacuation-time rule judges this dispatcher, as the product owner chose. A building relying on elevator evacuation would specify occupant evacuation operation, not plain collective control. `Safety.EvacuationCollective` keeps the collective result for comparison.
   - **Live view:** evacuation runs take a "Upper floors first / Collective" switch. `Run.Dispatch` is saved in the project file; empty means collective, so files saved earlier replay unchanged.

## Findings

- **The recommended 20-floor design is marginal in simulation.** With 10 seeds the group carries 142.4 of 144 people per 5 minutes (needs 141.1), so it passes narrowly. With 3 short seeds it fails. That is the formula's known optimism (minimum door dwell, ADR-0005) now showing up in the verdict. The verdict uses the simulation on purpose: it's the more realistic number.
- **The evacuation dispatcher changes who waits, not how long evacuation takes.** In the 20-floor office (1,200 people, 6 cars) the top floor is out in 1.7 min instead of 17.4. The total time is 17.0 vs 17.4 min, but half the occupants are out later (9.9 vs 7.4 min): cars spend their first trips on the long runs from the top. The longest wait barely changes; it moves from the top floors to the lowest, safest ones. For a 30-floor building the top floor is out at 1.7 vs 18.2 min.

## Known limitations (recorded, not fixed; none flips a current verdict)

- The fire floor can be set only in the engine (`sim.Evacuation.FireFloor`, tested). The UI and the safety scenario use top-down, which is the worst case for the upper floors.
- No floor-by-floor zoning, announcements, or fire-floor changes during the run (full occupant evacuation operation, ASME A17.1 §2.27.11 / IBC §3008, UNVERIFIED).
- Declarations persist across a code switch; facts the new code doesn't read are kept in the file but ignored.
- The printable report relies on the browser's print dialog; there is no server-side PDF file.
- Checklist text in CSV and HTML stays as written in the rules (mostly metric with imperial in brackets), whatever the unit toggle.

## Consequences

- An architect can go from preset to a verdict, answer the checklist's questions in place, and hand over a report (PDF, CSV or JSON) without the CLI.
- `report` is the third consumer of `compliance.Assessment` and `study.Validation`. `check` prints both evacuation strategies.
- Golden files: `testdata/check_*` changed (the evacuation lines). New report goldens in `report/testdata` (`go test ./report -update`).
