# ADR-0007: Safety and compliance core — data-driven checklist plus three safety simulations

- Status: Accepted
- Date: 2026-11-30
- Implements: step 4 of the plan (ADR-0006)

## Context

An architect judges a high-rise elevator system "safe and compliant" by asking five questions. Can firefighters use the elevators (car size, speed, lobby, power)? Do cars recall safely on a fire alarm? Can wheelchair users and an ambulance stretcher be carried? How long would evacuation by elevator take? Does service survive one car being out? Steps 1–3 answered none of these.

## What the architect needs, mapped to features

All clause references are from memory and **UNVERIFIED**. Where the sub-clause number is uncertain, the rule cites the standard and a topic instead of a guessed number.

| Item | ASME A17.1 / IBC | EN 81 / ISO 8100 | Architect inputs | Evaluated by | Output |
|---|---|---|---|---|---|
| Fire service access / firefighters lift | IBC §3007.1–.2, §3007.6 (>120 ft / 36.6 m: ≥2 cars ≥1,588 kg, lobby) | EN 81-72 (≥630 kg, 1,100×1,400, door ≥800, 60 s to furthest floor); trigger from national regs (UK 18 m) | fire service car (or the group's cars), lobby declared | Rule; 60 s travel time computed with the S-curve model | pass/fail with car size, load, travel time |
| Phase I recall / Phase II | A17.1 §2.27.3, IBC §3003.2, detectors §907.3.3 | EN 81-73, EN 81-72 | operation and detection declared | Rule + **simulation** | time until every car is recalled, riders returned, people left at landings |
| Occupant evacuation | IBC §403.5.2/§403.6.2 (>420 ft / 128 m: extra stair or OEE), §3008 | CEN/TS 81-76, national regs | extra stair / OEE declared, evacuation target | Rule + **simulation** | time to evacuate 50 / 90 / 100% by elevator vs target |
| Standby power | IBC §403.4.8, §3003.1, §3007.8; A17.1 §2.27.2 | EN 81-72 secondary supply | declared | Rule | needs-input until declared |
| Accessibility | ICC A117.1 §407.4.1 (68×51 in), §407.3.6 (36 in door), controls | EN 81-70 Type 2 (1,100×1,400), 800 mm door, controls | car size (defaulted from rated load), controls declared | Rule | pass/fail, flags assumed sizes |
| Stretcher car | IBC §3002.4 (≥4 stories, 24×84 in) | EN 81-72 1,100×2,100 where national rules require | fire service car size | Rule | pass/fail |
| Lobbies / hoistway | IBC §3006.2–.3 | EN 81-58 landing doors, national regs | declared | Rule | needs-input until declared |
| Redundancy | design guidance | design guidance | none | **Simulation** (N−1 cars at target demand) | interval and share of demand carried |

## Options considered

1. **Hard-coded Go checks per rule.** Quick, but every jurisdiction change is a code change.
2. **Data-driven rules (JSON) comparing named facts with limits**, embedded in the binary. Facts come from the design, the simulations or the architect's declarations; a missing fact makes the rule "needs input".
3. **A general expression language (e.g. CEL).** More expressive, adds a dependency; no current rule needs more than AND/OR of comparisons.

Simulations considered: one car out, fire recall, evacuation, Phase II, power loss on generator, fault injection.

## Decision

Option 2, plus the three simulations where a number cannot be declared: **one car out, Phase I recall and full-building evacuation**. Phase II, power loss and fault injection are deferred: each needs more engine work and adds less to the verdict than the first three.

- `compliance/rules/asme-ibc.json`, `en81.json` and `guidance.json` (design-guidance rules applied under both codes, labelled as not code). A rule has `when` conditions (all must hold, otherwise not applicable), `require` conditions (all, or `any`), a clause, a requirement in plain language and a fix.
- Outcomes are pass / fail / needs-input / not-applicable. A definite failure outranks a missing input. Items record which facts were assumed rather than entered (for example, car sizes defaulted from rated load via ISO 4190-1 typical sizes).
- Every item has `verified: false`. The checklist carries a disclaimer and is never presented as certification.
- The group's cars serve as the fire service cars unless the architect enters a separate fire service car (load, size, optional speed). Most real projects use one or two larger cars, and forcing the whole group to 1,600 kg would misstate the cost.
- `Recommend` stays capacity-only. The checklist shows code-driven failures (for example, fire service car too small) with the fix, so the architect sees why the design changes.

### Engine: Phase I recall

`Simulation.StartRecall(floor)` cancels car calls, ignores hall calls, stops boarding and sends every car nonstop to the recall level, where riders leave and the doors stay open (`Recalled` event). The dispatcher is bypassed while recall is active. Collective control also gains a load bypass: a full car no longer stops for hall calls, which matters in evacuation and doesn't change up-peak results (golden files unchanged).

## Known limitations (recorded, not fixed; none flips a current verdict)

- A moving car finishes its current hop before returning, where A17.1 has it reverse at the next floor. Recall times are slightly pessimistic, and no code sets a recall time limit.
- Evacuation has everyone ready at once, no pre-movement time, unlimited lobby discharge, all cars in service, collective control rather than a dedicated evacuation dispatcher, and no stairs. There is no stair-evacuation comparison yet.
- Fire service access level is assumed to be the lobby, so the top floor height is (floors − 1) × floor height.
- One uniform group plus at most one separate fire service car; the number of fire service cars isn't checked separately.
- Height triggers for EN depend on national regulation; 18 m (UK) is the default.

## Consequences

- An architect gets a cited checklist for either code family and three safety numbers in one command (`check`), and the JSON (`compliance.Assessment`) is ready for the report and UI steps.
- Adding a jurisdiction or correcting a limit means editing JSON; a test rejects unknown facts, operators or missing citations.
- First finding: the 20-floor / 1,200-person recommended design (6 × 1,250 kg) fails both redundancy rules. With one car out, the interval is about 36 s and the group carries about 88% of demand. This is the kind of result the brief asked for.
