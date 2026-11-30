# ADR-0001: Build order — thin end-to-end slice first

- Status: Accepted
- Date: 2026-11-30

## Context

The feature scope (multi-car dispatch, traffic, two compliance codes, safety scenarios, layered physics, architect report, recommender, live UI) is several times larger than the 10–25 hour budget, and the deadline is 2026-12-04. The brief scores "did we build the right product", SDLC discipline, and adaptability. A cut line is defined: report and recommender, then dispatch comparison, then safety scenarios, then physics fidelity.

## Options considered

- **A. Report first.** Engine → dispatch → recommender and report → compliance and safety → UI last. Strongest architect value and follows the cut line exactly; the UI and demo risk being thin.
- **B. Visual first.** Live animated UI and inspector first, analysis after. Best demo; puts the top of the cut line (report, recommender) at risk.
- **C. Thin end-to-end first.** Minimal version of every layer running together by day 2, then deepen in cut-line order.

## Decision

Option C.

## Consequences

- A complete, demoable product exists from day 2, so late cuts reduce depth rather than remove capabilities.
- Integration costs are paid early, while there is still time to adapt.
- The event-based engine needed for the UI stream also enables live what-if injection and deterministic replay at low extra cost.
- Every feature starts shallow; depth depends on how much of the budget remains after the skeleton.
