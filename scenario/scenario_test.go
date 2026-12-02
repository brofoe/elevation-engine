package scenario

import (
	"reflect"
	"testing"

	"elevatorsim/design"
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

// TestPowerLossAndPhaseIIReplay: a live power loss records the project's
// standby cars, and a run with a power loss, a recall and firefighters
// taking a car replays exactly.
func TestPowerLossAndPhaseIIReplay(t *testing.T) {
	f := Defaults()
	f.Compliance.Declared = map[string]float64{"standbyCars": 3}
	live, err := NewPlayer(f)
	if err != nil {
		t.Fatal(err)
	}
	for live.Tick() < 3000 {
		live.Step()
	}
	if err := live.Do(Recall, 0); err != nil {
		t.Fatal(err)
	}
	for !live.Groups[0].Cars[1].Recalled {
		if live.Tick() > 9000 {
			t.Fatal("car 2 never recalled")
		}
		live.Step()
	}
	if err := live.Do(Firefighter, 1); err != nil {
		t.Fatal(err)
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

func TestEvacuationRunFinishes(t *testing.T) {
	f := Defaults()
	f.Building = Building{Floors: 8, FloorHeight: 3.5, Population: 120}
	f.Design.Cars = 2
	f.Run.Mode = Evacuation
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
