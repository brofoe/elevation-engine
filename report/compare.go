package report

import (
	"fmt"
	"math"
	"reflect"
	"strings"

	"github.com/brofoe/elevation-engine/compliance"
	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/scenario"
	"github.com/brofoe/elevation-engine/study"
)

// Comparison sets two designs side by side (ADR-0013): the same measures
// for each, which one is better on each, and the checklist items whose
// result differs. Values are SI; Kind tells the UI how to show them.
type Comparison struct {
	A     Side         `json:"a"`
	B     Side         `json:"b"`
	Rows  []CompareRow `json:"rows"`
	Items []ItemDiff   `json:"items"` // checklist items whose status differs
	// Summary is the bottom line in plain language: what B changes, and
	// which is better on how many measures and checklist items.
	Summary []string `json:"summary"`
	// SameBuilding is false when A and B are different buildings (floors,
	// floor height, population or targets): then the rows compare the
	// projects, not two designs for one building.
	SameBuilding bool `json:"sameBuilding"`
	// Prepared is the date the comparison was made, set by the caller
	// (YYYY-MM-DD); empty in tests.
	Prepared string `json:"prepared,omitempty"`
}

// Side is one design's headline: its project, plan and verdict.
type Side struct {
	Title     string        `json:"title"`
	CodeName  string        `json:"codeName"`  // the code family checked, e.g. "ASME A17.1 / IBC"
	DesignRef string        `json:"designRef"` // Report.DesignRef
	Project   scenario.File `json:"project"`
	Design    design.Plan   `json:"design"`
	Verdict   Verdict       `json:"verdict"`
}

// CompareRow is one measure for both designs.
type CompareRow struct {
	Group string `json:"group"` // Design, Capacity (formula), Simulation, Traffic, Safety, Checklist
	Label string `json:"label"`
	// Kind is how to show the values: count, s, min, pct, length (m),
	// mass (kg), speed (m/s), wh, kwh or money; the UI converts length,
	// mass and speed.
	Kind string `json:"kind"`
	// Unit is the currency of a money row.
	Unit string  `json:"unit,omitempty"`
	A    float64 `json:"a"`
	B    float64 `json:"b"`
	// Better is "a", "b" or "" (the same, within simulation noise, or
	// neither is better, e.g. the number of zones).
	Better string `json:"better"`
	Note   string `json:"note,omitempty"` // e.g. "worst zone"
	// TextA and TextB, when set, are shown instead of the value: an
	// evacuation that never finished has the time limit as its value
	// ("no car", "not finished in 360 min").
	TextA string `json:"textA,omitempty"`
	TextB string `json:"textB,omitempty"`
}

// ItemDiff is a checklist item with a different result in A and B.
type ItemDiff struct {
	ID          string `json:"id"`
	Topic       string `json:"topic"`
	Requirement string `json:"requirement"`
	A           string `json:"a"` // status as shown: pass, fail, warn, needs-input, not-applicable
	B           string `json:"b"`
	Better      string `json:"better"` // "a", "b" or ""
}

// direction of a measure.
const (
	lower   = -1 // lower is better
	higher  = 1  // higher is better
	neutral = 0  // neither
)

// Compare compares two reports.
func Compare(a, b Report) Comparison {
	c := Comparison{
		A:            side(a),
		B:            side(b),
		SameBuilding: a.Project.Building == b.Project.Building && a.Project.Criteria == b.Project.Criteria,
	}
	row := func(group, label, kind string, va, vb float64, dir int, noise float64, note string) {
		r := CompareRow{Group: group, Label: label, Kind: kind, A: va, B: vb, Note: note}
		// Differences within rounding (or within the simulations' 95%
		// confidence intervals) are not a difference.
		tol := math.Max(noise, 0.005*math.Max(math.Abs(va), math.Abs(vb)))
		// Different buildings: the values are shown, but neither is
		// "better" (6 cars for 20 floors don't beat 21 for 60).
		if dir != neutral && c.SameBuilding && math.Abs(va-vb) > tol {
			if (va < vb) == (dir == lower) {
				r.Better = "a"
			} else {
				r.Better = "b"
			}
		}
		c.Rows = append(c.Rows, r)
	}
	zoned := a.Design.Zoned() || b.Design.Zoned()
	worst := ""
	if zoned {
		worst = "worst zone"
	}

	// Design: what it costs in cars and shafts.
	row("Design", "Zones", "count", float64(len(a.Design.Zones)), float64(len(b.Design.Zones)), neutral, 0, "")
	row("Design", "Passenger cars", "count", float64(a.Design.Cars), float64(b.Design.Cars), lower, 0, "")
	fa, fb := a.Project.Compliance.FireServiceCar.Cars(), b.Project.Compliance.FireServiceCar.Cars()
	if fa+fb > 0 {
		row("Design", "Separate fire service cars", "count", float64(fa), float64(fb), neutral, 0, "")
	}
	row("Design", "Hoistway length, all cars", "length", shaftLength(a), shaftLength(b), lower, 0, "sum of every car's rise")
	row("Design", "Largest rated load", "mass", maxOf(a.Design, func(r design.Result) float64 { return float64(r.RatedLoadKg) }),
		maxOf(b.Design, func(r design.Result) float64 { return float64(r.RatedLoadKg) }), neutral, 0, "")
	row("Design", "Fastest speed", "speed", maxOf(a.Design, func(r design.Result) float64 { return r.Speed }),
		maxOf(b.Design, func(r design.Result) float64 { return r.Speed }), neutral, 0, "")

	// Capacity from the formulas, worst zone.
	row("Capacity (formula)", "Interval", "s", maxOf(a.Design, func(r design.Result) float64 { return r.Interval }),
		maxOf(b.Design, func(r design.Result) float64 { return r.Interval }), lower, 0, worst)
	row("Capacity (formula)", "5-minute handling capacity", "pct", minOf(a.Design, func(r design.Result) float64 { return r.HC5Percent }),
		minOf(b.Design, func(r design.Result) float64 { return r.HC5Percent }), higher, 0, worst)
	row("Capacity (formula)", "Average wait", "s", maxOf(a.Design, func(r design.Result) float64 { return r.AWT }),
		maxOf(b.Design, func(r design.Result) float64 { return r.AWT }), lower, 0, worst)
	row("Capacity (formula)", "Average ride (in the car)", "s", maxOf(a.Design, func(r design.Result) float64 { return r.ATT }),
		maxOf(b.Design, func(r design.Result) float64 { return r.ATT }), lower, 0, worst)

	// Simulation at the target demand, worst zone; differences within the
	// confidence intervals are noise.
	interval := func(z ZoneSimulation) study.Stat { return z.Requirement.Interval }
	wait := func(z ZoneSimulation) study.Stat { return z.Requirement.AvgWait }
	ia, ib := worstSim(a, interval), worstSim(b, interval)
	row("Simulation", "Interval", "s", ia.Mean, ib.Mean, lower, ia.CI95+ib.CI95, worst)
	wa, wb := worstSim(a, wait), worstSim(b, wait)
	row("Simulation", "Average wait", "s", wa.Mean, wb.Mean, lower, wa.CI95+wb.CI95, worst)
	travel := func(z ZoneSimulation) study.Stat { return z.Requirement.AvgTravel }
	ta, tb := worstSim(a, travel), worstSim(b, travel)
	row("Simulation", "Average travel (wait + ride)", "s", ta.Mean, tb.Mean, lower, ta.CI95+tb.CI95, worst)
	row("Simulation", "Share of demand carried", "pct", delivered(a), delivered(b), higher, 1, worst)

	// Two-way traffic (ADR-0024), worst zone, for the profiles both have.
	for _, p := range design.Profiles() {
		pick := func(f func(study.Check) study.Stat) func(ZoneSimulation) study.Stat {
			return func(z ZoneSimulation) study.Stat {
				for _, t := range z.Traffic {
					if t.Profile.ID == p.ID {
						return f(t.Check)
					}
				}
				return study.Stat{}
			}
		}
		if !hasTraffic(a, p.ID) || !hasTraffic(b, p.ID) {
			continue
		}
		w := pick(func(c study.Check) study.Stat { return c.AvgWait })
		wa, wb := worstSim(a, w), worstSim(b, w)
		row("Traffic", p.Name+": average wait", "s", wa.Mean, wb.Mean, lower, wa.CI95+wb.CI95, worst)
		tr := pick(func(c study.Check) study.Stat { return c.AvgTravel })
		ta, tb := worstSim(a, tr), worstSim(b, tr)
		row("Traffic", p.Name+": average travel", "s", ta.Mean, tb.Mean, lower, ta.CI95+tb.CI95, worst)
		da, ca := trafficDelivered(a, p.ID)
		db, cb := trafficDelivered(b, p.ID)
		row("Traffic", p.Name+": share of demand carried", "pct", da, db, higher, math.Max(1, ca+cb), worst)
	}

	// Safety scenarios.
	sa, sb := a.Safety, b.Safety
	row("Safety", "Demand carried, one car out", "pct", sa.OneCarOut.DeliveredPercent, sb.OneCarOut.DeliveredPercent, higher, 1, worst)
	row("Safety", "Fire recall, all cars at the lobby", "s", sa.FireRecall.AllRecalled.Mean, sb.FireRecall.AllRecalled.Mean, lower,
		sa.FireRecall.AllRecalled.CI95+sb.FireRecall.AllRecalled.CI95, "average")
	// An evacuation that never finished shows why, not the time limit;
	// a finished one is better than an unfinished one.
	evacRow := func(label string, ea, eb study.Evacuation, note string) {
		row("Safety", label, "min", ea.Minutes100, eb.Minutes100, lower, 0.1, note)
		r := &c.Rows[len(c.Rows)-1]
		r.TextA, r.TextB = unfinished(ea), unfinished(eb)
		if r.TextA == "" && r.TextB == "" {
			return
		}
		if r.TextA == "no car" || r.TextB == "no car" {
			r.Note = strings.TrimPrefix(r.Note+"; no car: firefighters hold every car that runs", "; ")
		}
		r.Better = ""
		if c.SameBuilding && r.TextA == "" {
			r.Better = "a"
		} else if c.SameBuilding && r.TextB == "" {
			r.Better = "b"
		}
	}
	evacRow("Evacuation, everyone out", sa.Evacuation, sb.Evacuation, "fire floor first, fire service cars held for firefighters")
	evacRow("Evacuation with every car", sa.EvacuationAllCars, sb.EvacuationAllCars, "")
	if sa.FireRecall.FireCars > 0 && sb.FireRecall.FireCars > 0 {
		row("Safety", "Phase II, crews below the fire", "s", sa.FireRecall.CrewsUp.Mean, sb.FireRecall.CrewsUp.Mean, lower,
			sa.FireRecall.CrewsUp.CI95+sb.FireRecall.CrewsUp.CI95, "after the alarm, average")
	}
	pa, pb := sa.PowerLoss, sb.PowerLoss
	if pa.StandbyCars > 0 && pb.StandbyCars > 0 {
		note := fmt.Sprintf("standby power runs %d cars of each group", pa.StandbyCars)
		if pa.StandbyCars != pb.StandbyCars {
			note = fmt.Sprintf("standby power runs %d (A) and %d (B) cars of each group", pa.StandbyCars, pb.StandbyCars)
		}
		row("Safety", "Standby power for the elevators", "kw", pa.PowerKW, pb.PowerKW, lower, 1, note)
		row("Safety", "Power loss, everyone out of the cars", "s", pa.AllReleased.Mean, pb.AllReleased.Mean, lower, pa.AllReleased.CI95+pb.AllReleased.CI95, note)
		evacRow("Evacuation on standby power", pa.Evacuation, pb.Evacuation, "")
	}

	// Energy and operating cost (ADR-0025): estimates; the simulations'
	// spread is the noise, and costs only compare in one currency.
	ea, eb := a.Energy, b.Energy
	ciE := ea.RunningCI95KWh + eb.RunningCI95KWh
	row("Energy and cost", "Energy per year", "kwh", ea.TotalKWh, eb.TotalKWh, lower, ciE, "")
	row("Energy and cost", "Energy per car per year", "kwh", ea.KWhPerCar, eb.KWhPerCar, lower,
		ea.RunningCI95KWh/math.Max(1, float64(ea.Cars))+eb.RunningCI95KWh/math.Max(1, float64(eb.Cars)), "")
	if cur := ea.Inputs.Currency; cur == eb.Inputs.Currency {
		money := func(label string, va, vb, noise float64) {
			row("Energy and cost", label, "money", va, vb, lower, noise, "")
			c.Rows[len(c.Rows)-1].Unit = cur
		}
		money("Energy cost per year", ea.EnergyCost, eb.EnergyCost, ea.RunningCI95KWh*ea.Inputs.PricePerKWh+eb.RunningCI95KWh*eb.Inputs.PricePerKWh)
		money("Maintenance per year", ea.MaintenanceCost, eb.MaintenanceCost, 0)
		money("Operating cost per year", ea.OperatingCost, eb.OperatingCost, ea.RunningCI95KWh*ea.Inputs.PricePerKWh+eb.RunningCI95KWh*eb.Inputs.PricePerKWh)
	}

	// Checklist.
	row("Checklist", "Problems to fix", "count", float64(a.Verdict.Fails), float64(b.Verdict.Fails), lower, 0, "")
	row("Checklist", "Questions to answer", "count", float64(a.Verdict.Open), float64(b.Verdict.Open), lower, 0, "")
	row("Checklist", "Advisory warnings", "count", float64(a.Verdict.Advisories), float64(b.Verdict.Advisories), lower, 0, "")

	c.Items = itemDiffs(a.Checklist, b.Checklist)
	if c.Items == nil {
		c.Items = []ItemDiff{} // JSON [] rather than null: the UI reads its length
	}
	c.Summary = summarize(c, a, b)
	return c
}

// summarize writes the comparison's bottom line.
func summarize(c Comparison, a, b Report) []string {
	var out []string
	var changes []string
	diff := func(n int, one, many string) {
		switch {
		case n > 0:
			changes = append(changes, fmt.Sprintf("%d more %s", n, plural2(n, one, many)))
		case n < 0:
			changes = append(changes, fmt.Sprintf("%d fewer %s", -n, plural2(-n, one, many)))
		}
	}
	if za, zb := len(a.Design.Zones), len(b.Design.Zones); za != zb {
		changes = append(changes, fmt.Sprintf("%d zones instead of %d", zb, za))
	}
	diff(b.Design.Cars-a.Design.Cars, "passenger car", "passenger cars")
	diff(b.Project.Compliance.FireServiceCar.Cars()-a.Project.Compliance.FireServiceCar.Cars(), "separate fire service car", "separate fire service cars")
	if a.Project.Compliance.Code != b.Project.Compliance.Code {
		changes = append(changes, "a different code family")
	}
	if !c.SameBuilding {
		changes = append(changes, "a different building or targets")
	}
	pa, pb := a.Project, b.Project
	pa.Name, pb.Name, pa.Run, pb.Run = "", "", scenario.Run{}, scenario.Run{}
	switch {
	case len(changes) > 0:
		out = append(out, "B has "+joinAnd(changes)+" compared with A.")
	case reflect.DeepEqual(pa, pb):
		out = append(out, "A and B are the same design.")
	default:
		out = append(out, "A and B have the same cars and zones; they differ in car size, speed, the code inputs or the declarations.")
	}

	na, nb := 0, 0
	for _, r := range c.Rows {
		switch r.Better {
		case "a":
			na++
		case "b":
			nb++
		}
	}
	if c.SameBuilding {
		out = append(out, fmt.Sprintf("Better on %d of %d measures: A on %d, B on %d; the rest are the same or within simulation noise.", na+nb, len(c.Rows), na, nb))
	} else {
		out = append(out, "Different buildings, so no measure is marked better; each is judged against its own targets in its verdict.")
	}

	ia, ib := 0, 0
	for _, d := range c.Items {
		switch d.Better {
		case "a":
			ia++
		case "b":
			ib++
		}
	}
	switch {
	case len(c.Items) == 0:
		out = append(out, "Checklist: the same result on every item.")
	default:
		out = append(out, fmt.Sprintf("Checklist: %s differ; A does better on %d, B on %d.", plural(len(c.Items), "item"), ia, ib))
	}
	return out
}

func plural2(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func side(r Report) Side {
	return Side{Title: r.Title, CodeName: r.Checklist.CodeName, DesignRef: r.DesignRef, Project: r.Project, Design: r.Design, Verdict: r.Verdict}
}

func maxOf(p design.Plan, f func(design.Result) float64) float64 {
	v := math.Inf(-1)
	for _, z := range p.Zones {
		v = math.Max(v, f(z.Result))
	}
	return v
}

func minOf(p design.Plan, f func(design.Result) float64) float64 {
	v := math.Inf(1)
	for _, z := range p.Zones {
		v = math.Min(v, f(z.Result))
	}
	return v
}

// shaftLength is the total rise of every car (m), including separate fire
// service cars, which serve every floor: a proxy for hoistway and core
// cost that counts the express zones of high-rise cars.
func shaftLength(r Report) float64 {
	m := 0.0
	top := 0.0
	for _, z := range r.Design.Zones {
		rise := float64(z.Floors-1) * z.FloorHeight
		m += float64(z.Cars) * rise
		top = math.Max(top, rise)
	}
	return m + float64(r.Project.Compliance.FireServiceCar.Cars())*top
}

// worstSim is the zone with the highest mean of a simulated measure.
func worstSim(r Report, f func(ZoneSimulation) study.Stat) study.Stat {
	var w study.Stat
	for i, z := range r.Simulation.Zones {
		if st := f(z); i == 0 || st.Mean > w.Mean {
			w = st
		}
	}
	return w
}

// delivered is the smallest share of the target demand any zone carried
// in simulation (%).
func delivered(r Report) float64 {
	v := math.Inf(1)
	for _, z := range r.Simulation.Zones {
		if q := z.Requirement; q.ArrivalsPer5m > 0 {
			v = math.Min(v, 100*q.HC5.Mean/q.ArrivalsPer5m)
		}
	}
	if math.IsInf(v, 1) {
		return 0
	}
	return v
}

// hasTraffic reports whether every zone of r was simulated under profile id.
func hasTraffic(r Report, id string) bool {
	for _, z := range r.Simulation.Zones {
		found := false
		for _, t := range z.Traffic {
			found = found || t.Profile.ID == id
		}
		if !found {
			return false
		}
	}
	return len(r.Simulation.Zones) > 0
}

// trafficDelivered is the smallest share of a two-way profile's demand any
// zone carried in simulation, and its 95% confidence interval (%).
func trafficDelivered(r Report, id string) (share, ci float64) {
	share = math.Inf(1)
	for _, z := range r.Simulation.Zones {
		for _, t := range z.Traffic {
			if q := t.Check; t.Profile.ID == id && q.ArrivalsPer5m > 0 && 100*q.HC5.Mean/q.ArrivalsPer5m < share {
				share, ci = 100*q.HC5.Mean/q.ArrivalsPer5m, 100*q.HC5.CI95/q.ArrivalsPer5m
			}
		}
	}
	if math.IsInf(share, 1) {
		return 0, 0
	}
	return share, ci
}

// shown is how the UI shows an item's status: a failed advisory is a
// warning.
func shown(it compliance.Item) string {
	if it.Status == compliance.Fail && it.Advisory {
		return "warn"
	}
	return string(it.Status)
}

// rank orders statuses from worst to best for "which is better".
var rank = map[string]int{"fail": 0, "warn": 1, "needs-input": 2, "pass": 3, "not-applicable": 3}

// itemDiffs lists the checklist items (by ID, in A's order, then B's own)
// whose status differs. A and B may use different codes; an item only one
// has shows "" for the other.
func itemDiffs(a, b compliance.Checklist) []ItemDiff {
	bs := map[string]compliance.Item{}
	for _, it := range b.Items {
		bs[it.ID] = it
	}
	var out []ItemDiff
	seen := map[string]bool{}
	add := func(it compliance.Item, sa, sb string) {
		if sa == sb {
			return
		}
		d := ItemDiff{ID: it.ID, Topic: it.Topic, Requirement: it.Requirement, A: sa, B: sb}
		if sa != "" && sb != "" && rank[sa] != rank[sb] {
			d.Better = "a"
			if rank[sb] > rank[sa] {
				d.Better = "b"
			}
		}
		out = append(out, d)
	}
	for _, it := range a.Items {
		seen[it.ID] = true
		sb := ""
		if o, ok := bs[it.ID]; ok {
			sb = shown(o)
		}
		add(it, shown(it), sb)
	}
	for _, it := range b.Items {
		if !seen[it.ID] {
			add(it, "", shown(it))
		}
	}
	return out
}

// unfinished says why an evacuation has no finishing time, or "" if it
// finished.
func unfinished(e study.Evacuation) string {
	switch {
	case e.Complete:
		return ""
	case e.Cars == 0:
		return "no car"
	default:
		return fmt.Sprintf("not finished in %.0f min", e.Minutes100)
	}
}
