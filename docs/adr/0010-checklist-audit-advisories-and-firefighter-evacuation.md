# ADR-0010: Checklist audit: two fixes, four new rules, advisories and firefighter evacuation

- Status: Accepted
- Date: 2026-11-30
- Follows: ADR-0007 (checklist), ADR-0009 (verdict)

## Context

With the verdict in place (ADR-0009), I audited every rule by asking what an architect would do next with each result, and what would be wrong if they trusted it. The audit found two rules that gave wrong verdicts, four requirements an architect needs early that were missing, and a verdict that treated good practice the owner may accept (service with one car out) like a code failure.

## Decisions

1. **Fixed: number of fire service access elevators (IBC §3007.1).** The rule's text said "at least two", but it only checked the load, so one separate 1,600 kg fire car passed. New facts `fireCarCount` (group cars, or the separate fire cars' new `Count`) and `fireCarsRequired` (two, or every elevator if fewer) back a new rule `ibc-fsae-count`. The UI's fire car section gains a car count, defaulting to two under ASME and one under EN.
2. **Fixed: stretcher car (IBC §3002.4) accepts any car.** The rule looked only at the fire service car, so a deep passenger group with a small separate fire car got a false failure. New facts `stretcherLongSideMm` and `stretcherShortSideMm` take the car with the longest interior. EN's stretcher rule stays on the firefighters lift, as EN 81-72 requires.
3. **New rules:**
   - **Cars per hoistway** (IBC §3002.2): four or more cars need at least two hoistways, with at most four cars in each. Declared as "most cars in one hoistway".
   - **Water protection** for the fire service elevator hoistway (IBC §3007.3; EN 81-72). Declared.
   - **Car floor area within the limit for the rated load** (A17.1 §2.16.1, EN 81-20 §5.4.2.1 Table 6), for the group's cars and the fire cars. This stops an architect drawing a car larger than its rating, which a full car of people could overload. EN uses the table, interpolated. ASME uses W = 0.667 A² + 66.7 A up to 50 ft² (about 2,270 kg). My remembered formula for larger cars was not continuous at 50 ft², so above that ASME uses the EN table rather than an invented constant. The two codes agree within 1% at 1,600 kg, and a test checks that the ISO 4190-1 typical sizes we assume pass their own limits.
4. **Advisory rules.** A rule can be marked `advisory`: good practice the owner may knowingly accept. A failed advisory shows as **Warn** (CLI `WARN`, CSV/HTML `warn`, orange pill), is counted in `Summary.Advisory` rather than `Fail`, and becomes an `advice` action. It is named in the headline, e.g. "Ready for review, with 2 advisory warnings for the owner to accept or fix", but never makes a design "not ready". The two redundancy rules and the new firefighter evacuation rule are advisory. Code rules and the architect's own capacity targets are not.
5. **Evacuation with the fire service cars in firefighter use.** If the fire service cars are part of the passenger group, firefighters take them (Phase II): two under IBC, one under EN (`compliance.FirefighterCars`). `study.EvacuateReserving` repeats the evacuation without those cars, assuming they are taken from the start, which is the conservative case. With separate fire cars nothing is taken. This scenario depends on the project, not only the design, so the server caches it apart from the design scenarios (by design and number of cars taken), and declaration changes stay instant. The rule `guide-evacuation-firefighters` compares it with the evacuation target as an advisory. It's the trade-off behind "separate fire car or not", so it is shown, but the fire engineer decides how long elevator evacuation continues after firefighters arrive.

## Findings

- The 20-floor office (6 × 1,250 kg), fully specified with two separate 1,600 kg deep fire cars and every declaration answered: **"Ready for review, with 2 advisory warnings"** (with one car out, the interval is 36.9 s and the group carries 88% of demand). With 7 cars it is ready with no warnings. That's the decision an architect takes to the owner: one more car, or accept degraded service during maintenance.
- In the same building under EN, firefighters taking the one firefighters lift lengthens evacuation from 17.0 to 19.9 min.
- The hotel preset's recommended 800 kg car fails the ADA side-door size and its typical 900 mm door fails the 915 mm minimum. The capacity recommendation alone would have hidden that.

## Known limitations (recorded, not fixed)

- Firefighters are assumed to take their cars at the alarm. In practice they arrive some minutes later, so the scenario overstates the delay.
- Cars per hoistway counts the passenger group only. Separate fire cars are assumed to be in their own hoistway.
- ASME cars above 50 ft² use EN's area table.
- The checklist still doesn't cover machine rooms, pit and overhead dimensions, two-way communication or sprinkler details in hoistways. These are mostly the elevator consultant's and manufacturer's scope, and don't change the number, size or speed of cars.

## Consequences

- The verdict can now say "ready", and when it can't, the reason is a code failure, an open question or an owner decision, each labelled as such.
- New facts and rules are data (`compliance/rules/*.json`), covered by the rule well-formedness test plus targeted verdict tests (`TestKeyVerdicts`, `TestMaxCarArea`, `TestAdvisoryCounting`, `TestFirefighterCars`). The `check` and report golden files changed accordingly.
