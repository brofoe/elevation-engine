package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"elevatorsim/compliance"
	"elevatorsim/design"
	"elevatorsim/study"
)

// checkCmd sizes a building (or takes the design given by -cars, -load and
// -speed), simulates the safety scenarios and evaluates the code checklist.
func checkCmd(args []string) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	in := design.DefaultInputs()
	crit := design.OfficeCriteria()
	space := design.DefaultSearchSpace()
	opts := study.DefaultOptions()
	opts.Seeds, opts.Minutes = 10, 30
	p := compliance.Project{Code: compliance.ASME}

	fs.IntVar(&in.Floors, "floors", in.Floors, "total floors including the lobby")
	fs.Float64Var(&in.FloorHeight, "floor-height", in.FloorHeight, "average floor-to-floor height in meters")
	fs.IntVar(&in.Population, "population", 0, "number of people above the lobby (required)")
	fs.Float64Var(&crit.MaxInterval, "max-interval", crit.MaxInterval, "target: maximum interval in seconds")
	fs.Float64Var(&crit.MinHC5Percent, "min-hc5", crit.MinHC5Percent, "target: minimum 5-minute handling capacity, % of population")
	cars := fs.Int("cars", 0, "only consider this many cars (0 = use the recommendation)")
	load := fs.Int("load", 0, "only consider this rated load in kg")
	speed := fs.Float64("speed", 0, "only consider this speed in m/s")
	fs.StringVar(&p.Code, "code", p.Code, "code family: "+strings.Join(compliance.Codes, " or "))
	carSize := fs.String("car", "", "car interior WIDTHxDEPTH in mm, e.g. 2000x1400 (default: typical for the rated load)")
	fs.IntVar(&p.Car.DoorMm, "door", 0, "car door clear width in mm (default: typical for the rated load)")
	fireCar := fs.String("fire-car", "", "separate fire service car LOADKG:WIDTHxDEPTH:DOOR[:SPEED], e.g. 1600:1400x2400:1100")
	declare := fs.String("declare", "", "declared facts as name=yes|no|number, comma separated; names: "+strings.Join(compliance.DeclaredFacts(), ", "))
	fs.IntVar(&opts.Seeds, "seeds", opts.Seeds, "simulated runs for the one-car-out and fire recall scenarios")
	fs.IntVar(&opts.Minutes, "minutes", opts.Minutes, "measured minutes per one-car-out run")
	asJSON := fs.Bool("json", false, "print the full assessment as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if in.Population <= 0 {
		return fmt.Errorf("-population is required, e.g. -population 1200")
	}
	if *cars > 0 {
		space.Cars = []int{*cars}
	}
	if *load > 0 {
		space.Loads = []int{*load}
	}
	if *speed > 0 {
		space.Speeds = []float64{*speed}
	}
	var err error
	if *carSize != "" {
		if p.Car.WidthMm, p.Car.DepthMm, err = parseSize(*carSize); err != nil {
			return fmt.Errorf("-car: %w", err)
		}
	}
	if *fireCar != "" {
		if p.FireServiceCar, err = parseFireCar(*fireCar); err != nil {
			return fmt.Errorf("-fire-car: %w", err)
		}
	}
	if p.Declared, err = parseDeclared(*declare); err != nil {
		return fmt.Errorf("-declare: %w", err)
	}
	if err := p.Validate(); err != nil {
		return err
	}

	rec, err := design.Recommend(in, crit, space)
	if err != nil {
		return err
	}
	chosen := rec.Best
	if chosen == nil {
		chosen = rec.Closest
	}
	safety, err := compliance.Simulate(p, chosen.Result, crit, opts)
	if err != nil {
		return err
	}
	a, err := compliance.Assess(p, *chosen, crit, safety)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(a)
	}
	printAssessment(os.Stdout, a)
	return nil
}

func parseSize(s string) (w, d int, err error) {
	ws, ds, ok := strings.Cut(strings.ToLower(s), "x")
	if !ok {
		return 0, 0, fmt.Errorf("want WIDTHxDEPTH in mm, got %q", s)
	}
	if w, err = strconv.Atoi(ws); err == nil {
		d, err = strconv.Atoi(ds)
	}
	if err != nil || w <= 0 || d <= 0 {
		return 0, 0, fmt.Errorf("want WIDTHxDEPTH in mm, got %q", s)
	}
	return w, d, nil
}

func parseFireCar(s string) (*compliance.FireCar, error) {
	parts := strings.Split(s, ":")
	if len(parts) < 3 || len(parts) > 4 {
		return nil, fmt.Errorf("want LOADKG:WIDTHxDEPTH:DOOR[:SPEED], got %q", s)
	}
	fc := &compliance.FireCar{}
	var err error
	if fc.RatedLoadKg, err = strconv.Atoi(parts[0]); err != nil {
		return nil, fmt.Errorf("rated load %q: %w", parts[0], err)
	}
	if fc.Size.WidthMm, fc.Size.DepthMm, err = parseSize(parts[1]); err != nil {
		return nil, err
	}
	if fc.Size.DoorMm, err = strconv.Atoi(parts[2]); err != nil {
		return nil, fmt.Errorf("door %q: %w", parts[2], err)
	}
	if len(parts) == 4 {
		if fc.Speed, err = strconv.ParseFloat(parts[3], 64); err != nil {
			return nil, fmt.Errorf("speed %q: %w", parts[3], err)
		}
	}
	return fc, nil
}

func parseDeclared(s string) (map[string]float64, error) {
	out := map[string]float64{}
	for _, field := range strings.Split(s, ",") {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		name, val, ok := strings.Cut(field, "=")
		if !ok {
			return nil, fmt.Errorf("want name=value, got %q", field)
		}
		switch strings.ToLower(val) {
		case "yes", "y", "true":
			out[name] = 1
		case "no", "n", "false":
			out[name] = 0
		default:
			v, err := strconv.ParseFloat(val, 64)
			if err != nil {
				return nil, fmt.Errorf("%s: want yes, no or a number, got %q", name, val)
			}
			out[name] = v
		}
	}
	return out, nil
}

func printAssessment(w io.Writer, a compliance.Assessment) {
	d, s := a.Design, a.Safety
	status := "recommended"
	if !d.Pass {
		status = "does NOT meet the capacity targets"
	}
	fmt.Fprintf(w, "Design: %s (%s)\n", describe(&d), status)
	fmt.Fprintf(w, "Building: %d floors, %d people, top floor %.1f m above the lobby.\n\n",
		d.Floors, d.Population, float64(d.Floors-1)*d.FloorHeight)

	fmt.Fprintln(w, "SAFETY SCENARIOS (simulated)")
	out := s.OneCarOut
	if out.Requirement == nil {
		fmt.Fprintf(w, "  One car out of service: FAIL - %s.\n", strings.Join(out.Failures, "; "))
	} else {
		fmt.Fprintf(w, "  One car out of service (%d cars left, target demand): %s\n", out.CarsInService, passFail(out.Pass))
		fmt.Fprintf(w, "    interval %.1f ± %.1f s (target %.0f s), carries %.0f%% of demand, avg wait %.1f s\n",
			out.Requirement.Interval.Mean, out.Requirement.Interval.CI95, a.Criteria.MaxInterval,
			out.DeliveredPercent, out.Requirement.AvgWait.Mean)
		for _, f := range out.Failures {
			fmt.Fprintf(w, "    - %s\n", f)
		}
	}
	fr := s.FireRecall
	fmt.Fprintf(w, "  Phase I fire recall to floor %d, alarm after %d min of up-peak:\n", fr.RecallFloor, fr.AlarmMinute)
	fmt.Fprintf(w, "    all cars recalled in %.1f ± %.1f s (worst %.1f s); %.1f riders returned, %.1f people left at landings for the stairs\n",
		fr.AllRecalled.Mean, fr.AllRecalled.CI95, fr.WorstRecalled, fr.Returned.Mean, fr.LeftWaiting.Mean)
	ev := s.Evacuation
	fmt.Fprintf(w, "  Evacuation by elevator, %d people, %d cars, everyone ready at once:\n", ev.People, ev.Cars)
	evacs := []struct {
		name string
		ev   study.Evacuation
	}{{"upper floors first (judged)", s.Evacuation}, {"collective control (comparison)", s.EvacuationCollective}}
	if s.FirefighterCars > 0 && s.EvacuationFirefighters.People > 0 {
		evacs = append(evacs, struct {
			name string
			ev   study.Evacuation
		}{fmt.Sprintf("with %d fire service car%s in firefighter use", s.FirefighterCars, map[bool]string{true: "s"}[s.FirefighterCars > 1]), s.EvacuationFirefighters})
	}
	for _, e := range evacs {
		if !e.ev.Complete {
			fmt.Fprintf(w, "    %s: NOT finished within %.0f min\n", e.name, e.ev.Minutes100)
			continue
		}
		fmt.Fprintf(w, "    %s: top floor out in %.1f min, 50%% in %.1f, 90%% in %.1f, everyone in %.1f min; longest wait %.1f min\n",
			e.name, e.ev.TopFloor, e.ev.Minutes50, e.ev.Minutes90, e.ev.Minutes100, e.ev.MaxWait/60)
	}
	fmt.Fprintln(w)

	cl := a.Checklist
	fmt.Fprintf(w, "COMPLIANCE CHECKLIST: %s\n", cl.CodeName)
	fmt.Fprintf(w, "%d fail, %d advisory warnings, %d need input, %d pass, %d not applicable. All clauses UNVERIFIED.\n",
		cl.Summary.Fail, cl.Summary.Advisory, cl.Summary.NeedsInput, cl.Summary.Pass, cl.Summary.NotApplicable)
	// Failed advisories (good practice the owner may accept) print as WARN,
	// after the failures that must be fixed.
	const warn = "warn"
	labels := map[compliance.Status]string{
		compliance.Fail: "FAIL", warn: "WARN", compliance.NeedsInput: "INPUT", compliance.Pass: "pass", compliance.NotApplicable: "n/a",
	}
	for _, st := range []compliance.Status{compliance.Fail, warn, compliance.NeedsInput, compliance.Pass, compliance.NotApplicable} {
		for _, it := range cl.Items {
			shown := it.Status
			if it.Status == compliance.Fail && it.Advisory {
				shown = warn
			}
			if shown != st {
				continue
			}
			fmt.Fprintf(w, "\n%-5s %s: %s\n", labels[st], it.Topic, it.Requirement)
			fmt.Fprintf(w, "      [%s, UNVERIFIED]\n", it.Clause)
			fmt.Fprintf(w, "      %s\n", it.Detail)
			if len(it.Assumed) > 0 {
				fmt.Fprintf(w, "      Assumed, not entered: %s.\n", strings.Join(it.Assumed, "; "))
			}
			if it.Fix != "" {
				fmt.Fprintf(w, "      Fix: %s\n", it.Fix)
			}
		}
	}
	fmt.Fprintf(w, "\n%s\n", cl.Disclaimer)
}
