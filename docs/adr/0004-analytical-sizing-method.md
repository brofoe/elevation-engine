# ADR-0004: Analytical sizing — up-peak formulas with S-curve flight times and exhaustive search

- Status: Accepted
- Date: 2026-11-30

## Context

Step 2 must give architects a credible answer to "how many cars, what size, what speed" before the traffic and dispatch simulation exists, and that answer must later be validated by simulation (brief: "analytical formulas, validated by simulation").

## Options considered

1. **Rules of thumb** (cars per occupant). Trivial; not defensible, ignores height and speed.
2. **Up-peak formulas for one design the architect picks.** Industry standard; evaluates but doesn't recommend.
3. **Up-peak formulas plus exhaustive search** over car count × rated load × speed. Recommends; about 240 combinations evaluate in microseconds.
4. **Simulation-only search.** Handles any traffic, but needs steps 3–5 first and is slow and noisy.
5. **Integer-programming optimizer.** Search space is small enough that brute force is already exact; adds a dependency for nothing.
6. **Option 3 plus zoning** (separate low-rise and high-rise groups). Realistic for high-rises; roughly doubles the work. Can be layered on later.

## Decision

Option 3, with a kinematic correction to the round trip time.

The classic CIBSE Guide D / Barney formula `RTT = 2·H·tv + (S+1)·ts + 2·P·tp` assumes the car reaches rated speed between stops. Checking the first results by hand showed this favors fast cars unrealistically: with 1.0 m/s² acceleration, a 5 m/s car needs about 28 m to reach speed and stop, while the average spacing between up-peak stops in a 20-floor building is about 7 m. The first version recommended 5.0 m/s cars for a 66 m building.

The flight terms are therefore computed with the engine's own S-curve motion model: S hops of average spacing up to the highest reversal floor H, and one express run back. Door and transfer terms are unchanged. Both forms are equal when there is one floor above the lobby (tested). Ranking uses the kinematic RTT; the classic RTT is reported alongside.

Ranking: passing designs by fewest cars, then smallest rated load, then slowest speed, as a proxy for cost and shaft space. Groups are limited to 8 cars; when nothing passes, the tool says so, suggests zoning, and shows the closest design with the reasons it fails.

## Consequences

- Analytical and simulated results share one physics model, so step 3 can show which RTT form matches simulation.
- Using the average stop spacing in place of averaging flight times over random spacings is an approximation; simulation will measure its error.
- Up-peak only. Lunch and down-peak need simulation (step 3).
- Design criteria (interval ≤ 30 s, HC5 ≥ 12%) are design guidance, not code. Persons per car (rated load ÷ 75 kg, EN 81-20) is marked unverified.
- Zoning is the natural next extension when a building fails as a single group.
