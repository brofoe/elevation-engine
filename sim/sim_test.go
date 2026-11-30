package sim

import (
	"math"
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

func addPassenger(t *testing.T, s *Simulation, origin, dest int) {
	t.Helper()
	if err := s.AddPassenger(origin, dest); err != nil {
		t.Fatal(err)
	}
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

func eventsOf(s *Simulation, kind EventKind) []Event {
	var out []Event
	for _, e := range s.Events {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func TestCarTravelsFromFloor1To10(t *testing.T) {
	s := newSim(t, DefaultConfig())
	addPassenger(t, s, 1, 10)
	car := &s.Cars[0]
	runUntil(t, s, 10000, func() bool { return car.State == Moving })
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

// TestSinglePassengerTimeline checks one trip against timings worked out by
// hand from DefaultConfig (ticks of 0.1 s):
//
//	tick 0   passenger arrives at the lobby; the car is parked there
//	tick 1   dispatcher sends the car to its own floor: doors start opening
//	tick 20  doors open (2.0 s, counting tick 1)
//	tick 21  passenger starts boarding: wait = 21 ticks
//	tick 70  5.0 s hall-call minimum dwell has passed: doors start closing
//	tick 90  doors closed
//	tick 91  car departs for floor 10
func TestSinglePassengerTimeline(t *testing.T) {
	s := newSim(t, DefaultConfig())
	addPassenger(t, s, 1, 10)
	runUntil(t, s, 10000, s.Done)

	p := s.Passengers[0]
	if p.BoardTick-p.ArriveTick != 21 {
		t.Errorf("wait = %d ticks, want 21", p.BoardTick-p.ArriveTick)
	}
	opened := eventsOf(s, DoorsOpened)
	closing := eventsOf(s, DoorsClosingStarted)
	departed := eventsOf(s, Departed)
	if opened[0].Tick != 20 || closing[0].Tick != 70 || departed[0].Tick != 91 {
		t.Errorf("lobby doors opened %d, closing %d, departed %d; want 20, 70, 91",
			opened[0].Tick, closing[0].Tick, departed[0].Tick)
	}
	// The departure tick is the first tick of the start delay, so the car
	// arrives StartDelayTicks + ceil(duration) ticks after tick 90.
	// At floor 10 the passenger walks out right after the doors open.
	trip := PlanTrip(s.Building.FloorPosition(10), s.Config.Motion)
	arrive := 90 + s.Config.StartDelayTicks + int(math.Ceil(trip.Duration/TickSeconds-1e-9))
	if opened[1].Tick != arrive+20 {
		t.Errorf("floor 10 doors opened at %d, want %d", opened[1].Tick, arrive+20)
	}
	if want := opened[1].Tick + 1 + s.Config.TransferTicks; p.AlightTick != want {
		t.Errorf("alighted at %d, want %d", p.AlightTick, want)
	}
	// With nothing left to do, the next dispatch parks the car at the lobby.
	s.Step()
	departed = eventsOf(s, Departed)
	if last := departed[len(departed)-1]; last.Target != 1 {
		t.Errorf("last trip to %d, want return to lobby", last.Target)
	}
}

func TestCarNeverExceedsCapacity(t *testing.T) {
	s := newSim(t, DefaultConfig())
	for i := 0; i < 30; i++ {
		addPassenger(t, s, 1, 2+i%19)
	}
	runUntil(t, s, 100000, s.Done)

	for _, e := range s.Events {
		if e.Load > s.Config.CarCapacity {
			t.Fatalf("load %d exceeds capacity %d at %v", e.Load, s.Config.CarCapacity, e)
		}
	}
	first := eventsOf(s, Departed)[0]
	if first.Load != s.Config.CarCapacity {
		t.Errorf("first departure load %d, want full car (%d)", first.Load, s.Config.CarCapacity)
	}
	for _, p := range s.Passengers {
		if p.AlightTick == 0 {
			t.Errorf("passenger %d never delivered", p.ID)
		}
	}
}

func TestEveryoneDeliveredInBothDirections(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Cars = 2
	s := newSim(t, cfg)
	for _, trip := range [][2]int{{1, 12}, {7, 2}, {15, 3}, {4, 18}, {20, 1}, {9, 10}} {
		addPassenger(t, s, trip[0], trip[1])
	}
	runUntil(t, s, 100000, s.Done)
	for _, p := range s.Passengers {
		if p.AlightTick == 0 || p.BoardTick < p.ArriveTick || p.AlightTick <= p.BoardTick {
			t.Errorf("passenger %+v has an impossible timeline", p)
		}
	}
	for _, e := range eventsOf(s, Alighted) {
		if want := s.passenger(e.Passenger).Dest; e.Floor != want {
			t.Errorf("passenger %d alighted at %d, want %d", e.Passenger, e.Floor, want)
		}
	}
}

func runUpPeak(t *testing.T, seed uint64, perSecond float64, ticks int) *Simulation {
	t.Helper()
	cfg := DefaultConfig()
	cfg.Cars, cfg.Seed = 4, seed
	s := newSim(t, cfg)
	if err := s.SetTraffic(UpPeak{PerSecond: perSecond}); err != nil {
		t.Fatal(err)
	}
	for s.Tick < ticks {
		s.Step()
	}
	return s
}

func TestSameSeedReplaysIdentically(t *testing.T) {
	a := runUpPeak(t, 7, 0.3, 6000)
	b := runUpPeak(t, 7, 0.3, 6000)
	if !reflect.DeepEqual(a.Events, b.Events) || !reflect.DeepEqual(a.Passengers, b.Passengers) {
		t.Error("same seed produced different runs")
	}
	c := runUpPeak(t, 8, 0.3, 6000)
	if reflect.DeepEqual(a.Passengers, c.Passengers) {
		t.Error("different seeds produced identical passengers")
	}
}

func TestUpPeakArrivalRate(t *testing.T) {
	const perSecond, seconds = 0.5, 7200.0
	s := runUpPeak(t, 3, perSecond, int(seconds/TickSeconds))
	n := float64(len(s.Passengers))
	want := perSecond * seconds
	// Poisson: standard deviation is sqrt(mean); allow 4 of them.
	if math.Abs(n-want) > 4*math.Sqrt(want) {
		t.Errorf("%v arrivals in %v s, want about %v", n, seconds, want)
	}
	for _, p := range s.Passengers {
		if p.Origin != 1 || p.Dest < 2 || p.Dest > s.Building.Floors {
			t.Fatalf("up-peak passenger %+v", p)
		}
	}
}

func TestInvalidInputsRejected(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Cars = 0
	if _, err := New(cfg); err == nil {
		t.Error("New accepted a config with 0 cars")
	}
	s := newSim(t, DefaultConfig())
	for _, trip := range [][2]int{{0, 5}, {5, 5}, {1, 21}} {
		if err := s.AddPassenger(trip[0], trip[1]); err == nil {
			t.Errorf("AddPassenger(%d, %d) accepted", trip[0], trip[1])
		}
	}
	if err := s.SetTraffic(UpPeak{}); err == nil {
		t.Error("SetTraffic accepted a zero arrival rate")
	}
}

// TestFireRecall checks Phase I recall: a car carrying a rider up is sent
// home without opening its doors on the way, nobody waiting boards, the
// rider leaves at the recall level and the doors stay open there.
func TestFireRecall(t *testing.T) {
	s := newSim(t, DefaultConfig())
	addPassenger(t, s, 1, 15)
	car := &s.Cars[0]
	runUntil(t, s, 10000, func() bool { return car.State == Moving && car.Position > 10 })
	addPassenger(t, s, 5, 1) // waiting below the car when the alarm sounds
	if err := s.StartRecall(1); err != nil {
		t.Fatal(err)
	}
	alarm := len(s.Events)
	runUntil(t, s, 20000, func() bool { return car.Recalled })

	if car.Floor != 1 || car.State != DoorsOpen || len(car.Riders) != 0 {
		t.Errorf("car at floor %d, %v, %d riders; want floor 1, DoorsOpen, empty", car.Floor, car.State, len(car.Riders))
	}
	for _, e := range s.Events[alarm:] {
		if e.Kind == DoorsOpened && e.Floor != 1 {
			t.Errorf("doors opened at floor %d during recall", e.Floor)
		}
	}
	if p := s.Passengers[0]; p.AlightTick == 0 {
		t.Error("rider was not let out at the recall level")
	}
	if p := s.Passengers[1]; p.BoardTick != 0 {
		t.Error("a waiting passenger boarded during recall")
	}
	for i := 0; i < 600; i++ { // a minute later the doors are still open
		s.Step()
	}
	if car.State != DoorsOpen {
		t.Errorf("state = %v after recall, want DoorsOpen", car.State)
	}
}

// TestOutOfService: a car taken out of service delivers its rider, boards
// nobody else and parks; the other car serves the new hall call.
func TestOutOfService(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Cars = 2
	s := newSim(t, cfg)
	addPassenger(t, s, 1, 10)
	runUntil(t, s, 10000, func() bool { return s.Cars[0].State == Moving })
	if err := s.SetOutOfService(0, true); err != nil {
		t.Fatal(err)
	}
	addPassenger(t, s, 10, 1) // waiting where car 0 is about to stop
	runUntil(t, s, 20000, s.Done)

	if p := s.Passengers[0]; p.AlightTick == 0 || p.Car != 0 {
		t.Errorf("rider not delivered by car 0: %+v", p)
	}
	if p := s.Passengers[1]; p.Car != 1 {
		t.Errorf("hall call served by car %d, want car 1", p.Car)
	}
	if c := s.Cars[0]; c.Floor != 10 || c.State != Idle {
		t.Errorf("out-of-service car at floor %d, %v; want parked at 10", c.Floor, c.State)
	}
}

// TestStuckAndRelease: a stuck car stops between floors with its rider
// trapped, its claimed hall call goes to another car, and after release it
// levels to the nearest floor and still delivers the rider.
func TestStuckAndRelease(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Cars = 2
	s := newSim(t, cfg)
	addPassenger(t, s, 1, 15)
	car := &s.Cars[0]
	runUntil(t, s, 10000, func() bool { return car.Position > 12 })
	if err := s.Stick(0); err != nil {
		t.Fatal(err)
	}
	stuckAt := car.Position
	addPassenger(t, s, 8, 1)
	for i := 0; i < 1200; i++ {
		s.Step()
	}
	if car.State != Halted || car.Position != stuckAt || len(car.Riders) != 1 {
		t.Fatalf("car %v at %.2f m with %d riders; want Halted at %.2f m with 1", car.State, car.Position, len(car.Riders), stuckAt)
	}
	if p := s.Passengers[1]; p.AlightTick == 0 || p.Car != 1 {
		t.Errorf("hall call not served by car 1 while car 0 is stuck: %+v", p)
	}
	if err := s.Release(0); err != nil {
		t.Fatal(err)
	}
	runUntil(t, s, 30000, s.Done)
	if p := s.Passengers[0]; p.AlightTick == 0 {
		t.Error("trapped rider never delivered after release")
	}
	var leveled bool
	for _, e := range eventsOf(s, Arrived) {
		if e.Car == 0 && e.Floor == 1+int(math.Round(stuckAt/cfg.FloorHeight)) {
			leveled = true
		}
	}
	if !leveled {
		t.Error("released car did not level to the nearest floor")
	}
}

// TestStickArmsIdleCar: a fault on a parked car waits for it to move.
func TestStickArmsIdleCar(t *testing.T) {
	s := newSim(t, DefaultConfig())
	if err := s.Stick(0); err != nil {
		t.Fatal(err)
	}
	if s.Cars[0].State != Idle || !s.Cars[0].StickArmed {
		t.Fatalf("parked car: %v armed=%v", s.Cars[0].State, s.Cars[0].StickArmed)
	}
	addPassenger(t, s, 1, 5)
	runUntil(t, s, 10000, func() bool { return s.Cars[0].State == Halted })
	if s.Cars[0].Position <= 0 || s.Cars[0].Position >= s.Building.FloorPosition(2) {
		t.Errorf("stuck at %.2f m, want just above the lobby", s.Cars[0].Position)
	}
}
