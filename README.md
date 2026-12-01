# ElevatorSim

Size, simulate and safety-check elevator systems for high-rise buildings. Built for architects: pick a building, get a recommended elevator group, watch it run, inject failures and a fire recall, and see a code checklist (ASME A17.1/IBC or EN 81).

> Screening aid only, not a compliance certification. Code clauses are UNVERIFIED until checked against the adopted code text.

## Run it

You need [Go 1.26 or newer](https://go.dev/dl/).

```
git clone <this repository>
cd ElevatorSim
go run . serve
```

The UI opens at http://localhost:8080. Use `-addr localhost:8081` if that port is taken, or `-open=false` to skip opening the browser.

## Using the UI

- **Left:** start from a preset building, edit floors, population and targets, then press **Recommend a design** (or set cars, load and speed yourself). *Compare car counts* shows the trade-off.
- **Center:** the live simulation. Play/pause (Space), step (`.`), 1×/10×/100×, up-peak or evacuation traffic. **Fire recall** sends every car to the lobby. Click a car to take it out of service or make it stuck between floors.
- **Right:** the design check updates as you type. Live metrics come from the running simulation. **Run safety check** simulates one car out of service, a fire recall and an evacuation, then evaluates the code checklist.
- **Header:** metric/imperial, light/dark, **Save** (a project file that replays the run exactly, what-ifs included), **Load**, **Export JSON**.

## Command line

```
go run . size -floors 20 -population 1200        # recommend cars, size and speed
go run . validate -floors 20 -population 1200    # check the recommendation by simulation
go run . check -floors 30 -population 1800       # safety scenarios + compliance checklist
go test ./...
```

Design decisions are in [docs/adr](docs/adr).
