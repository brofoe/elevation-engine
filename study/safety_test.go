package study

import (
	"math"
	"testing"

	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/sim"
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
	fr := Recall(SimConfig(r), 60, quick, 14, 2)
	if !fr.Complete || fr.AllRecalled.Mean <= 0 || fr.WorstRecalled < fr.AllRecalled.Mean {
		t.Errorf("recall result %+v", fr)
	}
}

// TestFirefighterService: Phase II follows the recall: both fire service
// cars are ready before the crews reach the floor below the fire, and the
// ride up is at least the run there. A separate fire service car, idle at
// the lobby, is ready at once.
func TestFirefighterService(t *testing.T) {
	r := smallDesign(t, 15, 600, 3)
	cfg := SimConfig(r)
	fr := Recall(cfg, 60, quick, 11, 2)
	run := sim.PlanTrip(10*cfg.FloorHeight, cfg.Motion).Duration
	if !fr.PhaseIIComplete || fr.FireCars != 2 || fr.StagingFloor != 11 || fr.FireCarsReady.Mean <= 0 ||
		fr.PhaseIIRide < run || fr.WorstCrewsUp < fr.CrewsUp.Mean {
		t.Errorf("Phase II %+v; the run to floor 11 alone takes %.1f s", fr, run)
	}
	ready, up, err := FireCarService(cfg, 11)
	if err != nil {
		t.Fatal(err)
	}
	if ready > 5 || up-ready < run {
		t.Errorf("separate fire service car ready at %.1f s, at floor 11 at %.1f s", ready, up)
	}
}

// TestFireFloorFirst: with a fire on floor 8 of 15, the evacuation clears
// the fire floor long before everyone is out, the curve rises to the total,
// and holding a car for firefighters leaves fewer cars and a later finish.
func TestFireFloorFirst(t *testing.T) {
	r := smallDesign(t, 15, 600, 3)
	zones := []design.Result{r}
	fire := Fire{Floor: 8, Cars: 1}
	held := EvacuatePlan(zones, fire, 1, 0)
	all := EvacuatePlan(zones, fire, 0, 0)
	if !held.Complete || held.Cars != 2 || held.Held != 1 || all.Cars != 3 || all.Held != 0 || held.FireFloor != 8 {
		t.Fatalf("held %+v, all cars %+v", held, all)
	}
	if held.FireFloorOut <= 0 || held.FireFloorOut > held.Minutes50/2 {
		t.Errorf("fire floor out in %.1f min, half the building in %.1f", held.FireFloorOut, held.Minutes50)
	}
	if len(held.Curve) != 20 || held.Curve[19] != held.Minutes100 || held.Curve[9] != held.Minutes50 || held.Curve[17] != held.Minutes90 {
		t.Errorf("curve %v does not match the milestones %+v", held.Curve, held)
	}
	for i := 1; i < len(held.Curve); i++ {
		if held.Curve[i] < held.Curve[i-1] {
			t.Fatalf("curve goes back in time: %v", held.Curve)
		}
	}
	if held.Minutes100 <= all.Minutes100 {
		t.Errorf("holding a car: everyone out in %.1f min, %.1f with every car", held.Minutes100, all.Minutes100)
	}
}

// TestPowerLoss: a power failure traps riders. Each further car on standby
// power costs its peak power and lowers everyone sooner, serves more of the
// morning rush, and evacuates faster; the fire service car held for
// firefighters is one of the standby cars, so one car evacuates nobody.
func TestPowerLoss(t *testing.T) {
	r := smallDesign(t, 15, 600, 3)
	zones := []design.Result{r}
	c := design.Criteria{MaxInterval: 40, MinHC5Percent: 12}
	fire := Fire{Floor: 15, Cars: 1}
	pl := PlanPowerLoss(zones, c, quick, fire)
	if len(pl.Options) != 4 || pl.StandbyCars != 1 || pl.PeakKWPerCar <= 5 || pl.Trapped.Mean <= 0 {
		t.Fatalf("power loss %+v", pl)
	}
	one, all := pl.Options[1], pl.Options[3]
	if !one.Complete || !all.Complete || all.AllReleased.Mean <= StandbyStartSeconds || one.AllReleased.Mean <= all.AllReleased.Mean {
		t.Errorf("everyone out after %.0f s on one car, %.0f s on all three", one.AllReleased.Mean, all.AllReleased.Mean)
	}
	if math.Abs(all.PowerKW-3*one.PowerKW) > 1e-9 || one.PowerKW != pl.PeakKWPerCar {
		t.Errorf("standby power %.1f kW for one car, %.1f kW for three", one.PowerKW, all.PowerKW)
	}
	if one.ServicePercent >= all.ServicePercent || one.ServiceInterval <= all.ServiceInterval || all.ServicePercent < 99 {
		t.Errorf("limited service: one car %+v, three %+v", one, all)
	}
	if one.Evacuation.Complete || one.Evacuation.Cars != 0 {
		t.Errorf("one standby car, held for firefighters, still evacuated people: %+v", one.Evacuation)
	}
	if all.Evacuation.Minutes100 != EvacuatePlan(zones, fire, 1, 0).Minutes100 || !pl.Options[2].Evacuation.Complete ||
		pl.Options[2].Evacuation.Minutes100 <= all.Evacuation.Minutes100 {
		t.Errorf("evacuation on standby: two cars %.1f min, three %.1f", pl.Options[2].Evacuation.Minutes100, all.Evacuation.Minutes100)
	}
	pl.Select(0)
	if pl.StandbyCars != 0 || pl.Complete || pl.Evacuation.Complete {
		t.Error("without standby power the cars were lowered or the building evacuated")
	}
	pl.Select(9)
	if pl.StandbyCars != 3 || pl.AllReleased != all.AllReleased {
		t.Errorf("more standby cars than the group has: %+v", pl.StandbyOption)
	}
}

var quick = Options{Seeds: 3, FirstSeed: 1, WarmupMinutes: 5, Minutes: 10, DrainMinutes: 10}
