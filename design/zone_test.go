package design

import (
	"math"
	"testing"
)

// TestExpressZone: serving the same number of floors higher up adds the
// express run (exactly 2·E·tv in the classic round trip) and nothing else.
func TestExpressZone(t *testing.T) {
	low := DefaultInputs()
	low.Floors, low.Population, low.Cars, low.RatedLoadKg, low.Speed = 11, 500, 4, 1250, 5
	high := low
	high.Floors, high.LowestServed = 31, 22 // floors 22..31: also 10 served floors, 20 express
	a, err := UpPeak(low)
	if err != nil {
		t.Fatal(err)
	}
	b, err := UpPeak(high)
	if err != nil {
		t.Fatal(err)
	}
	if a.ExpectedStops != b.ExpectedStops || a.HighestReversal != b.HighestReversal {
		t.Errorf("stops differ: %v/%v vs %v/%v", a.ExpectedStops, a.HighestReversal, b.ExpectedStops, b.HighestReversal)
	}
	if d, want := b.ClassicRTT-a.ClassicRTT, 2*20*a.FloorTransit; math.Abs(d-want) > 1e-9 {
		t.Errorf("classic RTT grows by %.2f s, want 2·E·tv = %.2f s", d, want)
	}
	// The kinematic express run costs at least the classic one (the car
	// may not reach full speed) and the time in the car grows by it.
	if d := b.RTT - a.RTT; d < 2*20*a.FloorTransit-1e-9 {
		t.Errorf("kinematic RTT grows by %.2f s, less than 2·E·tv", d)
	}
	if b.ATT <= a.ATT {
		t.Errorf("riding through an express zone should take longer: %.1f vs %.1f s", b.ATT, a.ATT)
	}
}

func TestZoneInputs(t *testing.T) {
	base := DefaultInputs()
	base.Floors, base.Population = 60, 3540
	ins, err := ZoneInputs(base, []Zone{{Top: 20, Cars: 6, RatedLoadKg: 1250, Speed: 3.5}, {Top: 40}, {Cars: 8}})
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, in := range ins {
		total += in.Population
	}
	if total != base.Population {
		t.Errorf("zone populations add up to %d, want %d", total, base.Population)
	}
	if ins[0].LowestServed != 0 || ins[1].LowestServed != 21 || ins[2].LowestServed != 41 || ins[2].Floors != 60 || ins[2].Cars != 8 {
		t.Errorf("zones %+v", ins)
	}
	for _, bad := range [][]Zone{
		{{Top: 30}, {Top: 30}}, // empty high-rise zone
		{{Top: 60}, {Top: 0}},  // low-rise takes every floor
		{{Top: 20}, {Top: 50}}, // high-rise stops short of the top
		{{Top: 1}, {Top: 0}},   // low-rise serves no floor
		{{}, {}, {}, {}, {}},   // too many zones
	} {
		if _, err := ZoneInputs(base, bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}

// TestRecommendZones: a building one group can serve stays one group, with
// the same design Recommend gives; the supertall preset needs zones, and
// its plan covers every floor once with one car size.
func TestRecommendZones(t *testing.T) {
	for _, p := range Presets() {
		in := DefaultInputs()
		in.Floors, in.FloorHeight, in.Population = p.Floors, p.FloorHeight, p.Population
		rec, err := RecommendZones(in, p.Criteria, DefaultSearchSpace(), MaxZones)
		if err != nil {
			t.Fatal(err)
		}
		single, err := Recommend(in, p.Criteria, DefaultSearchSpace())
		if err != nil {
			t.Fatal(err)
		}
		if rec.Best == nil {
			t.Fatalf("%s: no plan", p.ID)
		}
		if single.Best != nil {
			b := rec.Best.Zones[0]
			if rec.Best.Zoned() || b.Cars != single.Best.Cars || b.RatedLoadKg != single.Best.RatedLoadKg || b.Speed != single.Best.Speed {
				t.Errorf("%s: zoning recommends %+v, Recommend %d x %d kg at %.1f", p.ID, rec.Best.Designs(), single.Best.Cars, single.Best.RatedLoadKg, single.Best.Speed)
			}
			continue
		}
		if !rec.Best.Zoned() || !rec.Best.Pass {
			t.Fatalf("%s: want a passing zoned plan, got %+v", p.ID, rec.Best.Designs())
		}
		next := 2
		for _, z := range rec.Best.Zones {
			if max(2, z.LowestServed) != next || z.RatedLoadKg != rec.Best.Zones[0].RatedLoadKg || z.Floors-next+1 < MinZoneFloors {
				t.Errorf("%s: zone %s %d..%d, %d kg breaks the plan", p.ID, z.Name, max(2, z.LowestServed), z.Floors, z.RatedLoadKg)
			}
			next = z.Floors + 1
		}
		if next != p.Floors+1 {
			t.Errorf("%s: zones end at %d, want %d", p.ID, next-1, p.Floors)
		}
		if first := rec.ByZones[0]; first.Pass || len(first.Fixes) <= len(first.Failures) {
			t.Errorf("%s: the failing single group should advise zoning: %+v", p.ID, first.Fixes)
		}
	}
}
