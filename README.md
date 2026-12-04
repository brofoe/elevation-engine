<div align="center">

<!-- BANNER: docs/images/banner.svg (1280 × 320). An original drawing in the app's blueprint style:
     a tower section with hoistways and cars on a dot grid, readable in light and dark.
     Use <picture> with banner-light.svg / banner-dark.svg if one image doesn't read in both. -->

# Elevation Engine

**Size, simulate and safety-check the elevators of a high-rise, from a preset building to a defensible verdict.**

One Go binary · works offline · ASME A17.1/IBC and EN 81 · metric or imperial

[Quick start](#quick-start) · [A ride through a design](#a-ride-through-a-design) · [Sample output](#sample-output) · [Architecture](#architecture) · [Documentation](docs/README.md)

</div>

<!-- HERO: docs/images/hero.png (about 1600 × 900, light theme). The Simulate tab with the
     20-floor office running in 3D, the Design check passing and the check bar visible. -->

> [!IMPORTANT]
> A screening aid, not a compliance certification. Every code clause and limit is marked unverified until checked against the adopted code edition. The authority having jurisdiction and a qualified elevator consultant decide compliance.

## Why

Architects have to fix a building's elevators early: how many cars, how large, how fast, and whether the design is safe and compliant once fire, power loss and evacuation are considered. Elevation Engine answers with one verdict and the actions to take. It sizes the group with the industry's up-peak formulas, confirms the result by simulation, runs the safety scenarios, checks the code rules, and prints a report for the code official with a spreadsheet of the numbers.

## Quick start

You need [Go 1.26 or newer](https://go.dev/dl/). The UI, three.js and OpenSeadragon are embedded in the binary, so nothing else is downloaded at run time.

```sh
go run ./cmd/elevation-engine serve      # opens http://localhost:8080
```

To install it as a command: `go install ./cmd/elevation-engine`, then `elevation-engine serve`. Flags: `-addr localhost:8081` for another port, `-open=false` to skip opening the browser, `-data ""` to run without the slide store.

New here? The app offers a three-minute guided tour on the first visit. It drives every step below and gives your design back at the end.

## What it does

| | |
|---|---|
| **Size** | Recommends cars, rated load and speed from the CIBSE Guide D up-peak method with S-curve flight times. Buildings one group can't serve are split into up to four zones. |
| **Simulate** | A deterministic engine: 100 ms ticks, jerk-limited motion, door timing, Poisson passengers and collective control. Each design is confirmed over 20 seeded runs in parallel, under up-peak, lunch and two-way traffic. |
| **Stress** | Fire recall with firefighters' service to the floor below the fire, evacuation by elevator against a target, power loss on standby power sized in kW, one car out of service. All of them also run live as one-click what-ifs. |
| **Comply** | 40 cited rules for ASME A17.1/IBC, EN 81 and design guidance, kept as data. A new code family is one JSON file. Many failures come with a one-click fix. |
| **Compare** | Two workspaces, A and B, side by side. A difference is marked only when it is beyond simulation noise. |
| **Report** | A printable report with a drawing-sheet title block, plus CSV, an Excel workbook of every run, and JSON, in metric or imperial units. |
| **Inspect** | Captured runs become zoomable slides with an accession number and a SHA-256 hash, which you can probe and annotate. |

## A ride through a design

<!-- DEMO VIDEO: a 3 to 5 minute recording following docs/DEMO.md. Upload it to the GitHub
     release or as a repository asset, then link it here with a poster frame:
     [![Watch the demo](docs/images/demo-poster.png)](VIDEO_URL) -->

### <kbd>L</kbd> Pick a building

Six presets, from a 12-floor office to a 60-floor supertall that needs zoning, or a custom building.

### <kbd>2</kbd> Recommend a design

One click fills cars, load and speed with the smallest group that meets the targets: fewest cars first, then the smallest car, then the slowest speed. The Design check updates as you type. The Elevators card also sets the car type (Passenger or Stretcher) and where the fire service cars come from: some of these cars, or separate ones.

### <kbd>3</kbd> Watch it run

2D or 3D, at 1×, 10× or 100×, under up-peak, lunch, two-way or evacuation traffic. Click a car to take it out of service, make it stuck, or make it a fire service car. **Fire recall** and **Power loss** show their figures as they happen, and they end with **Reset fire alarm** and **Restore power**.

<!-- GIF: docs/images/live-recall.gif (about 8 s, 1200 px wide). A fire recall at 10×: the cars
     return to the lobby, the two FS cars ride to the floor below the fire, the figures fill in. -->

### <kbd>4</kbd> Answer the code questions

Choose ASME A17.1/IBC or EN 81, set the fire floor, and declare what the drawings show, such as standby power or the evacuation target. An unanswered question stays "needs input". It is never taken as a no.

### <kbd>5</kbd> Run the safety check

The check simulates every scenario, then applies the code rules, and gives one verdict with the actions to take, often as one-click fixes. The evacuation is charted against its target, and the power loss is tabled for every standby supply.

<!-- SCREENSHOT: docs/images/verdict.png. The Safety & compliance card with a "Not ready" verdict,
     its one-click fix, and the evacuation chart. -->

### <kbd>6</kbd> Compare, report, keep

"B is A with 8 cars" puts two designs side by side. The report prints to PDF, with CSV and Excel files of the numbers. A saved project replays its run exactly, what-ifs included.

<!-- SCREENSHOT: docs/images/report.png. The first page of the printed report with its title block. -->

## Sample output

The same engine runs from the command line. Output from `size` for a 20-floor office of 1,200 people:

```text
$ elevation-engine size -floors 20 -population 1200
RECOMMENDED: 6 cars x 1250 kg (16 persons) at 3.5 m/s
  Interval 26.0 s | handling capacity 12.3% (148 people per 5 min) | round trip 155.9 s (textbook 150.4 s)
  Average wait 22.1 s | average ride 64.6 s | 12.8 passengers per trip, 9.5 stops

Best design for each car count:
  Cars  Load kg  Persons  Speed m/s  RTT s  Interval s  HC5 %  Avg wait s  Result
     5     1600       21        6.0  175.3        35.1   12.0        29.8    fail
     6     1250       16        3.5  155.9        26.0   12.3        22.1    pass
     7      800       10        5.0  116.5        16.6   12.0        14.1    pass
```

`validate` then checks the design over 20 seeded runs:

```text
$ elevation-engine validate -floors 20 -population 1200
REQUIREMENT CHECK: arrivals at the target, 12% of 1200 people per 5 minutes
                          Target  Simulated (95% CI)  Result
              Interval s   <= 30          28.0 ± 0.4    pass
     Delivered per 5 min     144         143.3 ± 1.3    pass
Simulation confirms the design meets the targets at the required demand.
```

Other commands: `check` (safety scenarios plus the code checklist, e.g. `-code en81`) and `run` (a raw simulation as an event log). Add `-json` for machine-readable output.

## Architecture

```mermaid
flowchart LR
  subgraph Engine ["Engine (no I/O)"]
    sim["sim<br/>ticks, motion, dispatch"]
    design["design<br/>up-peak sizing, zoning"]
    metrics["metrics"]
    energy["energy"]
  end
  subgraph Analysis
    study["study<br/>Monte Carlo, safety scenarios"]
    compliance["compliance<br/>rule engine + JSON rules"]
    scenario["scenario<br/>project files, replay"]
  end
  subgraph Output
    report["report<br/>HTML, CSV, XLSX, JSON"]
    slide["slide<br/>Deep Zoom scans"]
  end
  server["server<br/>HTTP, WebSocket, embedded UI"]
  store[("store<br/>SQLite")]
  cli["cmd/elevation-engine"]

  design --> sim
  study --> design & sim & metrics & energy
  compliance --> study
  scenario --> compliance
  report --> compliance & scenario
  slide --> scenario
  server --> report & slide & store
  cli --> server & compliance
```

- **Deterministic.** Time is kept in integer ticks, and all randomness comes from one seeded generator. The same inputs and seed give identical output, so a saved project replays exactly.
- **The engine is pure.** Only `cmd`, `server` and `store` do I/O. The browser never computes engine numbers: it only draws frames and converts units.
- **Code rules are data.** Each rule cites its clause, compares named facts with limits, and can offer a one-click fix. There is no code-specific branch in Go or JavaScript.
- **Small footprint.** Two direct dependencies: `coder/websocket`, and `modernc.org/sqlite` (pure Go, no cgo). three.js and OpenSeadragon are vendored unmodified.

## Project layout

```text
cmd/elevation-engine/   CLI: serve, size, validate, check, run
sim/               simulation engine
design/            analytical sizing, presets, zoning
study/             Monte Carlo validation and safety scenarios
compliance/        rule engine; rules/ holds one JSON file per code family
energy/ metrics/   energy per trip; measures of a finished run
scenario/          project files and deterministic replay
report/            architect report and comparison documents
slide/ store/      runs as slides; SQLite storage
server/            HTTP and WebSocket API; static/ is the embedded UI
docs/              design doc, assumptions, decision records, roadmap
```

## Quality

- **103 test functions**: unit, determinism and replay tests, and golden files for every architect-facing output (the CLI reports, and the report's HTML, CSV, workbook and verdict).
- **The code rules table** in the assumptions document is generated from the rule files, and a test keeps the two in step.
- **33 decision records** in [docs/adr](docs/adr), each with the options considered, and a [fix log](docs/FIXES.md) recording each fix's cause and guard.

```sh
go vet ./... && gofmt -l . && go test ./...
go test ./cmd/elevation-engine ./report ./compliance -update   # regenerate goldens after an intended change
```

## Documentation

The [design doc](docs/DESIGN.md) traces every customer requirement to a feature. [Assumptions and code rules](docs/ASSUMPTIONS.md) lists what is modelled and cited. Everything else is in the [documentation index](docs/README.md).

<!-- LICENSE: add a LICENSE file at the root, then a one-line "License" section here. -->
