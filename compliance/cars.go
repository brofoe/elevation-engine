package compliance

import (
	"fmt"
	"maps"
	"slices"

	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/study"
)

// Remedy ids, named by Rule.Remedies and offered on failed checklist items
// as one-click changes (ADR-0012).
const (
	RemedyStretcher = "stretcherCar" // the group's cars take Options.Stretcher's size
	RemedyFireCar   = "fireCar"      // add Options.FireCar as separate fire service cars
	RemedyTypical   = "typicalCar"   // clear the entered car size: the typical car for the load
	// RemedyStandby declares the fewest cars of each group standby power
	// must run to evacuate within the target (PowerLoss.Recommended).
	RemedyStandby = "standbyCars"
)

// CarOptions are ready-made car choices for a building, each checked
// against the code's rules, so the architect can pick a stretcher car or
// a code-minimum fire service car instead of typing dimensions.
type CarOptions struct {
	RatedLoadKg int `json:"ratedLoadKg"` // the load Stretcher is for
	// Stretcher is a deep car shape for the group's rated load (the
	// smallest zone's, when zoned) that takes a stretcher and meets the
	// code's car-size, door and area rules; nil when no standard shape
	// does (under ASME a deep 1,250 kg car is narrower than the ADA
	// minimum, and a wider one is too large for its load).
	Stretcher *CarSize `json:"stretcher,omitempty"`
	// FireCar is the code-minimum separate fire service car: the count and
	// rated load the code asks for, in a stretcher shape.
	FireCar FireCar `json:"fireCar"`
}

// stretcherShapes are deep cars that take an ambulance stretcher lying
// flat: the EN 81-72 stretcher car (1,100 × 2,100 mm) and ISO 4190-1
// class III bed and stretcher cars, smallest first.
//
// Source: from memory. Status: UNVERIFIED.
var stretcherShapes = []CarSize{
	{1100, 2100, 900},
	{1200, 2300, 1100},
	{1400, 2400, 1100},
	{1500, 2700, 1300},
	{1800, 2700, 1300},
}

// sizeFacts are the facts a car's interior, door and area decide, for a
// car used both as a passenger car and as the fire service car.
func sizeFacts(code string, ratedLoadKg int, c CarSize) Facts {
	area := float64(c.WidthMm*c.DepthMm) / 1e6
	limit := MaxCarAreaM2(code, ratedLoadKg)
	long, short := float64(max(c.WidthMm, c.DepthMm)), float64(min(c.WidthMm, c.DepthMm))
	return Facts{Values: map[string]float64{
		"carWidthMm": float64(c.WidthMm), "carDepthMm": float64(c.DepthMm), "doorWidthMm": float64(c.DoorMm),
		"carAreaM2": area, "carAreaMaxM2": limit,
		"fireCarWidthMm": float64(c.WidthMm), "fireCarDepthMm": float64(c.DepthMm), "fireCarDoorMm": float64(c.DoorMm),
		"fireCarAreaM2": area, "fireCarAreaMaxM2": limit,
		"fireCarLongSideMm": long, "fireCarShortSideMm": short,
		"stretcherLongSideMm": long, "stretcherShortSideMm": short,
	}}
}

// sizeOK reports whether car passes every rule of set that reads only the
// facts sizeFacts provides (whatever the rule's conditions for applying).
func sizeOK(set RuleSet, f Facts) bool {
	known := func(cs []Cond) bool {
		for _, c := range cs {
			if _, ok := f.Values[c.Fact]; !ok {
				return false
			}
			if _, ok := f.Values[c.ValueFact]; c.ValueFact != "" && !ok {
				return false
			}
		}
		return true
	}
	for _, r := range set.Rules {
		if !known(r.Require) {
			continue
		}
		r.When = nil // judge the car, whatever the building
		if evalRule(r, f).Status == Fail {
			return false
		}
	}
	return true
}

// StretcherCar returns the largest stretcher shape that a car of the rated
// load may have under the code (car area within the load's limit, and the
// code's accessibility and stretcher sizes met), or nil if none does.
func StretcherCar(code string, ratedLoadKg int) (*CarSize, error) {
	set, err := LoadRules(code)
	if err != nil {
		return nil, err
	}
	for _, c := range slices.Backward(stretcherShapes) {
		if sizeOK(set, sizeFacts(code, ratedLoadKg, c)) {
			return &c, nil
		}
	}
	return nil, nil
}

// FireCarMinimum returns the separate fire service car the code asks for
// at least, from its rules file: under IBC §3007 two cars of 3,500 lb
// (1,600 kg); under EN 81-72 one firefighters lift per firefighting shaft,
// here 1,000 kg so it takes a stretcher (§5.2.1, where national rules ask
// for one). Both in a stretcher shape. Speed 0 runs at the group's speed.
// Source: UNVERIFIED.
func FireCarMinimum(code string) (FireCar, error) {
	set, err := readRules(code)
	if err != nil {
		return FireCar{}, err
	}
	if set.FireService == nil {
		return FireCar{}, fmt.Errorf("the %s rules name no fire service car", code)
	}
	fc := FireCar{Count: set.FireService.Cars, RatedLoadKg: set.FireService.RatedLoadKg}
	size, err := StretcherCar(code, fc.RatedLoadKg)
	if err != nil {
		return FireCar{}, err
	}
	if size != nil {
		fc.Size = *size
	}
	return fc, nil
}

// Options returns the car options for a project's building.
func Options(p Project, plan design.Plan) (CarOptions, error) {
	smallest := plan.Zones[0].RatedLoadKg
	for _, z := range plan.Zones {
		smallest = min(smallest, z.RatedLoadKg)
	}
	st, err := StretcherCar(p.Code, smallest)
	if err != nil {
		return CarOptions{}, err
	}
	fc, err := FireCarMinimum(p.Code)
	if err != nil {
		return CarOptions{}, err
	}
	return CarOptions{RatedLoadKg: smallest, Stretcher: st, FireCar: fc}, nil
}

// GroupFireLoads reports whether a plan's cars fail the code's fire
// service car rules (those offering the fireCar remedy) at the typical size
// for their load with no separate fire service car, and, if they do, which
// of loads would pass as stretcher cars of that load serving as the fire
// service cars themselves: the way to meet the rules without extra
// hoistways (ADR-0029). Only the facts are built (no simulation).
func GroupFireLoads(p Project, plan design.Plan, c design.Criteria, loads []int) (fails bool, ok []int, err error) {
	set, err := LoadRules(p.Code)
	if err != nil {
		return false, nil, err
	}
	var rules []Rule
	for _, r := range set.Rules {
		if slices.Contains(r.Remedies, RemedyFireCar) {
			rules = append(rules, r)
		}
	}
	passes := func(q Project, pl design.Plan) bool {
		f := BuildFacts(q, pl, c, study.Safety{})
		for _, r := range rules {
			if evalRule(r, f).Status == Fail {
				return false
			}
		}
		return true
	}
	base := p
	base.FireServiceCar = nil
	base.Car = CarSize{}
	if passes(base, plan) {
		return false, nil, nil
	}
	for _, l := range loads {
		st, err := StretcherCar(p.Code, l)
		if err != nil {
			return true, nil, err
		}
		if st == nil {
			continue
		}
		q := base
		q.Car = *st
		pl := plan
		pl.Zones = slices.Clone(plan.Zones)
		for i := range pl.Zones {
			pl.Zones[i].RatedLoadKg = l
		}
		if passes(q, pl) {
			ok = append(ok, l)
		}
	}
	return true, ok, nil
}

// apply returns p with the remedy applied, and false if the remedy is
// unavailable or already applied.
func (o CarOptions) apply(p Project, remedy string) (Project, bool) {
	switch remedy {
	case RemedyStretcher:
		if o.Stretcher == nil || p.Car == *o.Stretcher {
			return p, false
		}
		p.Car = *o.Stretcher
	case RemedyFireCar:
		if fc := p.FireServiceCar; fc != nil && *fc == o.FireCar {
			return p, false
		}
		fc := o.FireCar
		p.FireServiceCar = &fc
	case RemedyTypical:
		if p.Car == (CarSize{}) {
			return p, false
		}
		p.Car = CarSize{}
	default:
		return p, false
	}
	return p, true
}

// applyStandby returns p declaring standby power for n cars of each group,
// and false if there is no such recommendation or it is already declared.
func applyStandby(p Project, n int) (Project, bool) {
	if v, ok := p.Declared["standbyCars"]; n < 1 || ok && int(v) == n {
		return p, false
	}
	p.Declared = maps.Clone(p.Declared)
	if p.Declared == nil {
		p.Declared = map[string]float64{}
	}
	p.Declared["standbyCars"] = float64(n)
	return p, true
}

// addRemedies keeps, on each failed item, the remedies whose change makes
// its rule pass. Only the facts are rebuilt (no simulation), so this is
// cheap; the safety results the facts read don't depend on car sizes.
func addRemedies(cl *Checklist, set RuleSet, p Project, plan design.Plan, c design.Criteria, s study.Safety, o CarOptions) {
	facts := map[string]Facts{}
	for i, r := range set.Rules {
		if cl.Items[i].Status != Fail {
			continue
		}
		for _, id := range r.Remedies {
			q, ok := o.apply(p, id)
			if id == RemedyStandby {
				q, ok = applyStandby(p, s.PowerLoss.Recommended)
			}
			if !ok {
				continue
			}
			f, done := facts[id]
			if !done {
				f = BuildFacts(q, plan, c, s)
				facts[id] = f
			}
			if evalRule(r, f).Status == Pass {
				cl.Items[i].Remedies = append(cl.Items[i].Remedies, id)
			}
		}
	}
}
