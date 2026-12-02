# ADR-0026: Phase II firefighter service and power loss on standby power

- Status: Accepted
- Date: 2026-12-02
- Amends: ADR-0007 (safety scenarios and the checklist), ADR-0009 (the report), ADR-0013 (Compare)
- Requirement: R5, the safety scenarios: fire recall with Phase II firefighter service, power loss on standby power, and evacuation by elevator. The engineer said all three matter equally and none is optional.

## Context

Phase I recall and evacuation by elevator were simulated (ADR-0007, ADR-0009). Phase II and power loss were not. The checklist only asked whether Phase II and standby power were *declared*. An architect couldn't see how long firefighters need to reach the top floor, what happens to people in the cars when the power fails, or whether evacuation still works with only the cars standby power can run. Those are the questions a fire engineer asks about a high-rise.

## Options considered

1. **Analytic estimates.** Compute the Phase II ride from `sim.PlanTrip`, and the power-loss time as (cars ÷ standby cars) × one trip down. It is quick, but it ignores where the cars actually are when the alarm sounds or the power fails, and who is in them. It also gives nothing to watch live or replay.
2. **Engine features plus one scenario each (chosen).** Add `PowerFail` and `FirefighterService` to `sim`, reusing the recall machinery: a car sent home, doors open, riders out, then parked. `study` runs each scenario after up-peak over the seeds, as it does for recall. The checklist, report, Compare and the UI read the results, and both become one-click live what-ifs.
3. **A power budget.** Model the generator in kW, the draw of each car from the energy model (ADR-0025), and load shedding as cars start, with firefighters called from a fire floor. This is the most faithful, but it needs generator sizing that architects don't have at this stage, and it puts a power budget into the stepping loop. "How many cars run at once" is the number a design team actually agrees on.

## Decisions

- **Power failure (`Simulation.PowerFail(Standby{Cars, StartTicks})`).**
  - Every car stops where it is, its calls cancelled. A rider who is already stepping out completes. Nobody boards.
  - Cars already recalled stay parked: they are empty, at the recall floor, with their doors open.
  - After `StartTicks`, standby power runs up to `Cars` cars at once. A car in firefighter service goes first, since fire service elevators must run on standby power (IBC 2021 §3007.8). Then the car with the most riders.
  - Each powered car goes to the lobby (the recall floor during a recall), lets its riders out and stays there with its doors open. Then the next car gets power.
  - With no standby power, nobody is let out.
  - Events `PowerLost` and `StandbyOn`.
  - A test checks that no car moves before standby power starts and that no more than `Cars` cars run at once.
- **Phase II (`Simulation.FirefighterService(car, floor)`).**
  - Only a recalled car can be taken (recalled, doors open at the recall floor).
  - It leaves recall, goes nonstop to the floor, opens its doors and stays.
  - Nobody else boards. Event `PhaseII`.
- **The scenarios (`study`).**
  - **Phase II** runs inside the recall runs. Firefighters take the fire service car (car 1 of the group, or of the top zone when zoned) as soon as it is recalled, and ride to the top floor. The runs report:
    - when the car is ready;
    - when the firefighters are at the top, timed from the alarm;
    - the ride itself.
  - **A separate fire service car** gets its own single-car run, at its own speed.
  - **Power loss** strikes after the same 10 minutes of up-peak. Standby power starts 60 s later (the most IBC Type 60 standby power allows; UNVERIFIED). The runs report:
    - how many people are trapped;
    - the time until every car is lowered and everyone is out, with a 1-hour limit.
  - **Evacuation on standby power** is a second evacuation with only the standby cars of each group running.
  - Standby cars come from the declaration if made. Otherwise they are assumed to be the group's fire service cars, at least one, and every output says the number is assumed.
- **The checklist.**
  - A new declaration, `standbyCars`, accepts whole numbers only (`FactInfo.Whole`).
  - IBC 2021 §3007.8: standby power runs at least the group's fire service cars, above 36.58 m.
  - EN 81-72: the same, for the firefighters lift, above 18 m.
  - An advisory (guidance) item: after a power failure, evacuation with only the standby cars still meets the fire engineer's target.
  - A needs-input item now asks only for facts the architect can declare, not for simulated ones (`docs/FIXES.md`).
- **Where it shows.**
  - The CLI `check`, and the report's safety table, CSV and workbook.
  - Compare: Phase II at the top, the power loss and the evacuation on standby power, with the simulation spread as noise.
  - The safety check's scenario cards. The power card has a button to declare the standby cars.
  - **Live:**
    - A **Power loss** button next to Fire recall, with a banner that counts the people trapped and the cars lowered.
    - Clicking a recalled car offers **Firefighter service (Phase II)**.
    - Both are recorded actions. A power loss stores its standby cars in the action, so a saved run replays the same even if the declaration changes later.
  - The Inspector labels both what-ifs.
- **The server** caches the power loss by design, targets and standby cars, beside the firefighters' evacuation (`cached`).

## Consequences

- R5 is met. Each of the three safety scenarios:
  - is simulated: recall, Phase II and power loss over 10 seeds; evacuation as one deterministic run;
  - is measured in the report, the spreadsheets and Compare;
  - is checked by a cited rule;
  - can be run live in one click.
- On the 20-floor office (6 × 1,250 kg, 3.5 m/s):
  - Firefighters have the fire service car 28 s after the alarm and are at the top floor at 56 s (worst 63 s).
  - The power fails with about 37 people in the cars.
  - With 2 standby cars (the assumed number), everyone is out in 134 s.
  - Evacuation on standby power alone takes 48.8 min, against 17.0 min with every car. That misses a 30-minute target, so the checklist warns.
  - With 4 standby cars it is 24.4 min and passes. This is a sizing decision the architect can now see and take to the electrical engineer.
- Found while testing the live what-ifs, before release:
  - A power failure during a recall used to strand the cars already parked at the lobby. They are now left alone.
  - A firefighters' car waited behind cars with riders. It now gets standby power first.
- Known limits:
  - Firefighters' response time to the building is not included. Phase II goes to the top floor; there is no fire floor in the UI.
  - Standby power starts at a fixed 60 s. There is no generator kW budget, no load shedding, and no time limit on the generator.
  - After lowering, cars stay parked. ASME lets a selected car return to normal service on standby power; the evacuation on standby power stands in for that.
  - Riders in a car stopped at a landing count as trapped until it is lowered; doors are not opened at the landing.
  - The power fails across the whole building at once, and arrivals continue (the lobby queue grows).
  - All of it is UNVERIFIED against the adopted code text.
