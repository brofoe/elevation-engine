package metrics

import (
	"testing"

	"github.com/brofoe/elevation-engine/sim"
)

func run(t *testing.T, cfg sim.Config, trips [][2]int) *sim.Simulation {
	t.Helper()
	s, err := sim.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, trip := range trips {
		if err := s.AddPassenger(trip[0], trip[1]); err != nil {
			t.Fatal(err)
		}
	}
	for !s.Done() && s.Tick < 100000 {
		s.Step()
	}
	return s
}

func TestSinglePassengerMetrics(t *testing.T) {
	s := run(t, sim.DefaultConfig(), [][2]int{{1, 10}})
	m := Compute(s, Window{From: 0, To: s.Tick + 1})
	p := s.Passengers[0]

	if m.Arrived != 1 || m.Served != 1 || m.Unserved != 0 {
		t.Errorf("arrived/served/unserved = %d/%d/%d, want 1/1/0", m.Arrived, m.Served, m.Unserved)
	}
	if want := 2.1; m.AvgWait != want || m.P95Wait != want || m.MaxWait != want {
		t.Errorf("waits avg/p95/max = %v/%v/%v, want all %v", m.AvgWait, m.P95Wait, m.MaxWait, want)
	}
	if want := float64(p.AlightTick-p.BoardTick) * sim.TickSeconds; m.AvgRide != want {
		t.Errorf("ride = %v, want %v", m.AvgRide, want)
	}
	if m.Departures != 1 || m.AvgLoad != 1 || m.Interval != 0 || m.RTT != 0 {
		t.Errorf("departures %d load %v interval %v rtt %v; want 1, 1, 0, 0",
			m.Departures, m.AvgLoad, m.Interval, m.RTT)
	}
}

func TestWindowExcludesEarlierArrivals(t *testing.T) {
	s, err := sim.New(sim.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddPassenger(1, 5); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		s.Step()
	}
	if err := s.AddPassenger(1, 8); err != nil {
		t.Fatal(err)
	}
	for !s.Done() && s.Tick < 100000 {
		s.Step()
	}
	m := Compute(s, Window{From: 50, To: s.Tick + 1})
	if m.Arrived != 1 {
		t.Errorf("arrived = %d, want only the passenger from tick 50", m.Arrived)
	}
}

func TestIntervalAndRoundTripFromLobbyDepartures(t *testing.T) {
	// 40 people at the lobby, one 13-person car: it must make several
	// loaded lobby departures, and with one car the interval is the RTT.
	var trips [][2]int
	for i := 0; i < 40; i++ {
		trips = append(trips, [2]int{1, 2 + i%19})
	}
	s := run(t, sim.DefaultConfig(), trips)
	m := Compute(s, Window{From: 0, To: s.Tick + 1})
	if m.Departures < 4 {
		t.Fatalf("departures = %d, want at least 4", m.Departures)
	}
	if m.Interval <= 0 || m.Interval != m.RTT {
		t.Errorf("interval %v, rtt %v: want equal and positive with one car", m.Interval, m.RTT)
	}
	if m.Served != 40 {
		t.Errorf("served %d, want 40", m.Served)
	}
}
