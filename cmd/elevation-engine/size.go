package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/brofoe/elevation-engine/design"
)

// sizeCmd recommends a car count, rated load and speed for a building.
func sizeCmd(args []string) error {
	fs := flag.NewFlagSet("size", flag.ContinueOnError)
	in := design.DefaultInputs()
	crit := design.OfficeCriteria()
	space := design.DefaultSearchSpace()

	fs.IntVar(&in.Floors, "floors", in.Floors, "total floors including the lobby")
	fs.Float64Var(&in.FloorHeight, "floor-height", in.FloorHeight, "average floor-to-floor height in meters")
	fs.IntVar(&in.Population, "population", 0, "number of people above the lobby (required)")
	fs.Float64Var(&crit.MaxInterval, "max-interval", crit.MaxInterval, "target: maximum interval in seconds")
	fs.Float64Var(&crit.MinHC5Percent, "min-hc5", crit.MinHC5Percent, "target: minimum 5-minute handling capacity, % of population")
	cars := fs.Int("cars", 0, "only consider this many cars (0 = search 1-8)")
	load := fs.Int("load", 0, "only consider this rated load in kg (0 = search catalog sizes)")
	speed := fs.Float64("speed", 0, "only consider this speed in m/s (0 = search catalog speeds)")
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
	// When one group can't serve the building, find the zoning plan
	// (unless the search was narrowed to one car count).
	var zr *design.ZoneRecommendation
	if rec.Best == nil && *cars == 0 {
		z, err := design.RecommendZones(in, crit, space, design.MaxZones)
		if err != nil {
			return err
		}
		zr = &z
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if zr != nil {
			return enc.Encode(struct {
				design.Recommendation
				Zoning *design.ZoneRecommendation `json:"zoning"`
			}{rec, zr})
		}
		return enc.Encode(rec)
	}
	printRecommendation(os.Stdout, in, rec, zr)
	return nil
}

func printRecommendation(w io.Writer, in design.Inputs, rec design.Recommendation, zr *design.ZoneRecommendation) {
	c := rec.Criteria
	fmt.Fprintf(w, "Building: %d floors (%d above the lobby), %.2f m floor height, %d people\n",
		in.Floors, in.Floors-1, in.FloorHeight, in.Population)
	fmt.Fprintf(w, "Targets:  interval <= %.0f s, 5-minute handling capacity >= %.0f%% of population\n\n",
		c.MaxInterval, c.MinHC5Percent)

	if rec.Best != nil {
		fmt.Fprintf(w, "RECOMMENDED: %s\n", describe(rec.Best))
		printMetrics(w, rec.Best)
	} else {
		fmt.Fprintf(w, "NO SINGLE GROUP OF UP TO %d CARS MEETS THE TARGETS.\n", design.MaxCarsPerGroup)
		if zr != nil && zr.Best != nil {
			b := zr.Best
			fmt.Fprintf(w, "\nRECOMMENDED: %d zones, %d cars; each zone is a group serving the lobby and its floors:\n", len(b.Zones), b.Cars)
			for _, z := range b.Zones {
				c := z.Candidate
				fmt.Fprintf(w, "  %-9s floors %d-%d, %d people: %s\n", z.Name, max(2, z.LowestServed), z.Floors, z.Population, describe(&c))
				fmt.Fprintf(w, "            interval %.1f s | handling capacity %.1f%% | average wait %.1f s | average ride %.1f s\n",
					z.Interval, z.HC5Percent, z.AWT, z.ATT)
			}
			fmt.Fprintln(w, "\nFor comparison, the strongest single group:")
		} else {
			fmt.Fprintln(w, "Consider splitting the building into zones (separate low-rise and high-rise groups),")
			fmt.Fprintln(w, "or revisit the population or targets.")
		}
		fmt.Fprintf(w, "\nClosest design: %s\n", describe(rec.Closest))
		printMetrics(w, rec.Closest)
		for _, f := range rec.Closest.Failures {
			fmt.Fprintf(w, "  - fails: %s\n", f)
		}
	}

	fmt.Fprintln(w, "\nBest design for each car count:")
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "Cars\tLoad kg\tPersons\tSpeed m/s\tRTT s\tInterval s\tHC5 %\tAvg wait s\tResult\t")
	for _, cand := range bestPerCarCount(rec) {
		result := "pass"
		if !cand.Pass {
			result = "fail"
		}
		fmt.Fprintf(tw, "%d\t%d\t%d\t%.1f\t%.1f\t%.1f\t%.1f\t%.1f\t%s\t\n",
			cand.Cars, cand.RatedLoadKg, cand.Persons, cand.Speed,
			cand.RTT, cand.Interval, cand.HC5Percent, cand.AWT, result)
	}
	tw.Flush()

	fmt.Fprintln(w, "\nNotes:")
	fmt.Fprintln(w, "  - Up-peak analysis (morning arrival, everyone boards at the lobby), CIBSE Guide D / Barney method,")
	fmt.Fprintln(w, "    with flight times from the S-curve motion model instead of the textbook rated-speed assumption.")
	fmt.Fprintln(w, "  - Targets are design guidance, not code requirements. This is not a compliance certification.")
	fmt.Fprintln(w, "  - Persons per car = rated load / 75 kg per EN 81-20 (unverified).")
}

func describe(c *design.Candidate) string {
	plural := "s"
	if c.Cars == 1 {
		plural = ""
	}
	return fmt.Sprintf("%d car%s x %d kg (%d persons) at %.1f m/s", c.Cars, plural, c.RatedLoadKg, c.Persons, c.Speed)
}

func printMetrics(w io.Writer, c *design.Candidate) {
	fmt.Fprintf(w, "  Interval %.1f s | handling capacity %.1f%% (%.0f people per 5 min) | round trip %.1f s (textbook %.1f s)\n",
		c.Interval, c.HC5Percent, c.HC5, c.RTT, c.ClassicRTT)
	fmt.Fprintf(w, "  Average wait %.1f s | average ride %.1f s | %.1f passengers per trip, %.1f stops\n",
		c.AWT, c.ATT, c.Passengers, c.ExpectedStops)
}

// bestPerCarCount returns, for each car count, the first candidate in
// ranked order: the smallest passing design if one exists, otherwise the
// strongest failing one.
func bestPerCarCount(rec design.Recommendation) []design.Candidate {
	seen := map[int]bool{}
	var out []design.Candidate
	for _, cand := range rec.Candidates {
		if !seen[cand.Cars] {
			seen[cand.Cars] = true
			out = append(out, cand)
		}
	}
	// Ranked order mixes car counts; present them in ascending count.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Cars < out[j-1].Cars; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
