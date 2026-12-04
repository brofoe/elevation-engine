<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/banner-dark.svg">
    <img src="docs/images/banner-light.svg" alt="Elevation Engine: size, simulate and safety-check the elevators of a high-rise" width="100%">
  </picture>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white" alt="Go 1.26">
  <img src="https://img.shields.io/badge/codes-ASME%20A17.1%2FIBC%20%C2%B7%20EN%2081-2357c6" alt="Codes: ASME A17.1/IBC and EN 81">
  <img src="https://img.shields.io/badge/runs-offline%2C%20one%20binary-142033" alt="Runs offline as one binary">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-5f6b7d" alt="License: MIT"></a>
</p>

<p align="center"><b>An elevator design tool for high-rise architects: how many cars, how large, how fast, and is it safe and compliant?</b></p>

<p align="center">
  <a href="#key-features">Key features</a> •
  <a href="#how-to-use">How to use</a> •
  <a href="#installation">Installation</a> •
  <a href="#customization">Customization</a> •
  <a href="#architecture">Architecture</a> •
  <a href="#project-goals-and-limits">Project goals</a> •
  <a href="docs/README.md">Docs</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/hero-dark.png">
    <img src="docs/images/hero-light.png" alt="The Simulate tab: a 20-floor office with six stretcher cars running in 3D, meeting its targets and ready for review" width="100%">
  </picture>
</p>

> [!IMPORTANT]
> A screening aid, not a compliance certification. Every code clause and limit is marked unverified until checked against the adopted code edition. The authority having jurisdiction and a qualified elevator consultant decide compliance.

## Key features

### From a preset to a design in one click

Start from one of six buildings, from a 12-floor office to a 60-floor supertall, or enter your own. **Recommend a design** sizes the group with the CIBSE Guide D up-peak method, using S-curve flight times. It picks the fewest cars that meet the interval and handling-capacity targets, then the smallest car, then the slowest speed. The design check updates as you type, and you can override any value.

### Watch it run, in 2D or 3D

A deterministic engine moves every car and passenger in 100 ms ticks, with jerk-limited motion, door timing, Poisson arrivals and collective control. Play it at 1×, 10× or 100× under up-peak, lunch, two-way or evacuation traffic. Click a car to take it out of service, make it stuck, or make it a fire service car.

### The three safety scenarios, as promised to the fire engineer

**Fire recall and firefighters' service.** A smoke alarm sends every car to the lobby. Firefighters then take the fire service cars to the floor below the fire. The run shows when all cars are recalled, how many people are left at landings, and when crews arrive.

<p align="center"><img src="docs/images/recall.png" alt="A live fire recall: two fire service cars at floor 19 below the fire, the other cars recalled to the lobby" width="90%"></p>

**Evacuation by elevator.** The fire floor and the floors near it empty first, with the fire service cars held for firefighters. The run reports 50%, 90% and 100% of occupants out, against your target. **Power loss on standby power.** The cars stop, the generator lowers them in turn, and limited service follows. Every possible standby supply is simulated with its kW, which tells you how big the generator must be.

<p align="center"><img src="docs/images/evac.png" alt="Evacuation chart of occupants out over time, and the standby power sizing table" width="75%"></p>

### Towers one group can't serve

When no single group meets the targets, the building is split into up to four zones above the main lobby. Each zone is sized, simulated and checked on its own, then combined for the building.

<p align="center"><img src="docs/images/zoned.png" alt="A 60-floor supertall in 3D, split into low-, mid- and high-rise zones" width="90%"></p>

### Code rules as data, with one-click fixes

40 cited rules cover ASME A17.1/IBC, EN 81 and design guidance. Each rule compares named facts with limits. An unanswered question stays "needs input" and is never taken as a no. Many failures come with a fix you apply in one click: stretcher cars, code-minimum fire service cars, or enough cars on standby power to meet the target.

### Compare two designs

Workspaces A and B sit side by side. "B is A with 8 cars" builds the usual question in one click. A measure is marked better only when the difference is beyond simulation noise. The comparison prints, or exports as CSV.

<p align="center"><img src="docs/images/compare.png" alt="Compare tab: 6 cars against 8, with a bottom line and the better value marked" width="90%"></p>

### A report for the code official

The report has one verdict and the actions to take. It prints to PDF with a drawing-sheet title block and a "not a compliance certification" stamp. It also exports as an Excel workbook with every simulated run, as CSV and as JSON, in metric or imperial units. Energy use and yearly operating cost are included for the owner. The assumptions and the code rules modelled print as a companion document.

<p align="center"><img src="docs/images/report.png" alt="The architect report with its title block, verdict and action list" width="90%"></p>

### Runs as slides

Capture a live run as an immutable slide with an accession number and a SHA-256 hash. The Inspector zooms from the whole run down to one door cycle, and you can probe any point and pin notes. A saved project replays its run exactly, what-ifs included.

## How to use

Start the web UI. It offers a three-minute guided tour on the first visit:

```sh
elevation-engine serve                 # opens http://localhost:8080
```

In the UI, the flow is:

1. **Pick a building**, or customize floors, population and targets.
2. **Recommend a design**, and override anything.
3. **Answer the code questions:** ASME A17.1/IBC or EN 81, the fire floor, and what the drawings show, such as standby power or an evacuation target.
4. **Run the safety check** for one verdict, with fixes.
5. **Compare** with another design, then **print the report**.

The same engine runs from the command line. Recommend a design for a building:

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

Check the design by simulation over 20 seeded runs:

```text
$ elevation-engine validate -floors 20 -population 1200
REQUIREMENT CHECK: arrivals at the target, 12% of 1200 people per 5 minutes
                          Target  Simulated (95% CI)  Result
              Interval s   <= 30          28.0 ± 0.4    pass
     Delivered per 5 min     144         143.3 ± 1.3    pass
Simulation confirms the design meets the targets at the required demand.
```

Run the safety scenarios and the code checklist, here under EN 81 with the fire on floor 14:

```sh
elevation-engine check -floors 20 -population 1200 -code en81 -fire-floor 14
```

Evaluate a design of your own, or a building that needs zoning:

```sh
elevation-engine size -floors 20 -population 1200 -cars 4 -load 1000 -speed 2.5
elevation-engine size -floors 60 -floor-height 4 -population 3540
```

Simulate passengers tick by tick, or as an event log:

```sh
elevation-engine run -cars 3 -rate 30 -minutes 2 -log events
```

Add `-json` to `size`, `validate` or `check` for machine-readable output.

## Installation

You need [Go 1.26 or newer](https://go.dev/dl/). The UI, three.js and OpenSeadragon are embedded in the binary, so nothing is downloaded at run time and the app works offline.

**From a clone:**

```sh
git clone https://github.com/brofoe/elevation-engine.git
cd elevation-engine
go run ./cmd/elevation-engine serve       # or: go install ./cmd/elevation-engine
```

**With `go install`:**

```sh
go install github.com/brofoe/elevation-engine/cmd/elevation-engine@latest
```

While the repository is private, `go install` also needs `GOPRIVATE=github.com/brofoe` and Git access to the repository.

**Server flags:** `-addr localhost:8081` for another port, `-open=false` to skip opening the browser, `-data path/to/slides.db` to choose where slides are stored, or `-data ""` to run without the slide store.

## Customization

- **Building code.** A code family is one JSON file in [`compliance/rules/`](compliance/rules): its header holds everything code-specific, and each rule cites its clause. Neither the Go nor the JavaScript has a branch for any particular code. See [Adding a code](docs/ADDING-A-CODE.md).
- **Targets.** The maximum interval and minimum 5-minute handling capacity are set per project, in the UI or with `-max-interval` and `-min-hc5`.
- **Declarations.** The questions only the architect can answer: standby power, evacuation target, lobbies, fire service operation. In the UI they are a checklist, and on the CLI they are `-declare name=yes|no|number`.
- **Units and theme.** Metric or imperial for display and every export; the engine stays SI. The light theme is a drafting sheet and the dark theme is a blueprint.
- **Projects.** Save a project as a file that replays deterministically, what-ifs included, and load it on any machine.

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
- **A pure engine.** Only `cmd`, `server` and `store` do I/O. The browser never computes engine numbers: it only draws frames and converts units.
- **Parallel and cached.** Monte Carlo seeds run on a goroutine pool, with results stored by seed index so the output doesn't depend on scheduling. The server caches simulations by design, so changing the code or a declaration re-checks instantly.
- **Small footprint.** Two direct dependencies: `coder/websocket`, and `modernc.org/sqlite` (pure Go, no cgo). three.js and OpenSeadragon are vendored unmodified.

```text
cmd/elevation-engine/   CLI: serve, size, validate, check, run
sim/                    simulation engine
design/                 analytical sizing, presets, zoning
study/                  Monte Carlo validation and safety scenarios
compliance/             rule engine; rules/ holds one JSON file per code family
energy/ metrics/        energy per trip; measures of a finished run
scenario/               project files and deterministic replay
report/                 architect report and comparison documents
slide/ store/           runs as slides; SQLite storage
server/                 HTTP and WebSocket API; static/ is the embedded UI
docs/                   design doc, assumptions, decision records, roadmap
```

## Development

```sh
go vet ./... && gofmt -l . && go test ./...
go test ./cmd/elevation-engine ./report ./compliance -update   # regenerate golden files after an intended change
```

- **103 test functions:** unit, determinism and replay tests, plus golden files for every architect-facing output (the CLI reports, and the report's HTML, CSV, workbook and verdict).
- **The code rules table** in the assumptions document is generated from the rule files, and a test keeps the two in step.
- **33 decision records** in [docs/adr](docs/adr), each with the options considered, and a [fix log](docs/FIXES.md) recording each fix's cause and guard.

The UI is plain HTML, CSS and JavaScript with no build step, embedded with `go:embed`: rebuild or restart `serve` after editing `server/static/`.

## Documentation

| Document | What it holds |
|---|---|
| [Design doc](docs/DESIGN.md) | Requirements traced to features, architecture, tool choices, testing, and how the plan adapted. |
| [Assumptions and code rules](docs/ASSUMPTIONS.md) | What is modelled, and every code rule checked, cited and marked unverified. The app serves it as a printable page. |
| [Decision records](docs/adr) | 33 ADRs, one per decision. |
| [Roadmap](docs/ROADMAP.md) | Status against the brief, and what would come next. |
| [Demo script](docs/DEMO.md) | The walkthrough, shot by shot. |
| [Documentation index](docs/README.md) | Everything else. |

## Project goals and limits

Elevation Engine helps an architect reach a **defensible design early**: the right number, size and speed of cars, a check of that design by simulation, and a list of the code questions still open. It favors breadth over precision. A cited, approximately right safety or compliance check beats a more precise version of something already covered, and accuracy is refined only where an error could flip a verdict.

It is not a substitute for a traffic consultant's study or a code review. Known limits are recorded with each decision and in the [roadmap](docs/ROADMAP.md). They include: minimum door dwell is left out of the sizing formula (the verdict uses the simulation), smoke spread and firefighters' response time are not modelled, and zoned buildings have no sky lobbies.

## License

Elevation Engine is released under the [MIT License](LICENSE). The vendored [three.js](server/static/vendor/three/LICENSE) and [OpenSeadragon](server/static/vendor/openseadragon/LICENSE.txt) keep their own licenses.
