# Where we are, and ideas for improvement

Reassessed on 2026-12-01 against the NovoPath brief and the cut line in CLAUDE.md. Ideas are ranked by how much they change what an architect can conclude, and then by cost. Pick from the top; record a decision in an ADR when one is built.

## Where we are

| Brief area | Status |
|---|---|
| Recommender (formulas, validated by simulation) | Done: one group or up to 4 zones; accessible car sizes only (ADR-0004, 0005, 0011) |
| Architect report (wait, interval, HC5, checklist; PDF, CSV, JSON; metric/imperial) | Done, plus a title block with a design reference, an Excel workbook with every run (ADR-0009, ADR-0022), and energy use and operating cost (ADR-0025) |
| Compliance, both code families, data-driven | Done: 41 rules (18 ASME/IBC, 17 EN, 6 design guidance), cited and UNVERIFIED, advisories, one-click car remedies (ADR-0007, 0010, 0012); a code family is one rules file, added with no Go change (ADR-0023) |
| Safety scenarios | As our email promised (ADR-0027): a fire floor; Phase I recall, then firefighters take the fire service cars to the floor below the fire; evacuation fire floor first with the fire cars held, 50/90/100% against the target, on a chart; power loss with limited service and every standby supply sized in kW. One car out, stuck and out-of-service cars; all live what-ifs (ADR-0026). **Missing:** door, sensor and overload faults |
| Buildings and presets | Done: 6 presets from 12 to 60 floors, wide and slim |
| Traffic | Sized for up-peak; the lunch peak and mid-day two-way traffic are simulated for every design (wait, travel time, people carried per 5 min) and are live run modes (ADR-0024). **Missing:** down-peak and passenger traits (wheelchair, luggage) |
| Dispatch | Collective plus the evacuation dispatcher. **Missing:** cost-based group control, destination dispatch, head-to-head comparison |
| Physics | S-curve motion and door timing; energy per trip with or without regeneration (ADR-0025). **Missing:** rope sway and comfort |
| UI | One screen, presets, Recommend, live shafts, what-ifs, save/load replay, help everywhere, phone layout, workspaces A/B with Compare (ADR-0013), tabs, 3D view, Inspector with captured runs as zoomable slides (ADR-0014–0017). **Missing:** the Report dashboard |
| Process | 12 ADRs, a fix log, unit, determinism and golden tests. **Missing:** an up-to-date README or design doc, and the demo video |

The architect path, from preset to recommended design to safety check to verdict to fixes to report, works end to end for every preset, including the supertall one. The biggest gaps against the brief are **down-peak** and **dispatch comparison** (Phase II and power loss were added on 2026-12-02, ADR-0026).

## UI plan (decided with the user, 2026-12-01)

The audience is mainly the NovoPath review and the demo video, and first impressions count. Build in this order (structure first, because the tour walks through everything else):

1. ~~**Tabs and style.**~~ Done (ADR-0014). Top tabs as in the brief: Simulate (today's screen), Compare, Report, Inspector. The style moves to an *architectural presentation* look: warm neutrals, large type, soft shadows, a plan-drawing feel. It stays desktop first; phones keep working (2D view, stacked cards).
2. ~~**A 3D view**~~ Done (ADR-0015, ADR-0016), with a 2D / 3D switch on the live view; 2D stays the exact working view. All three levels of detail, aiming for a great-looking animation:
   - the core and cars: slabs, glass hoistways in zone colors, express sections shaded, smooth motion, doors, a floor label on each car;
   - people: figures queuing, boarding and riding, counterweights, cars colored by state;
   - the building: a translucent shell, lighting, fire recall as alarm lighting, and an automatic camera tour.

   three.js is bundled into the binary so the app works offline (ADR when built). The 3D view follows the same frames, what-ifs and recall as 2D.
3. **Report and Inspector tabs.**
   - Report: a dashboard (verdict, key tiles, charts) above the full live report, with Print/PDF, CSV and JSON; a Compare section when B exists. *Cut to the verdict and a few tiles if time is short.*
   - ~~Inspector~~ Done (ADR-0017), redirected with the user on 2026-12-01 to mirror a pathology LIS/IMS (the reviewer's domain): a captured run is a slide with an accession number and a hash, stored in SQLite, served as a Deep Zoom pyramid and opened in OpenSeadragon. Click any point for the floor's queue, the passengers (with their trip drawn) and the nearest car's stops; pin notes. ADR-0020 (user feedback, "easier to digest and read"): the slide is three panels on one time axis (car paths in a color per car, waiting in five steps, car load per car) with a key strip above it. Not built (the user chose the viewer and storage instead): case sign-off with amendments, an audit trail, a FHIR-style export.
4. **First run, tour and hints.** The tour is done (ADR-0028): offered on the first visit, it drives the app through the architect's path and the three safety scenarios, auto-play or step through. Not built: opening on the 60-floor showcase, and hints on single controls.
   - The first visit opens on the showcase (the 60-floor zoned tower in 3D, running); later visits reopen on what was used last, with workspaces remembered in the browser.
   - A "Take the tour" button plays a scripted story: preset → Recommend → safety check → one-click fix → zoned tower in 3D → Compare → fire recall → report. The viewer chooses auto-play (pausable, captioned, good for recording) or click-through.
   - First-visit hints for the less obvious features: what-ifs on cars, zones and splits, declarations and the code switch.

## Ideas, ranked

### High value: could change a verdict, or the brief asks for it by name

1. ~~**Compare A/B.**~~ Done (ADR-0013): workspaces A and B, and Compare. ADR-0018 added the one-click "B is A with N cars" and the comparison as a printable page (PDF) and a CSV. Energy and operating cost added (ADR-0025); core area once it exists.
2. **Hoistway and core area.** Architects size the core. From the car size and the code's clearances, give the hoistway's width and depth, then the core area per zone (shafts, lobby depth) and the floor area that zoning frees above the low-rise. This turns "21 cars" into square metres per floor, which is what the plan needs.
3. ~~**Lunch and down-peak traffic.**~~ Lunch and mid-day two-way done (ADR-0024), as advice next to the up-peak sizing. Down-peak is still missing.
4. ~~**Energy use and operating cost.**~~ Done (ADR-0025): energy per simulated trip from its S-curve, load and counterweight, regeneration on or off, scaled to a year by usage plus standby, priced with a tariff and maintenance; in the report, workbook, CSV, Compare and the Simulate tab.
5. ~~**Power loss on standby power.**~~ Done (ADR-0026). IBC and EN ask for standby power; the checklist only asks whether it's declared. Simulate a generator that runs N cars at a time (recall them in turn, then evacuate with N), and give the time to bring everyone down. This can make "standby power: yes" a measured result.

### Medium value: safety breadth and realism

6. ~~**Phase II firefighter service.**~~ Done (ADR-0026). A car under in-car control, called from the fire floor, that occupants can't use. The evacuation already removes firefighters' cars; Phase II would show the firefighters' own travel times.
7. ~~**A fire floor in the UI.**~~ Done (ADR-0027): in Code & fire strategy, used by every fire scenario, live and in the safety check.
8. **Passenger traits.** Wheelchair users (about twice the floor space, longer transfer), luggage in hotels. This lowers real capacity, especially in the hotel preset.
9. **Destination dispatch and a dispatch comparison.** The brief names it, and it sits third in the cut line. Destination dispatch lets fewer cars meet up-peak, which could change a recommendation.
10. **Door, sensor and overload faults** as what-ifs: a door that won't close holds a car; an overload blocks it.
11. **More one-click fixes.** For a capacity failure, "Apply the recommended design"; for EN's 60 s travel time, a faster fire service car; for blind hoistways, a hint about the emergency door spacing.

### Lower value or refinements (record, don't build unless asked)

12. Sky lobbies and more than 4 zones; a car size per zone; lobby crowding between zones (ADR-0011).
13. The ADA centered-door size (80 × 51 in), once the door position is an input; wide stretcher cars (stretcher across the car).
14. ~~An Inspector tab~~ (done, ADR-0017); timeline scrubbing of the live run; region annotations and note authors on slides.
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
