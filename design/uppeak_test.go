package design

import (
	"math"
	"testing"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// Two floors, two passengers: each passenger picks floor 1 or 2.
// P(both same floor) = 1/2, so E[stops] = 1/2·1 + 1/2·2 = 1.5.
// P(highest is 1) = 1/4, so E[highest] = 1/4·1 + 3/4·2 = 1.75.
func TestStopsAndReversalByHand(t *testing.T) {
	if got := ExpectedStops(2, 2); !near(got, 1.5, 1e-12) {
		t.Errorf("S(2,2) = %v, want 1.5", got)
	}
	if got := HighestReversal(2, 2); !near(got, 1.75, 1e-12) {
		t.Errorf("H(2,2) = %v, want 1.75", got)
	}
}

func TestStopsAndReversalLimits(t *testing.T) {
	// Many passengers: every floor gets a stop and the car reaches the top.
	if got := ExpectedStops(20, 10000); !near(got, 20, 1e-6) {
		t.Errorf("S(20, many) = %v, want 20", got)
	}
	if got := HighestReversal(20, 10000); !near(got, 20, 1e-6) {
		t.Errorf("H(20, many) = %v, want 20", got)
	}
	// One passenger: one stop, highest floor is the average floor.
	if got := ExpectedStops(20, 1); !near(got, 1, 1e-12) {
		t.Errorf("S(20, 1) = %v, want 1", got)
	}
	if got := HighestReversal(20, 1); !near(got, 10.5, 1e-12) {
		t.Errorf("H(20, 1) = %v, want 10.5", got)
	}
}

// With one floor above the lobby there is exactly one stop and no
// intermediate travel, so the classic and kinematic forms must agree, and
// both must equal a trip up and back plus two door cycles and transfers.
func TestSingleFloorRoundTrip(t *testing.T) {
	in := DefaultInputs()
	in.Floors, in.Population, in.Cars = 2, 100, 1
	r, err := UpPeak(in)
	if err != nil {
		t.Fatal(err)
	}
	doorCycle := in.DoorOpen + in.DoorClose + in.StartDelay
	want := 2*r.SingleFlight + 2*doorCycle + 2*r.Passengers*in.TransferTime
	if !near(r.RTT, want, 1e-9) || !near(r.ClassicRTT, want, 1e-9) {
		t.Errorf("RTT = %v, classic = %v, want both %v", r.RTT, r.ClassicRTT, want)
	}
}

func TestMoreCarsShortenInterval(t *testing.T) {
	in := DefaultInputs()
	in.Population = 1000
	var prev Result
	for cars := 1; cars <= 8; cars++ {
		in.Cars = cars
		r, err := UpPeak(in)
		if err != nil {
			t.Fatal(err)
		}
		if cars > 1 {
			if r.RTT != prev.RTT {
				t.Errorf("%d cars: RTT changed %v -> %v; it should not depend on car count", cars, prev.RTT, r.RTT)
			}
			if !near(r.HC5, prev.HC5*float64(cars)/float64(cars-1), 1e-9) {
				t.Errorf("%d cars: HC5 %v not proportional to car count", cars, r.HC5)
			}
		}
		if !near(r.Interval*float64(cars), r.RTT, 1e-9) {
			t.Errorf("%d cars: interval %v × cars != RTT %v", cars, r.Interval, r.RTT)
		}
		prev = r
	}
}

func TestPersonsFromRatedLoad(t *testing.T) {
	for kg, want := range map[int]int{630: 8, 800: 10, 1000: 13, 1250: 16, 1600: 21} {
		if got := Persons(kg); got != want {
			t.Errorf("Persons(%d) = %d, want %d", kg, got, want)
		}
	}
}

func TestInvalidInputsRejected(t *testing.T) {
	for name, mutate := range map[string]func(*Inputs){
		"one floor":     func(in *Inputs) { in.Floors = 1 },
		"no population": func(in *Inputs) { in.Population = 0 },
		"tiny car":      func(in *Inputs) { in.RatedLoadKg = 50 },
		"load factor":   func(in *Inputs) { in.LoadFactor = 1.5 },
	} {
		in := DefaultInputs()
		in.Population = 500
		mutate(&in)
		if _, err := UpPeak(in); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
