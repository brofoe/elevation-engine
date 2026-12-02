# ADR-0018: One-click car-count comparison, and the comparison as documents

- Status: Accepted
- Date: 2026-12-01
- Follows: ADR-0013 (workspaces and Compare)
- Requirement: R4, "a working, configurable simulator that compares at least two configurations (for example, 6 cars vs. 8)"

## Context

Compare A/B (ADR-0013) could already compare any two designs, but getting "6 cars vs. 8" took several steps: start B, switch to it, change the count, come back. The comparison was also only on screen: the architect couldn't hand it to the design team as a PDF or a spreadsheet.

## Options considered

The one-click variant:

1. **B is a copy of A with N cars (chosen).** It reuses the workspaces and `POST /api/compare`, keeps the car size and speed, so only the count changes, and B stays editable afterwards.
2. A server sweep over several car counts (6, 7, 8) in one table. Rejected: a new data shape and UI, it repeats the formula's car-count table on the Simulate tab, and it simulates every count at once.
3. A "compare" action on each row of the car-count table. Rejected: each row is the formula's best design for that count, so the car size and speed change too, and the question "what do two more of the same cars buy?" gets lost.

The comparison in the report:

1. **A separate comparison document (chosen):** `POST /api/compare?format=html|csv&units=metric|imperial`. The code official's report stays about one design, and the comparison is its own document with golden files.
2. An appendix in A's report. Rejected: it would put an alternative design into the report for the code official, and the report request would need two projects.
3. Printing the Compare tab with print CSS. Rejected: no CSV, and it couldn't be golden-tested.

## Decisions

- **Quick comparison** at the top of the Compare tab: "B is A with [N] cars" (plus "in the [zone]" for a zoned building) and Compare.
  - It suggests two more cars than A, up to the 8-car group limit, and resets the suggestion when A's design changes.
  - B gets A's project with only the count changed. A's what-ifs are dropped, since their car numbers may not exist in B. B is named, for example, "20-floor office, 8 cars".
  - A stays the active workspace, so it's one click from the Compare tab.
- **Comparison documents** come from `report.CompareHTML` and `report.CompareCSV`, which only format `report.Compare`'s numbers in the units chosen.
  - The page has the two designs with their verdicts, the bottom line, the measures with the better one ticked, the checklist items that differ, and the disclaimer.
  - The CSV has the same in rows (`section, item, A, B, unit, better, note`).
  - The Compare tab has Print / PDF (the page opens in a new tab) and CSV buttons.
- **Shared printed style:** the report and the comparison share one style (`report/common.tmpl`), so both printed documents look the same, and the title block can change in one place.
- `Side.CodeName` names the code family each side was checked against.

## Findings

20-floor office, 6 against 8 cars of 1,250 kg at 3.5 m/s (ASME, test options):
- 8 cars are better on 11 measures. The simulated interval drops from 25.4 to 14.7 s and the average wait from 28.6 to 9.8 s. With one car out, 8 cars carry 98.5% of demand against 84.1%, which clears both redundancy warnings. Evacuation drops from 17.0 to 12.9 min.
- The cost is 2 cars and 133 m (436 ft) more hoistway.

## Known limitations

- The quick comparison only changes the car count. Other variants (car size, speed, zoning) still go through "Start B as a copy of A".
- Only one zone at a time changes in a zoned building.
- The PDF comes from the browser's Print → Save as PDF, as for the report (ADR-0009).

## Consequences

- Tests:
  - `report.TestCompareGolden` locks the 6 vs 8 CSV (metric) and the page (imperial): `report/testdata/office20_6v8_*`.
  - `server.TestAPI` downloads the comparison as CSV in imperial units.
