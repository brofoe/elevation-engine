# ADR-0032: Ending an emergency in the live run, with its figures

- Status: Accepted
- Date: 2026-12-03
- Amends: ADR-0026 (Phase II and power loss), ADR-0027 (the safety scenarios as promised)
- Requirement: R5, email 3's promise of what each safety scenario shows; the engineer's review: fire recall and power loss "end up doing nothing after an elapsed amount of time".

## Context

A live fire recall or power loss ran to its end state (every car at the lobby with its doors open, crews below the fire, riders let out) and then stayed there for the rest of the run. Nothing said the scenario was over or what it had shown, and nothing could bring the building back. The safety check reports the scenario's figures, but the live run, which is where an architect watches it, only showed a sentence about the current state.

## Options considered

1. **The figures in the banner, and an end button that is a recorded action (chosen).** While a recall or power loss is active, its banner shows the figures email 3 promised as each is reached (all cars recalled, people left at landings, crews at the floor below the fire; people trapped, the longest time trapped, everyone out), and a button ends it: Reset fire alarm, Restore power. Ending is a what-if like the others, so saved projects replay it.
2. **End automatically once the scenario settles.** No button, but the architect loses the end state they were looking at, and a timer is one more assumption.
3. **Pause the run with a summary card when it settles.** Clear, but it stops the simulation the architect may want to keep watching, and it adds a modal state to the live run.

## Decisions

- `sim.Simulation.EndRecall` resets Phase I: recalled cars and cars under Phase II go back to normal service (the time firefighters take to hand cars back is not modelled). `RestorePower` ends a power failure: a car still stopped levels to the nearest floor and opens, lowered cars go back to service unless a recall is still active, and a car stuck by a fault stays stuck. Both register car calls again for riders still aboard (an emergency cancels them), so everyone reaches their floor. New events `RecallEnded` and `PowerRestored`.
- `scenario` actions `resetAlarm` and `restorePower`, recorded with their tick and replayed exactly (`TestEmergencyEndsAndReplays`).
- `scenario.Player` follows each emergency (`Emergency()`): seconds since it started, and the moment each milestone is reached, from the cars' states. The live frame carries it with the live metrics; the UI only formats it.
- The figures are the live run's own, one seed: the safety check's are over 20 seeds with a fixed alarm time, and remain the ones the verdict uses.

## Consequences

- A recall or power loss now shows what it measured and can be ended, and the run goes on under normal service.
- The Inspector lists the new actions; slides captured with them replay them.
- People left at landings counts everyone waiting when the figure is read, the lobby included, as the safety check does at the alarm.
