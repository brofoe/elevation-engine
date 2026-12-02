package energy

import (
	"math"
	"testing"
)

// TestAnnual checks the year's arithmetic: trips from people, days and the
// day's traffic mix; standby for every car, fire service cars included;
// returns subtracted only with regenerative drives; and the costs.
func TestAnnual(t *testing.T) {
	m := DefaultModel()
	in := DefaultInputs()
	z := Zone{Name: "", Cars: 4, Population: 1000, PerTrip: map[string]Trip{
		"upPeak": {Wh: 12, CI95: 1, ReturnWh: 2},
		"lunch":  {Wh: 6, CI95: 0.5, ReturnWh: 3},
		"twoWay": {Wh: 8, CI95: 1, ReturnWh: 4},
	}}
	y := Annual([]Zone{z}, 2, in, m)
	trips := 1000 * 4.0 * 250
	wh := 0.25*12 + 0.5*6 + 0.25*8
	standby := 6 * 150 * 8760 / 1000.0
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-6*math.Max(1, want) }
	if !near(y.Zones[0].TripsPerYear, trips) || !near(y.Zones[0].WhPerTrip, wh) || !near(y.RunningKWh, trips*wh/1000) {
		t.Errorf("trips %v, Wh per trip %v, running %v kWh", y.Zones[0].TripsPerYear, y.Zones[0].WhPerTrip, y.RunningKWh)
	}
	if y.Cars != 6 || !near(y.StandbyKWh, standby) || !near(y.FireStandbyKWh, 2*150*8760/1000.0) {
		t.Errorf("cars %d, standby %v kWh (fire service %v)", y.Cars, y.StandbyKWh, y.FireStandbyKWh)
	}
	if !near(y.TotalKWh, y.RunningKWh+standby) || !near(y.OperatingCost, y.TotalKWh*0.15+6*5000) {
		t.Errorf("total %v kWh, operating cost %v", y.TotalKWh, y.OperatingCost)
	}

	in.Regenerative = true
	r := Annual([]Zone{z}, 2, in, m)
	back := trips * (0.25*2 + 0.5*3 + 0.25*4) / 1000
	if !near(r.ReturnKWh, back) || !near(r.TotalKWh, y.TotalKWh-back) {
		t.Errorf("regenerative: returns %v kWh, total %v, want %v and %v", r.ReturnKWh, r.TotalKWh, back, y.TotalKWh-back)
	}
}

func TestInputsValidate(t *testing.T) {
	if err := DefaultInputs().Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func(*Inputs){
		func(in *Inputs) { in.PricePerKWh = -1 },
		func(in *Inputs) { in.TripsPerPerson = 0 },
		func(in *Inputs) { in.DaysPerYear = 400 },
	} {
		in := DefaultInputs()
		bad(&in)
		if in.Validate() == nil {
			t.Errorf("%+v accepted", in)
		}
	}
}
