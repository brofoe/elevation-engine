# ADR-0005: Passengers, dispatcher interface, door dwell and simulation validation

- Status: Accepted
- Date: 2026-11-30

## Context

Step 3 adds real passengers so simulation can validate the analytical sizing from ADR-0004. Four design choices were needed.

## Decisions

### 1. Dispatcher interface: snapshot in, commands out, every tick

Options: (A) assign each hall call to a car, which fits cost-based group scheduling and destination dispatch but not collective control; (B) each stopped car asks "where next?", which fits collective control but not group-wide assignment; (C) every tick the dispatcher receives a read-only snapshot of the building (`View`) and returns `Command`s for idle cars.

Chosen: C. It can express all three algorithms in the brief, keeps dispatchers free of engine internals, and is cheap for groups of at most 8 cars. The first implementation is directional collective control.

### 2. Hop-by-hop trips

Rest-to-rest S-curve profiles can't be retargeted mid-flight (ADR-0004 context). Options: replan from a moving state (exact, about 2–3 hours of kinematics), or plan one hop at a time, from each stop to the next committed stop.

Chosen: hop by hop. A moving car doesn't pick up a call that appears between it and its next stop; another car or a later hop serves it. This loses nothing at up-peak, where every car call is registered at the lobby before departure. Replanning is deferred to the dispatch-comparison phase.

### 3. Passenger-driven door dwell (replaces the fixed 10 s dwell)

A fixed 10 s dwell adds about 10 s per stop, roughly 100 s per up-peak round trip, so simulation could never be compared with the sizing formulas, which time stops by passenger transfers. Chosen: doors stay open while passengers alight then board, one at a time at 1.2 s each, and never close before a minimum dwell of 3 s at a car-call stop or 5 s at a hall-call stop. Those minimums follow ADA / ASME A17.1 door-timing guidance and are **unverified**.

The formulas have no minimum dwell, so at upper floors where only one or two people alight, simulation will be somewhat slower than the formulas. That is a real effect, and the validation report shows it rather than hiding it.

### 4. Validation at two demand levels, Monte Carlo over seeds

- Capacity check: arrivals at the design's calculated handling capacity, so cars load near the formulas' 80% assumption. This is the like-for-like comparison of round trip time and interval.
- Requirement check: arrivals at the target demand (default 12% of population per 5 minutes). This answers whether the design meets the architect's requirement.

Each check runs N seeds (default 20) in parallel goroutines, 60 minutes measured after a 10-minute warm-up, and reports mean and an approximate 95% confidence interval. Results are collected by seed index, so output is identical on every run regardless of goroutine scheduling.

## Consequences

- The fixed `DoorDwellTicks` setting is gone; `Config` gains car capacity, transfer time, minimum dwells and motor start delay, matching the sizing inputs.
- `Request(floor)` is replaced by `AddPassenger(origin, dest)` and Poisson traffic generators.
- The event log now carries passenger events, from which all metrics are computed.
- Validation results are structs with JSON tags, ready for the report (step 4) and UI (step 5).
