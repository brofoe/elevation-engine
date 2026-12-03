# ADR-0027: The safety scenarios as our email promised them

- Status: Accepted
- Date: 2026-12-03
- Amends: ADR-0010 (the firefighters' evacuation was advisory), ADR-0026 (Phase II to the top floor, power loss without limited service or a power figure)
- Requirement: R5. Email 3 is our own description of the three scenarios, and email 4 says "All three matter equally to us; none are optional." The gaps listed in CLAUDE.md on 2026-12-02 are what this closes.

## Context

Email 3 promised, for each scenario, what happens and what is shown:

- **Fire recall:** firefighters "use two cars to move crews to a floor below the fire", showing the time until all cars are recalled, people left at landings and the time to get crews upstairs.
- **Power loss:** the generator lowers the cars in turn, "then runs limited service", presenting the longest time trapped and service on generator power. "It answers how big the generator should be."
- **Evacuation:** "starting with the fire floor and the floors near it. Two cars are held for firefighters", rendering the time to evacuate 50%, 90% and 100% against the target.

What we had differed: Phase II took one car to the top floor, there was no fire floor, the judged evacuation used every car with the two-cars-held run only an advisory, the power loss ended in an evacuation instead of limited service, its answer was a car count rather than a power, and the evacuation card showed no 90%. A missed target on standby power only warned.

## Options considered

1. **Relabel what exists.** Add a fire floor input that only renames the outputs, and explain the differences in the assumptions. Cheapest, but it breaks a promise we made in writing, and the engineer chose the scenarios from that description.
2. **Model the promise (chosen).** A fire floor in the project; the evacuation dispatcher already ranks floors from it. Firefighters take every fire service car (two under IBC, one under EN) to the floor below the fire. The judged evacuation holds them. The power loss is simulated for every standby supply, with its power from the energy model, limited service and the evacuation on standby power. The live run uses the same setup.
3. **A fuller fire model.** Smoke spread floor by floor, pre-movement time, occupants of the fire floor leaving by stair, and a generator with a kW budget and load shedding inside the stepping loop. The most faithful, but it needs inputs architects don't have at this stage (smoke control, generator curves) and a day we don't have.

## Decisions

- **The fire (`study.Fire{Floor, Cars}`, `Project.FireFloor`).** The fire floor is an input in Code & fire strategy and `check -fire-floor`; blank is the top floor, the longest ride for firefighters. A floor above a lowered building's top uses the top floor. Crews stage on the floor below (`Fire.Staging`). The fire service cars are those of the group serving the staging floor (`FireZone`); with separate fire service cars, none of the group's are taken.
- **Fire recall.** Phase I as before; then firefighters take each fire service car as it is recalled and open (`TakeFireCars`) and ride it nonstop to the staging floor. Shown: every car recalled, people left at landings, crews below the fire (all timed from the alarm, mean over the seeds, worst seed too).
- **Evacuation, judged.** Fire floor first (the fire floor, the floors above it nearest first, then those below from the top), with the fire service cars held out of service at the lobby from the start (`FireEvacuationSim`), the conservative case. Every car and collective control are comparisons. The result carries a curve, the minutes until each further 5% is out, so 50%, 90% and 100% and a chart come from the same run. It is judged against the declared target and is no longer advisory.
- **Power loss.** The same failure is simulated for every standby supply, from one car of each group to every car of the largest (`PowerLoss.Options`). Each option has:
  - its power: the cars it runs times one car's peak demand going up full (`energy.Model.PeakKW`, typical drive values, UNVERIFIED);
  - the longest time anyone is trapped;
  - the limited service those cars give afterwards (the up-peak formulas with that many cars, worst zone): interval and share of the morning demand;
  - evacuation on standby power alone, fire floor first, with the fire service cars (which get standby power first) held among them.
  The project's supply is selected from the declaration (or assumed, as before), and compliance marks the fewest that meet the target (`Recommended`). Declaring a different supply needs no new simulation.
- **The verdict.** Missing the evacuation target on standby power now fails the design ("all three matter equally"), with a one-click remedy that declares the fewest cars that meet it.
- **Where it shows.** Each scenario card leads with the promised figures as tiles. Evacuation has a chart of the share out over time (judged, every car, standby power) with the target line, a crosshair readout at each 5% and a table. Power loss has the sizing table with a Use button per row. The report, CSV, workbook, Compare and `check` carry the same; the printed report draws the evacuation chart too (inline SVG, `report/chart.go`).
- **Live.** A recall records the fire service cars and the staging floor in its action, and firefighters take them as each is back. Recalls saved before carry neither and replay as recorded. A new evacuation dispatch, "Fire floor first" (the default), holds the fire service cars. Because the live run and the safety check share one setup, the live evacuation's last person is out at the same tick as in the safety check (tested). The fire floor and the crews' floor are marked on the shafts, and in 3D the fire floor glows and flickers with a band on the floor below it. A running session takes fire floor and standby changes for later what-ifs.
- **Server cache.** Safety results are cached by design, targets and fire; declarations re-check instantly.

## Consequences

- Every promise in email 3 is now shown, in the safety check, the documents and the live run.
- On the 20-floor office (6 × 1,250 kg at 3.5 m/s, fire on the top floor, 30-minute target):
  - Every car is recalled in 33 s (worst 43 s); 12 people are left at landings; crews are below the fire 58 s after the alarm.
  - Evacuation with two cars held: 50% in 14.0 min, 90% in 23.0, everyone in 24.4 (17.0 with every car). It meets the target.
  - With the assumed standby power (the two fire service cars, 99 kW), firefighters hold both, so nobody is evacuated by elevator after a power failure. Six cars of each group (297 kW) is the fewest that meets 30 minutes, with limited service carrying all of the morning demand. This is the number to take to the electrical engineer.
- Holding the fire service cars out of service instead of removing them gave identical results (every golden file matched), so the change of setup cost nothing.
- Known limits:
  - The fire does not spread and nobody takes the stairs; firefighters' response time to the building is not included.
  - The power is the cars' peak demand only: motor starting current, other loads, generator derating and margins are left to the electrical engineer. The generator runs a fixed number of cars; there is no load shedding.
  - Limited service comes from the formulas, not a simulation of the standby cars; it is information, not part of the verdict.
  - Phase II takes the fire service cars of one group (the one serving the staging floor).
  - Fire recall has no pass or fail: codes set no time limit for it.
  - All of it is UNVERIFIED against the adopted code text.
