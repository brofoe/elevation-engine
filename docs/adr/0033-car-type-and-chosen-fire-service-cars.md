# ADR-0033: Car type and the fire service cars, chosen where the cars are

- Status: Accepted
- Date: 2026-12-03
- Amends: ADR-0012 (one-click car choices), ADR-0027 (the safety scenarios as promised)
- Requirement: R1 and R5; the engineer's review: "There is still no way to change a car to a fire service car or a stretcher car."

## Context

The car size (typical, stretcher, custom) and the fire service cars (the group's, or separate) could already be chosen, but only inside two disclosures of the Code & fire card, where the reviewer did not find them. Which of the group's cars firefighters take was fixed: always the first ones.

## Options considered

1. **Switches in the Elevators card, and a car menu item (chosen).** "Car type: Passenger | Stretcher" and "Fire service: N of these | Separate" sit under the rated load and speed; the live run's car menu offers "Make it a fire service car"; chips, the 2D shafts and the 3D labels mark the fire service cars FS. The detailed editors (custom sizes, separate car fields) stay in Code & fire.
2. **Move the editors into the Elevators card.** One place for everything, but the card would be too long for the first screen (ADR-0031).
3. **A per-car type editor (each car passenger or stretcher).** Closest to "change a car", but the sizing, the checklist and the report assume one car size per group (ADR-0011); mixed groups would be a new model for no verdict change.

## Decisions

- `compliance.Project.FireCars`: the group's cars chosen as fire service cars, numbered from 1, in the order chosen. `FireFor` gives `study.Fire.IDs`: the latest choices, then the lowest-numbered others, up to the code's count. Validated as distinct car numbers.
- The simulated safety scenarios don't depend on which of the identical cars it is, so `IDs` is not part of the result or the cache key; the live run uses it: a recall records the cars (`Action.IDs`, so replays don't depend on later choices) and `TakeFireCars` takes them; an evacuation fire floor first holds them (`FireEvacuationSim` takes car indices). Old files have no `IDs` and replay as before (`TestChosenFireServiceCars`).
- The live frame carries `fireService`, the project's fire service cars at all times, for the FS marks. Choosing a car from the menu replaces the oldest choice, updates the running Player (`SetCompliance`) and restarts an evacuation fire floor first, which holds its cars from the start.
- Car type is the existing car size choice: Stretcher is the code-checked stretcher option (disabled with the reason when none fits the load), Passenger the typical car; a custom size shows as Passenger and is edited under Code & fire.

## Consequences

- An architect can make the cars stretcher cars or add separate fire service cars from the Elevators card, and pick which cars firefighters take by clicking them.
- The choice is saved in the project, so it applies to later recalls and to the saved file; it never changes the verdict.
