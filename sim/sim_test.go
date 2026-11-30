package sim

import (
	"reflect"
	"testing"
)

func newSim(t *testing.T, cfg Config) *Simulation {
	t.Helper()
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// runUntil steps s until done returns true, failing after limit ticks.
func runUntil(t *testing.T, s *Simulation, limit int, done func() bool) {
	t.Helper()
	for !done() {
		if s.Tick >= limit {
			t.Fatalf("condition not reached after %d ticks", limit)
		}
		s.Step()
	}
}

func TestCarTravelsFromFloor1To10(t *testing.T) {
	s := newSim(t, DefaultConfig())
	if err := s.Request(10); err != nil {
		t.Fatal(err)
	}
	s.Step()
	car := &s.Cars[0]
	runUntil(t, s, 10000, func() bool { return car.State != Moving })

	if want := s.Building.FloorPosition(10); car.Position != want {
		t.Errorf("position = %v m, want %v m", car.Position, want)
	}
	if car.State != DoorsOpening {
		t.Errorf("state = %v, want DoorsOpening", car.State)
	}
	if car.Speed != 0 {
		t.Errorf("speed = %v m/s, want 0", car.Speed)
	}
}

func TestTripEventSequence(t *testing.T) {
	s := newSim(t, DefaultConfig())
	if err := s.Request(5); err != nil {
		t.Fatal(err)
	}
	runUntil(t, s, 10000, s.Done)

	var got []EventKind
	for _, e := range s.Events {
		got = append(got, e.Kind)
	}
	want := []EventKind{RequestQueued, TripStarted, Arrived, DoorsOpened, DoorsClosingStarted, DoorsClosed}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
	for i := 1; i < len(s.Events); i++ {
		if s.Events[i].Tick < s.Events[i-1].Tick {
			t.Errorf("event %d tick %d before previous tick %d", i, s.Events[i].Tick, s.Events[i-1].Tick)
		}
	}
}

func TestCarsServeRequestsInParallel(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Cars = 2
	s := newSim(t, cfg)
	for _, f := range []int{10, 5} {
		if err := s.Request(f); err != nil {
			t.Fatal(err)
		}
	}
	runUntil(t, s, 10000, s.Done)

	arrivals := map[int]int{} // car -> floor
	for _, e := range s.Events {
		if e.Kind == Arrived {
			arrivals[e.Car] = e.Floor
		}
	}
	if want := map[int]int{0: 10, 1: 5}; !reflect.DeepEqual(arrivals, want) {
		t.Errorf("arrivals = %v, want %v", arrivals, want)
	}
}

func TestInvalidConfigRejected(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Cars = 0
	if _, err := New(cfg); err == nil {
		t.Error("New accepted a config with 0 cars")
	}
}
