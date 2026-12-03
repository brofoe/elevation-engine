# ElevatorSim

Size, simulate and safety-check the elevators of a high-rise building. It is built for architects: start from a preset building, get a recommended elevator group, check it by simulation, run the safety scenarios (fire recall with firefighter service, power loss on standby power, evacuation by elevator), compare two designs, and print a report for the code official with a spreadsheet of the numbers.

> **Screening aid only, not a compliance certification.** Code clauses and limits are UNVERIFIED until checked against the adopted code editions. The authority having jurisdiction and a qualified elevator consultant decide compliance.

- **Design doc:** [docs/DESIGN.md](docs/DESIGN.md) (requirements, architecture, tool choices, testing).
- **Decisions:** [docs/adr](docs/adr), 33 records.
- **Assumptions and the code rules modelled:** [docs/ASSUMPTIONS.md](docs/ASSUMPTIONS.md), also in the app's Report tab as a printable page.
- **Demo script:** [docs/DEMO.md](docs/DEMO.md).

## Run it

You need [Go 1.26 or newer](https://go.dev/dl/). Everything else is in the repository: the UI, three.js and OpenSeadragon are embedded in the binary, so it works offline.

```
git clone <this repository>
cd ElevatorSim
go run . serve
```

The UI opens at http://localhost:8080.

- Use `-addr localhost:8081` if that port is taken.
- Use `-open=false` to skip opening the browser.
- Use `-data ""` to run without the slide store (captured runs are kept in a SQLite file).

## Using the UI

The tabs are **Simulate**, **Compare A·B**, **Report** and **Inspector**. The header has metric/imperial, light/dark, **Tour**, **Save**, **Load** and **Export**.

**New here? Take the tour.** It is offered on the first visit and from the **Tour** button: about three minutes, it drives the app through every step below, the three safety scenarios included, and gives your design back at the end.

1. **Pick a preset** (Building, left). There are six, from a 12-floor office to a 60-floor supertall that needs zoning. Edit floors, population and targets as needed.
2. **Press Recommend a design** (Elevators). It fills cars, rated load and speed with the smallest group that meets the targets, or a zoning plan. Any value can then be overridden. If those cars can't be the code's fire service cars, it shows both ways to get them (separate cars, or the group's cars as stretcher cars) with the hoistways each takes, and **Compare both** sets them side by side. **Car type** (Passenger or Stretcher) and **Fire service** (some of these cars, or separate ones) are switches in the same card; click a car in the run to make it a fire service car. The **Design check** (right) updates as you type.
3. **Watch it run** (center).
   - Controls: play/pause (Space), step (`.`), 1×/10×/100×, and a 2D or 3D view.
   - Traffic: up-peak, lunch, two-way or evacuation (fire floor first, with the fire service cars held for firefighters, as the safety check runs it).
   - What-ifs, all in one click:
     - **Power loss** and **Fire recall**: after a recall, firefighters take the fire service cars to the floor below the fire, marked on the shafts.
     - Click a car to take it out of service or make it stuck.
     - Click another recalled car to hand it to firefighters too (Phase II).
4. **Answer the code questions** (Code & fire, left; it unfolds from its title): ASME A17.1/IBC or EN 81, the fire floor, the declarations (such as the evacuation target), car size and a separate fire service car.
5. **Run safety check** (in the bar at the top, or along the bottom on a phone; it is always on screen). It simulates the morning rush, lunch and two-way traffic, one car out of service, fire recall with Phase II, evacuation and a power loss, then checks the code rules. The result is one verdict with the actions to take, often a one-click fix. Each safety scenario leads with its figures: evacuation has a chart of 50%, 90% and 100% out against the target, and the power loss a table of every standby supply in kW, to size the standby power in one click.
6. **Compare A·B.** For example, "B is A with 8 cars" puts 6 cars against 8 side by side, with the better value marked only when it is beyond simulation noise.
7. **Report.**
   - The printable report becomes a PDF via the browser's print dialog.
   - The Excel workbook and CSV hold the underlying numbers, every simulated run included.
   - JSON holds the raw results.
   - **Assumptions & code rules**, beside the report, is the short document of what the simulator assumes and every code rule it checks, cited and marked unverified. It prints with the same title block.
8. **Save** writes a project file. Loading it replays the run exactly, what-ifs included. **Capture slide** keeps a run as a zoomable slide in the Inspector.

## Command line

```
go run . size -floors 20 -population 1200         # recommend cars, size and speed (-json)
go run . size -floors 60 -floor-height 4 -population 3540   # too tall for one group: a zoning plan
go run . validate -floors 20 -population 1200     # Monte Carlo check of the design, 20 seeds in parallel
go run . check -floors 30 -population 1800 -code asme-ibc -declare standbyPower=yes,standbyCars=2,evacuationTargetMin=20
go run . run -cars 3 -rate 30 -minutes 2 -log events   # a raw simulation as an event log
```

## Tests

```
go vet ./... && gofmt -l . && go test ./...
go test . -update && go test ./report -update && go test ./compliance -update   # after an intended output change
```

The architect-facing outputs (the `size`, `validate` and `check` text, and the report's HTML, CSV, workbook and verdict) are locked by golden files. The code rules table in docs/ASSUMPTIONS.md is generated from the rule files and locked by a test.
