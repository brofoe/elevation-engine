package sim

import "testing"

// TestEvacuationFireFloorFirst: with a fire floor, its occupants reach the
// lobby before those of any floor below it, and the floors above it are
// served before the floors below.
func TestEvacuationFireFloorFirst(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Floors, cfg.Cars, cfg.CarCapacity = 12, 2, 10
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s.Dispatcher = Evacuation{FireFloor: 6}
	for f := 2; f <= cfg.Floors; f++ {
		for range 15 {
			if err := s.AddPassenger(f, 1); err != nil {
				t.Fatal(err)
			}
		}
	}
	for !s.Done() && s.Tick < 60*60*10 {
		s.Step()
	}
	if !s.Done() {
		t.Fatal("evacuation did not finish")
	}
	cleared := make([]int, cfg.Floors+1) // last arrival at the lobby, by origin floor
	for _, p := range s.Passengers {
		cleared[p.Origin] = max(cleared[p.Origin], p.AlightTick)
	}
	for f := 2; f < 6; f++ {
		if cleared[6] >= cleared[f] {
			t.Errorf("fire floor cleared at tick %d, after floor %d (tick %d)", cleared[6], f, cleared[f])
		}
	}
	if cleared[cfg.Floors] >= cleared[2] {
		t.Errorf("top floor (above the fire) cleared at tick %d, after floor 2 (tick %d)", cleared[cfg.Floors], cleared[2])
	}
}
