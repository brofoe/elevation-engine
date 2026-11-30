package sim

import "testing"

func TestCarTravelsFromFloor1To10(t *testing.T) {
	s := New(DefaultConfig())
	if err := s.Request(10); err != nil {
		t.Fatal(err)
	}

	// Run until the car stops moving, with a generous safety limit.
	s.Step()
	for i := 0; s.Car.State == Moving; i++ {
		if i > 10000 {
			t.Fatalf("car still moving after %d ticks, position %.3f m", i, s.Car.Position)
		}
		s.Step()
	}

	want := s.Building.FloorPosition(10)
	if s.Car.Position != want {
		t.Errorf("position = %v m, want %v m", s.Car.Position, want)
	}
	if s.Car.State != DoorsOpening {
		t.Errorf("state = %v, want DoorsOpening", s.Car.State)
	}
	if s.Car.Speed != 0 {
		t.Errorf("speed = %v m/s, want 0", s.Car.Speed)
	}
}
