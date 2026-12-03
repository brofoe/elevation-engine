# ADR-0029: Two ways to get fire service cars, offered with the recommendation

- Status: Accepted
- Date: 2026-12-03
- Amends: ADR-0004 (recommender), ADR-0012 (one-click car choices), ADR-0013/0018 (Compare A/B)
- Requirement: R4 ("compares at least two configurations"), R5 (fire service), and the product's question: how many cars, of what size, and is the design safe and compliant.

## Context

Recommend sizes for traffic alone. For every single-group preset under ASME A17.1 / IBC, the smallest group that meets the targets is 1,250 kg cars (or 1,600 kg cars that are not deep enough for a stretcher). So the first safety check after Recommend says "Not ready": IBC §3007 asks for two fire service access elevators of at least 3,500 lb (1,600 kg) that take a stretcher. The checklist offered one fix, two separate fire service cars, at the cost of two more hoistways.

The other legal way is the one most office towers take: make the group's own cars large stretcher cars and designate two of them. That may need different cars, sized again for the targets. It saves hoistways, and so floor area on every floor. It costs the evacuation: firefighters take two of the passenger cars. Choosing between the two is a real decision about car count and size, and the tool hid it.

## Options considered

1. **Two ways in the recommendation (chosen).** `/api/recommend` returns both ways when the recommended cars can't be the fire service cars, with the hoistways each takes. A panel under the recommendation shows them. Use applies one way. Compare both puts one in each workspace and runs the whole comparison: evacuation, Phase II, standby power, energy and cost, and the checklist. The trade-off stays visible, and the decision is the architect's.
2. **A checklist remedy, "make the group the fire service".** It shows up where the failure is shown. But a remedy changes only the project (car size, separate cars), while this one changes the design, so the recommender would have to move into `compliance`. And one click would hide what the change costs the evacuation.
3. **Recommend picks the fewest hoistways itself.** This is the simplest answer for the user. But it puts a judgement into the recommender that the code doesn't make (separate cars are often preferred for evacuation), and it changes every golden file and the tour.

## Decision

- **Which rules.** The fire service rules are the code's rules that offer the `fireCar` remedy. They are judged on the facts alone, with no simulation (`compliance.GroupFireLoads`), so adding a code needs no Go change. The recommended cars at the typical size, with no separate fire service car, either pass (nothing is offered) or fail.
- **Separate.** The code-minimum fire service cars (`FireCarMinimum`) beside the recommended plan. Hoistways: every car plus the fire service cars.
- **Group.** The recommender runs again, as one group, over the accessible loads whose stretcher shape (`StretcherCar`) passes the fire service rules. The result is the design with the fewest cars that meets the targets, in the stretcher shape. Hoistways: its cars. There is no group way when zoned: a zone's cars don't serve every floor, so the generic check rejects it.
- **The panel** reads only the server's answer. It marks the way in use. Compare both names the workspaces "separate fire service cars" and "stretcher cars as fire service", and opens Compare.

## Consequences

- 20-floor office: 6 × 1,250 kg plus 2 separate cars, 8 hoistways, against 6 × 1,600 kg at 5 m/s, 6 hoistways. Compare (two seeds) shows what that costs:
  - everyone out in 21.8 min instead of 17.0, because two of the six cars are held for firefighters;
  - crews below the fire in 51 s instead of 29 s;
  - on the assumed standby power, no car left for occupants (both standby cars are the fire service cars).
  
  And what it saves:
  - USD 10,000 a year in maintenance;
  - one car out of service no longer drops below the target.
- Every ASME single-group preset gets both ways, and the group way saves 1–2 hoistways. Under EN 81 the typical cars already meet the firefighters lift rules, so nothing is offered. The zoned 60-floor tower gets separate cars only.
- The tour's Recommend step points at the panel. The tour's one-click fix still adds separate fire service cars.
- Hoistway count is a proxy for core area. Machine rooms, pits and the fire service lobby are not modelled.
