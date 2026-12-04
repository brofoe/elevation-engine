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
  <a href="#customization">Customization</a> •
  <a href="#architecture">Architecture</a> •
  <a href="#development">Development</a> •
  <a href="docs/README.md">Docs</a>
</p>

<p align="center">
  <img src="docs/images/hero.png" alt="The Simulate tab: a 20-floor office with six stretcher cars running in 3D, meeting its targets and ready for review" width="100%">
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
- **[A command line](#5-or-work-from-the-terminal):** size, validate and check from a terminal, with JSON output.

## Getting started

Elevation Engine is one Go program. The web UI, three.js and OpenSeadragon are built into it, so there is nothing else to install and it runs offline. The commands are the same in PowerShell, Command Prompt and macOS or Linux terminals.

### 1. Install Go and Git

You need [Go 1.26 or newer](https://go.dev/dl/) and [Git](https://git-scm.com/downloads). Check that Go is installed:

```sh
go version
```

### 2. Get the code

Clone the repository and move into its folder:

```sh
git clone https://github.com/brofoe/elevation-engine.git
cd elevation-engine
```

While the repository is private, cloning needs a GitHub account with access to it.

### 3. Start the app

```sh
go run ./cmd/elevation-engine serve
```

The first run compiles the program, so it takes a little longer. Then your browser opens the app at the address printed, `http://127.0.0.1:8080`. Press <kbd>Ctrl</kbd>+<kbd>C</kbd> in the terminal to stop it.

<p align="center">
  <img src="docs/images/term-start.png" alt="A terminal running steps 1 to 3: go version, git clone, cd elevation-engine, then go run ./cmd/elevation-engine serve, which prints the app's address and where captured slides are stored" width="100%">
</p>

<details>
<summary><b>Server options</b></summary>

| Flag | Default | What it does |
|---|---|---|
| `-addr` | `localhost:8080` | The address to listen on. Use `-addr localhost:8081` if port 8080 is taken. |
| `-open` | `true` | Opens the browser at start. Use `-open=false` to skip it. |
| `-data` | `slides.db` in your user config folder | Where captured slides are stored. Use `-data ""` to run without the slide store. |

</details>

### 4. Design a building in the browser

On the first visit the app offers a guided tour of about three minutes that drives every step below. The **Tour** button in the header plays it again. To do it yourself:

1. **Pick a building** in the Building card: six presets from 12 to 60 floors, or your own floors, population and targets.
2. Press **Recommend a design**. The design check updates as you type, and you can override any value.
3. In **Code & fire**, choose ASME A17.1/IBC or EN 81, set the fire floor, and answer what the drawings show, such as standby power or an evacuation target.
4. Press **Run safety check** for one verdict, with the actions to take and one-click fixes.
5. Weigh it against another design in the **Compare A·B** tab. Print the report from the **Report** tab, or download the workbook from the **Export** menu.

[A ride through the design](#a-ride-through-the-design), below, follows these steps with screenshots.

### 5. Or work from the terminal

The same engine runs from the command line, in the `elevation-engine` folder. Recommend a design for 20 floors and 1,200 people:

```sh
go run ./cmd/elevation-engine size -floors 20 -population 1200
```

<p align="center">
  <img src="docs/images/term-size.png" alt="Output of size: recommended 6 cars of 1250 kg at 3.5 m/s, with interval, handling capacity and waits, and the best design for each car count" width="100%">
</p>

Check that design by simulation, over 20 seeded runs in parallel. The same command goes on to simulate lunch and two-way traffic:

```sh
go run ./cmd/elevation-engine validate -floors 20 -population 1200
```

<p align="center">
  <img src="docs/images/term-validate.png" alt="Output of validate: the formula against the simulation with 95% confidence intervals, and the requirement check passing; the lunch and two-way traffic follow" width="100%">
</p>

Run the safety scenarios and the code checklist. ASME A17.1/IBC is the default. Add `-code en81` for EN 81, `-fire-floor 14` to move the fire, or `-declare standbyPower=yes,evacuationTargetMin=20` to answer the code's questions.

```sh
go run ./cmd/elevation-engine check -floors 20 -population 1200
```

<p align="center">
  <img src="docs/images/term-check.png" alt="Output of check: one car out of service, Phase I recall, Phase II firefighter service, power loss for each standby supply, evacuation by elevator, then the checklist summary and two failed items with their clauses and fixes" width="100%">
</p>

Add `-json` to `size`, `validate` or `check` for machine-readable output, and `-h` to any command to list its options. With no command, `go run ./cmd/elevation-engine` runs a short simulation and prints it tick by tick.

### 6. Install the command (optional)

To run `elevation-engine` from any folder, install it. Here it sizes a 60-floor tower that no single group can serve, and recommends three zones:

```sh
go install ./cmd/elevation-engine
elevation-engine size -floors 60 -floor-height 4 -population 3540
```

<p align="center">
  <img src="docs/images/term-install.png" alt="go install, then elevation-engine size for a 60-floor tower: no single group of up to 8 cars meets the targets, so it recommends 3 zones and 21 cars" width="100%">
</p>

`go install` puts the program in the `bin` folder of your Go path (`go env GOPATH`). If the command isn't found, add that folder to your PATH. After that, `elevation-engine serve` starts the app from anywhere. To install without cloning, run `go install github.com/brofoe/elevation-engine/cmd/elevation-engine@latest`. While the repository is private, that also needs `GOPRIVATE=github.com/brofoe`.

## A ride through the design

One building from preset to verdict: the **20-floor office** preset, with 1,200 people above the lobby. The default targets are a car leaving the lobby at least every 30 s, and 12% of the people carried in 5 minutes.

### Recommend a design

**Recommend a design** sizes the group with the CIBSE Guide D up-peak method, using flight times from the engine's jerk-limited motion. It tries every car count up to eight with each car size and speed. It picks the fewest cars that meet the targets, then the smallest car, then the slowest speed: here, six 1,250 kg cars at 3.5 m/s. The interval, handling capacity, waits and round trip update as you type.

<p align="center">
  <img src="docs/images/design-check.png" alt="Design check card: 6 cars of 1,250 kg at 3.5 m/s meet the targets, with a 26.0 s interval against 30 s and a 12.3% handling capacity against 12%" width="48%">
</p>

### Fix what the code flags

The checklist runs as soon as there is a design. Each item cites its clause, is marked unverified, and says what the design shows and how to fix it. An unanswered question stays "needs input" and is never taken as a no. Here, IBC wants two fire service cars rated at least 3,500 lb (1,588 kg) that take a stretcher, and these cars are too small. The Elevators card offers the two ways to get them: add two separate fire service cars, or make the group's six cars 1,600 kg stretcher cars, re-sized to 5 m/s. **Compare both in A·B** weighs them in one click. This tour takes the second.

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

Answer the code questions in **Code & fire** and press **Run safety check**. The design is simulated under the morning rush, lunch and two-way traffic, and with one car out of service, then through the three safety scenarios with the fire on the top floor:

- **Fire recall and firefighters' service.** The alarm sends every car to the lobby, and firefighters take the fire service cars to the floor below the fire. Shown: when all cars are recalled, who is left at landings, and when the crews arrive.
- **Evacuation by elevator.** The fire floor and the floors near it empty first, with two cars held for firefighters. Shown: 50%, 90% and 100% of occupants out, against your target.
- **Power loss on standby power.** The cars stop, the generator lowers them in turn, then runs limited service. Every possible supply is simulated with its kW, which sizes the generator.

The result is one verdict with the actions to take: here *ready for review, with one advisory warning*, as in the screenshot at the top. A missed evacuation target fails the design. Fire recall is measured, not judged, since the codes set no time for it.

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

The live view runs the same engine the verdict uses, car by car and passenger by passenger, in 2D or 3D at 1×, 10× or 100×. Switch the traffic between up-peak, lunch, two-way and evacuation. **Power loss** and **Fire recall** are one click during the run, and clicking a car takes it out of service, makes it stuck, or makes it a fire service car. Here the alarm has sounded: the two fire service cars (FS) carry crews to floor 19, below the fire, and the other cars wait at the lobby with their doors open.

<p align="center">
  <img src="docs/images/live-recall.png" alt="Live run during a fire recall: the fire on floor 20, two fire service cars at floor 19, four cars recalled to the lobby, and the banner's figures for recall time, people left at landings and crew arrival" width="70%">
</p>

### Towers one group can't serve

When no single group meets the targets, the building is split into up to four zones served from the main lobby. Each zone is sized, simulated and checked on its own, then combined for the building. The 60-floor supertall preset becomes three zones with 21 cars.

<p align="center">
  <img src="docs/images/zoned.png" alt="A 60-floor supertall in 3D, split into low-, mid- and high-rise zones, with the per-zone interval and handling capacity in the design check" width="100%">
</p>

### Compare two designs

Workspaces A and B hold two designs, and **B is A with 8 cars** builds the usual question in one click. Both are checked the way the safety check does, side by side. A measure is marked better only when the difference is beyond simulation noise, and a bottom line sums it up. The comparison prints, or downloads as CSV.

<p align="center">
  <img src="docs/images/compare.png" alt="Compare tab: 6 cars against 8, with the bottom line (better on 21 of 35 measures: A on 7, B on 14) and the better value of each measure marked" width="100%">
</p>

### The report

The report has one verdict and the actions to take. It prints to PDF with a drawing-sheet title block, a design reference and a "not a compliance certification" stamp. It also downloads as an Excel workbook with a sheet per part and every simulated run, and as CSV or JSON. It follows the metric or imperial units shown, and includes energy use and yearly operating cost for the owner. The assumptions and the code rules modelled print as a companion document.

<p align="center">
  <img src="docs/images/report.png" alt="The architect report: title block, verdict with one advisory warning, building and design, and the capacity table with formula and simulation side by side" width="100%">
</p>

### Runs as slides

**Capture slide** keeps the run so far as an immutable slide with an accession number and a SHA-256 hash. The Inspector shows it as three panels on one time axis: car paths, people waiting and car load. You can zoom from the whole run down to one door cycle, click any point to see what happened there, and pin notes. A saved project replays its run exactly, what-ifs included.

<p align="center">
  <img src="docs/images/inspector.png" alt="The Inspector: slide RUN-2026-000001 with car paths, waiting and car load panels, and the slide's accession, run, scan size and SHA-256" width="100%">
</p>

## Customization

- **Building code.** A code family is one JSON file in [`compliance/rules/`](compliance/rules). Its header holds everything code-specific, and each rule cites its clause. Neither the Go nor the JavaScript has a branch for any particular code. See [Adding a code](docs/ADDING-A-CODE.md).
- **Targets.** The maximum interval and minimum 5-minute handling capacity are set per project, in the UI or with `-max-interval` and `-min-hc5`.
- **Declarations.** These are the questions only the architect can answer: standby power, evacuation target, lobbies, fire service operation. In the UI they are a checklist, and on the command line they are `-declare name=yes|no|number`.
- **Units and theme.** Metric or imperial for display and every export; the engine stays SI. The light theme is a drafting sheet and the dark theme is a blueprint.
- **Projects.** **Save** writes the project, what-ifs included, to a file that replays deterministically on any machine. **Load** opens it.

## Architecture

<p align="center">
  <img src="docs/images/architecture.png" alt="Architecture: five layers of Go packages. Interfaces (browser UI, command line), delivery (server, store: the only I/O), outputs (report, slide), analysis (scenario, compliance, study) and the engine (design, sim, energy, metrics), each importing only from its own layer or below" width="100%">
</p>

- **The engine has no I/O and no clock.** Time is integer ticks of 100 ms, and all randomness comes from one seeded generator, so the same inputs and seed give the same run. That is what lets a saved project replay exactly and the golden-file tests hold.
- **The browser never computes an engine number.** It draws the frames the server streams and converts units, so every figure on screen comes from the Go side.
- **The server caches simulations by design.** Changing the code, a declaration or the car size re-checks the checklist instantly, without simulating again.

| Built with | Why |
|---|---|
| Go 1.26, mostly the standard library | The engine, server, command line and report in one binary. Goroutines run the Monte Carlo seeds in parallel, `go:embed` ships the UI, and the Excel workbook is plain `archive/zip` and XML. |
| [coder/websocket](https://github.com/coder/websocket) | Streams the live run to the browser, 30 frames a second. |
| [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) | Stores slides in SQLite with pure Go, so the build needs no C compiler. |
| Plain HTML, CSS and JavaScript | No build step and no framework. The UI is embedded and works offline. |
| [three.js](https://threejs.org) r170 and [OpenSeadragon](https://openseadragon.github.io) 5.0.1 | The 3D view and the slide viewer, vendored unmodified. |

The [design doc](docs/DESIGN.md) traces each requirement to a feature and explains these choices, and each decision has a record in [docs/adr](docs/adr).

## Development

```sh
go vet ./... && gofmt -l . && go test ./...

# After an intended change to a report's output, regenerate its golden files:
go test ./cmd/elevation-engine ./report ./compliance -update
```

- **103 test functions:** unit, determinism and replay tests, plus golden files for every architect-facing output (the command-line reports, and the report's HTML, CSV, workbook and verdict).
- **The code rules table** in the assumptions document is generated from the rule files, and a test keeps the two in step.
- **33 decision records** in [docs/adr](docs/adr), each with the options considered, and a [fix log](docs/FIXES.md) recording each fix's cause and guard.

The UI is embedded with `go:embed`, so restart `serve` after editing `server/static/`.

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
| [Assumptions and code rules](docs/ASSUMPTIONS.md) | What is modelled, and every code rule checked, cited and marked unverified. The app serves it as a printable page. |
| [Decision records](docs/adr) | 33 ADRs, one per decision. |
| [Roadmap](docs/ROADMAP.md) | Status against the brief, and what would come next. |
| [Demo script](docs/DEMO.md) | The walkthrough, shot by shot. |
| [Documentation index](docs/README.md) | Everything else. |

## Project goals and limits

Elevation Engine helps an architect reach a **defensible design early**: the right number, size and speed of cars, a check of that design by simulation, and a list of the code questions still open. It favors breadth over precision. A cited, approximately right safety or compliance check beats a more precise version of something already covered, and accuracy is refined only where an error could flip a verdict.

It is not a substitute for a traffic consultant's study or a code review. Known limits are recorded with each decision and in the [roadmap](docs/ROADMAP.md). For example, the sizing formula leaves out the minimum door dwell (the verdict uses the simulation), smoke spread and firefighters' response time are not modelled, and zoned buildings have no sky lobbies.

## License

Elevation Engine is released under the [MIT License](LICENSE). The vendored [three.js](server/static/vendor/three/LICENSE) and [OpenSeadragon](server/static/vendor/openseadragon/LICENSE.txt) keep their own licenses.
