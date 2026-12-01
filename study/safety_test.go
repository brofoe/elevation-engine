package study

import (
	"testing"

	"elevatorsim/design"
	"elevatorsim/sim"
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

// TestEvacuationDeliversEveryone checks both dispatchers carry everyone to
// the lobby, in order 50% <= 90% <= 100%, and that the evacuation
// dispatcher does what it is for: the top floor is out much sooner, without
// a materially slower total. (The longest wait does not shrink; it moves to
// the lowest, safest floors. ADR-0009.)
func TestEvacuationDeliversEveryone(t *testing.T) {
	r := smallDesign(t, 10, 200, 2)
	var got [2]Evacuation
	for i, d := range []sim.Dispatcher{sim.Collective{}, sim.Evacuation{}} {
		ev := Evacuate(SimConfig(r), r.Population, d)
		if !ev.Complete || ev.People != 200 || ev.Dispatch != d.Name() {
			t.Fatalf("%s: evacuation incomplete: %+v", d.Name(), ev)
		}
		if !(ev.Minutes50 > 0 && ev.Minutes50 <= ev.Minutes90 && ev.Minutes90 <= ev.Minutes100) {
			t.Errorf("%s: milestones out of order: %+v", d.Name(), ev)
		}
		// Two 13-person cars need many round trips; this cannot be quick.
		if ev.Minutes100 < 3 {
			t.Errorf("%s: evacuation took %.1f min, implausibly fast", d.Name(), ev.Minutes100)
		}
		got[i] = ev
	}
	col, evac := got[0], got[1]
	if evac.TopFloor >= col.TopFloor/2 {
		t.Errorf("evacuation dispatch should clear the top floor much sooner: collective %.1f min, evacuation %.1f min", col.TopFloor, evac.TopFloor)
	}
	if evac.Minutes100 > 1.15*col.Minutes100 {
		t.Errorf("evacuation dispatch total %.1f min vs collective %.1f min", evac.Minutes100, col.Minutes100)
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
