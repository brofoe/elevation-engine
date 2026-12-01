package study

import (
	"testing"

	"elevatorsim/design"
)

// TestPlanSafety: a two-zone building evacuates everyone in both zones at
// once (as long as its slowest zone takes), recalls every car, reports
// its worst zone with one car out, and taking firefighters' cars from one
// zone never makes the evacuation faster.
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
	sf, err := PlanSafety(zones, design.OfficeCriteria(), o)
	if err != nil {
		t.Fatal(err)
	}
	ev := sf.Evacuation
	if len(sf.Zones) != 2 || ev.People != 450 || ev.Cars != 5 || !ev.Complete {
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
	ff := EvacuatePlanReserving(zones, 1)
	if ff.People != 450 || ff.Minutes100 < ev.Minutes100 {
		t.Errorf("with a firefighters' car taken: %+v, without %+v", ff, ev)
	}
	// The low-rise zone has two cars: taking both leaves it no service.
	if none := EvacuatePlanReserving(zones, 2); none.Complete {
		t.Errorf("a zone with no car left cannot finish: %+v", none)
	}
}
