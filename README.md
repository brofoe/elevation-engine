<p align="center">
  <img src="docs/images/banner.svg" alt="Elevation Engine: size, simulate and safety-check the elevators of a high-rise" width="100%">
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white" alt="Go 1.26">
  <img src="https://img.shields.io/badge/codes-ASME%20A17.1%2FIBC%20%C2%B7%20EN%2081-2357c6" alt="Codes: ASME A17.1/IBC and EN 81">
  <img src="https://img.shields.io/badge/runs-offline%2C%20one%20binary-142033" alt="Runs offline as one binary">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-5f6b7d" alt="License: MIT"></a>
</p>

<p align="center"><b>An elevator design tool for high-rise architects: how many cars, how large, how fast, and is it safe and compliant?</b></p>

<p align="center">
  <a href="#features">Features</a> •
  <a href="#getting-started">Getting started</a> •
  <a href="#a-ride-through-the-design">Feature tour</a> •
  <a href="#architecture">Architecture</a> •
  <a href="#development">Development</a> •
  <a href="docs/README.md">Docs</a>
</p>

<p align="center">
  <img src="docs/images/demo.gif" alt="A walk through the app: Recommend a design for a 20-floor office, the live run in 3D in the light and dark themes, a fire recall, the safety check, a captured slide in the Inspector, 6 cars against 8 in Compare, and the printable report" width="100%">
</p>

> [!IMPORTANT]
> A screening aid, not a compliance certification. Every code clause and limit is marked unverified until checked against the adopted code edition. The authority having jurisdiction and a qualified elevator consultant decide compliance.

## Features

- **[Recommend a design](#recommend-a-design):** the fewest cars, smallest car and slowest speed that meet your targets.
- **[A code checklist](#fix-what-the-code-flags):** 40 cited rules (ASME A17.1/IBC, EN 81 and guidance), with one-click fixes.
- **[Three safety scenarios](#one-verdict-and-the-three-safety-scenarios):** fire recall, power loss on standby power, evacuation by elevator.
- **[Live in 2D or 3D](#watch-it-run-and-pull-the-alarm):** every car and passenger, with what-ifs during the run.
- **[Zoning](#towers-one-group-cant-serve):** towers one group can't serve are split into up to four zones.
- **[Compare A and B](#compare-two-designs):** 6 cars against 8 in one click, with simulation noise never counted as a difference.
- **[A report for the code official](#the-report):** PDF, Excel, CSV and JSON, with energy use and operating cost.
- **[Runs as slides](#runs-as-slides):** capture a run and zoom from the whole run down to one door cycle.
- **[A command line](#from-the-terminal):** size, validate and check from a terminal, with JSON output.

## Getting started

Elevation Engine is one Go program with the web UI built in, so it needs nothing else and runs offline. You need [Go 1.26 or newer](https://go.dev/dl/) and [Git](https://git-scm.com/downloads).

```sh
git clone https://github.com/brofoe/elevation-engine.git
cd elevation-engine
go run ./cmd/elevation-engine serve
```

Your browser opens the app at `http://127.0.0.1:8080`. The first run compiles the program, so it takes a little longer. Press <kbd>Ctrl</kbd>+<kbd>C</kbd> to stop it. Options: `-addr localhost:8081` for another port, `-open=false` to skip opening the browser, and `-data ""` to run without the slide store.

### In the browser

The first visit offers a three-minute guided tour that drives every step below; the **Tour** button plays it again.

1. **Pick a building** from six presets of 12 to 60 floors, or enter your own floors, population and targets.
2. Press **Recommend a design**, then override any value. The design check updates as you type.
3. In **Code & fire**, choose ASME A17.1/IBC or EN 81, set the fire floor, and answer what the drawings show.
4. Press **Run safety check** for one verdict, with the actions to take and one-click fixes.
5. Weigh it against another design in **Compare A·B**, and print or download the report from **Report** or **Export**.

### From the terminal

The same engine runs from the command line. `size` recommends a design, `validate` checks it over 20 seeded simulations (and under lunch and two-way traffic), and `check` runs the safety scenarios and the code checklist:

```sh
go run ./cmd/elevation-engine size -floors 20 -population 1200
go run ./cmd/elevation-engine validate -floors 20 -population 1200
go run ./cmd/elevation-engine check -floors 20 -population 1200 -code en81 -declare standbyPower=yes,evacuationTargetMin=20
```

<p align="center">
  <img src="docs/images/term-size.png" alt="Output of size: recommended 6 cars of 1250 kg at 3.5 m/s, with interval, handling capacity and waits, and the best design for each car count" width="100%">
</p>

Add `-json` for machine-readable output and `-h` to list a command's options. `go install ./cmd/elevation-engine` puts `elevation-engine` on your PATH (in `$(go env GOPATH)/bin`).

<details>
<summary><b>Sample <code>check</code> output</b></summary>

<p align="center">
  <img src="docs/images/term-check.png" alt="Output of check: one car out of service, Phase I recall, Phase II firefighter service, power loss for each standby supply, evacuation by elevator, then the checklist summary and two failed items with their clauses and fixes" width="100%">
</p>

</details>

## A ride through the design

One building from preset to verdict: the **20-floor office**, 1,200 people above the lobby, with the default targets of a car leaving the lobby at least every 30 s and 12% of the people carried in 5 minutes.

### Recommend a design

**Recommend a design** sizes the group with the CIBSE Guide D up-peak method, using flight times from the engine's jerk-limited motion. It tries every car count up to eight with each car size and speed, and picks the fewest cars, then the smallest car, then the slowest speed: here, six 1,250 kg cars at 3.5 m/s.

<p align="center">
  <img src="docs/images/design-check.png" alt="Design check card: 6 cars of 1,250 kg at 3.5 m/s meet the targets, with a 26.0 s interval against 30 s and a 12.3% handling capacity against 12%" width="48%">
</p>

### Fix what the code flags

Each checklist item cites its clause, is marked unverified, and says what the design shows and how to fix it. An unanswered question stays "needs input", never a no. Here IBC wants two stretcher-sized fire service cars of at least 3,500 lb (1,588 kg), so the app offers two fixes: add two separate fire service cars, or make the group's cars 1,600 kg stretcher cars. **Compare both in A·B** weighs them in one click.

<table>
  <tr>
    <th width="50%">The checklist: cited, unverified, with the fix</th>
    <th width="50%">Two ways to get fire service cars</th>
  </tr>
  <tr>
    <td valign="top"><img src="docs/images/checklist.png" alt="Code checklist: 2 fail, 2 warn, 11 need input, 6 pass, 2 not applicable. The fire service access elevators item cites IBC 2021 sections 3007.1 and 3007.2, unverified, and offers a one-click fix" width="100%"></td>
    <td valign="top"><img src="docs/images/fire-service-cars.png" alt="Fire service cars, choose 1 of 2: add 2 separate fire service cars (6 + 2 cars, 8 hoistways) or make the group's cars stretcher cars (6 × 1,600 kg at 5 m/s, 6 hoistways), or compare both in A·B" width="100%"></td>
  </tr>
</table>

### One verdict, and the three safety scenarios

**Run safety check** simulates the design under the morning rush, lunch, two-way traffic and one car out of service, then through the three safety scenarios:

- **Fire recall and firefighters' service:** when all cars are recalled to the lobby, who is left at landings, and when crews reach the floor below the fire.
- **Evacuation by elevator:** the fire floor and its neighbours first, two cars held for firefighters; 50%, 90% and 100% out against your target.
- **Power loss on standby power:** the generator lowers the cars in turn, then runs limited service. Every supply is simulated with its kW, which sizes the generator.

The result is one verdict with the actions to take. A missed evacuation target fails the design; fire recall is measured, not judged, since the codes set no time for it.

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/images/scenario-recall.png" alt="Fire recall: all cars recalled in 33 s, 5 people left at landings to use the stairs, crews at floor 19 below the fire 51 s after the alarm" width="100%">
      <img src="docs/images/scenario-evacuation.png" alt="Evacuation by elevator, pass: 50% out in 12.5 min, 90% in 19.7 min, everyone in 21.8 min against a 30-minute target, with a chart of occupants out over time" width="100%">
    </td>
    <td width="50%" valign="top">
      <img src="docs/images/scenario-power.png" alt="Power loss on standby power, pass: longest trapped 96 s, full service on standby, 560 kW for 6 cars, and a table of standby supplies from 1 to 6 cars with their kW, trapped time, service and evacuation time" width="100%">
    </td>
  </tr>
</table>

### Watch it run, and pull the alarm

The live view runs the same engine the verdict uses, in 2D or 3D at 1×, 10× or 100×, under up-peak, lunch, two-way or evacuation traffic. **Power loss** and **Fire recall** are one click during the run, and clicking a car takes it out of service, makes it stuck, or makes it a fire service car.

<p align="center">
  <img src="docs/images/live-recall.png" alt="Live run during a fire recall: the fire on floor 20, two fire service cars at floor 19, four cars recalled to the lobby, and the banner's figures for recall time, people left at landings and crew arrival" width="70%">
</p>

### Towers one group can't serve

When no single group meets the targets, the building is split into up to four zones served from the main lobby, each sized, simulated and checked, then combined. The 60-floor supertall preset becomes three zones with 21 cars.

<p align="center">
  <img src="docs/images/zoned.png" alt="A 60-floor supertall in 3D, split into low-, mid- and high-rise zones, with the per-zone interval and handling capacity in the design check" width="100%">
</p>

### Compare two designs

Workspaces A and B hold two designs, and **B is A with 8 cars** builds the usual question in one click. A measure is marked better only when the difference is beyond simulation noise, and a bottom line sums it up. The comparison prints or downloads as CSV.

<p align="center">
  <img src="docs/images/compare.png" alt="Compare tab: 6 cars against 8, with the bottom line (better on 21 of 35 measures: A on 7, B on 14) and the better value of each measure marked" width="100%">
</p>

### The report

One verdict and the actions to take, printed to PDF with a drawing-sheet title block and a "not a compliance certification" stamp, or downloaded as an Excel workbook (a sheet per part and every simulated run), CSV or JSON. It follows the units shown, includes energy use and yearly operating cost, and has the assumptions and modelled code rules as a companion document.

<p align="center">
  <img src="docs/images/report.png" alt="The architect report: title block, verdict with one advisory warning, building and design, and the capacity table with formula and simulation side by side" width="100%">
</p>

### Runs as slides

**Capture slide** keeps the run so far as an immutable slide with an accession number and a SHA-256 hash. The Inspector shows car paths, people waiting and car load on one time axis: zoom from the whole run to one door cycle, click any point to see what happened, and pin notes.

<p align="center">
  <img src="docs/images/inspector.png" alt="The Inspector: slide RUN-2026-000001 with car paths, waiting and car load panels, and the slide's accession, run, scan size and SHA-256" width="100%">
</p>

## Customization

- **Building code:** a code family is one JSON file in [`compliance/rules/`](compliance/rules), with no code-specific branches in Go or JavaScript. See [Adding a code](docs/ADDING-A-CODE.md).
- **Targets and declarations:** interval and handling capacity per project; the architect's answers (standby power, evacuation target, lobbies) in the UI or with `-declare name=yes|no|number`.
- **Units, theme and projects:** metric or imperial for display and every export (the engine stays SI), a drafting-sheet light theme and a blueprint dark theme, and **Save**/**Load** of projects that replay deterministically, what-ifs included.

## Architecture

<p align="center">
  <img src="docs/images/architecture.png" alt="Architecture: five layers of Go packages. Interfaces (browser UI, command line), delivery (server, store: the only I/O), outputs (report, slide), analysis (scenario, compliance, study) and the engine (design, sim, energy, metrics), each importing only from its own layer or below" width="100%">
</p>

- **Deterministic engine:** no I/O and no clock; time is integer ticks of 100 ms and all randomness comes from one seeded generator, so saved projects replay exactly.
- **The browser never computes an engine number:** it draws the frames the server streams and converts units.
- **Simulations are cached by design,** so changing the code, a declaration or the car size re-checks instantly.

| Built with | Why |
|---|---|
| Go 1.26, mostly the standard library | Engine, server, CLI and report in one binary; goroutines run Monte Carlo seeds in parallel; the Excel workbook is plain `archive/zip` and XML. |
| [coder/websocket](https://github.com/coder/websocket) | Streams the live run at 30 frames a second. |
| [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) | Stores slides in pure-Go SQLite, so the build needs no C compiler. |
| Plain HTML, CSS and JavaScript | No build step or framework; embedded and offline. |
| [three.js](https://threejs.org) r170, [OpenSeadragon](https://openseadragon.github.io) 5.0.1 | The 3D view and the slide viewer, vendored unmodified. |

The [design doc](docs/DESIGN.md) traces each requirement to a feature, and each decision has a record in [docs/adr](docs/adr).

## Development

```sh
go vet ./... && gofmt -l . && go test ./...
go test ./cmd/elevation-engine ./report ./compliance -update   # after an intended output change
```

103 test functions cover units, determinism and replay, with golden files for every architect-facing output. The code rules table in the assumptions document is generated from the rule files and locked by a test. The UI is embedded with `go:embed`, so restart `serve` after editing `server/static/`.

```text
cmd/elevation-engine/   command line: serve, size, validate, check, run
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

## Documentation

| Document | What it holds |
|---|---|
| [Design doc](docs/DESIGN.md) | Requirements traced to features, architecture, tool choices, testing, and how the plan adapted. |
| [Assumptions and code rules](docs/ASSUMPTIONS.md) | What is modelled, and every code rule checked, cited and marked unverified. |
| [Decision records](docs/adr) | 33 ADRs, one per decision. |
| [Roadmap](docs/ROADMAP.md) | Status against the brief, known limits, and what would come next. |
| [Documentation index](docs/README.md) | Everything else, including the fix log and demo script. |

## License

Elevation Engine is released under the [MIT License](LICENSE). The vendored [three.js](server/static/vendor/three/LICENSE) and [OpenSeadragon](server/static/vendor/openseadragon/LICENSE.txt) keep their own licenses.
