package design

import (
	"fmt"
	"sort"
)

// Criteria are the design targets a group must meet at up-peak. They are
// industry design guidance (CIBSE Guide D gives typical office targets), not
// legal code requirements.
type Criteria struct {
	MaxInterval   float64 // s
	MinHC5Percent float64 // % of population carried in 5 minutes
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
	Pass     bool
	Failures []string // why it fails the criteria; empty when Pass
}

// Recommendation is the outcome of a search.
type Recommendation struct {
	Criteria   Criteria
	Best       *Candidate  // smallest passing design, or nil if none passes
	Closest    *Candidate  // best-performing design when none passes, else nil
	Candidates []Candidate // every design tried, best first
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
				rec.Candidates = append(rec.Candidates, evaluate(r, c))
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

func evaluate(r Result, c Criteria) Candidate {
	cand := Candidate{Result: r}
	if r.Interval > c.MaxInterval {
		cand.Failures = append(cand.Failures,
			fmt.Sprintf("interval %.1f s exceeds %.0f s", r.Interval, c.MaxInterval))
	}
	if r.HC5Percent < c.MinHC5Percent {
		cand.Failures = append(cand.Failures,
			fmt.Sprintf("handling capacity %.1f%% below %.0f%%", r.HC5Percent, c.MinHC5Percent))
	}
	cand.Pass = len(cand.Failures) == 0
	return cand
}
