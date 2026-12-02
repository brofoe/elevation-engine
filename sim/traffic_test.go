package sim

import (
	"math"
	"math/rand/v2"
	"testing"
)

// TestTwoWayTrips checks the trip mix: shares close to those asked for,
// every trip between floors the group serves, and none going nowhere.
func TestTwoWayTrips(t *testing.T) {
	tw := TwoWay{PerSecond: 1, Incoming: 0.45, Outgoing: 0.45}
	for _, b := range []Building{
		{Floors: 20},                   // a single group
		{Floors: 40, LowestServed: 21}, // a high-rise zone with an express zone
		{Floors: 22, LowestServed: 22}, // one floor above the lobby: no interfloor trips
	} {
		r := rand.New(rand.NewPCG(1, 2))
		const n = 20000
		var in, out, inter int
		for range n {
			o, d := tw.Trip(r, b)
			if o == d || !b.Serves(o) || !b.Serves(d) {
				t.Fatalf("%+v: trip %d -> %d", b, o, d)
			}
			switch {
			case o == 1:
				in++
			case d == 1:
				out++
			default:
				inter++
			}
		}
		share := func(k int) float64 { return float64(k) / n }
		wantInter := 0.10
		if b.LowestServed == b.Floors {
			wantInter = 0
		}
		if math.Abs(share(in)-0.45) > 0.015 || math.Abs(share(inter)-wantInter) > 0.015 {
			t.Errorf("%+v: shares in %.3f, out %.3f, interfloor %.3f", b, share(in), share(out), share(inter))
		}
	}
}

func TestTwoWayRejectsBadShares(t *testing.T) {
	s, err := New(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	for _, tw := range []TwoWay{
		{PerSecond: 0, Incoming: 0.5},
		{PerSecond: 1, Incoming: 0.6, Outgoing: 0.6},
		{PerSecond: 1, Incoming: -0.1},
	} {
		if s.SetTraffic(tw) == nil {
			t.Errorf("%+v accepted", tw)
		}
	}
}

// TestTwoWayDeterministic runs lunch traffic twice with one seed and
// expects the same event log.
func TestTwoWayDeterministic(t *testing.T) {
	run := func() []Event {
		cfg := DefaultConfig()
		cfg.Floors, cfg.Cars, cfg.Seed = 12, 3, 7
		s, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.SetTraffic(TwoWay{PerSecond: 0.3, Incoming: 0.45, Outgoing: 0.45}); err != nil {
			t.Fatal(err)
		}
		for s.Tick < 6000 {
			s.Step()
		}
		return s.Events
	}
	a, b := run(), run()
	if len(a) != len(b) || len(a) == 0 {
		t.Fatalf("event counts %d and %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("event %d differs: %+v vs %+v", i, a[i], b[i])
		}
	}
}
