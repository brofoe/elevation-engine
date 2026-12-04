package study

import (
	"math"

	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/energy"
	"github.com/brofoe/elevation-engine/sim"
)

// PowerLoss is a failure of normal power during the up-peak at the target
// demand (ADR-0026). Every car stops where it is, with its riders trapped.
// Once standby power starts, it lowers StandbyCars cars of each group at a
// time to the lobby, where they let everyone out; then those cars run a
// limited service. ADR-0027 tries every number of cars standby power could
// run (Options), which is how big the generator must be; Select picks the
// project's.
type PowerLoss struct {
	StandbyCars  int     `json:"standbyCars"`       // cars of each group standby power runs at once
	Assumed      bool    `json:"assumed,omitempty"` // StandbyCars is assumed, not declared (set by compliance)
	StartSeconds float64 `json:"startSeconds"`      // from the failure until standby power supplies the elevators
	FailMinute   int     `json:"failMinute"`        // minutes of up-peak before the failure
	Trapped      Stat    `json:"trapped"`           // riders in the cars when the power fails
	// PeakKWPerCar is one car's peak electrical demand (energy.Model.PeakKW),
	// the highest of any zone. Status: UNVERIFIED.
	PeakKWPerCar float64 `json:"peakKWPerCar"`
	// FireCarKW is the peak demand of separate fire service cars, included
	// in every supply's PowerKW: fire service elevators run on standby
	// power whatever else it runs (set by compliance; 0 without them).
	FireCarKW float64 `json:"fireCarKW,omitempty"`
	// StandbyOption is the selected supply: Options[StandbyCars].
	StandbyOption
	// Options holds every supply from none (index 0) to every car of the
	// largest group, by the cars of each group it runs.
	Options []StandbyOption `json:"options"`
	// Recommended is the fewest cars of each group that evacuates the
	// building within the target; 0 when there is no target or none does.
	// Set by compliance, which knows the target.
	Recommended int `json:"recommended,omitempty"`
}

// StandbyOption is the power loss with standby power running Cars cars of
// each group at once.
type StandbyOption struct {
	Cars          int     `json:"cars"`          // cars of each group standby power runs at once
	PowerKW       float64 `json:"powerKW"`       // their peak electrical demand, every group together
	AllReleased   Stat    `json:"allReleased"`   // s from the failure until every car is at the lobby, empty, doors open
	WorstReleased float64 `json:"worstReleased"` // s, slowest seed
	Complete      bool    `json:"complete"`      // every car lowered within the time limit in every seed
	// Limited service (ADR-0027): once everyone is out, the standby cars
	// run the morning rush on their own (up-peak formulas, worst zone).
	ServiceInterval float64 `json:"serviceInterval"` // s; 0 with no car
	ServicePercent  float64 `json:"servicePercent"`  // % of the target demand they carry, at most 100
	// Evacuation is evacuation by elevator on standby power: fire floor
	// first, with the fire service cars (first on standby power) held for
	// firefighters among these cars.
	Evacuation Evacuation `json:"evacuation"`
}

// StandbyStartSeconds is how long after a power failure standby power
// supplies the elevators: the most IBC allows for its Type 60 standby
// power (IBC 2021 §2702, NFPA 110; UNVERIFIED). Generators often start in
// about 10 s, so this is conservative.
const StandbyStartSeconds = 60

// powerLimitMinutes caps the scenario, for a supply too small to finish.
const powerLimitMinutes = 60

// powerRun is one seed of the power loss scenario.
type powerRun struct {
	seconds  float64
	trapped  int
	complete bool
}

func powerRuns(cfg sim.Config, per5m float64, o Options, standbyCars int) []powerRun {
	return forSeeds(o.Seeds, func(i int) powerRun {
		s := warmUp(cfg, per5m, o, i)
		var rv powerRun
		for i := range s.Cars {
			rv.trapped += len(s.Cars[i].Riders)
		}
		_ = s.SetTraffic(nil) // nobody else waits for a car
		st := sim.Standby{Cars: standbyCars, StartTicks: int(math.Round(StandbyStartSeconds / sim.TickSeconds))}
		if err := s.PowerFail(st); err != nil {
			panic(err)
		}
		fail := s.Tick
		for !allRecalled(s) && s.Tick < fail+powerLimitMinutes*perMinute {
			s.Step()
		}
		rv.complete = allRecalled(s)
		rv.seconds = float64(s.Tick-fail) * sim.TickSeconds
		return rv
	})
}

// PlanPowerLoss simulates a power failure in every zone at the same moment
// of the same seeds, once for each number of cars standby power could run
// at a time, from one car of each group to every car of the largest. The
// building is clear when its last car is lowered. It returns the result
// with one car selected.
func PlanPowerLoss(zones []design.Result, c design.Criteria, o Options, fire Fire) PowerLoss {
	most := 0
	for _, r := range zones {
		most = max(most, r.Cars)
	}
	pl := PowerLoss{StartSeconds: StandbyStartSeconds, FailMinute: o.WarmupMinutes}
	m := energy.DefaultModel()
	peaks := make([]float64, len(zones))
	for i, r := range zones {
		cfg := SimConfig(r)
		rise := float64(cfg.Floors-1) * cfg.FloorHeight
		peaks[i] = m.PeakKW(sim.PlanTrip(rise, cfg.Motion), float64(r.RatedLoadKg))
		pl.PeakKWPerCar = math.Max(pl.PeakKWPerCar, peaks[i])
	}
	pl.Options = make([]StandbyOption, most+1)
	pl.Options[0] = StandbyOption{AllReleased: Stat{Mean: powerLimitMinutes * 60},
		WorstReleased: powerLimitMinutes * 60, Evacuation: strandedEvacuation(zones, fire)}
	for n := 1; n <= most; n++ {
		opt := StandbyOption{Cars: n, Complete: true, ServicePercent: 100}
		var runs []powerRun
		for i, r := range zones {
			k := min(n, r.Cars)
			opt.PowerKW += float64(k) * peaks[i]
			zr := powerRuns(SimConfig(r), float64(r.Population)*c.MinHC5Percent/100, o, n)
			if i == 0 {
				runs = zr
			} else {
				for j := range runs {
					runs[j].seconds = math.Max(runs[j].seconds, zr[j].seconds)
					runs[j].trapped += zr[j].trapped
					runs[j].complete = runs[j].complete && zr[j].complete
				}
			}
			in := r.Inputs
			in.Cars = k
			if res, err := design.UpPeak(in); err == nil {
				opt.ServiceInterval = math.Max(opt.ServiceInterval, res.Interval)
				opt.ServicePercent = math.Min(opt.ServicePercent, 100*res.HC5Percent/c.MinHC5Percent)
			}
		}
		secs := make([]float64, len(runs))
		trapped := make([]float64, len(runs))
		for j, rv := range runs {
			secs[j], trapped[j] = rv.seconds, float64(rv.trapped)
			opt.WorstReleased = math.Max(opt.WorstReleased, rv.seconds)
			opt.Complete = opt.Complete && rv.complete
		}
		opt.AllReleased = meanCI(secs)
		if n == 1 {
			pl.Trapped = meanCI(trapped) // the same seeds strike the same moment for every supply
		}
		opt.Evacuation = EvacuatePlan(zones, fire, fire.Cars, n)
		pl.Options[n] = opt
	}
	pl.Select(1)
	return pl
}

// Select makes the supply running n cars of each group the selected one
// (at most every car of the largest group).
func (pl *PowerLoss) Select(n int) {
	n = max(0, min(n, len(pl.Options)-1))
	pl.StandbyCars, pl.StandbyOption = n, pl.Options[n]
}

// strandedEvacuation is the evacuation with no car running: nobody leaves
// by elevator.
func strandedEvacuation(zones []design.Result, fire Fire) Evacuation {
	runs := make([]evacRun, len(zones))
	for i, r := range zones {
		runs[i] = strandedRun(SimConfig(r), r.Population, 0, fire.Floor)
	}
	return summarizeEvacuation(sim.Evacuation{}.Name(), runs, fire.Floor)
}

// strandedRun is a group's evacuation with no car for occupants.
func strandedRun(cfg sim.Config, population, held, fireFloor int) evacRun {
	run := evacRun{floors: cfg.Floors, people: population, held: held, topFloor: evacLimitMinutes,
		hasFire: fireFloor > 1 && serves(cfg, fireFloor)}
	if run.hasFire {
		run.fireOut = evacLimitMinutes
	}
	return run
}
