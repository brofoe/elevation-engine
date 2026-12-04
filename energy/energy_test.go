package energy

import (
	"math"
	"testing"

	"github.com/brofoe/elevation-engine/sim"
)

var limits = sim.MotionLimits{MaxSpeed: 2.5, MaxAccel: 1, MaxJerk: 1.5}

// TestHopConservesEnergy: with a lossless machine, what is drawn less what
// is returned is the change in potential energy, whatever the speed: the
// kinetic energy put in speeding up comes back braking.
func TestHopConservesEnergy(t *testing.T) {
	m := DefaultModel()
	m.Friction, m.Efficiency = 0, 1
	const rated = 1000.0
	for _, tc := range []struct {
		dist    float64
		up      bool
		persons int
	}{{35, true, 13}, {35, false, 13}, {35, true, 0}, {35, false, 0}, {3.5, true, 6}, {70, false, 2}} {
		p := sim.PlanTrip(tc.dist, limits)
		d, r := m.Hop(p, tc.up, rated, tc.persons)
		imbalance := float64(tc.persons)*m.PersonKg - m.Balance*rated // car side minus counterweight side, kg
		h := tc.dist
		if !tc.up {
			h = -h
		}
		want := imbalance * gravity * h / 3600
		if math.Abs((d-r)-want) > 1e-6 {
			t.Errorf("%+v: drawn %.3f - returned %.3f = %.3f Wh, want %.3f", tc, d, r, d-r, want)
		}
	}
}

// TestHopDirections: a full car going up and an empty car going down both
// lift the heavier side, so they draw energy; an empty car going up lets the
// counterweight fall, so a regenerative drive returns energy. A balanced
// car costs only its losses, the same up or down.
func TestHopDirections(t *testing.T) {
	m := DefaultModel()
	p := sim.PlanTrip(40, limits)
	fullUp, _ := m.Hop(p, true, 1000, 13)
	emptyDown, _ := m.Hop(p, false, 1000, 0)
	emptyUp, back := m.Hop(p, true, 1000, 0)
	if fullUp <= emptyUp || emptyDown <= emptyUp || back <= 0 {
		t.Errorf("full up %.1f, empty down %.1f, empty up %.1f (returns %.1f) Wh", fullUp, emptyDown, emptyUp, back)
	}
	// 6 persons is 450 kg, the counterweight's 45% of 1,000 kg.
	up, _ := m.Hop(p, true, 1000, 6)
	down, _ := m.Hop(p, false, 1000, 6)
	if math.Abs(up-down) > 1e-9 || up <= 0 {
		t.Errorf("balanced car: up %.3f, down %.3f Wh", up, down)
	}
}

// TestRunSumsTheLog: a run's energy is the sum of its departures, each hop
// planned as the car flew it.
func TestRunSumsTheLog(t *testing.T) {
	cfg := sim.DefaultConfig()
	cfg.RatedLoadKg = 1000
	s, err := sim.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetTraffic(sim.UpPeak{PerSecond: 0.05}); err != nil {
		t.Fatal(err)
	}
	for s.Tick < 6000 {
		s.Step()
	}
	m := DefaultModel()
	u := Run(s, 0, s.Tick+1, m)
	var want Use
	for _, e := range s.Events {
		if e.Kind != sim.Departed {
			continue
		}
		d, r := m.Hop(sim.PlanTrip(math.Abs(float64(e.Target-e.Floor))*cfg.FloorHeight, cfg.Motion), e.Target > e.Floor, 1000, e.Load)
		want.Trips++
		want.DrawnWh += d
		want.ReturnWh += r
	}
	if want.Trips == 0 || u.Trips != want.Trips || math.Abs(u.DrawnWh-want.DrawnWh) > 1e-9 || math.Abs(u.ReturnWh-want.ReturnWh) > 1e-9 {
		t.Errorf("run %+v, want %+v", u, want)
	}
	if half := Run(s, 0, 3000, m); half.Trips == 0 || half.Trips >= u.Trips {
		t.Errorf("the first half has %d of %d trips", half.Trips, u.Trips)
	}
}
