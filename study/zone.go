package study

import (
	"fmt"
	"math"

	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/sim"
)

// Zoned buildings (ADR-0011). Each zone is its own group serving the lobby
// and a band of floors; zones share only the lobby, which the model treats
// as unlimited, so they are simulated separately and combined: everyone in
// the building evacuates at once, a fire recall is complete when the last
// car of any zone is home, and with one car out the worst zone is what
// counts.

// ValidatePlan validates every zone of a plan by simulation.
func ValidatePlan(zones []design.Result, c design.Criteria, o Options) ([]Validation, error) {
	out := make([]Validation, len(zones))
	for i, r := range zones {
		v, err := Validate(r, c, o)
		if err != nil {
			return nil, zoneErr(i, len(zones), err)
		}
		out[i] = v
	}
	return out, nil
}

// PlanSafety simulates the safety scenarios for a building's zones (one
// zone for a single group) with the given fire: one car out, fire recall
// with Phase II, evacuation by elevator and the power loss on standby
// power (ADR-0007, ADR-0026, ADR-0027).
func PlanSafety(zones []design.Result, c design.Criteria, o Options, fire Fire) (Safety, error) {
	if o.Seeds < 1 || o.Minutes < 1 || o.WarmupMinutes < 0 || o.DrainMinutes < 0 {
		return Safety{}, fmt.Errorf("invalid options %+v", o)
	}
	if top := SimConfig(zones[len(zones)-1]).Floors; fire.Floor < 2 || fire.Floor > top {
		return Safety{}, fmt.Errorf("the fire floor must be between 2 and %d, got %d", top, fire.Floor)
	}
	if fire.Cars < 0 {
		return Safety{}, fmt.Errorf("invalid fire service cars %d", fire.Cars)
	}
	fz := FireZone(zones, fire)
	sf := Safety{Fire: fire}
	var (
		recalls    [][]recallRun
		collective []evacRun
	)
	for i, r := range zones {
		cfg := SimConfig(r)
		if err := cfg.Validate(); err != nil {
			return Safety{}, zoneErr(i, len(zones), err)
		}
		out, err := OneCarOutCheck(r, c, o)
		if err != nil {
			return Safety{}, zoneErr(i, len(zones), err)
		}
		if len(zones) > 1 {
			out.Zone = design.ZoneName(i, len(zones))
			sf.Zones = append(sf.Zones, ZoneSafety{Name: out.Zone, OneCarOut: out})
		}
		if i == 0 || worseOneCarOut(out, sf.OneCarOut) {
			sf.OneCarOut = out
		}
		k := 0
		if i == fz {
			k = fire.Cars
		}
		recalls = append(recalls, recallRuns(cfg, float64(r.Population)*c.MinHC5Percent/100, o, fire.Staging(), k))
		cs, err := EvacuationSim(cfg, r.Population)
		if err != nil {
			return Safety{}, err
		}
		collective = append(collective, runEvacuation(cs, cfg, 0, 0)) // collective control is the dispatcher by default
	}
	sf.FireRecall = summarizeRecall(mergeRecall(recalls, fz), o, fire.Staging(), min(fire.Cars, zones[fz].Cars))
	runs := planRuns(zones, fire, fire.Cars, 0)
	sf.Evacuation = summarizeEvacuation(sim.Evacuation{}.Name(), runs, fire.Floor)
	for i := range sf.Zones {
		sf.Zones[i].Evacuation = summarizeEvacuation(sim.Evacuation{}.Name(), runs[i:i+1], fire.Floor)
	}
	sf.EvacuationAllCars = EvacuatePlan(zones, fire, 0, 0)
	sf.EvacuationCollective = summarizeEvacuation(sim.Collective{}.Name(), collective, 0)
	sf.PowerLoss = PlanPowerLoss(zones, c, o, fire)
	return sf, nil
}

// worseOneCarOut reports whether a is a worse one-car-out result than b:
// carries less of the demand, then a longer interval.
func worseOneCarOut(a, b OneCarOut) bool {
	if a.DeliveredPercent != b.DeliveredPercent {
		return a.DeliveredPercent < b.DeliveredPercent
	}
	return interval(a) > interval(b)
}

func interval(o OneCarOut) float64 {
	if o.Requirement == nil {
		return math.Inf(1)
	}
	return o.Requirement.Interval.Mean
}

func zoneErr(i, n int, err error) error {
	if n == 1 {
		return err
	}
	return fmt.Errorf("%s zone: %w", design.ZoneName(i, n), err)
}
