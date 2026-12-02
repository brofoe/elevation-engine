# ADR-0024: Lunch and two-way traffic

- Status: Accepted
- Date: 2026-12-02
- Amends: ADR-0005 (passengers and validation), ADR-0009 (the report)
- Requirement: R2, "Size for morning up-peak, but model lunch and two-way traffic too. The architects need wait time, travel time, and peak throughput to size the system."

## Context

Every design was sized and simulated for the morning up-peak only: everyone arriving at the lobby and riding up. Offices are often busiest at lunch, when people leave and return at once, and the architect also asked for travel time (arrival at the landing to arrival at the floor), which no output gave.

## Options considered

1. **Report only.** Simulate each profile in the validation and show the numbers in the report, the workbook and the comparison. This is cheap and covers the deliverables, but the simulator can't show lunch traffic.
2. **Report plus live modes (chosen).** Do option 1, and add Lunch and Two-way to the live run next to Up-peak and Evacuation, with a traffic card in the Simulate tab's scenarios. It costs about an hour more, and the architect can watch what the numbers describe.
3. **A whole-day profile.** Model morning, lunch and evening in one run, with arrival rates that change over the day. It is more realistic, but it needs a time-varying arrival process and about 20× the simulation time, and it would not change a verdict, since the design is sized for up-peak by the architect's choice.

## Decisions

- **The traffic.** `sim.TwoWay` is Poisson arrivals where each trip is:
  - incoming, from the lobby up;
  - outgoing, from a floor down to the lobby;
  - or interfloor, between two floors above the lobby.

  The trip is chosen by the given shares, and floors are uniform over the floors the group serves.
- **The profiles.** `design.Profiles` has two, as shares of the project's up-peak target demand, so they follow the building type's targets:

  | Profile | In | Out | Between floors | Demand |
  |---|---|---|---|---|
  | Lunch peak | 45% | 45% | 10% | 100% of the up-peak target |
  | Mid-day two-way | 40% | 40% | 20% | 75% of the up-peak target |

  These are assumptions from CIBSE Guide D practice for offices, written from memory and marked UNVERIFIED.
- **The measures.** `study.Validate` runs each profile with the same seeds and run lengths as the up-peak checks. Each gives:
  - the people carried per 5 minutes (peak throughput), against the profile's arrivals;
  - the average and 95th percentile wait;
  - the average travel time (`metrics.AvgTravel`: arrival at the landing to leaving the car, the wait plus the ride), which up-peak now reports too.

  Interval and round trip are measured from lobby departures, which mean little under two-way traffic, so they are not shown for these profiles.
- **Advice, not a failure.** The design is sized for up-peak, as the architect asked. A profile the cars can't keep up with (less than 98% carried, or a growing queue) adds an advisory action to the verdict and shows Warn, but never makes the design "not ready".
- **Where it shows:**
  - the Simulate tab, as a "Lunch and two-way traffic" scenario card;
  - the printed report, as a table;
  - the CSV's Traffic rows;
  - the workbook's Simulation sheet, with every run on its Runs sheet;
  - the comparison, as wait, travel and share carried per profile;
  - `validate`.
- **Live modes.** `lunch` and `twoWay` (the profile IDs) are run modes, and the demand slider scales the profile's own demand. Saved files replay as before; a file with an unknown mode is refused.

## Consequences

- R2 is met: wait, travel and peak throughput for up-peak, lunch and mid-day two-way, in the report, the spreadsheet and the comparison.
- The validation runs twice as many simulations. The safety check for the 3-zone 60-floor tower takes about 4 s on the server.
- On the 20-floor office with 6 cars, the lunch peak carries its demand, but the average wait rises from about 33 s at up-peak to 43 s; average travel stays about 113 s. With 8 cars, the lunch wait drops to about 20 s and travel to about 72 s.
- Known limits:
  - no down-peak;
  - one floor population for every floor;
  - interfloor trips uniform over the group;
  - collective control for every profile.
