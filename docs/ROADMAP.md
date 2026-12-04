# Status and roadmap

Where the simulator stands against the project brief, and what would come next. Items are ranked by how much they would change what an architect can conclude, then by cost. A decision record is written when one is built.

## Status against the brief

| Brief area | Status |
|---|---|
| Recommender | Done. Up-peak formulas (CIBSE Guide D), validated by Monte Carlo simulation; one group or up to 4 zones; accessible car sizes only (ADR-0004, 0005, 0011). |
| Architect report | Done. Verdict and actions, wait, interval, HC5, checklist, energy and operating cost; printable PDF, CSV, Excel workbook and JSON, metric or imperial (ADR-0009, 0022, 0025). |
| Compliance | Done. ASME A17.1/IBC and EN 81 as data: 40 rules (18 ASME/IBC, 17 EN 81, 5 design guidance), each cited and marked unverified; a new code family is one rules file (ADR-0007, 0010, 0023). |
| Safety scenarios | Done. Fire recall with firefighters' service to the floor below the fire, evacuation by elevator against a target, power loss on standby power sized in kW, one car out of service, stuck and out-of-service cars as live what-ifs (ADR-0026, 0027, 0032). Not built: door, sensor and overload faults. |
| Buildings | Done. Six presets from 12 to 60 floors, wide and slim, and custom buildings. |
| Traffic | Sized for up-peak; lunch and mid-day two-way traffic simulated for every design (ADR-0024). Not built: down-peak, passenger traits (wheelchair, luggage). |
| Dispatch | Collective control and a fire-aware evacuation dispatcher. Not built: cost-based group control, destination dispatch, a head-to-head comparison. |
| Physics | S-curve motion, door timing, energy per trip with or without regeneration. Not built: rope sway, ride comfort. |
| UI | Single screen with presets, Recommend, 2D and 3D live views, one-click what-ifs, Compare A·B, Report, Inspector with captured runs as slides, guided tour, phone layout (ADR-0008, 0013 to 0020, 0028, 0031). |

## Next, ranked

### Could change a verdict

1. **Hoistway and core area.** From the car size and the code's clearances, give each hoistway's width and depth and the core area per zone, so "21 cars" becomes square metres per floor.
2. **Down-peak traffic**, beside the lunch and two-way profiles.
3. **Destination dispatch and a dispatch comparison.** Destination dispatch can let fewer cars meet up-peak, which could change a recommendation.
4. **Passenger traits.** Wheelchair users and luggage lower real capacity, most in the hotel preset.

### Safety breadth

5. **Door, sensor and overload faults** as what-ifs.
6. **More one-click fixes:** apply the recommended design on a capacity failure; a faster fire service car for EN 81's travel time limit.
7. **A clause verification pass:** mark rules checked against the adopted code text, and list those still unverified.

### Refinements

8. Sky lobbies, more than 4 zones, a car size per zone, lobby crowding between zones (ADR-0011).
9. Minimum door dwell in the sizing formula, which is about 13% optimistic; the verdict already uses the simulation (ADR-0005).
10. A server-side PDF file instead of print to PDF.
11. Timeline scrubbing of the live run; case sign-off and an audit trail for slides (ADR-0017).
12. Rope sway, ride comfort, stack effect.
