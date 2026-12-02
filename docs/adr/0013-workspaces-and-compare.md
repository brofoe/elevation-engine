# ADR-0013: Workspaces A and B, and the comparison

- Status: Accepted
- Date: 2026-12-01
- Follows: ADR-0009 (verdict and report), ADR-0011 (zoning), ADR-0012 (car choices)

## Context

The brief asks for a side-by-side A/B comparison of two designs. Architects decide by comparing: zoning against one group, separate fire service cars against larger group cars, one more car against faster cars. Until now the tool showed one design at a time, so the architect had to remember the numbers from one design while looking at the other.

## Options considered

1. **A pinned snapshot.** Pin the current results as A, edit, and compare with the pinned numbers. Simple, but A can't be edited again, and the live run, code inputs and declarations aren't part of the snapshot.
2. **Two workspaces (chosen).** A and B are each a whole project (building, design, code inputs, declarations, the live run) with what the server returned for it. A switch in the header changes which one the screen edits; Compare checks both and shows them side by side. B starts as a copy of A, because the usual question is "what if I change this?".
3. **Comparison in the browser.** Show the two assessments the UI already has. Rejected: it would put engine logic in JavaScript (which value is better, what counts as noise), and the comparison couldn't be tested in Go or used in a report.

## Decisions

- **`report.Compare(a, b Report) Comparison`** is the comparison. It has:
  - **Rows:** each measure for A and B (SI, with a kind for unit conversion) and which is better. The rows cover the design (zones, cars, separate fire service cars, total hoistway length, the largest load, the fastest speed), the formula, the simulation, the safety scenarios and the checklist counts.
  - **Checklist items** whose status differs.
  - **A plain-language bottom line.**
- **No false winners:**
  - Simulated measures differing by less than the sum of their 95% confidence intervals, and any difference under 0.5%, get no "better" mark.
  - The number of zones, the rated load and the speed are neutral: none is better in itself.
  - When A and B are different buildings, no measure is marked better; the bottom line says why.
- **Hoistway length** sums every car's rise, including separate fire service cars, which serve every floor. It is a rough measure of shaft and core cost that counts the express zones of high-rise cars.
- **`POST /api/compare`** takes `{"a": File, "b": File}` and builds both reports in parallel, using the server's simulation cache. An error names the design ("design B: …").
- **The UI:**
  - A and B switch in the header, with each workspace's name; on phones they sit on a second header row.
  - Switching saves the active workspace (project, results, what-ifs), restores the other and replays its run.
  - Compare opens a full-screen view: both verdicts, the bottom line, the measures table (a tick and a tint on the better value) and the differing checklist items.
  - The view has "Edit A" / "Edit B" and "Make B a copy of A" buttons. Esc or the backdrop closes it.
  - B's color is violet, not the warning orange.

## Findings

- 20-floor office, 6 against 7 cars (ASME): 7 cars are better on 11 measures. One car out, they carry 98.9% of demand instead of 88.1%, which clears both redundancy warnings. Evacuation drops from 17.0 to 14.5 min. The cost is about 218 ft (66 m) more hoistway. Fire recall (33.0 s against 31.9 s) is within simulation noise, so it has no mark.
- 60-floor tower, with and without two separate fire service cars: B clears all 3 problems for about 1,550 ft (472 m) more hoistway.

## Known limitations

- Two workspaces, not N. Workspaces last until the page is reloaded; Save keeps the active one as a file.
- ~~The comparison isn't in the downloadable report yet.~~ Done in ADR-0018: a printable comparison (PDF) and a CSV.
- Live runs aren't shown side by side; each workspace replays its own run when it becomes active.

## Consequences

- Tests: `report.TestCompare` (against itself: no marks, `[]` items, "the same design"; one more car plus fire cars: the expected winners, the stretcher item fixed, the summary; a different building: no marks) and the compare calls in `server.TestAPI`.
