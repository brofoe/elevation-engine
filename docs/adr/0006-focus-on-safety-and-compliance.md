# ADR-0006: Focus on safety and compliance over detail

- Status: Accepted
- Date: 2026-11-30
- Amends: ADR-0003 (plan order) and the brief's cut line

## Context

After steps 1–3 (engine, analytical sizing, simulation validation), about 10 of the 10–25 hour budget is used and the deadline is 2026-12-04. The product owner reviewed progress and found the work too focused on small details: formula accuracy, tick-level timing, output formatting. Those are correct, but they don't yet answer the brief's central question, whether an elevator system is **safe and compliant** in the high-rise.

So far the product can size a group and check its capacity. It cannot yet tell an architect anything about fire-service elevators, evacuation, standby power, accessibility or what happens when a car fails.

## Decision

1. Make safety and compliance the next step (step 4), ahead of the report, the UI and dispatch comparison.
2. Move "safety and compliance" above "dispatch comparison" in the cut line.
3. Adopt working rules (recorded in CLAUDE.md): every task must change what an architect can conclude about safety, compliance or capacity; prefer breadth over depth; refine accuracy only when it could flip a verdict; keep tests proportionate; keep plans short; no CLI polish.
4. Defer known detail items explicitly: long `run` output, minimum dwell in the sizing formula, mid-flight replanning, dispatch comparison, physics beyond S-curve motion.

## Consequences

- The remaining budget goes to the capabilities that define the product: a cited compliance checklist for both code families, and simulations of the scenarios that make a design unsafe (car out of service, fire recall, evacuation).
- Known inaccuracies stay documented rather than fixed; the validation report already exposes the largest one (formula about 13% optimistic).
- Dispatch comparison may not be reached. Collective control remains the only dispatcher unless time allows.
