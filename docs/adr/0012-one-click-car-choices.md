# ADR-0012: One-click car choices and checklist remedies

- Status: Accepted
- Date: 2026-12-01
- Follows: ADR-0007 (checklist), ADR-0009 (Code & fire strategy card), ADR-0011 (zoned buildings)

## Context

The checklist's most common failures in a tall building are about which cars serve the fire service and which car takes a stretcher. The 60-floor preset fails three of them. Clearing them meant opening two collapsed sections, ticking "a separate fire service car", and typing a count, a load and three dimensions the architect had to know (IBC asks for 1,588 kg; a stretcher needs a 2,134 mm long side; the car must still meet the accessibility and area limits). The failed item's fix text described the change, but the architect had to make it by hand.

## Options considered

1. **Better help text only.** Cheapest, but the architect still has to type dimensions.
2. **Presets in the UI** (JavaScript tables of stretcher cars and code minimums). Fast, but code data would live in the browser and could disagree with the rules. The architecture keeps engine and code numbers out of JavaScript.
3. **Server-side car options, checked against the rules, plus remedies on failed items (chosen).** The server proposes a stretcher shape and the code-minimum fire service car for the building and code, and keeps on each failed item only the changes that make it pass. The UI shows the choices and applies them in one click.

## Decisions

- **`compliance.CarOptions`** (`Options(project, plan)`, returned by `/api/evaluate` and in the assessment):
  - **Stretcher:** the largest of the standard deep stretcher cars (EN 81-72 1,100 × 2,100 mm and the ISO 4190-1 bed and stretcher cars, UNVERIFIED) that passes every rule of the code that reads only car size, door and area, for the group's smallest rated load. It is nil when none does: under ASME a deep 1,250 kg car is narrower than ADA allows, and a wider one is too large for its load. The UI then says so and points to separate fire service cars.
  - **Fire service car:** the code minimum in a stretcher shape: two 1,600 kg cars, 1,400 × 2,400 mm, under IBC §3007; one 1,000 kg lift, 1,100 × 2,100 mm, under EN 81-72.
- **Remedies are data:** a rule lists the remedies that may fix it (`"remedies": ["stretcherCar", "fireCar"]`, or `typicalCar` for an entered car size that fails). `Assess` applies each one to a copy of the project, rebuilds the facts (no simulation), and keeps it on the item only if the rule then passes. A remedy is never offered when it wouldn't work: the stretcher car isn't offered for EN's firefighters-lift stretcher rule while separate fire cars exist, since that rule reads the fire car.
- **Rules can list alternatives (`or`).** ADA Table 407.4.1 accepts 68 × 51 in with a side door, or 54 × 80 in or 60 × 60 in with any door. The rule only checked the first, so a deep stretcher car (1,400 × 2,400 mm) failed accessibility wrongly. That would have made the stretcher option fail under ASME. The centered-door size (80 × 51 in) is still not checked, because the door position isn't an input.
- **UI:** Car size has Typical / Stretcher / Custom (Stretcher is disabled with the reason when there is none). Fire service cars has The group's cars / Separate cars; choosing Separate fills in the code minimum, and a "Reset to the code minimum" link appears once edited. Failed checklist items and verdict actions show one-click buttons ("Add 2 fire service cars (1,600 kg, stretcher)", "Use stretcher cars", "Use the typical car"). One change often fixes several items, so the verdict offers it once and notes that it also fixes the rest. An up-to-date safety check re-runs at once.

## Findings

- 60-floor preset (ASME): one click on "Add 2 fire service cars" takes the verdict from 3 problems to none (load, every floor, stretcher).
- Under EN, the 1,250 kg group can be stretcher cars (1,200 × 2,300 mm), which clears the stretcher item where national rules ask for one (tested). A zoned EN tower still needs a firefighters lift serving every floor, and the verdict then offers the separate lift.

## Known limitations

- The stretcher shapes are a short standard list, not a free search. A wide car with the stretcher lying across it is not proposed.
- The code-minimum fire service car runs at the group's speed (the high-rise zone's when zoned); a remedy for EN's 60 s travel time (a faster fire car) is not offered.
- Remedies cover car choices only. Capacity failures still point to Recommend.

## Consequences

- The report JSON's verdict actions and checklist items carry `remedies` (ids); the CSV and HTML are unchanged apart from the ADA requirement text.
- Tests: `compliance.TestCarOptions` (shapes per code and load, the code minimum clears every fire service rule under both codes, which remedies are offered, the ADA deep car) and the zoned server test (the offered remedy, applied as the UI does, clears the every-floor failure).
