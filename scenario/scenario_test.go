package scenario

import (
	"reflect"
	"testing"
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
	for live.Sim.Tick < 4000 {
		if a, ok := do[live.Sim.Tick]; ok {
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
	for replay.Sim.Tick < 4000 {
		replay.Step()
	}
	if !reflect.DeepEqual(live.Sim.Events, replay.Sim.Events) {
		t.Error("replayed event log differs from the live run")
	}
	if !reflect.DeepEqual(replay.Actions(), f.Run.Actions) {
		t.Errorf("replay applied %+v, want %+v", replay.Actions(), f.Run.Actions)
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

func TestBadFilesRejected(t *testing.T) {
	for name, mutate := range map[string]func(*File){
		"mode":     func(f *File) { f.Run.Mode = "lunch" },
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
