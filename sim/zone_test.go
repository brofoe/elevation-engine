package sim

import "testing"

// TestExpressZone: a high-rise group serving floors 11..20 takes up-peak
// passengers only there, never stops in the express zone (floors 2..10),
// rejects trips to it, and a car stuck there levels to a served floor.
func TestExpressZone(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Cars, cfg.LowestServed = 2, 11
	s := newSim(t, cfg)
	if err := s.AddPassenger(1, 5); err == nil {
		t.Error("trip to floor 5 in the express zone accepted")
	}
	if err := s.SetTraffic(UpPeak{PerSecond: 0.2}); err != nil {
		t.Fatal(err)
	}
	for s.Tick < 6000 {
		s.Step()
	}
	_ = s.SetTraffic(nil)
	runUntil(t, s, 30000, s.Done)
	if len(s.Passengers) < 50 {
		t.Fatalf("only %d passengers arrived", len(s.Passengers))
	}
	for _, p := range s.Passengers {
		if p.Dest < 11 || p.AlightTick == 0 {
			t.Fatalf("passenger %+v: want a destination of 11..20, delivered", p)
		}
	}
	for _, e := range s.Events {
		if (e.Kind == Arrived || e.Kind == DoorsOpened) && e.Floor > 1 && e.Floor < 11 {
			t.Fatalf("car %d stopped at express floor %d: %+v", e.Car, e.Floor, e)
		}
	}

	// Stuck at about floor 4 (low in the express zone): levels to the lobby.
	s = newSim(t, cfg)
	addPassenger(t, s, 1, 20)
	car := &s.Cars[0]
	runUntil(t, s, 10000, func() bool { return car.Position > 10 })
	if err := s.Stick(0); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(0); err != nil {
		t.Fatal(err)
	}
	if car.Target != 1 {
		t.Errorf("car stuck at %.1f m in the express zone levels to floor %d, want the lobby", car.Position, car.Target)
	}
	runUntil(t, s, 30000, s.Done)
}
