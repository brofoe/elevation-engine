package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/study"
)

// validateCmd sizes a building (or takes the design given by -cars, -load
// and -speed) and checks the analytical numbers by simulation.
func validateCmd(args []string) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	in := design.DefaultInputs()
	crit := design.OfficeCriteria()
	space := design.DefaultSearchSpace()
	opts := study.DefaultOptions()

	fs.IntVar(&in.Floors, "floors", in.Floors, "total floors including the lobby")
	fs.Float64Var(&in.FloorHeight, "floor-height", in.FloorHeight, "average floor-to-floor height in meters")
	fs.IntVar(&in.Population, "population", 0, "number of people above the lobby (required)")
	fs.Float64Var(&crit.MaxInterval, "max-interval", crit.MaxInterval, "target: maximum interval in seconds")
	fs.Float64Var(&crit.MinHC5Percent, "min-hc5", crit.MinHC5Percent, "target: minimum 5-minute handling capacity, % of population")
	cars := fs.Int("cars", 0, "only consider this many cars (0 = use the recommendation)")
	load := fs.Int("load", 0, "only consider this rated load in kg")
	speed := fs.Float64("speed", 0, "only consider this speed in m/s")
	fs.IntVar(&opts.Seeds, "seeds", opts.Seeds, "number of simulated runs per check")
	fs.Uint64Var(&opts.FirstSeed, "seed", opts.FirstSeed, "first random seed")
	fs.IntVar(&opts.Minutes, "minutes", opts.Minutes, "measured minutes per run")
	fs.IntVar(&opts.WarmupMinutes, "warmup", opts.WarmupMinutes, "warm-up minutes before measuring")
	asJSON := fs.Bool("json", false, "print the full result as JSON")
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

	rec, err := design.Recommend(in, crit, space)
	if err != nil {
		return err
	}
	chosen := rec.Best
	if chosen == nil {
		chosen = rec.Closest
	}
	v, err := study.Validate(chosen.Result, crit, opts)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	printValidation(os.Stdout, chosen, v)
	return nil
}

func printValidation(w io.Writer, chosen *design.Candidate, v study.Validation) {
	r, o, c := v.Design, v.Options, v.Criteria
	status := "recommended"
	if !chosen.Pass {
		status = "does NOT meet the targets analytically"
	}
	fmt.Fprintf(w, "Design: %s (%s)\n", describe(chosen), status)
	fmt.Fprintf(w, "Building: %d floors, %d people. Simulation: %d runs x %d min of up-peak after a %d min warm-up, seeds %d-%d, collective control.\n\n",
		r.Floors, r.Population, o.Seeds, o.Minutes, o.WarmupMinutes, o.FirstSeed, o.FirstSeed+uint64(o.Seeds)-1)

	// Textbook figures follow from the classic RTT the same way the
	// corrected ones follow from the kinematic RTT.
	cars := float64(r.Cars)
	classicInterval := r.ClassicRTT / cars
	classicAWT := r.AWT * classicInterval / r.Interval
	classicATT := 0.5*r.HighestReversal*r.FloorTransit + 0.5*r.ExpectedStops*r.StopTime + r.Passengers*r.TransferTime
	classicHC5 := 300 * r.Passengers / classicInterval

	cap := v.Capacity
	fmt.Fprintf(w, "CAPACITY CHECK: %s (%.0f people per 5 min)\n", cap.Description, cap.ArrivalsPer5m)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "\tTextbook\tCorrected\tSimulated (95% CI)\t")
	row := func(name string, textbook, corrected float64, s study.Stat) {
		fmt.Fprintf(tw, "%s\t%.1f\t%.1f\t%.1f ± %.1f\t\n", name, textbook, corrected, s.Mean, s.CI95)
	}
	row("Round trip s", r.ClassicRTT, r.RTT, cap.RTT)
	row("Interval s", classicInterval, r.Interval, cap.Interval)
	row("Avg wait s", classicAWT, r.AWT, cap.AvgWait)
	row("Avg ride s", classicATT, r.ATT, cap.AvgRide)
	row("Passengers per trip", r.Passengers, r.Passengers, cap.AvgLoad)
	row("Capacity / carried per 5 min", classicHC5, r.HC5, cap.HC5)
	tw.Flush()
	fmt.Fprintf(w, "Corrected round trip is %+.1f%% from simulation; textbook is %+.1f%%.\n\n",
		pctDiff(r.RTT, cap.RTT.Mean), pctDiff(r.ClassicRTT, cap.RTT.Mean))

	req := v.Requirement
	fmt.Fprintf(w, "REQUIREMENT CHECK: %s\n", req.Description)
	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "\tTarget\tSimulated (95% CI)\tResult\t")
	intervalOK := req.IntervalOK(c)
	deliveredOK := req.DeliveredOK()
	fmt.Fprintf(tw, "Interval s\t<= %.0f\t%.1f ± %.1f\t%s\t\n", c.MaxInterval, req.Interval.Mean, req.Interval.CI95, passFail(intervalOK))
	fmt.Fprintf(tw, "Delivered per 5 min\t%.0f\t%.1f ± %.1f\t%s\t\n", req.ArrivalsPer5m, req.HC5.Mean, req.HC5.CI95, passFail(deliveredOK))
	fmt.Fprintf(tw, "Avg wait s\t\t%.1f ± %.1f\t\t\n", req.AvgWait.Mean, req.AvgWait.CI95)
	fmt.Fprintf(tw, "95th percentile wait s\t\t%.1f ± %.1f\t\t\n", req.P95Wait.Mean, req.P95Wait.CI95)
	fmt.Fprintf(tw, "Avg ride s\t\t%.1f ± %.1f\t\t\n", req.AvgRide.Mean, req.AvgRide.CI95)
	fmt.Fprintf(tw, "Passengers per trip\t\t%.1f ± %.1f\t\t\n", req.AvgLoad.Mean, req.AvgLoad.CI95)
	tw.Flush()
	if intervalOK && deliveredOK {
		fmt.Fprintln(w, "Simulation confirms the design meets the targets at the required demand.")
	} else {
		fmt.Fprintln(w, "Simulation shows the design does NOT meet the targets at the required demand.")
	}

	if len(v.Traffic) > 0 {
		fmt.Fprintln(w, "\nTWO-WAY TRAFFIC (sized for up-peak; these are advice, ADR-0024)")
		tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
		fmt.Fprintln(tw, "\tArrivals per 5 min\tCarried per 5 min\tAvg wait s\t95th pct wait s\tAvg travel s\tKeeps up\t")
		for _, t := range v.Traffic {
			ch := t.Check
			fmt.Fprintf(tw, "%s (%s)\t%.0f\t%.1f ± %.1f\t%.1f ± %.1f\t%.1f ± %.1f\t%.1f ± %.1f\t%s\t\n", t.Profile.Name, t.Profile.Mix(),
				ch.ArrivalsPer5m, ch.HC5.Mean, ch.HC5.CI95, ch.AvgWait.Mean, ch.AvgWait.CI95, ch.P95Wait.Mean, ch.P95Wait.CI95,
				ch.AvgTravel.Mean, ch.AvgTravel.CI95, map[bool]string{true: "yes", false: "NO"}[ch.DeliveredOK()])
		}
		tw.Flush()
		fmt.Fprintln(w, "Travel is from arriving at the landing to leaving the car: the wait plus the ride.")
	}

	fmt.Fprintln(w, "\nNotes:")
	fmt.Fprintln(w, "  - Simulated cars hold doors open at least 3 s (car call) or 5 s (hall call), ADA/A17.1 guidance (unverified);")
	fmt.Fprintln(w, "    the formulas have no minimum, so simulation is slower where only one or two people leave per stop.")
	fmt.Fprintln(w, "  - Simulated cars leave the lobby when nobody else is boarding, so loads vary around the formulas' 80%.")
	fmt.Fprintln(w, "  - Delivered per 5 min passes if at least 98% of the target demand is carried and the queue does not grow.")
	fmt.Fprintln(w, "  - Targets are design guidance, not code requirements. This is not a compliance certification.")
}

func pctDiff(predicted, simulated float64) float64 {
	return 100 * (predicted - simulated) / simulated
}

func passFail(ok bool) string {
	if ok {
		return "pass"
	}
	return "FAIL"
}
