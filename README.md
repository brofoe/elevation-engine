<p align="center">
  <img src="docs/images/banner.svg" alt="Elevation Engine: size, simulate and safety-check the elevators of a high-rise" width="100%">
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white" alt="Go 1.26">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-5f6b7d" alt="License: MIT"></a>
</p>

Elevation Engine sizes, simulates and safety-checks the elevators of a high-rise. Give it floors, population and targets and it recommends how many cars of what size and speed, validates that by simulation, runs fire recall, power loss and evacuation, and checks the design against ASME A17.1/IBC or EN 81. It is a screening aid, not a compliance certification.

![The Simulate tab: a 20-floor office with six stretcher cars running in 3D, meeting its targets and ready for review](docs/images/hero.png)

## Quick start

You need [Go 1.26 or newer](https://go.dev/dl/).

```sh
git clone https://github.com/brofoe/elevation-engine.git
cd elevation-engine
go run ./cmd/elevation-engine serve
```

The app opens at `http://127.0.0.1:8080` and works offline. The first run takes longer because it compiles. Use `-addr` to change the port and `-open=false` to keep the browser from opening.

In the app:

1. Pick a building preset.
2. Press **Recommend a design**.
3. Press **Run safety check** to get the verdict and the fixes.
4. Open **Report** to print it or download it.

## Where to start

- **Take the tour.** The app offers a three-minute guided tour on the first visit, and the **Tour** button replays it.
- **Read the [design doc](docs/DESIGN.md).** It maps each customer requirement to the feature that meets it and the tests that prove it.
- **Read the engine.** `sim/sim.go` holds the simulation step and `design/uppeak.go` holds the sizing formulas.
- **Read the code rules.** Each code family is one JSON file in [`compliance/rules/`](compliance/rules).

## What it does

- Recommends the fewest cars, the smallest car and the slowest speed that meet the interval and handling-capacity targets, then checks the result over 20 seeded simulations, including lunch and two-way traffic.
- Checks the design against 40 cited rules from ASME A17.1/IBC and EN 81, each marked unverified, and applies a fix in one click.
- Simulates fire recall with firefighters' service, power loss on standby power, and evacuation by elevator, all judged against your evacuation target.
- Splits towers that one group can't serve into up to four zones.
- Compares two designs side by side, for example 6 cars against 8, and ignores differences that fall within simulation noise.
- Produces a report as PDF, Excel, CSV or JSON, in metric or imperial units, including energy use and operating cost.

## Command line

The same engine runs from a terminal:

```sh
go run ./cmd/elevation-engine size -floors 20 -population 1200       # recommend a design
go run ./cmd/elevation-engine validate -floors 20 -population 1200   # check it by simulation
go run ./cmd/elevation-engine check -floors 20 -population 1200 -code en81 -declare standbyPower=yes,evacuationTargetMin=20
```

Add `-json` for machine-readable output, or `-h` to list a command's options.

## Layout

```text
cmd/elevation-engine/   command line: serve, size, validate, check, run
sim/                    simulation engine (no I/O, seeded, 100 ms ticks)
design/                 analytical sizing, presets, zoning
study/                  Monte Carlo validation and safety scenarios
compliance/             rule engine; rules/ holds one JSON file per code family
energy/ metrics/        energy per trip; measures of a finished run
scenario/               project files and deterministic replay
report/                 report and comparison documents
slide/ store/           captured runs; SQLite storage
server/                 HTTP and WebSocket API; static/ is the embedded UI
docs/                   design doc, assumptions, decision records
```

## Development

```sh
go vet ./... && gofmt -l . && go test ./...
go test ./cmd/elevation-engine ./report ./compliance -update   # after an intended output change
```

The UI is embedded with `go:embed`, so restart `serve` after you edit `server/static/`.

## Screenshots

| | |
|---|---|
| ![Code checklist with cited, unverified items and a one-click fix](docs/images/checklist.png) | ![Two ways to get fire service cars: separate cars or stretcher cars in the group](docs/images/fire-service-cars.png) |
| ![Fire recall: all cars recalled in 33 s, 5 people left at landings, crews below the fire at 51 s](docs/images/scenario-recall.png)<br>![Evacuation by elevator: 50%, 90% and 100% out against a 30-minute target](docs/images/scenario-evacuation.png) | ![Power loss on standby power: longest time trapped, service and kW for each standby supply](docs/images/scenario-power.png) |
| ![Compare: 6 cars against 8, with the better value of each measure marked](docs/images/compare.png) | ![The report: title block, verdict, design and capacity](docs/images/report.png) |

## Docs

- [Design doc](docs/DESIGN.md): requirements, architecture, tool choices and testing.
- [Assumptions and code rules](docs/ASSUMPTIONS.md): what the simulator models and every code rule it checks.
- [Decision records](docs/adr): one ADR per decision.
- [Index](docs/README.md): everything else.

## License

[MIT](LICENSE). The vendored [three.js](server/static/vendor/three/LICENSE) and [OpenSeadragon](server/static/vendor/openseadragon/LICENSE.txt) keep their own licenses.
