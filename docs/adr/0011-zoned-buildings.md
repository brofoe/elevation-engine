# ADR-0011: Zoned buildings

- Status: Accepted
- Date: 2026-11-30
- Follows: ADR-0004 (sizing), ADR-0007 (checklist), ADR-0009 (verdict), ADR-0010 (advisories)

## Context

The tallest preset (60 floors, 3,540 people) never got a verdict. No single group of up to 8 cars meets the targets: the best one, 8 × 1,600 kg at 6 m/s, carries 4% of the population per 5 minutes against 12%. The tool said "split into zones" and stopped. Tall buildings are where an architect most needs the tool, and zoning is the decision that shapes their core: how many groups, where the splits fall, and how many shafts run up each part of the building.

## Options considered

How to model zones:

1. **Formula only.** Size each zone with the up-peak formulas. Rejected: since ADR-0009 the verdict rests on simulation, and safety (evacuation, recall) is simulated.
2. **Groups inside one engine.** Each car belongs to a group with its own floors, dispatch and lobby queue, in one simulation. This is needed for lobby crowding, sky-lobby transfers and destination dispatch across groups, none of which the model has. It means reworking cars, dispatch, the view and metrics.
3. **Composition (chosen).** A zone is a group serving the lobby and a band of floors; the cars pass the floors below in an express zone. Zones share only the lobby, which the model treats as unlimited, so simulating each zone separately and combining the results is exact for this model. The engine needs one field (`Config.LowestServed`); everything else is composition in `design`, `study`, `scenario` and `server`. If the lobby ever becomes a modeled constraint, option 2 is the path.

How to recommend a plan (each version tried on every preset):

1. **Per zone, as Recommend ranks a single group** (fewest cars, then smallest car, then slowest speed), with dynamic programming over the split floors. It found plans, but not credible ones: a 14-floor low-rise zone of 630 kg cars at 6 m/s next to 1,600 kg cars elsewhere, because a small car made fast passes the capacity target with fewer cars.
2. **Slowest speed before smallest car.** Fixed that case, but put tall rises on slow cars (a 40-floor tower at 2.5 m/s).
3. **One passenger car size for the building, speed chosen per zone (chosen).** This is common practice (one car type to buy, maintain and draw), and it keeps the checklist's single car size valid for every zone. For each rated load, the best plan for each zone count is found by DP; across loads the plan with the fewest cars, then the least hoistway, wins, with the smallest car winning ties. The 60-floor preset gets 2–20 / 21–40 / 41–60, 6, 7 and 8 × 1,250 kg at 3.5, 6 and 6 m/s: balanced and conventional. For a single group the result is identical to Recommend's on every preset (tested).

The search first took 1.5 s for the 60-floor preset. Memoizing the stop formulas and running the five loads in parallel brought it to 0.48 s. Computing the fewest cars directly from the round trip (which doesn't depend on the car count) brought it to 0.08 s with the same answers, fast enough for the Recommend button.

How many zones to recommend: **the fewest that pass.** More zones can save cars (and core area on the upper floors), but each adds a group, a lobby bank and more shafts at the base, so consultants zone only when needed. The Recommend panel's comparison table shows the best plan for every zone count, so the architect can pick another.

## Decisions

- **Engine:** `sim.Config.LowestServed`. Up-peak trips only go to served floors, dispatch may only stop at them, and a car released in an express zone levels to the nearer served floor.
- **Design:** `UpPeak` handles an express zone: the first hop and the run back cross it, the classic RTT gains 2·E·tv, and every rider sits through the express run (ATT). `design.Zone`, `ZoneInputs`, `EvaluatePlan` (a `Plan` of zones; a single group is one zone), `RecommendZones` (1–4 zones, at least 4 floors per zone). People per zone follow the evacuation's per-floor split.
- **Simulation and safety:** `study.ValidatePlan` and `study.PlanSafety` simulate every zone. The evacuation pools everyone (all zones evacuate at once), the recall waits for the last car of any zone, and one car out reports the worst zone, with each zone's own results in `Safety.Zones`. Firefighters take cars in the zone with the fire, so `EvacuatePlanReserving` tries every zone and keeps the slowest.
- **Checklist:** each fact takes the zone that is worst for the rules reading it (longest interval, smallest car, worst area ratio), and the finding names that zone when zones differ ("interval (High-rise zone)"). Two rules zoning brings in:
  - **Fire service elevators must serve every floor** (IBC §3007.1; EN 81-72 and national rules). A zoned group's cars don't, so a zoned building needs separate fire service cars, or the authority's agreement to zone-by-zone fire service. The old load rule's text promised "serves every floor" without checking it; it now has its own rule.
  - **Express hoistways longer than 11 m between landing doors need emergency doors** (A17.1 §2.11.1.2, EN 81-20 §5.2.3.1). Declared.
- **Recommendation respects accessibility:** the recommender only offers rated loads whose typical car passes the code's car-size and door rules (`compliance.AccessibleLoads`, read from the rule data). Under ASME that is 1,250 and 1,600 kg; the typical 1,000 kg car is narrower than the ADA side-door minimum. ADR-0010 had recorded this for the hotel preset without fixing it.
- **Relevant questions:** `/api/evaluate` lists the declarations that apply to the building (`compliance.Relevant`: rules whose height or layout triggers hold). The UI puts the rest under "Not needed for this building", so a single group isn't asked about express hoistways.
- **Project file:** `design.zones` (lowest first; the last zone's `top` is 0, meaning the top floor); without it the file is one group, so old files load and replay unchanged. The live player runs one simulation per zone in step (zone *i* uses seed + *i*, so a single group replays as before), with cars numbered across zones.
- **UI:** a Zones switch (1–4) fills the best plan for that count; a zone list selects which zone the car inputs edit; the zone's top floor is editable. The design check shows each zone, and the shaft view draws each zone's shafts to its top floor with the express zone hatched. Car chips are grouped by zone (L1, M3, H8, or M1-2 with four zones) and go compact above 10 cars. The safety text and the report (JSON, CSV, HTML) give each zone and the building totals.

## Findings

- **60-floor office (ASME):** one group fails; 2 zones fail (16 cars); **3 zones pass with 21 cars**; 4 zones pass with 23. Simulated, every zone meets the targets, with intervals of 27.5, 28.5 and 27.8 s. Evacuating all 3,540 people takes 22.0 min (by zone: low-rise 16.6, mid-rise 19.3, high-rise 22.0). It takes 28.3 min if firefighters take two cars of the worst zone. Every car is back at the lobby 63 s after the alarm on average (worst 82 s).
- **The verdict shows what zoning costs in the code.** With the group's cars as fire service elevators, three items fail: the cars are under 1,588 kg, no car serves every floor, and none takes a stretcher. Two separate 1,600 kg, 1,400 × 2,400 mm fire service cars clear all three. That is the usual answer in a zoned tower, and the tool now leads the architect to it.
- **30 floors, 1,800 people:** one group can't meet the targets; 2 zones of 5 × 1,250 kg can.
- **Zoning a building one group can serve costs cars:** the 20-floor office needs 6 cars as one group, 8 in 2 zones and 11 in 3.

## Known limitations (recorded, not fixed)

- No sky lobbies: up to 4 zones served from the main lobby. Taller buildings get the closest plan and a note.
- The lobby is unlimited, each zone has its own queue, and the shared lobby crowding of a real zoned building is not modeled.
- One entered car size applies to every zone; blank sizes are typical for each zone's load. The recommender uses one load for the building, but zones can be edited to differ.
- Separate fire service cars are taken to serve every floor and to be in their own hoistway.
- The every-floor rule reads IBC §3007.1 conservatively. Some authorities accept fire service elevators zone by zone; the fix says to ask.
- The recommender minimizes cars, then hoistway length, not cost. Comparison plans for more zones can have very small zones.

## Consequences

- Every preset now ends in a verdict, including the supertall one.
- A single group behaves exactly as before. The `size`, `validate` and report golden files show this, changing only where the new rules apply. The `check` golden for 30 floors now shows a 2-zone design, which is what that building needs.
- Main tests: `sim.TestExpressZone`, `design.TestExpressZone`, `TestZoneInputs`, `TestRecommendZones`, `study.TestPlanSafety`, `scenario.TestZonedRun`, `server.TestZonedBuilding`, `compliance.TestAccessibleLoads`, `report.TestSameQuestionOnce`.
