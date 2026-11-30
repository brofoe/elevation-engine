We're continuing ElevatorSim. Read CLAUDE.md (especially "Focus: safe and compliant, not small details") and docs/adr/ before doing anything. Steps 1–3 are done and pushed: the S-curve simulation engine, analytical up-peak sizing (`go run . size`), and passengers with collective dispatch plus Monte Carlo validation (`go run . validate`).

Course correction: so far the work has gone too deep on small details (formula accuracy, tick timing, output formatting). The product exists so an architect can determine whether an elevator system is safe and compliant in a high-rise. From now on:
- Every task must change what an architect can conclude about safety, compliance or capacity. If it doesn't, defer it.
- Breadth over depth: a working, cited, roughly right safety or compliance feature beats refining what already exists.
- Don't refine formulas, physics or CLI output unless it could flip a verdict. The long `run` output and the formula's missing door dwell are known and deferred.

Your task this session is step 4, the safety and compliance core.

1. Write a short plan (one page at most). First, define what an architect needs to see to judge a high-rise elevator system "safe and compliant", then map that to features. For each item give: the code reference for both ASME A17.1/IBC and EN 81/ISO 8100, the inputs the architect must provide, whether it is evaluated by a rule check or by simulation, and what the output shows. Candidate items, all to be verified before relying on them:
   - Fire service access elevators for tall buildings (IBC 3007; EN 81-72 firefighters lifts)
   - Phase I fire recall and Phase II firefighter operation (ASME A17.1 section 2.27; EN 81-73)
   - Occupant evacuation elevators and evacuation time using elevators (IBC 3008)
   - Standby or emergency power for elevators (IBC 3003)
   - Accessibility: car size and controls (ADA / ICC A117.1; EN 81-70)
   - Stretcher-capable car (IBC 3002.4)
   - Elevator lobbies and hoistway protection (IBC 3006), as inputs the architect declares
   - Redundancy: does the design still meet its targets with one car out of service?
2. Pick the smallest build that gives an architect a compliance checklist (pass / fail / needs-input, with a plain-language fix) plus the two or three most valuable safety simulations. Recommend it with one line of reasoning. Ask me only about decisions that are genuinely mine.
3. Build it with proportionate tests, results as JSON-tagged structs ready for the report and UI, update CLAUDE.md, and add an ADR. Every code value must cite its clause and be marked UNVERIFIED; never present output as certified compliance. Don't commit without asking.

Context: about 10 of the 10–25 hour budget is used and it's due December 4. After this come the combined architect report (JSON/CSV, then PDF) and the web UI.
