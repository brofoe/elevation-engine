package design

import "testing"

func building(floors, population int) Inputs {
	in := DefaultInputs()
	in.Floors, in.Population = floors, population
	return in
}

func TestRecommendPicksSmallestPassingDesign(t *testing.T) {
	rec, err := Recommend(building(20, 1200), OfficeCriteria(), DefaultSearchSpace())
	if err != nil {
		t.Fatal(err)
	}
	if rec.Best == nil {
		t.Fatal("no design recommended")
	}
	if !rec.Best.Pass || rec.Closest != nil {
		t.Errorf("best = %+v, closest = %v", rec.Best, rec.Closest)
	}
	// No passing design may be smaller than the recommendation.
	for _, c := range rec.Candidates {
		if !c.Pass {
			continue
		}
		smaller := c.Cars < rec.Best.Cars ||
			c.Cars == rec.Best.Cars && c.RatedLoadKg < rec.Best.RatedLoadKg ||
			c.Cars == rec.Best.Cars && c.RatedLoadKg == rec.Best.RatedLoadKg && c.Speed < rec.Best.Speed
		if smaller {
			t.Errorf("passing design %d×%dkg@%v is smaller than recommendation %d×%dkg@%v",
				c.Cars, c.RatedLoadKg, c.Speed, rec.Best.Cars, rec.Best.RatedLoadKg, rec.Best.Speed)
		}
	}
	// Every candidate's pass flag must agree with the criteria.
	for _, c := range rec.Candidates {
		meets := c.Interval <= rec.Criteria.MaxInterval && c.HC5Percent >= rec.Criteria.MinHC5Percent
		if c.Pass != meets {
			t.Errorf("%d×%dkg@%v: pass=%v but meets=%v", c.Cars, c.RatedLoadKg, c.Speed, c.Pass, meets)
		}
	}
}

func TestRecommendReportsClosestWhenNothingPasses(t *testing.T) {
	rec, err := Recommend(building(40, 5000), OfficeCriteria(), DefaultSearchSpace())
	if err != nil {
		t.Fatal(err)
	}
	if rec.Best != nil {
		t.Fatalf("expected no passing design, got %+v", rec.Best)
	}
	if rec.Closest == nil || len(rec.Closest.Failures) == 0 {
		t.Fatalf("closest = %+v, want a failing design with reasons", rec.Closest)
	}
	for _, c := range rec.Candidates {
		if c.HC5Percent > rec.Closest.HC5Percent {
			t.Errorf("candidate with HC5 %.2f%% beats closest %.2f%%", c.HC5Percent, rec.Closest.HC5Percent)
		}
	}
}

func TestRecommendRespectsRestrictedSearch(t *testing.T) {
	space := SearchSpace{Cars: []int{4}, Loads: []int{1000}, Speeds: []float64{2.5}}
	rec, err := Recommend(building(15, 600), OfficeCriteria(), space)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Candidates) != 1 {
		t.Fatalf("got %d candidates, want 1", len(rec.Candidates))
	}
	c := rec.Candidates[0]
	if c.Cars != 4 || c.RatedLoadKg != 1000 || c.Speed != 2.5 {
		t.Errorf("candidate %d×%dkg@%v, want 4×1000kg@2.5", c.Cars, c.RatedLoadKg, c.Speed)
	}
}

// TestPresetsAreUsable: every preset sizes without error, only the
// supertall preset (the zoning example) has no passing single group, and
// every preset has a usage for the energy estimate.
func TestPresetsAreUsable(t *testing.T) {
	for _, p := range Presets() {
		if u := p.Usage; u.TripsPerPerson <= 0 || u.DaysPerYear < 1 || u.DaysPerYear > 366 {
			t.Errorf("%s: usage %+v", p.ID, u)
		}
		in := DefaultInputs()
		in.Floors, in.FloorHeight, in.Population = p.Floors, p.FloorHeight, p.Population
		rec, err := Recommend(in, p.Criteria, DefaultSearchSpace())
		if err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		if wantZoning := p.ID == "office-supertall-60"; (rec.Best == nil) != wantZoning {
			t.Errorf("%s: passing design found = %v, want %v", p.ID, rec.Best != nil, !wantZoning)
		}
	}
}
