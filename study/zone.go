package study

import (
	"fmt"
	"math"

	"elevatorsim/design"
	"elevatorsim/sim"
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

// PlanSafety simulates the safety scenarios for a building's zones. With one
// zone it is SafetyScenarios.
func PlanSafety(zones []design.Result, c design.Criteria, o Options) (Safety, error) {
	if len(zones) == 1 {
		return SafetyScenarios(zones[0], c, o)
	}
	if o.Seeds < 1 || o.Minutes < 1 || o.WarmupMinutes < 0 || o.DrainMinutes < 0 {
		return Safety{}, fmt.Errorf("invalid options %+v", o)
	}
	var (
		sf                Safety
		recalls           [][]recallRun
		evacs, collective []evacRun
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
		name := design.ZoneName(i, len(zones))
		out.Zone = name
		if i == 0 || worseOneCarOut(out, sf.OneCarOut) {
			sf.OneCarOut = out
		}
		recalls = append(recalls, recallRuns(cfg, float64(r.Population)*c.MinHC5Percent/100, o))
		ev := runEvacuation(cfg, r.Population, sim.Evacuation{})
		evacs = append(evacs, ev)
		collective = append(collective, runEvacuation(cfg, r.Population, sim.Collective{}))
		sf.Zones = append(sf.Zones, ZoneSafety{Name: name, OneCarOut: out,
			Evacuation: summarizeEvacuation(sim.Evacuation{}.Name(), []evacRun{ev})})
	}
	sf.FireRecall = summarizeRecall(mergeRecall(recalls), o)
	sf.Evacuation = summarizeEvacuation(sim.Evacuation{}.Name(), evacs)
	sf.EvacuationCollective = summarizeEvacuation(sim.Collective{}.Name(), collective)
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

// EvacuatePlanReserving simulates the building's evacuation with reserved
// cars of one zone taken by firefighters from the start (EvacuateReserving),
// the other zones unaffected. Firefighters work in the zone with the fire,
// so every zone is tried and the slowest building evacuation returned. With
// one zone it is EvacuateReserving.
func EvacuatePlanReserving(zones []design.Result, reserved int) Evacuation {
	if len(zones) == 1 {
		return EvacuateReserving(zones[0], reserved)
	}
	normal := make([]evacRun, len(zones))
	for i, r := range zones {
		normal[i] = runEvacuation(SimConfig(r), r.Population, sim.Evacuation{})
	}
	var worst Evacuation
	for i, r := range zones {
		runs := append([]evacRun(nil), normal...)
		runs[i] = reservedRun(r, reserved)
		ev := summarizeEvacuation(sim.Evacuation{}.Name(), runs)
		if i == 0 || ev.Minutes100 > worst.Minutes100 || !ev.Complete && worst.Complete {
			worst = ev
		}
	}
	return worst
}

// reservedRun is a zone's evacuation with reserved of its cars taken.
func reservedRun(r design.Result, reserved int) evacRun {
	cfg := SimConfig(r)
	if cfg.Cars-reserved < 1 {
		return evacRun{floors: cfg.Floors, people: r.Population, topFloor: evacLimitMinutes}
	}
	cfg.Cars -= reserved
	return runEvacuation(cfg, r.Population, sim.Evacuation{})
}

func zoneErr(i, n int, err error) error {
	if n == 1 {
		return err
	}
	return fmt.Errorf("%s zone: %w", design.ZoneName(i, n), err)
}
