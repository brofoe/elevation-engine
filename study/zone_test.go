package study

import (
	"testing"

	"github.com/brofoe/elevation-engine/design"
)

// TestPlanSafety: a two-zone building evacuates everyone in both zones at
// once (as long as its slowest zone takes), recalls every car, reports
// its worst zone with one car out, and takes the firefighters' cars from
// the zone serving the floor below the fire, which never makes the
// evacuation faster.
func TestPlanSafety(t *testing.T) {
	base := design.DefaultInputs()
	base.Floors, base.Population = 16, 450
	ins, err := design.ZoneInputs(base, []design.Zone{
		{Top: 8, Cars: 2, RatedLoadKg: 1000, Speed: 2.5},
		{Cars: 3, RatedLoadKg: 1000, Speed: 3.5},
	})
	if err != nil {
		t.Fatal(err)
	}
	var zones []design.Result
	for _, in := range ins {
		r, err := design.UpPeak(in)
		if err != nil {
			t.Fatal(err)
		}
		zones = append(zones, r)
	}
	o := Options{Seeds: 2, FirstSeed: 1, WarmupMinutes: 3, Minutes: 5, DrainMinutes: 10}
	sf, err := PlanSafety(zones, design.OfficeCriteria(), o, Fire{Floor: 12, Cars: 1})
	if err != nil {
		t.Fatal(err)
	}
	ev := sf.Evacuation
	if len(sf.Zones) != 2 || ev.People != 450 || ev.Cars != 4 || ev.Held != 1 || sf.Zones[1].Evacuation.Held != 1 || !ev.Complete {
		t.Fatalf("building evacuation %+v with %d zones", ev, len(sf.Zones))
	}
	low, high := sf.Zones[0].Evacuation, sf.Zones[1].Evacuation
	if low.People+high.People != 450 || ev.Minutes100 != max(low.Minutes100, high.Minutes100) || ev.TopFloor != high.TopFloor {
		t.Errorf("building %+v does not combine low %+v and high %+v", ev, low, high)
	}
	if !sf.FireRecall.Complete || sf.FireRecall.AllRecalled.Mean <= 0 {
		t.Errorf("fire recall %+v", sf.FireRecall)
	}
	if sf.OneCarOut.Zone == "" || sf.OneCarOut.DeliveredPercent > sf.Zones[0].OneCarOut.DeliveredPercent || sf.OneCarOut.DeliveredPercent > sf.Zones[1].OneCarOut.DeliveredPercent {
		t.Errorf("one car out %+v is not the worst zone", sf.OneCarOut)
	}
	if all := sf.EvacuationAllCars; all.Cars != 5 || all.Minutes100 > ev.Minutes100 {
		t.Errorf("with a firefighters' car held: %+v, with every car %+v", ev, all)
	}
	if fr := sf.FireRecall; !fr.PhaseIIComplete || fr.StagingFloor != 11 || fr.FireCars != 1 {
		t.Errorf("Phase II %+v", fr)
	}
	// A fire on floor 9 puts the crews on floor 8, in the low-rise zone,
	// which has two cars: holding both leaves it no service.
	if FireZone(zones, Fire{Floor: 9}) != 0 || FireZone(zones, Fire{Floor: 10}) != 1 {
		t.Error("firefighters use the wrong zone")
	}
	if none := EvacuatePlan(zones, Fire{Floor: 9, Cars: 2}, 2, 0); none.Complete {
		t.Errorf("a zone with no car left cannot finish: %+v", none)
	}
}
