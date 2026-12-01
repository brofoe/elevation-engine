# Where we are, and ideas for improvement

Reassessed on 2026-12-01 against the NovoPath brief and the cut line in CLAUDE.md. Ideas are ranked by how much they change what an architect can conclude, and then by cost. Pick from the top; record a decision in an ADR when one is built.

## Where we are

| Brief area | Status |
|---|---|
| Recommender (formulas, validated by simulation) | Done: one group or up to 4 zones; accessible car sizes only (ADR-0004, 0005, 0011) |
| Architect report (wait, interval, HC5, checklist; PDF, CSV, JSON; metric/imperial) | Done, **except energy use and operating cost**, which the brief lists (ADR-0009) |
| Compliance, both code families, data-driven | Done: 38 rules (17 ASME/IBC, 16 EN, 5 design guidance), cited and UNVERIFIED, advisories, one-click car remedies (ADR-0007, 0010, 0012) |
| Safety scenarios | Phase I recall, one car out, evacuation by elevator (with the evacuation dispatcher and firefighters' cars taken), stuck and out-of-service cars. **Missing:** Phase II firefighter service, power loss with generator, door, sensor and overload faults |
| Buildings and presets | Done: 6 presets from 12 to 60 floors, wide and slim |
| Traffic | Up-peak Poisson only. **Missing:** down-peak, lunch (two-way) and passenger traits (wheelchair, luggage) |
| Dispatch | Collective plus the evacuation dispatcher. **Missing:** cost-based group control, destination dispatch, head-to-head comparison |
| Physics | S-curve motion and door timing. **Missing:** energy and regeneration, rope sway and comfort |
| UI | One screen, presets, Recommend, live shafts, what-ifs, save/load replay, help everywhere, phone layout. **Missing:** Compare A/B, Report and Inspector tabs |
| Process | 12 ADRs, a fix log, unit, determinism and golden tests. **Missing:** an up-to-date README or design doc, and the demo video |

The architect path, from preset to recommended design to safety check to verdict to fixes to report, works end to end for every preset, including the supertall one. The biggest gaps against the brief are **Compare A/B**, **energy and operating cost**, **traffic beyond up-peak** and **dispatch comparison**.

## Ideas, ranked

### High value: could change a verdict, or the brief asks for it by name

1. **Compare A/B.** The brief's Adaptability section and UI tabs list it. Pin the current design as A, change it, and see B side by side: cars, core area, interval, HC5, evacuation, verdict and failed items. Cheap, because every number already comes from `/api/assess`. It also shows the cost of zoning against a single group, or of separate fire cars against bigger group cars.
2. **Hoistway and core area.** Architects size the core. From the car size and the code's clearances, give the hoistway's width and depth, then the core area per zone (shafts, lobby depth) and the floor area that zoning frees above the low-rise. This turns "21 cars" into square metres per floor, which is what the plan needs.
3. **Lunch and down-peak traffic.** Offices are often sized by lunch two-way traffic, not up-peak. Add time-of-day profiles to `sim.Traffic` and a "governing peak" to the verdict. This could flip the capacity verdict for the 20-floor office.
4. **Energy use and operating cost.** The brief lists it in the report. Energy per trip from the S-curve profile (car, load and counterweight at 40–50% balance, drive efficiency, regeneration on or off), plus standby, scaled to kWh per year and cost at an entered tariff. Report it per design, and in Compare A/B.
5. **Power loss on standby power.** IBC and EN ask for standby power; the checklist only asks whether it's declared. Simulate a generator that runs N cars at a time (recall them in turn, then evacuate with N), and give the time to bring everyone down. This can make "standby power: yes" a measured result.

### Medium value: safety breadth and realism

6. **Phase II firefighter service.** A car under in-car control, called from the fire floor, that occupants can't use. The evacuation already removes firefighters' cars; Phase II would show the firefighters' own travel times.
7. **A fire floor in the UI.** The engine already supports `sim.Evacuation{FireFloor}`. A floor picker on the Evacuation mode, and the fire floor and the floors above in the evacuation scenario.
8. **Passenger traits.** Wheelchair users (about twice the floor space, longer transfer), luggage in hotels. This lowers real capacity, especially in the hotel preset.
9. **Destination dispatch and a dispatch comparison.** The brief names it, and it sits third in the cut line. Destination dispatch lets fewer cars meet up-peak, which could change a recommendation.
10. **Door, sensor and overload faults** as what-ifs: a door that won't close holds a car; an overload blocks it.
11. **More one-click fixes.** For a capacity failure, "Apply the recommended design"; for EN's 60 s travel time, a faster fire service car; for blind hoistways, a hint about the emergency door spacing.

### Lower value or refinements (record, don't build unless asked)

12. Sky lobbies and more than 4 zones; a car size per zone; lobby crowding between zones (ADR-0011).
13. The ADA centered-door size (80 × 51 in), once the door position is an input; wide stretcher cars (stretcher across the car).
14. An Inspector tab (one passenger's trip, a car's event log), and timeline scrubbing.
15. Minimum door dwell in the sizing formula (it is about 13% optimistic; the verdict already uses the simulation).
16. A server-side PDF file instead of print to PDF.
17. Rope sway and comfort metrics; stack effect.

### Handoff (in the wrap-up sessions)

18. **README** rewritten for the finished product: the verdict, zoning, one-click fixes, the report, and how to run and test.
19. **A design doc**: one page linking the ADRs in order, with the architecture diagram and the key findings (20-floor office, 60-floor tower).
20. **A demo script** (3–5 minutes): preset, Recommend, safety check, one-click fix, zoned tower, report, fire recall and stuck car. Then record the video.
21. **A clause verification pass**: mark rules checked against the actual code text where possible, and list those still UNVERIFIED.

## Noticed along the way (small)

- The car size and fire service sections are in the left column below the elevators. A verdict fix button now reaches them; a link from a checklist item to the field would also help.
- The car size hint is long when no stretcher car fits; it could be one sentence plus the ⓘ.
- `docs/next-chat-prompt.md` describes the 2026-11-30 session and needs refreshing for the next one.
