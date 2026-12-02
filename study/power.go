package study

import (
	"math"

	"elevatorsim/design"
	"elevatorsim/sim"
)

// PowerLoss is a failure of normal power during the up-peak at the target
// demand (ADR-0026). Every car stops where it is, with its riders trapped.
// Once standby power starts, it lowers StandbyCars cars of each group at a
// time to the lobby, where they let everyone out.
type PowerLoss struct {
	StandbyCars   int     `json:"standbyCars"`       // cars of each group standby power runs at once
	Assumed       bool    `json:"assumed,omitempty"` // StandbyCars is assumed, not declared (set by compliance)
	StartSeconds  float64 `json:"startSeconds"`      // from the failure until standby power supplies the elevators
	FailMinute    int     `json:"failMinute"`        // minutes of up-peak before the failure
	Trapped       Stat    `json:"trapped"`           // riders in the cars when the power fails
	AllReleased   Stat    `json:"allReleased"`       // s from the failure until every car is at the lobby, empty, doors open
	WorstReleased float64 `json:"worstReleased"`     // s, slowest seed
	Complete      bool    `json:"complete"`          // every car lowered within the time limit in every seed
	// Evacuation is the full evacuation by elevator with only the standby
	// cars of each group running.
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
// of the same seeds, with standby power running standbyCars cars of each
// group at a time, and the evacuation with only those cars running. The
// building is clear when its last car is lowered.
func PlanPowerLoss(zones []design.Result, c design.Criteria, o Options, standbyCars int) PowerLoss {
	var runs []powerRun
	for i, r := range zones {
		zr := powerRuns(SimConfig(r), float64(r.Population)*c.MinHC5Percent/100, o, standbyCars)
		if i == 0 {
			runs = zr
			continue
		}
		for k := range runs {
			runs[k].seconds = math.Max(runs[k].seconds, zr[k].seconds)
			runs[k].trapped += zr[k].trapped
			runs[k].complete = runs[k].complete && zr[k].complete
		}
	}
	pl := PowerLoss{StandbyCars: standbyCars, StartSeconds: StandbyStartSeconds, FailMinute: o.WarmupMinutes, Complete: true}
	secs := make([]float64, len(runs))
	trapped := make([]float64, len(runs))
	for k, rv := range runs {
		secs[k], trapped[k] = rv.seconds, float64(rv.trapped)
		pl.WorstReleased = math.Max(pl.WorstReleased, rv.seconds)
		pl.Complete = pl.Complete && rv.complete
	}
	pl.AllReleased, pl.Trapped = meanCI(secs), meanCI(trapped)
	pl.Evacuation = EvacuatePlanCars(zones, standbyCars)
	return pl
}

// EvacuatePlanCars simulates the evacuation of every zone at once, upper
// floors first, with at most n of each zone's cars running.
func EvacuatePlanCars(zones []design.Result, n int) Evacuation {
	runs := make([]evacRun, len(zones))
	for i, r := range zones {
		runs[i] = reservedRun(r, max(0, r.Cars-n))
	}
	return summarizeEvacuation(sim.Evacuation{}.Name(), runs)
}
