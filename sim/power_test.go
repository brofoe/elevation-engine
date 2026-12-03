package sim

import "testing"

// riders returns the IDs of everyone in a car.
func riders(s *Simulation) []int {
	var out []int
	for i := range s.Cars {
		out = append(out, s.Cars[i].Riders...)
	}
	return out
}

// TestPowerFailStandby: when the power fails, every car stops where it is
// and nothing moves until standby power starts; then at most its capacity
// moves at a time, every car ends at the lobby with its doors open, and
// everyone who was trapped is let out there.
func TestPowerFailStandby(t *testing.T) {
	s := runUpPeak(t, 3, 0.4, 3000)
	trapped := riders(s)
	if len(trapped) == 0 {
		t.Fatal("nobody riding at the power failure; pick a busier moment")
	}
	pos := make([]float64, len(s.Cars))
	for i := range s.Cars {
		pos[i] = s.Cars[i].Position
	}
	if err := s.PowerFail(Standby{Cars: 1, StartTicks: 100}); err != nil {
		t.Fatal(err)
	}
	if err := s.PowerFail(Standby{Cars: 1}); err == nil {
		t.Error("a second power failure was accepted")
	}
	failed := s.Tick
	for s.Tick < failed+100 {
		s.Step()
		for i := range s.Cars {
			if s.Cars[i].Position != pos[i] {
				t.Fatalf("car %d moved before standby power started", i+1)
			}
		}
	}
	allDown := func() bool {
		for i := range s.Cars {
			if !s.Cars[i].Recalled {
				return false
			}
		}
		return true
	}
	for !allDown() {
		if s.Tick > failed+20000 {
			t.Fatal("cars not all lowered within 2000 s")
		}
		s.Step()
		moving := 0
		for i := range s.Cars {
			if c := &s.Cars[i]; !c.Recalled && !c.WaitingForPower() && c.State != Halted {
				moving++
			}
		}
		if moving > 1 {
			t.Fatalf("tick %d: %d cars on a standby supply for one", s.Tick, moving)
		}
	}
	for i := range s.Cars {
		if c := &s.Cars[i]; c.Floor != 1 || c.State != DoorsOpen || len(c.Riders) != 0 {
			t.Errorf("car %d at floor %d, %v, %d riders", i+1, c.Floor, c.State, len(c.Riders))
		}
	}
	for _, id := range trapped {
		if s.Passengers[id-1].AlightTick <= failed {
			t.Errorf("passenger %d was not let out", id)
		}
	}
	for _, e := range s.Events {
		if e.Tick > failed && e.Kind == Boarded {
			t.Fatalf("passenger %d boarded after the power failure", e.Passenger)
		}
	}
	if len(eventsOf(s, PowerLost)) != 1 || len(eventsOf(s, StandbyOn)) != 1 {
		t.Error("want one PowerLost and one StandbyOn event")
	}
}

// TestPowerFailNoStandby: without standby power nobody is let out.
func TestPowerFailNoStandby(t *testing.T) {
	s := runUpPeak(t, 3, 0.4, 3000)
	trapped := len(riders(s))
	if err := s.PowerFail(Standby{}); err != nil {
		t.Fatal(err)
	}
	for range 6000 {
		s.Step()
	}
	if got := len(riders(s)); got != trapped || trapped == 0 {
		t.Errorf("%d riders after 10 minutes, want the %d trapped", got, trapped)
	}
}

// TestFirefightersFirstOnStandby: when the power fails after recall, the
// car firefighters have takes the first standby slot, ahead of cars with
// riders.
func TestFirefightersFirstOnStandby(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Cars = 3
	s := newSim(t, cfg)
	addPassenger(t, s, 1, 15)
	runUntil(t, s, 10000, func() bool { return s.Cars[0].State == Moving && s.Cars[0].Position > 10 })
	if err := s.StartRecall(1); err != nil {
		t.Fatal(err)
	}
	runUntil(t, s, 20000, func() bool { return s.Cars[1].Recalled })
	if err := s.FirefighterService(1, cfg.Floors); err != nil {
		t.Fatal(err)
	}
	if !s.Cars[2].Recalled {
		t.Fatal("car 3 not recalled yet; the test needs it parked")
	}
	if err := s.PowerFail(Standby{Cars: 1, StartTicks: 10}); err != nil {
		t.Fatal(err)
	}
	runUntil(t, s, 30000, func() bool { return s.Cars[1].Floor == cfg.Floors && s.Cars[1].State == DoorsOpen })
	if s.Cars[0].Position == 0 && s.Cars[0].Recalled {
		t.Error("the car with a rider was lowered before the firefighters' car ran")
	}
	// A car already recalled stays parked with its doors open: the power
	// failure traps nobody in it.
	if c := &s.Cars[2]; !c.Recalled || c.State != DoorsOpen || c.WaitingForPower() {
		t.Errorf("recalled car 3: %v, recalled %v, waiting for power %v", c.State, c.Recalled, c.WaitingForPower())
	}
}

// TestFirefighterService: after recall, firefighters take a car to the
// top floor; its doors open there and stay open, and the other cars stay
// recalled. A car that isn't recalled yet can't be taken.
func TestFirefighterService(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Cars = 2
	s := newSim(t, cfg)
	if err := s.FirefighterService(0, cfg.Floors); err == nil {
		t.Error("firefighter service accepted without recall")
	}
	addPassenger(t, s, 1, 12)
	runUntil(t, s, 10000, func() bool { return s.Cars[0].State == Moving && s.Cars[0].Position > 5 })
	if err := s.StartRecall(1); err != nil {
		t.Fatal(err)
	}
	if err := s.FirefighterService(0, cfg.Floors); err == nil {
		t.Error("firefighter service accepted for a car still moving")
	}
	runUntil(t, s, 20000, func() bool { return s.Cars[0].Recalled && s.Cars[1].Recalled })
	if err := s.FirefighterService(0, cfg.Floors); err != nil {
		t.Fatal(err)
	}
	car := &s.Cars[0]
	runUntil(t, s, 30000, func() bool { return car.Floor == cfg.Floors && car.State == DoorsOpen })
	for range 600 {
		s.Step()
	}
	if car.Floor != cfg.Floors || car.State != DoorsOpen {
		t.Errorf("firefighters' car at floor %d, %v; want floor %d, doors open", car.Floor, car.State, cfg.Floors)
	}
	if !s.Cars[1].Recalled || s.Cars[1].Floor != 1 {
		t.Error("the other car left the recall level")
	}
	if ev := eventsOf(s, PhaseII); len(ev) != 1 || ev[0].Target != cfg.Floors {
		t.Errorf("PhaseII events %v", ev)
	}
}

// TestRestorePower: when normal power returns, cars stopped between floors
// level and open, the dispatcher takes over again, and everyone who was
// trapped still reaches the floor they were going to.
func TestRestorePower(t *testing.T) {
	s := runUpPeak(t, 3, 0.4, 3000)
	trapped := riders(s)
	if len(trapped) == 0 {
		t.Fatal("nobody riding at the power failure; pick a busier moment")
	}
	if err := s.RestorePower(); err == nil {
		t.Error("power restored before it failed")
	}
	if err := s.PowerFail(Standby{}); err != nil {
		t.Fatal(err)
	}
	for range 600 {
		s.Step()
	}
	if err := s.RestorePower(); err != nil {
		t.Fatal(err)
	}
	if out, _ := s.PowerOut(); out {
		t.Fatal("power still out after RestorePower")
	}
	_ = s.SetTraffic(nil)
	for !s.Done() {
		if s.Tick > 30000 {
			t.Fatal("trapped riders never delivered after the power returned")
		}
		s.Step()
	}
	for _, id := range trapped {
		p := s.Passengers[id-1]
		if p.AlightTick == 0 {
			t.Errorf("passenger %d never got out", id)
		}
	}
	for _, e := range s.Events {
		if e.Kind == Alighted {
			if p := s.Passengers[e.Passenger-1]; e.Floor != p.Dest {
				t.Errorf("passenger %d got out at floor %d, not their floor %d", p.ID, e.Floor, p.Dest)
			}
		}
	}
}

// TestEndRecall: after the fire alarm is reset, recalled cars and the car
// firefighters had go back to normal service and carry new passengers.
func TestEndRecall(t *testing.T) {
	s := runUpPeak(t, 5, 0.3, 3000)
	if err := s.EndRecall(); err == nil {
		t.Error("a recall ended before it started")
	}
	if err := s.StartRecall(1); err != nil {
		t.Fatal(err)
	}
	for !s.Cars[0].Recalled || s.Cars[0].State != DoorsOpen {
		if s.Tick > 9000 {
			t.Fatal("car 1 never recalled")
		}
		s.Step()
	}
	if err := s.FirefighterService(0, 10); err != nil {
		t.Fatal(err)
	}
	for range 1200 {
		s.Step()
	}
	if err := s.EndRecall(); err != nil {
		t.Fatal(err)
	}
	for i := range s.Cars {
		if c := &s.Cars[i]; c.Recalled || c.PhaseII != 0 {
			t.Errorf("car %d still recalled (%v) or with firefighters (%d)", i+1, c.Recalled, c.PhaseII)
		}
	}
	reset := s.Tick
	for range 3000 {
		s.Step()
	}
	carried := 0
	for _, p := range s.Passengers {
		if p.BoardTick > reset {
			carried++
		}
	}
	if carried == 0 {
		t.Error("nobody boarded in the 5 minutes after the alarm was reset")
	}
}
