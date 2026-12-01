package design

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
)

// Zoning (ADR-0011). A building too tall or too busy for one group is split
// into zones: each zone is a group of cars serving the main lobby and a
// contiguous band of floors, and the groups above the first pass the floors
// below their band in an express zone. Zones share nothing but the lobby, so
// each is sized, simulated and checked as its own group; building-level
// results (evacuation, fire recall) combine them.

// Zone is the design of one zone. Zones are listed from the lowest; zone i
// serves the floors above zone i−1's Top up to its own Top.
type Zone struct {
	Top         int     `json:"top"` // highest floor served; the last zone's is the building's top floor (0 means that too)
	Cars        int     `json:"cars"`
	RatedLoadKg int     `json:"ratedLoadKg"`
	Speed       float64 `json:"speed"` // m/s
}

// MaxZones is the most zones served from one main lobby the tool models.
// Taller buildings use sky lobbies, which are not modeled.
const MaxZones = 4

// MinZoneFloors is the fewest floors the recommender puts in a zone.
const MinZoneFloors = 4

// ZoneName returns the conventional name of zone i of n: "Low-rise",
// "Mid-rise", "High-rise". A single group has no zone name.
func ZoneName(i, n int) string {
	switch {
	case n <= 1:
		return ""
	case i == 0:
		return "Low-rise"
	case i == n-1:
		return "High-rise"
	case n == 3:
		return "Mid-rise"
	}
	return fmt.Sprintf("Mid-rise %d", i)
}

// FloorPopulation returns the people on floor f (2..floors) when population
// is spread evenly over the floors above the lobby, the remainder going to
// the top floors, as the evacuation scenario places them.
func FloorPopulation(floors, population, f int) int {
	above := floors - 1
	n := population / above
	if f > floors-population%above {
		n++
	}
	return n
}

// ZonePopulation returns the people on floors lo..hi.
func ZonePopulation(floors, population, lo, hi int) int {
	n := 0
	for f := lo; f <= hi; f++ {
		n += FloorPopulation(floors, population, f)
	}
	return n
}

// ZoneInputs splits the building in base (its Floors and Population) into
// one set of inputs per zone, each with its own cars and population. base's
// own car design is ignored.
func ZoneInputs(base Inputs, zones []Zone) ([]Inputs, error) {
	if len(zones) == 0 || len(zones) > MaxZones {
		return nil, fmt.Errorf("a building has 1 to %d zones, got %d", MaxZones, len(zones))
	}
	out := make([]Inputs, len(zones))
	lo := 2
	for i, z := range zones {
		top := z.Top
		if i == len(zones)-1 {
			if top != 0 && top != base.Floors {
				return nil, fmt.Errorf("the %s zone must reach the top floor %d, not %d", strings.ToLower(ZoneName(i, len(zones))), base.Floors, top)
			}
			top = base.Floors
		}
		if top < lo {
			return nil, fmt.Errorf("the %s zone ends at floor %d, below its first floor %d: each zone needs at least one floor", strings.ToLower(ZoneName(i, len(zones))), top, lo)
		}
		if top >= base.Floors && i < len(zones)-1 {
			return nil, fmt.Errorf("the %s zone reaches the top floor %d, leaving no floors for the zones above: lower it or use fewer zones", strings.ToLower(ZoneName(i, len(zones))), base.Floors)
		}
		in := base
		in.Floors, in.LowestServed = top, 0
		if lo > 2 {
			in.LowestServed = lo
		}
		in.Population = ZonePopulation(base.Floors, base.Population, lo, top)
		in.Cars, in.RatedLoadKg, in.Speed = z.Cars, z.RatedLoadKg, z.Speed
		out[i] = in
		lo = top + 1
	}
	return out, nil
}

// ZoneCandidate is one zone of an evaluated plan.
type ZoneCandidate struct {
	Name string `json:"name"` // "" for a single group
	Candidate
}

// Plan is an evaluated zoning plan: every zone against the criteria. A
// single group is a plan with one zone.
type Plan struct {
	Zones    []ZoneCandidate `json:"zones"`
	Pass     bool            `json:"pass"`               // every zone meets the criteria
	Cars     int             `json:"cars"`               // in all zones
	Failures []string        `json:"failures,omitempty"` // named by zone when zoned
	Fixes    []string        `json:"fixes,omitempty"`    // one per failure, then any general advice
}

// Zoned reports whether the plan has more than one zone.
func (p Plan) Zoned() bool { return len(p.Zones) > 1 }

// Results returns each zone's up-peak result.
func (p Plan) Results() []Result {
	out := make([]Result, len(p.Zones))
	for i, z := range p.Zones {
		out[i] = z.Result
	}
	return out
}

// Designs returns the plan's zone designs, as entered.
func (p Plan) Designs() []Zone {
	out := make([]Zone, len(p.Zones))
	for i, z := range p.Zones {
		out[i] = Zone{Top: z.Floors, Cars: z.Cars, RatedLoadKg: z.RatedLoadKg, Speed: z.Speed}
	}
	return out
}

// EvaluatePlan sizes every zone of the building in base and checks it
// against c.
func EvaluatePlan(base Inputs, zones []Zone, c Criteria) (Plan, error) {
	ins, err := ZoneInputs(base, zones)
	if err != nil {
		return Plan{}, err
	}
	cands := make([]Candidate, len(ins))
	for i, in := range ins {
		r, err := UpPeak(in)
		if err != nil {
			if len(ins) > 1 {
				err = fmt.Errorf("%s zone: %w", strings.ToLower(ZoneName(i, len(ins))), err)
			}
			return Plan{}, err
		}
		cands[i] = Evaluate(r, c)
	}
	return newPlan(cands), nil
}

// newPlan combines evaluated zones into a plan.
func newPlan(cands []Candidate) Plan {
	p := Plan{Pass: true}
	n := len(cands)
	for i, cand := range cands {
		name := ZoneName(i, n)
		p.Zones = append(p.Zones, ZoneCandidate{Name: name, Candidate: cand})
		p.Cars += cand.Cars
		p.Pass = p.Pass && cand.Pass
		for j, f := range cand.Failures {
			fix := ""
			if j < len(cand.Fixes) {
				fix = cand.Fixes[j]
			}
			if n > 1 {
				f = fmt.Sprintf("%s (floors %d–%d): %s", name, cand.Result.firstServed(), cand.Floors, f)
			}
			p.Failures = append(p.Failures, f)
			p.Fixes = append(p.Fixes, fix)
		}
	}
	// General advice when a group is already at the practical limit.
	for _, cand := range cands {
		if !cand.Pass && cand.Cars >= MaxCarsPerGroup {
			if n == 1 {
				p.Fixes = append(p.Fixes, fmt.Sprintf("a group already has %d cars: split the building into zones", cand.Cars))
			} else if n < MaxZones {
				p.Fixes = append(p.Fixes, fmt.Sprintf("a zone already has %d cars: move floors to another zone, or add a zone", cand.Cars))
			}
			break
		}
	}
	return p
}

func (r Result) firstServed() int { return max(2, r.LowestServed) }

// ZoneRecommendation is the outcome of a zoning search.
type ZoneRecommendation struct {
	Criteria Criteria `json:"criteria"`
	// Best is the recommended plan: the fewest zones that meet the
	// criteria, then the fewest cars. Nil when no plan up to MaxZones does.
	Best *Plan `json:"best,omitempty"`
	// ByZones holds the best plan for each zone count from 1 to the
	// maximum asked for, or the closest when none of that count passes.
	// Counts the building is too short for are left out.
	ByZones []Plan `json:"byZones"`
}

// RecommendZones finds, for each zone count from 1 to maxZones, the
// smallest plan that meets c: fewest cars in total, then the least hoistway
// (cars × floors their shafts rise through, i.e. core area given up on the
// floors above), then the smallest cars, then the slowest. Each zone is
// sized as Recommend would size it alone. Zones have at least MinZoneFloors
// floors. The recommended plan uses the fewest zones that pass: zoning adds
// a group, a lobby bank and transfers in the core, so a building is zoned
// only when one group can't serve it.
func RecommendZones(base Inputs, c Criteria, space SearchSpace, maxZones int) (ZoneRecommendation, error) {
	maxZones = max(1, min(maxZones, MaxZones))
	rec := ZoneRecommendation{Criteria: c}
	if c.MaxInterval <= 0 || c.MinHC5Percent <= 0 {
		return rec, fmt.Errorf("targets must be positive")
	}
	if err := base.validate(); err != nil {
		return rec, err
	}
	loads := slices.Sorted(slices.Values(space.Loads))
	top := base.Floors
	maxK := maxZones
	if most := (top - 1) / MinZoneFloors; most < maxK {
		maxK = max(1, most)
	}
	// One search per rated load (a building uses one passenger car size;
	// speeds and car counts vary by zone), run in parallel. Each zoner
	// memoizes its zones, so later zone counts reuse earlier work.
	type found struct {
		plan Plan
		cost cost
		ok   bool
	}
	results := make([][]found, len(loads)) // by load, then zone count
	var wg sync.WaitGroup
	for li, load := range loads {
		wg.Add(1)
		go func() {
			defer wg.Done()
			z := &zoner{base: base, c: c, space: space, load: load, best: map[[2]int]*Candidate{}, stops: stopsCache{}}
			for k := 1; k <= maxK; k++ {
				minFloors := MinZoneFloors
				if k == 1 {
					minFloors = 1
				}
				p, cc, ok := z.plan(k, minFloors)
				results[li] = append(results[li], found{p, cc, ok})
			}
		}()
	}
	wg.Wait()

	for k := 1; k <= maxK; k++ {
		// Fewest cars, then least hoistway; ties go to the smallest car
		// (loads are in ascending order), then the slowest speeds.
		var best *found
		for li := range loads {
			f := &results[li][k-1]
			if f.ok && (best == nil || f.cost[0] < best.cost[0] ||
				f.cost[0] == best.cost[0] && f.cost[1] < best.cost[1]) {
				best = f
			}
		}
		if best != nil {
			rec.ByZones = append(rec.ByZones, best.plan)
			if rec.Best == nil {
				p := best.plan
				rec.Best = &p
			}
			continue
		}
		closest, err := closestPlan(base, c, space, k)
		if err != nil {
			return rec, err
		}
		rec.ByZones = append(rec.ByZones, closest)
	}
	return rec, nil
}

// zoner searches zoning plans for one rated load. Zone designs are
// memoized by the floors they serve, since a zone's sizing doesn't depend
// on the other zones.
type zoner struct {
	base  Inputs
	c     Criteria
	space SearchSpace
	load  int
	best  map[[2]int]*Candidate // smallest passing design for floors lo..hi; nil if none
	stops stopsCache
}

// cost ranks plans: cars, then hoistway floors, then speed (summed over
// cars), compared in that order.
type cost [3]float64

func (a cost) add(b cost) cost { return cost{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func (a cost) less(b cost) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func candCost(c *Candidate) cost {
	n := float64(c.Cars)
	return cost{n, n * float64(c.Floors), n * c.Speed}
}

// zoneBest returns the passing design for floors lo..hi with the zoner's
// rated load, fewest cars then slowest speed, or nil.
func (z *zoner) zoneBest(lo, hi int) *Candidate {
	key := [2]int{lo, hi}
	if c, ok := z.best[key]; ok {
		return c
	}
	in := z.base
	in.Floors, in.LowestServed = hi, 0
	if lo > 2 {
		in.LowestServed = lo
	}
	in.Population = ZonePopulation(z.base.Floors, z.base.Population, lo, hi)
	in.RatedLoadKg = z.load
	// The round trip doesn't depend on the number of cars, so for each
	// speed the fewest cars follow from it directly: the interval and the
	// handling capacity both scale with the car count.
	var found *Candidate
	carOptions := slices.Sorted(slices.Values(z.space.Cars))
	if in.Population > 0 && len(carOptions) > 0 {
		for _, speed := range slices.Sorted(slices.Values(z.space.Speeds)) {
			in.Cars, in.Speed = 1, speed
			one, err := upPeak(in, z.stops)
			if err != nil {
				continue
			}
			need := math.Max(one.RTT/z.c.MaxInterval, z.c.MinHC5Percent/one.HC5Percent)
			for _, cars := range carOptions {
				if float64(cars) < need-1e-9 || found != nil && cars >= found.Cars {
					continue
				}
				in.Cars = cars
				r, err := upPeak(in, z.stops)
				if err != nil {
					break
				}
				if cand := Evaluate(r, z.c); cand.Pass {
					found = &cand // fewer cars than any slower speed needed
					break
				}
			}
		}
	}
	z.best[key] = found
	return found
}

// plan finds the cheapest passing plan with exactly k zones by dynamic
// programming over the zones' top floors.
func (z *zoner) plan(k, minFloors int) (Plan, cost, bool) {
	top := z.base.Floors
	type entry struct {
		ok   bool
		cost cost
		prev int // top floor of the zone below
		cand *Candidate
	}
	// dp[j][t]: best j zones covering floors 2..t.
	dp := make([][]entry, k+1)
	for j := range dp {
		dp[j] = make([]entry, top+1)
	}
	dp[0][1] = entry{ok: true}
	for j := 1; j <= k; j++ {
		for t := 1 + j*minFloors; t <= top; t++ {
			if j == k && t != top {
				continue
			}
			for prev := 1 + (j-1)*minFloors; prev <= t-minFloors; prev++ {
				below := dp[j-1][prev]
				if !below.ok {
					continue
				}
				cand := z.zoneBest(prev+1, t)
				if cand == nil {
					continue
				}
				cc := below.cost.add(candCost(cand))
				if e := &dp[j][t]; !e.ok || cc.less(e.cost) {
					*e = entry{ok: true, cost: cc, prev: prev, cand: cand}
				}
			}
		}
	}
	if !dp[k][top].ok {
		return Plan{}, cost{}, false
	}
	cands := make([]Candidate, k)
	for j, t := k, top; j >= 1; j-- {
		e := dp[j][t]
		cands[j-1] = *e.cand
		t = e.prev
	}
	return newPlan(cands), dp[k][top].cost, true
}

// closest returns a k-zone plan when none passes: floors split as evenly
// as possible, each zone with its strongest design (Recommend's Closest).
func closestPlan(base Inputs, c Criteria, space SearchSpace, k int) (Plan, error) {
	above := base.Floors - 1
	zones := make([]Zone, k)
	for i := range zones {
		zones[i].Top = 1 + above*(i+1)/k
	}
	ins, err := ZoneInputs(base, zones)
	if err != nil {
		return Plan{}, err
	}
	cands := make([]Candidate, k)
	for i, in := range ins {
		rec, err := Recommend(in, c, space)
		if err != nil {
			return Plan{}, err
		}
		if rec.Best != nil {
			cands[i] = *rec.Best
		} else {
			cands[i] = *rec.Closest
		}
	}
	return newPlan(cands), nil
}
