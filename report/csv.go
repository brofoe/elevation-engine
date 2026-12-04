package report

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/brofoe/elevation-engine/compliance"
	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/study"
)

// Unit systems for CSV.
const (
	Metric   = "metric"
	Imperial = "imperial"
)

// convert returns an SI value and its unit in the chosen system. Imperial
// uses US elevator practice: ft, fpm, lb and inches.
func convert(v float64, unit, system string) (float64, string) {
	if system != Imperial {
		return v, unit
	}
	switch unit {
	case "m":
		return v * 3.28084, "ft"
	case "m/s":
		return v * 196.850394, "fpm" // shown whole: see digitsFor
	case "kg":
		return v * 2.20462262, "lb"
	case "mm":
		return v / 25.4, "in"
	}
	return v, unit
}

// itemStatus is a checklist item's status for the report: a failed
// advisory is "warn", not "fail".
func itemStatus(it compliance.Item) string {
	if it.Status == compliance.Fail && it.Advisory {
		return "warn"
	}
	return string(it.Status)
}

// namedEvac is one evacuation scenario with its name.
type namedEvac struct {
	Name string
	Ev   study.Evacuation
}

// evacuations lists the evacuation scenarios in report order (ADR-0027):
// the judged one (fire floor first, the fire service cars held for
// firefighters), the same with every car and under collective control for
// comparison, and on standby power.
func evacuations(sf study.Safety) []namedEvac {
	judged := "fire floor first"
	if h := sf.Evacuation.Held; h > 0 {
		judged += ", " + plural(h, "car") + " held for firefighters"
	}
	out := []namedEvac{{judged + " (judged)", sf.Evacuation}}
	if sf.Evacuation.Held > 0 && sf.EvacuationAllCars.People > 0 {
		out = append(out, namedEvac{"fire floor first, every car (comparison)", sf.EvacuationAllCars})
	}
	out = append(out, namedEvac{"collective control, every car (comparison)", sf.EvacuationCollective})
	if pl := sf.PowerLoss; pl.StandbyCars > 0 && pl.Evacuation.People > 0 {
		out = append(out, namedEvac{fmt.Sprintf("on standby power, %s of each group", plural(pl.StandbyCars, "car")), pl.Evacuation})
	}
	return out
}

// crewsWhich says which cars firefighters take.
func crewsWhich(fr study.FireRecall) string {
	if fr.SeparateFireCar {
		return plural2(fr.FireCars, "the separate fire service car", fmt.Sprintf("the %d separate fire service cars", fr.FireCars))
	}
	return plural2(fr.FireCars, "fire service car 1 of the group", fmt.Sprintf("fire service cars 1 to %d of the group", fr.FireCars))
}

// standbyBasis says where the standby cars came from.
func standbyBasis(pl study.PowerLoss) string {
	if pl.Assumed {
		return "assumed: the fire service cars of the group, at least one; declare the real number"
	}
	return "declared"
}

// zonePrefix names a zone at the start of a report item, e.g.
// "High-rise (floors 41-60): "; empty for a single group.
func zonePrefix(z design.ZoneCandidate) string {
	if z.Name == "" {
		return ""
	}
	return fmt.Sprintf("%s (floors %d-%d): ", z.Name, max(2, z.LowestServed), z.Floors)
}

// digitsFor returns the decimals to show for a converted unit: fpm is
// quoted in whole feet per minute.
func digitsFor(unit string, digits int) int {
	if unit == "fpm" {
		return 0
	}
	return digits
}

// cell is one value of a report row: a number shown with Digits
// decimals, or text.
type cell struct {
	Text   string
	Num    float64
	Digits int
	IsNum  bool
}

func (c cell) String() string {
	if c.IsNum {
		return strconv.FormatFloat(c.Num, 'f', c.Digits, 64)
	}
	return c.Text
}

// row is one result of the report, in the units of the chosen system:
// the CSV writes it as a line and the workbook as a row of its section's
// sheet. CI is the 95% confidence half-width of a simulated mean.
type row struct {
	Section, Item string
	Value, CI     cell
	Unit, Target  string
	Status, Ref   string
	Note          string
}

// rows lists the report's results in order. Numbers follow system;
// checklist detail text stays as written in the rules (metric).
func rows(r Report, system string) []row {
	var out []row
	text := func(section, item, value, unit, target, status, ref, note string) {
		out = append(out, row{Section: section, Item: item, Value: cell{Text: value}, Unit: unit, Target: target, Status: status, Ref: ref, Note: note})
	}
	// num converts an SI value to the chosen system with digits decimals.
	num := func(v float64, unit string, digits int) (cell, string) {
		x, u := convert(v, unit, system)
		d := digitsFor(u, digits)
		return cell{Num: x, Digits: d, IsNum: true}, u // full precision; Digits is for display
	}
	q := func(section, item string, v float64, unit string, digits int, target, status, ref, note string) {
		c, u := num(v, unit, digits)
		out = append(out, row{Section: section, Item: item, Value: c, Unit: u, Target: target, Status: status, Ref: ref, Note: note})
	}
	stat := func(section, item string, s study.Stat, unit, target, status, note string) {
		v, u := num(s.Mean, unit, 1)
		ci, _ := num(s.CI95, unit, 1)
		out = append(out, row{Section: section, Item: item, Value: v, CI: ci, Unit: u, Target: target, Status: status, Note: note})
	}
	pf := func(ok bool) string {
		if ok {
			return "pass"
		}
		return "fail"
	}

	p, d, crit := r.Project, r.Design, r.Project.Criteria
	text("Project", "Name", r.Title, "", "", "", "", "")
	if r.DesignRef != "" {
		text("Project", "Design reference", r.DesignRef, "", "", "", "", "the same design always has the same reference")
	}
	text("Project", "Code family", r.Checklist.CodeName, "", "", "", "", "")
	text("Project", "Units", system, "", "", "", "", "JSON exports are always SI")

	v := r.Verdict
	text("Verdict", "Status", v.Status, "", "", v.Status, "", v.Headline)
	q("Verdict", "Problems to fix", float64(v.Fails), "", 0, "0", "", "", "")
	q("Verdict", "Questions to answer", float64(v.Open), "", 0, "0", "", "", "")
	top := p.Building.Floors
	q("Building", "Floors including the lobby", float64(top), "", 0, "", "", "", "")
	q("Building", "Floor height", p.Building.FloorHeight, "m", 2, "", "", "", "")
	q("Building", "Top floor above the lobby", float64(top-1)*p.Building.FloorHeight, "m", 1, "", "", "", "")
	q("Building", "Population above the lobby", float64(p.Building.Population), "people", 0, "", "", "", "")

	if d.Zoned() {
		q("Design", "Zones", float64(len(d.Zones)), "", 0, "", "", "", "each zone is a group serving the lobby and its floors")
		q("Design", "Cars in all zones", float64(d.Cars), "", 0, "", "", "", "")
	}
	for i, z := range d.Zones {
		in := zonePrefix(z)
		q("Design", in+"Cars", float64(z.Cars), "", 0, "", "", "", "")
		q("Design", in+"Rated load", float64(z.RatedLoadKg), "kg", 0, "", "", "", fmt.Sprintf("%d persons", z.Persons))
		q("Design", in+"Rated speed", z.Speed, "m/s", 2, "", "", "", "")
		if e := z.ExpressFloors(); e > 0 {
			q("Design", in+"Express zone", float64(e)*z.FloorHeight, "m", 1, "", "", "", fmt.Sprintf("floors 2-%d passed without stopping", z.LowestServed-1))
		}
		q("Design (formula)", in+"Interval", z.Interval, "s", 1, fmt.Sprintf("<= %g", crit.MaxInterval), pf(z.Interval <= crit.MaxInterval), "CIBSE Guide D up-peak", "")
		q("Design (formula)", in+"5-minute handling capacity", z.HC5Percent, "%", 1, fmt.Sprintf(">= %g", crit.MinHC5Percent), pf(z.HC5Percent >= crit.MinHC5Percent), "CIBSE Guide D up-peak", fmt.Sprintf("%.0f people per 5 min", z.HC5))
		q("Design (formula)", in+"Average wait", z.AWT, "s", 1, "", "", "", "")
		q("Design (formula)", in+"Average ride", z.ATT, "s", 1, "", "", "", "")
		q("Design (formula)", in+"Round trip", z.RTT, "s", 1, "", "", "", "")

		if i >= len(r.Simulation.Zones) {
			continue
		}
		s := r.Simulation.Zones[i]
		req := s.Requirement
		note := fmt.Sprintf("%d runs x %d min at the target demand", r.Options.Seeds, r.Options.Minutes)
		stat("Simulation", in+"Interval", req.Interval, "s", fmt.Sprintf("<= %g", crit.MaxInterval), pf(s.IntervalOK), note)
		stat("Simulation", in+"Carried per 5 min", req.HC5, "people", fmt.Sprintf(">= %.0f (98%% of %.0f)", 0.98*req.ArrivalsPer5m, req.ArrivalsPer5m), pf(s.DeliveredOK), note)
		stat("Simulation", in+"Average wait", req.AvgWait, "s", "", "", note)
		stat("Simulation", in+"95th percentile wait", req.P95Wait, "s", "", "", note)
		stat("Simulation", in+"Average ride", req.AvgRide, "s", "", "", note)
		stat("Simulation", in+"Average travel (wait + ride)", req.AvgTravel, "s", "", "", note)
		stat("Simulation", in+"Round trip at design capacity", s.Capacity.RTT, "s", "", "", fmt.Sprintf("formula %.1f s", z.RTT))
		for _, t := range s.Traffic {
			ch, name := t.Check, in+t.Profile.Name+": "
			tn := fmt.Sprintf("%s; %d runs x %d min", t.Profile.Mix(), r.Options.Seeds, r.Options.Minutes)
			status := "pass"
			if !t.DeliveredOK {
				status = "warn"
			}
			stat("Traffic", name+"carried per 5 min", ch.HC5, "people", fmt.Sprintf(">= %.0f (98%% of %.0f)", 0.98*ch.ArrivalsPer5m, ch.ArrivalsPer5m), status, tn)
			stat("Traffic", name+"average wait", ch.AvgWait, "s", "", "", tn)
			stat("Traffic", name+"95th percentile wait", ch.P95Wait, "s", "", "", tn)
			stat("Traffic", name+"average travel (wait + ride)", ch.AvgTravel, "s", "", "", tn)
		}
	}

	sf := r.Safety
	// Redundancy is advisory (ADR-0010): a miss is a warning, as in the
	// checklist.
	pw := func(ok bool) string { return map[bool]string{true: "pass", false: "warn"}[ok] }
	oneCarOut := func(prefix string, one study.OneCarOut) {
		if one.Requirement != nil {
			stat("Safety", prefix+"interval", one.Requirement.Interval, "s", fmt.Sprintf("<= %g", crit.MaxInterval), pw(one.Requirement.IntervalOK(crit)), fmt.Sprintf("%d cars in service", one.CarsInService))
			q("Safety", prefix+"share of demand carried", one.DeliveredPercent, "%", 0, ">= 98", pw(one.Requirement.DeliveredOK()), "Design guidance", "")
		} else {
			text("Safety", strings.TrimSuffix(prefix, ": "), "", "", "", "warn", "", strings.Join(one.Failures, "; "))
		}
	}
	if len(sf.Zones) == 0 {
		oneCarOut("One car out: ", sf.OneCarOut)
	}
	for _, z := range sf.Zones {
		oneCarOut("One car out, "+strings.ToLower(z.Name)+" zone: ", z.OneCarOut)
	}
	fr := sf.FireRecall
	stat("Safety", "Fire recall: all cars at the lobby", fr.AllRecalled, "s", "", map[bool]string{true: "measured", false: "fail"}[fr.Complete],
		fmt.Sprintf("worst %.1f s; alarm after %d min of up-peak", fr.WorstRecalled, fr.AlarmMinute))
	stat("Safety", "Fire recall: people left at landings", fr.LeftWaiting, "people", "", "", "they must use the stairs")
	if fr.FireCars > 0 {
		stat("Safety", "Phase II: fire service cars ready at the lobby", fr.FireCarsReady, "s", "", "measured",
			"from the alarm, the last of them; firefighters take "+crewsWhich(fr)+" as each is recalled")
		stat("Safety", fmt.Sprintf("Phase II: crews at floor %d, below the fire", fr.StagingFloor), fr.CrewsUp, "s", "", map[bool]string{true: "measured", false: "fail"}[fr.PhaseIIComplete],
			fmt.Sprintf("from the alarm, every crew; worst %.1f s, a %.1f s ride; their response time not included", fr.WorstCrewsUp, fr.PhaseIIRide))
	}
	if pl := sf.PowerLoss; len(pl.Options) > 1 {
		stat("Safety", "Power loss: people trapped", pl.Trapped, "people", "", "", fmt.Sprintf("riders in the cars when the power fails after %d min of up-peak", pl.FailMinute))
		if pl.StandbyCars > 0 {
			basis := fmt.Sprintf("standby power from %.0f s runs %s of each group at once (%s)", pl.StartSeconds, plural(pl.StandbyCars, "car"), standbyBasis(pl))
			stat("Safety", "Power loss: every car lowered, everyone out", pl.AllReleased, "s", "", map[bool]string{true: "measured", false: "fail"}[pl.Complete],
				fmt.Sprintf("worst %.1f s; %s", pl.WorstReleased, basis))
			note := "peak electrical demand of the standby cars (energy model, UNVERIFIED); add starting current, other loads and margins"
			if pl.FireCarKW > 0 {
				note += fmt.Sprintf("; includes %.0f kW for the separate fire service cars", pl.FireCarKW)
			}
			q("Safety", "Power loss: standby power for the elevators", pl.PowerKW, "kW", 0, "", "", "", note)
			q("Safety", "Power loss: limited service interval", pl.ServiceInterval, "s", 1, "", "", "", "the standby cars running the morning rush once everyone is out (up-peak formulas)")
			q("Safety", "Power loss: limited service, share of demand carried", pl.ServicePercent, "%", 0, "", "", "", "of the morning-rush target demand")
		}
		for _, o := range pl.Options[1:] {
			name := fmt.Sprintf("Standby power for %s of each group: ", plural(o.Cars, "car"))
			q("Safety", name+"power", o.PowerKW, "kW", 0, "", "", "", "peak electrical demand (energy model, UNVERIFIED)")
			q("Safety", name+"everyone out of the cars", o.AllReleased.Mean, "s", 1, "", map[bool]string{true: "", false: "fail"}[o.Complete], "", fmt.Sprintf("worst %.1f s", o.WorstReleased))
			q("Safety", name+"evacuation, everyone out", o.Evacuation.Minutes100, "min", 1, "", map[bool]string{true: "", false: "fail"}[o.Evacuation.Complete], "",
				fmt.Sprintf("%s for occupants, %d held for firefighters", plural(o.Evacuation.Cars, "car"), o.Evacuation.Held))
		}
		if pl.Recommended > 0 {
			o := pl.Options[pl.Recommended]
			text("Safety", "Standby power that meets the evacuation target", plural(o.Cars, "car")+" of each group", "", "", "", "",
				fmt.Sprintf("about %.0f kW; everyone out in %.1f min", o.PowerKW, o.Evacuation.Minutes100))
		}
	}
	for _, e := range evacuations(sf) {
		ev, name := e.Ev, "Evacuation, "+e.Name
		note := fmt.Sprintf("%d people, %d cars, everyone ready at once", ev.People, ev.Cars)
		status := "measured"
		if !ev.Complete {
			status = "fail"
			note += fmt.Sprintf("; not finished within %.0f min, so the times not reached show that limit", ev.Minutes100)
			if ev.Cars == 0 {
				note += "; no car is left for occupants, as firefighters hold every car that runs"
			}
		}
		if ev.FireFloor > 0 {
			q("Safety", fmt.Sprintf("%s: fire floor (%d) out", name, ev.FireFloor), ev.FireFloorOut, "min", 1, "", "", "", note)
		}
		q("Safety", name+": top floor out", ev.TopFloor, "min", 1, "", "", "", note)
		q("Safety", name+": 50% out", ev.Minutes50, "min", 1, "", "", "", note)
		q("Safety", name+": 90% out", ev.Minutes90, "min", 1, "", "", "", note)
		q("Safety", name+": everyone out", ev.Minutes100, "min", 1, "", status, "", note)
		q("Safety", name+": longest wait", ev.MaxWait/60, "min", 1, "", "", "", note)
	}
	for _, z := range sf.Zones {
		ev := z.Evacuation
		q("Safety", "Evacuation, "+strings.ToLower(z.Name)+" zone alone: everyone out", ev.Minutes100, "min", 1, "", map[bool]string{true: "measured", false: "fail"}[ev.Complete], "", fmt.Sprintf("%d people, %d cars", ev.People, ev.Cars))
	}

	// Energy and operating cost (ADR-0025): an estimate, never a status.
	en, ei := r.Energy, r.Energy.Inputs
	cur := ei.Currency
	usage := fmt.Sprintf("%g trips per person a day, %d days a year", ei.TripsPerPerson, ei.DaysPerYear)
	for _, z := range en.Zones {
		in := ""
		if z.Name != "" {
			in = z.Name + " zone: "
		}
		q("Energy", in+"Energy per passenger trip", z.WhPerTrip, "Wh", 1, "", "", "", "drawn by the drive; a day's mix of up-peak, lunch and two-way trips")
		q("Energy", in+"Passenger trips per year", z.TripsPerYear, "trips", 0, "", "", "", usage)
	}
	drive := "drives without regeneration"
	if ei.Regenerative {
		drive = "regenerative drives"
	}
	q("Energy", "Running energy per year", en.RunningKWh, "kWh", 0, "", "", "", fmt.Sprintf("95%% CI ± %.0f kWh; drawn by the drives", en.RunningCI95KWh))
	q("Energy", "Returned by regenerative drives", en.ReturnKWh, "kWh", 0, "", "", "",
		fmt.Sprintf("%.0f%% of the running energy; %s", en.RegenShare(), map[bool]string{true: "subtracted from the total", false: "not subtracted: the drives burn it in braking resistors"}[ei.Regenerative]))
	q("Energy", "Standby energy per year", en.StandbyKWh, "kWh", 0, "", "", "", fmt.Sprintf("%.0f W per car, all year", en.Model.StandbyW))
	q("Energy", "Energy per year", en.TotalKWh, "kWh", 0, "", "", "", drive)
	q("Energy", "Energy per car per year", en.KWhPerCar, "kWh", 0, "", "", "", plural(en.Cars, "car"))
	q("Energy", "Energy cost per year", en.EnergyCost, cur, 0, "", "", "", fmt.Sprintf("at %g %s per kWh", ei.PricePerKWh, cur))
	q("Energy", "Maintenance per year", en.MaintenanceCost, cur, 0, "", "", "", fmt.Sprintf("%g %s per car", ei.MaintenancePerCar, cur))
	q("Energy", "Operating cost per year", en.OperatingCost, cur, 0, "", "", "", "energy plus maintenance")

	for _, it := range r.Checklist.Items {
		n := it.Detail
		if len(it.Assumed) > 0 {
			n += " Assumed, not entered: " + strings.Join(it.Assumed, "; ") + "."
		}
		if it.Status == "fail" && it.Fix != "" {
			n += " Fix: " + it.Fix
		}
		text("Checklist", it.Topic+": "+it.Requirement, "", "", "", itemStatus(it), it.Clause+" (UNVERIFIED)", n)
	}

	for i, a := range v.Actions {
		text("Actions", fmt.Sprintf("%d. %s", i+1, a.Area), "", "", "", a.Kind, "", a.Problem+" "+a.Do)
	}
	for _, n := range r.Notes {
		text("Notes", n, "", "", "", "", "", "")
	}
	text("Notes", r.Disclaimer, "", "", "", "", "", "")
	return out
}

// CSV writes the report as one flat table, one row per result, for a
// spreadsheet. Numbers follow system (Metric or Imperial); checklist detail
// text stays as written in the rules (metric).
func CSV(w io.Writer, r Report, system string) error {
	if system != Imperial {
		system = Metric
	}
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"section", "item", "value", "unit", "target", "status", "reference", "note"})
	for _, x := range rows(r, system) {
		note := x.Note
		if x.CI.IsNum {
			note = strings.TrimSpace("95% CI ± " + x.CI.String() + " " + x.Unit + ". " + note)
		}
		_ = cw.Write([]string{x.Section, x.Item, x.Value.String(), x.Unit, x.Target, x.Status, x.Ref, note})
	}
	cw.Flush()
	return cw.Error()
}
