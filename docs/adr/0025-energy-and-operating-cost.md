# ADR-0025: Energy use and operating cost

- Status: Accepted
- Date: 2026-12-02
- Amends: ADR-0009 (the report), ADR-0013 (Compare), ADR-0022 (the workbook)
- Requirement: R3, "A PDF report for the code official and a spreadsheet with the underlying numbers. Include energy use and operating cost."

## Context

The report, workbook and comparison gave wait, interval, handling capacity, travel time and the checklist, but no energy use or operating cost, which R3 and the brief both ask for. An owner choosing between 6 and 8 cars also wants to know what each costs to run, not only what each costs to build.

## Options considered

1. **An analytic estimate.** Use an ISO 25745-2 style formula: trips per day × average travel × a specific energy per kg·m for the drive category, plus standby. It is quick and is what the standard does. But it needs the standard's category tables, which I can't verify here. It also ignores the design's own traffic, so the 6-car and 8-car designs would differ only by their car count.
2. **Physics from the simulated trips (chosen).** Every simulated hop already has its S-curve profile, its direction and the people aboard in the event log. A per-hop energy balance gives Wh per passenger trip for each traffic the design is simulated under. That is then scaled to a year by usage and priced. It reuses the simulations the verdict already runs, needs no new runs, and responds to what changes between designs: loading, number of round trips and speed.
3. **Metering every tick.** Integrate motor power in `sim` each 100 ms tick. It is the most faithful, but it puts energy state into the engine and needs a power model in the stepping loop. It gives the same totals as option 2 for rest-to-rest S-curve hops.

## Decisions

- **The per-hop balance (`energy.Model.Hop`).**
  - The force along the travel is (car + load − counterweight) · g · direction, plus friction (2% of the moving weight).
  - Each phase (speeding up, cruising, braking) is netted separately, with the kinetic energy ½ M v² added while speeding up and recovered while braking. `sim.Profile.Phases` gives the distance of each phase.
  - Positive work is drawn at 80% efficiency. Negative work is energy a regenerative drive returns at 80%, or a standard drive burns in its braking resistor.
  - Masses: the car is 1.2 × the rated load, the counterweight is the car plus 45% of the rated load, and a passenger is 75 kg.
  - A lossless test checks that drawn − returned equals the potential energy change.
- **Per run (`energy.Run`).** It sums the `Departed` events in a run's measured window. `metrics` reports Wh per passenger (drawn and regenerable). `study` gives its mean and 95% CI over the seeds for up-peak, lunch and two-way.
- **The year (`energy.Annual`).**
  - Passenger trips per year = population × trips per person a day × operating days.
  - Energy per trip mixes a day's traffic: 25% up-peak, 50% lunch and 25% two-way (two-way stands in for the evening, since down-peak isn't modelled).
  - Standby is 150 W a car, all year.
  - Separate fire service cars count for standby and maintenance only.
  - Regenerative drives subtract what they return.
  - Cost is kWh × tariff + maintenance per car.
- **Inputs.** `scenario.File.Energy`, absent in old files and filled with defaults:
  - tariff (0.15) and maintenance per car per year (5,000);
  - currency (USD);
  - standard or regenerative drives;
  - trips per person a day and days a year.

  Presets carry a `design.Usage` by building type, applied when a preset is chosen: office 4 trips a day on 250 days, hotel 4 on 365, residential 3 on 365. Costs are never unit-converted; they are in the currency entered.
- **Not part of the verdict.** Energy is information for the owner. It never changes "ready" or "not ready", and the verdict's basis says so.
- **Where it shows:**
  - the printed report, as an "Energy and operating cost (estimate)" section, per zone when zoned;
  - the CSV's Energy rows;
  - the workbook's "Energy and cost" sheet, with each run's energy on its Runs sheet;
  - the comparison: energy per year, per car, energy cost, maintenance and operating cost, with the simulations' spread as the noise below which neither is marked better;
  - the Simulate tab: an Energy & cost input card, and a result in the safety check, which re-checks as the inputs change.

## Consequences

- R3 is met: energy use and operating cost in the PDF report, the spreadsheets and the comparison.
- No extra simulation time: the estimate reads the runs the validation already makes.
- On the 20-floor office, 6 cars use about 18,800 kWh a year (9 Wh per passenger trip, 7,900 kWh of it standby) and cost about USD 32,800 a year to run, mostly maintenance. With 8 cars, it is about 29,800 kWh and USD 45,800.
- The 8-car design uses about 55% more energy for the same people. I checked this against the event log rather than assuming a bug: at the same up-peak demand, 8 cars make 109 round trips against 67, each leaving the lobby less full (about 7 riders against 13). Every round trip ends with an empty run down that lifts the counterweight, so the cars cover 1,808 floors against 1,187. The help text says so.
- Known limits, all UNVERIFIED typical values:
  - the masses, balance, friction, efficiency and standby power;
  - the day's mix and the usage;
  - no car lighting and ventilation while moving;
  - no ISO 25745 energy class;
  - no down-peak, and collective control for every traffic (a lobby dispatcher that holds cars to fill them would use less).

  The estimate is for comparing designs and budgeting, not a guaranteed consumption.
