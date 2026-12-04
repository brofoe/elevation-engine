package scenario

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/sim"
	"github.com/brofoe/elevation-engine/study"
)

// TestReplayIsExact: what-ifs applied live, saved and loaded again give the
// identical event log. This is what makes a saved project trustworthy.
func TestReplayIsExact(t *testing.T) {
	f := Defaults()
	live, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	do := map[int][2]any{
		600:  {Stick, 2},
		1500: {OutOfService, 4},
		2100: {Release, 2},
		2400: {Recall, 0},
	}
	for live.Tick() < 4000 {
		if a, ok := do[live.Tick()]; ok {
			if err := live.Do(a[0].(string), a[1].(int)); err != nil {
				t.Fatal(err)
			}
		}
		live.Step()
	}
	if err := live.Do(Recall, 0); err == nil {
		t.Error("a second recall was accepted")
	}

	f.Run.Actions = live.Actions()
	if len(f.Run.Actions) != 4 {
		t.Fatalf("recorded %d actions, want 4: %+v", len(f.Run.Actions), f.Run.Actions)
	}
	replay, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	for replay.Tick() < 4000 {
		replay.Step()
	}
	if !reflect.DeepEqual(live.Groups[0].Events, replay.Groups[0].Events) {
		t.Error("replayed event log differs from the live run")
	}
	if !reflect.DeepEqual(replay.Actions(), f.Run.Actions) {
		t.Errorf("replay applied %+v, want %+v", replay.Actions(), f.Run.Actions)
	}
}

// TestPowerLossAndPhaseIIReplay: a live recall records the fire service
// cars and the floor below the fire, and firefighters take those cars to it
// as each is back (ADR-0027); a live power loss records the project's
// standby cars; and a run with a power loss, a recall and firefighters
// taking another car replays exactly.
func TestPowerLossAndPhaseIIReplay(t *testing.T) {
	f := Defaults()
	f.Compliance.Declared = map[string]float64{"standbyCars": 3}
	live, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	// The fire floor is set while the run plays; the replay's file has
	// none, yet the recorded actions carry it.
	c := f.Compliance
	c.FireFloor = 12
	if err := live.SetCompliance(c); err != nil {
		t.Fatal(err)
	}
	for live.Tick() < 3000 {
		live.Step()
	}
	if err := live.Do(Recall, 0); err != nil {
		t.Fatal(err)
	}
	if a := live.Actions()[0]; a.Cars != 2 || a.Floor != 11 {
		t.Fatalf("recall recorded %+v; want the 2 fire service cars to floor 11", a)
	}
	cars := live.Groups[0].Cars
	for !cars[2].Recalled || cars[0].PhaseII == 0 || cars[1].PhaseII == 0 {
		if live.Tick() > 9000 {
			t.Fatal("car 3 never recalled, or firefighters never took cars 1 and 2")
		}
		live.Step()
	}
	if cars[0].PhaseII != 11 || cars[1].PhaseII != 11 {
		t.Errorf("fire service cars go to floors %d and %d; want 11", cars[0].PhaseII, cars[1].PhaseII)
	}
	if err := live.Do(Firefighter, 2); err != nil {
		t.Fatal(err)
	}
	if a := live.Actions()[1]; a.Floor != 11 {
		t.Errorf("firefighter action %+v; want floor 11", a)
	}
	for range 300 {
		live.Step()
	}
	if err := live.Do(PowerLoss, 0); err != nil {
		t.Fatal(err)
	}
	if err := live.Do(PowerLoss, 0); err == nil {
		t.Error("a second power loss was accepted")
	}
	for range 3000 {
		live.Step()
	}
	acts := live.Actions()
	if len(acts) != 3 || acts[2].Kind != PowerLoss || acts[2].Cars != 3 {
		t.Fatalf("recorded %+v; want the power loss with 3 standby cars last", acts)
	}
	f.Run.Actions = acts
	replay, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	for replay.Tick() < live.Tick() {
		replay.Step()
	}
	if !reflect.DeepEqual(live.Groups[0].Events, replay.Groups[0].Events) {
		t.Error("replayed event log differs from the live run")
	}
}

// TestEmergencyEndsAndReplays (ADR-0032): a recall reports when every car
// is back and the crews are up, a power failure its trapped riders and when
// they are out; resetting the alarm and restoring the power end them, the
// cars carry people again, and the run replays exactly.
func TestEmergencyEndsAndReplays(t *testing.T) {
	f := Defaults()
	live, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	for live.Tick() < 3000 {
		live.Step()
	}
	if live.Emergency() != nil {
		t.Fatal("emergency figures before any emergency")
	}
	if err := live.Do(ResetAlarm, 0); err == nil {
		t.Error("an alarm was reset with no recall")
	}
	if err := live.Do(Recall, 0); err != nil {
		t.Fatal(err)
	}
	for e := live.Emergency(); e.AllBack == 0 || e.CrewsUp == 0; e = live.Emergency() {
		if live.Tick() > 12000 {
			t.Fatalf("recall never settled: %+v", e)
		}
		live.Step()
	}
	if e := live.Emergency(); !e.Recall || e.AllBack > e.RecallFor || e.CrewsUp > e.RecallFor || e.StagingFloor != 19 {
		t.Errorf("recall figures %+v", e)
	}
	if err := live.Do(ResetAlarm, 0); err != nil {
		t.Fatal(err)
	}
	if live.RecallFloor() != 0 || live.Emergency() != nil {
		t.Fatal("recall still active after the alarm was reset")
	}
	if fire, _ := live.FireShown(); fire != 0 {
		t.Errorf("fire on floor %d still shown after the reset", fire)
	}
	for range 1200 {
		live.Step()
	}
	if err := live.Do(PowerLoss, 0); err != nil {
		t.Fatal(err)
	}
	trapped := live.Emergency().Trapped
	if trapped == 0 {
		t.Fatal("nobody in the cars at the power failure; pick a busier moment")
	}
	for e := live.Emergency(); e.AllOut == 0; e = live.Emergency() {
		if live.Tick() > 30000 {
			t.Fatalf("trapped riders never out: %+v", e)
		}
		live.Step()
	}
	if e := live.Emergency(); e.StillTrapped != 0 || e.LongestTrapped == 0 || e.LongestTrapped > e.AllOut {
		t.Errorf("power figures %+v", e)
	}
	if err := live.Do(RestorePower, 0); err != nil {
		t.Fatal(err)
	}
	restored := live.Tick()
	for range 3000 {
		live.Step()
	}
	boarded := 0
	for _, p := range live.Groups[0].Passengers {
		if p.BoardTick > restored {
			boarded++
		}
	}
	if boarded == 0 {
		t.Error("nobody boarded in the 5 minutes after the power returned")
	}
	f.Run.Actions = live.Actions()
	if n := len(f.Run.Actions); n != 4 {
		t.Fatalf("recorded %d actions, want 4", n)
	}
	replay, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	for replay.Tick() < live.Tick() {
		replay.Step()
	}
	if !reflect.DeepEqual(live.Groups[0].Events, replay.Groups[0].Events) {
		t.Error("replayed event log differs from the live run")
	}
}

// TestChosenFireServiceCars (ADR-0033): the architect's choice of fire
// service cars is what the run marks, what a live recall takes to the floor
// below the fire (and replays), and what an evacuation holds; the latest
// choices win when there are more than the code asks for.
func TestChosenFireServiceCars(t *testing.T) {
	f := Defaults()
	f.Compliance.FireCars = []int{2, 5, 6} // IBC asks for two: 5 and 6 win
	live, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	if got := live.FireServiceCars(); !reflect.DeepEqual(got, []int{4, 5}) {
		t.Fatalf("fire service cars %v, want cars 5 and 6 (4, 5)", got)
	}
	for live.Tick() < 3000 {
		live.Step()
	}
	if err := live.Do(Recall, 0); err != nil {
		t.Fatal(err)
	}
	cars := live.Groups[0].Cars
	for cars[4].PhaseII == 0 || cars[5].PhaseII == 0 {
		if live.Tick() > 9000 {
			t.Fatal("firefighters never took cars 5 and 6")
		}
		live.Step()
	}
	for i := range 4 {
		if cars[i].PhaseII != 0 {
			t.Errorf("firefighters took car %d, not a fire service car", i+1)
		}
	}
	f.Run.Actions = live.Actions()
	f.Compliance.FireCars = nil // the recorded recall keeps its cars
	replay, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	for replay.Tick() < live.Tick() {
		replay.Step()
	}
	if !reflect.DeepEqual(live.Groups[0].Events, replay.Groups[0].Events) {
		t.Error("replayed event log differs from the live run")
	}

	e := Defaults()
	e.Run.Mode, e.Run.Dispatch = Evacuation, FireDispatch
	e.Compliance.FireCars = []int{3}
	evac, err := NewPlayer(e)
	if err != nil {
		t.Fatal(err)
	}
	if got := evac.FireCars(); !reflect.DeepEqual(got, []int{0, 2}) {
		t.Errorf("evacuation holds %v, want cars 1 and 3 (0, 2)", got)
	}
	if c := evac.Groups[0].Cars; !c[0].OutOfService || !c[2].OutOfService || c[1].OutOfService {
		t.Error("the evacuation does not hold cars 1 and 3")
	}
	bad := Defaults()
	bad.Compliance.FireCars = []int{2, 2}
	if _, err := NewPlayer(bad); err == nil {
		t.Error("a car chosen twice was accepted")
	}
}

// TestEvacuationRunFinishes: a live evacuation, fire floor first with the
// fire service cars held (ADR-0027), gets everyone out with the other cars
// in the time the safety check gives; the held cars carry nobody.
func TestEvacuationRunFinishes(t *testing.T) {
	f := Defaults()
	f.Building = Building{Floors: 8, FloorHeight: 3.5, Population: 120}
	f.Design.Cars = 4
	f.Run.Mode = Evacuation
	f.Compliance.FireFloor = 5
	p, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	for !p.Finished() {
		p.Step()
	}
	if l := p.LiveMetrics(); l.Evacuated != 100 || l.Delivered != 120 || l.AvgWait <= 0 {
		t.Errorf("live metrics at the end: %+v", l)
	}
	if fire, _ := p.FireShown(); fire != 5 || !slices.Equal(p.FireCars(), []int{0, 1}) {
		t.Errorf("fire floor %d, held cars %v; want 5 and cars 1 and 2", fire, p.FireCars())
	}
	for _, e := range p.Groups[0].Events {
		if e.Car < 2 && e.Load > 0 {
			t.Fatalf("held car %d carried people: %+v", e.Car+1, e)
		}
	}
	plan, err := f.Evaluate()
	if err != nil {
		t.Fatal(err)
	}
	ev := study.EvacuatePlan(plan.Results(), study.Fire{Floor: 5, Cars: 2}, 2, 0)
	last := 0
	for _, ps := range p.Groups[0].Passengers {
		last = max(last, ps.AlightTick)
	}
	if live := float64(last) * sim.TickSeconds / 60; math.Abs(live-ev.Minutes100) > 1e-9 {
		t.Errorf("live evacuation took %.2f min; the safety check says %.2f", live, ev.Minutes100)
	}
}

// TestTwoWayRun: a lunch-peak run has trips down to the lobby and between
// floors as well as up from it, at the profile's demand.
func TestTwoWayRun(t *testing.T) {
	f := Defaults()
	f.Run.Mode = "lunch"
	p, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	for p.Tick() < 6000 {
		p.Step()
	}
	var up, down, between int
	for _, ps := range p.Groups[0].Passengers {
		switch {
		case ps.Origin == 1:
			up++
		case ps.Dest == 1:
			down++
		default:
			between++
		}
	}
	if up == 0 || down == 0 || between == 0 {
		t.Errorf("trips up %d, down %d, between floors %d: want all three", up, down, between)
	}
	lunch, _ := design.ProfileByID("lunch")
	want := lunch.Per5Min(f.Building.Population, f.Criteria) * 2 // 10 minutes
	if n := float64(up + down + between); n < 0.8*want || n > 1.2*want {
		t.Errorf("%.0f arrivals in 10 min, want about %.0f", n, want)
	}
}

func TestBadFilesRejected(t *testing.T) {
	for name, mutate := range map[string]func(*File){
		"mode":     func(f *File) { f.Run.Mode = "downPeak" },
		"action":   func(f *File) { f.Run.Actions = []Action{{Tick: 5, Kind: "explode"}} },
		"car":      func(f *File) { f.Run.Actions = []Action{{Tick: 5, Kind: Stick, Car: 9}} },
		"order":    func(f *File) { f.Run.Actions = []Action{{Tick: 9, Kind: Recall}, {Tick: 5, Kind: Recall}} },
		"floors":   func(f *File) { f.Building.Floors = 1 },
		"criteria": func(f *File) { f.Criteria.MaxInterval = 0 },
	} {
		f := Defaults()
		mutate(&f)
		if _, err := NewPlayer(f); err == nil {
			t.Errorf("%s: bad file accepted", name)
		}
	}
}

// TestZonedRun: a zoned file runs one group per zone in step, numbers cars
// across zones (car 3 is the high-rise zone's first), keeps each zone's
// passengers on its own floors, replays exactly, and evacuates everyone.
func TestZonedRun(t *testing.T) {
	f := Defaults()
	f.Building = Building{Floors: 16, FloorHeight: 3.5, Population: 450}
	f.Design.Zones = []design.Zone{{Top: 8, Cars: 3, RatedLoadKg: 1000, Speed: 2.5}, {Cars: 3, RatedLoadKg: 1000, Speed: 3.5}}
	f.Run.Dispatch = ""
	live, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(live.Groups) != 2 || live.Cars() != 6 || live.Names[1] != "High-rise" {
		t.Fatalf("groups %d, cars %d, names %v", len(live.Groups), live.Cars(), live.Names)
	}
	for live.Tick() < 3000 {
		if live.Tick() == 600 {
			if err := live.Do(OutOfService, 3); err != nil {
				t.Fatal(err)
			}
		}
		live.Step()
	}
	if car, zone, _ := live.Car(3); zone != 1 || !car.OutOfService {
		t.Errorf("car 3 should be the high-rise zone's first car, out of service: zone %d, %+v", zone, car)
	}
	for z, g := range live.Groups {
		for _, p := range g.Passengers {
			if z == 1 && p.Dest < 9 || z == 0 && p.Dest > 8 {
				t.Fatalf("zone %d passenger going to floor %d", z, p.Dest)
			}
		}
	}
	f.Run.Actions = live.Actions()
	replay, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	for replay.Tick() < 3000 {
		replay.Step()
	}
	for z := range live.Groups {
		if !reflect.DeepEqual(live.Groups[z].Events, replay.Groups[z].Events) {
			t.Errorf("zone %d: replayed event log differs", z)
		}
	}

	f.Run = Run{Mode: Evacuation, Seed: 1, Dispatch: EvacuationDispatch}
	ev, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	for !ev.Finished() {
		ev.Step()
	}
	if l := ev.LiveMetrics(); l.Delivered != 450 || l.Evacuated != 100 {
		t.Errorf("zoned evacuation: %+v", l)
	}
}
