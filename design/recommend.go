package design

import (
	"fmt"
	"sort"
)

// Criteria are the design targets a group must meet at up-peak. They are
// industry design guidance (CIBSE Guide D gives typical office targets), not
// legal code requirements.
type Criteria struct {
	MaxInterval   float64 `json:"maxInterval"`   // s
	MinHC5Percent float64 `json:"minHC5Percent"` // % of population carried in 5 minutes
}

// OfficeCriteria returns typical targets for a single-tenant office.
func OfficeCriteria() Criteria {
	return Criteria{MaxInterval: 30, MinHC5Percent: 12}
}

// SearchSpace lists the options the recommender tries.
type SearchSpace struct {
	Cars   []int
	Loads  []int     // kg
	Speeds []float64 // m/s
}

// MaxCarsPerGroup is the practical limit on cars in one group: beyond about
// eight, cars are too far apart for passengers to reach the arriving car in
// time, so buildings are split into zones instead.
const MaxCarsPerGroup = 8

// DefaultSearchSpace covers common catalog sizes and speeds.
func DefaultSearchSpace() SearchSpace {
	cars := make([]int, MaxCarsPerGroup)
	for i := range cars {
		cars[i] = i + 1
	}
	return SearchSpace{
		Cars:   cars,
		Loads:  []int{630, 800, 1000, 1250, 1600},
		Speeds: []float64{1.0, 1.6, 2.5, 3.5, 5.0, 6.0},
	}
}

// Candidate is one evaluated design.
type Candidate struct {
	Result
	Pass     bool     `json:"pass"`
	Failures []string `json:"failures,omitempty"` // why it fails the criteria; empty when Pass
	Fixes    []string `json:"fixes,omitempty"`    // what to change, one per failure
}

// Recommendation is the outcome of a search.
type Recommendation struct {
	Criteria   Criteria    `json:"criteria"`
	Best       *Candidate  `json:"best,omitempty"`    // smallest passing design, or nil if none passes
	Closest    *Candidate  `json:"closest,omitempty"` // best-performing design when none passes, else nil
	Candidates []Candidate `json:"candidates"`        // every design tried, best first
}

// Recommend evaluates every combination in space for the building in base
// (its Cars, RatedLoadKg and Speed are overwritten) and picks the smallest
// design that meets c. Smallest means fewest cars, then smallest car, then
// slowest speed, which tracks installed cost and shaft space.
func Recommend(base Inputs, c Criteria, space SearchSpace) (Recommendation, error) {
	rec := Recommendation{Criteria: c}
	for _, cars := range space.Cars {
		for _, load := range space.Loads {
			for _, speed := range space.Speeds {
				in := base
				in.Cars, in.RatedLoadKg, in.Speed = cars, load, speed
				r, err := UpPeak(in)
				if err != nil {
					return Recommendation{}, err
				}
				rec.Candidates = append(rec.Candidates, Evaluate(r, c))
			}
		}
	}
	if len(rec.Candidates) == 0 {
		return Recommendation{}, fmt.Errorf("search space is empty")
	}

	sort.SliceStable(rec.Candidates, func(i, j int) bool {
		a, b := rec.Candidates[i], rec.Candidates[j]
		if a.Pass != b.Pass {
			return a.Pass
		}
		if !a.Pass {
			// Nothing to rank by size yet: put the strongest performers first.
			return a.HC5Percent > b.HC5Percent
		}
		if a.Cars != b.Cars {
			return a.Cars < b.Cars
		}
		if a.RatedLoadKg != b.RatedLoadKg {
			return a.RatedLoadKg < b.RatedLoadKg
		}
		return a.Speed < b.Speed
	})

	if first := &rec.Candidates[0]; first.Pass {
		rec.Best = first
	} else {
		rec.Closest = first
	}
	return rec, nil
}

// Evaluate checks one design against the criteria.
func Evaluate(r Result, c Criteria) Candidate {
	cand := Candidate{Result: r}
	if r.Interval > c.MaxInterval {
		cand.Failures = append(cand.Failures,
			fmt.Sprintf("interval %.1f s exceeds %.0f s", r.Interval, c.MaxInterval))
		cand.Fixes = append(cand.Fixes, "add a car or use faster cars to shorten the interval")
	}
	if r.HC5Percent < c.MinHC5Percent {
		cand.Failures = append(cand.Failures,
			fmt.Sprintf("handling capacity %.1f%% below %.0f%%", r.HC5Percent, c.MinHC5Percent))
		cand.Fixes = append(cand.Fixes, "add a car or use larger cars to carry more people per 5 minutes")
	}
	if len(cand.Failures) > 0 && r.Cars >= MaxCarsPerGroup {
		cand.Fixes = append(cand.Fixes, fmt.Sprintf("a group already has %d cars: split the building into zones", r.Cars))
	}
	cand.Pass = len(cand.Failures) == 0
	return cand
}
