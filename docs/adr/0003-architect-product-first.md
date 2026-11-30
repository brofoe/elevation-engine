# ADR-0003: Architect product first — reorder the plan

- Status: Accepted
- Date: 2026-11-30
- Amends: ADR-0001 (keeps the thin end-to-end approach, changes its order)

## Context

ADR-0001 chose to build a minimal version of every layer first, in the order engine → dispatcher → traffic → report → UI. After step 1 (the engine), the product owner made the architect-facing product the explicit top priority: the tool exists to help architects size and validate an elevator system, and the cut line already protects the report and recommender first.

In the original order, the first architect-usable output (a sizing answer) would only appear after dispatch, traffic and metrics were all working, late on day 2.

## Decision

Keep the thin end-to-end approach but order steps by architect value:

1. Engine (done).
2. Analytical sizing and recommender.
3. Traffic and a simple dispatcher, so simulation can validate the analytical numbers.
4. Architect report and compliance checklist.
5. Web UI, with report and recommender views before animation.
6. Determinism and golden-file tests alongside every step.

## Consequences

- Architects get a usable answer ("how many cars, what size, what speed") from step 2 onward, without waiting for the simulation pipeline.
- Analytical sizing is the industry's standard first-pass method, so the recommender is credible before simulation exists; simulation then becomes validation rather than the only source of numbers.
- The dispatcher starts simpler, and the head-to-head dispatch comparison stays in the deepening phase, as the cut line already implied.
- The UI arrives later, so the demo video depends on step 5 being reached; the CLI output must be presentable in the meantime.
