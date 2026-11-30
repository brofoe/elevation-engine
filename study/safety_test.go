package study

import (
	"testing"

	"elevatorsim/design"
)

func smallDesign(t *testing.T, floors, population, cars int) design.Result {
	t.Helper()
	in := design.DefaultInputs()
	in.Floors, in.Population, in.Cars = floors, population, cars
	r, err := design.UpPeak(in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestEvacuationDeliversEveryone checks the evacuation scenario carries
// everyone to the lobby, in order 50% <= 90% <= 100%.
func TestEvacuationDeliversEveryone(t *testing.T) {
	r := smallDesign(t, 10, 200, 2)
	ev := Evacuate(SimConfig(r), r.Population)
	if !ev.Complete || ev.People != 200 {
		t.Fatalf("evacuation incomplete: %+v", ev)
	}
	if !(ev.Minutes50 > 0 && ev.Minutes50 <= ev.Minutes90 && ev.Minutes90 <= ev.Minutes100) {
		t.Errorf("milestones out of order: %+v", ev)
	}
	// Sanity: two 13-person cars need at least ceil(200/26) round trips each
	// way, so this cannot take under a few minutes.
	if ev.Minutes100 < 3 {
		t.Errorf("evacuation took %.1f min, implausibly fast", ev.Minutes100)
	}
}

// TestOneCarOutSingleCarFails: a one-car building has no service with its
// car out, which must be reported as a failure, not skipped.
func TestOneCarOutSingleCarFails(t *testing.T) {
	r := smallDesign(t, 10, 200, 1)
	out, err := OneCarOutCheck(r, design.OfficeCriteria(), quick)
	if err != nil {
		t.Fatal(err)
	}
	if out.Pass || out.CarsInService != 0 || len(out.Failures) == 0 {
		t.Errorf("got %+v, want a failure with no cars in service", out)
	}
}

// TestFireRecallCompletes checks every seed recalls every car.
func TestFireRecallCompletes(t *testing.T) {
	r := smallDesign(t, 15, 600, 3)
	fr := Recall(SimConfig(r), 60, quick)
	if !fr.Complete || fr.AllRecalled.Mean <= 0 || fr.WorstRecalled < fr.AllRecalled.Mean {
		t.Errorf("recall result %+v", fr)
	}
}

var quick = Options{Seeds: 3, FirstSeed: 1, WarmupMinutes: 5, Minutes: 10, DrainMinutes: 10}
