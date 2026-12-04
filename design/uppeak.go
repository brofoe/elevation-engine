// Package design sizes elevator groups analytically, the way traffic
// consultants do before simulating: the classic up-peak round trip time
// (RTT) calculation, and a recommender that searches car count, rated load
// and speed for the smallest design that meets the design criteria.
//
// Method: CIBSE Guide D (Transportation systems in buildings) and G. Barney,
// Elevator Traffic Handbook. Up-peak assumes every passenger boards at the
// main lobby (floor 1) and travels up, with floors of equal population and
// equal height. The motion terms come from the simulation engine's S-curve
// model, so analytical and simulated results share the same physics.
//
// A tall building is split into zones (zone.go): each zone is a group
// serving the lobby and a band of floors, and the groups above the first
// pass the lower floors in an express zone.
package design

import (
	"fmt"
	"math"

	"github.com/brofoe/elevation-engine/sim"
)

// Inputs describes one candidate design and the building it serves.
type Inputs struct {
	Floors      int     `json:"floors"`      // highest floor served (the building's top floor for a single group); floor 1 is the main lobby
	FloorHeight float64 `json:"floorHeight"` // m, average interfloor height
	Population  int     `json:"population"`  // people on the floors this group serves above the lobby
	// LowestServed is the lowest floor above the lobby the group serves; the
	// floors from 2 up to it are an express zone the cars pass without
	// stopping. 0 means 2: no express zone.
	LowestServed int `json:"lowestServed,omitempty"`

	Cars        int     `json:"cars"`        // cars in the group
	RatedLoadKg int     `json:"ratedLoadKg"` // rated load of each car
	Speed       float64 `json:"speed"`       // m/s, rated (contract) speed

	MaxAccel float64 `json:"maxAccel"` // m/s²
	MaxJerk  float64 `json:"maxJerk"`  // m/s³

	DoorOpen     float64 `json:"doorOpen"`     // s, door opening time
	DoorClose    float64 `json:"doorClose"`    // s, door closing time
	StartDelay   float64 `json:"startDelay"`   // s, motor start delay after doors close
	TransferTime float64 `json:"transferTime"` // s, per passenger per direction (boarding or alighting)
	LoadFactor   float64 `json:"loadFactor"`   // average car load at up-peak as a fraction of capacity
}

// DefaultInputs returns typical office values. Motion and door times match
// sim.DefaultConfig so analysis and simulation agree.
func DefaultInputs() Inputs {
	cfg := sim.DefaultConfig()
	tick := sim.TickSeconds
	return Inputs{
		Floors:       cfg.Floors,
		FloorHeight:  cfg.FloorHeight,
		Cars:         1,
		RatedLoadKg:  1000,
		Speed:        cfg.Motion.MaxSpeed,
		MaxAccel:     cfg.Motion.MaxAccel,
		MaxJerk:      cfg.Motion.MaxJerk,
		DoorOpen:     float64(cfg.DoorOpenTicks) * tick,
		DoorClose:    float64(cfg.DoorCloseTicks) * tick,
		StartDelay:   float64(cfg.StartDelayTicks) * tick,
		TransferTime: float64(cfg.TransferTicks) * tick,
		LoadFactor:   0.8,
	}
}

// Result is the up-peak performance of one design.
type Result struct {
	Inputs

	Persons    int     `json:"persons"`    // CC: car capacity in persons, from rated load
	Passengers float64 `json:"passengers"` // P: average passengers per trip

	ExpectedStops   float64 `json:"expectedStops"`   // S: probable stops above the lobby per trip
	HighestReversal float64 `json:"highestReversal"` // H: probable highest floor reached, counted above the lobby
	FloorTransit    float64 `json:"floorTransit"`    // tv: s to pass one floor at rated speed
	SingleFlight    float64 `json:"singleFlight"`    // tf(1): s to travel one floor, start to stop
	StopTime        float64 `json:"stopTime"`        // ts: s lost per stop compared with passing the floor

	UpRun   float64 `json:"upRun"`   // s, S-curve flight time for the S hops up to H
	DownRun float64 `json:"downRun"` // s, S-curve flight time for the express return from H

	RTT        float64 `json:"rtt"`        // s, round trip time (kinematic; drives all metrics below)
	ClassicRTT float64 `json:"classicRtt"` // s, textbook round trip time, for reference
	Interval   float64 `json:"interval"`   // s, average time between car departures from the lobby
	HC5        float64 `json:"hc5"`        // passengers carried per 5 minutes
	HC5Percent float64 `json:"hc5Percent"` // HC5 as a percentage of Population
	AWT        float64 `json:"awt"`        // s, average waiting time estimate
	ATT        float64 `json:"att"`        // s, average time in car to destination
}

// UpPeak computes up-peak performance for in.
func UpPeak(in Inputs) (Result, error) {
	return upPeak(in, nil)
}

// stopsKey identifies an S and H calculation.
type stopsKey struct {
	n int
	p float64
}

// stopsCache memoizes ExpectedStops and HighestReversal, which dominate
// the cost of a large search. Not safe for concurrent use.
type stopsCache map[stopsKey][2]float64

func (c stopsCache) get(n int, p float64) (s, h float64) {
	if c == nil {
		return ExpectedStops(float64(n), p), HighestReversal(float64(n), p)
	}
	k := stopsKey{n, p}
	if v, ok := c[k]; ok {
		return v[0], v[1]
	}
	s, h = ExpectedStops(float64(n), p), HighestReversal(float64(n), p)
	c[k] = [2]float64{s, h}
	return s, h
}

func upPeak(in Inputs, cache stopsCache) (Result, error) {
	if err := in.validate(); err != nil {
		return Result{}, err
	}
	r := Result{Inputs: in}
	express := float64(in.ExpressFloors())

	r.Persons = Persons(in.RatedLoadKg)
	r.Passengers = in.LoadFactor * float64(r.Persons)
	// N: floors served above the lobby.
	r.ExpectedStops, r.HighestReversal = cache.get(in.ServedFloors(), r.Passengers)

	limits := sim.MotionLimits{MaxSpeed: in.Speed, MaxAccel: in.MaxAccel, MaxJerk: in.MaxJerk}
	r.FloorTransit = in.FloorHeight / in.Speed
	r.SingleFlight = sim.PlanTrip(in.FloorHeight, limits).Duration
	// ts = performance time − tv, where performance time is a one-floor
	// trip from doors starting to close to doors fully open.
	r.StopTime = r.SingleFlight - r.FloorTransit + in.DoorClose + in.DoorOpen + in.StartDelay

	// Classic: RTT = 2·(H + E)·tv + (S+1)·ts + 2·P·tp
	// Travel through the E express floors and up to H and back, one stop at
	// the lobby plus S above it, and every passenger boarding once and
	// alighting once (Barney's form for an express zone).
	r.ClassicRTT = 2*(r.HighestReversal+express)*r.FloorTransit +
		(r.ExpectedStops+1)*r.StopTime +
		2*r.Passengers*in.TransferTime

	// Kinematic: the classic form assumes the car reaches rated speed
	// between every pair of stops and charges each stop only tf(1) − tv.
	// With fast cars and closely spaced stops that is optimistic, so the
	// flight terms are replaced with S-curve trips: S hops of the average
	// spacing on the way up, and one express run from H back to the lobby.
	// The two forms agree when N = 1. The average-spacing hop approximates
	// the mean of flight times over random spacings. With an express zone
	// the first hop also crosses it, and the run back starts from H above
	// the express floors.
	local := r.HighestReversal * in.FloorHeight
	hop := sim.PlanTrip(local/r.ExpectedStops, limits).Duration
	first := sim.PlanTrip(express*in.FloorHeight+local/r.ExpectedStops, limits).Duration
	r.UpRun = first + (r.ExpectedStops-1)*hop
	r.DownRun = sim.PlanTrip(express*in.FloorHeight+local, limits).Duration
	doorCycle := in.DoorClose + in.DoorOpen + in.StartDelay
	r.RTT = r.UpRun + r.DownRun +
		(r.ExpectedStops+1)*doorCycle +
		2*r.Passengers*in.TransferTime

	cars := float64(in.Cars)
	r.Interval = r.RTT / cars
	r.HC5 = 300 * r.Passengers / r.Interval
	r.HC5Percent = 100 * r.HC5 / float64(in.Population)

	// Barney's up-peak waiting-time approximation, fitted for car loads of
	// 50–80% of capacity.
	load := r.Passengers / float64(r.Persons)
	r.AWT = (0.4 + math.Pow(1.8*load-0.77, 2)) * r.Interval

	// Barney's ATT = 0.5·H·tv + 0.5·S·ts + P·tp, with the kinematic up run:
	// the average passenger rides half the local journey and its stops, and
	// waits through every passenger's boarding and alighting. Everyone rides
	// the express run in full: the first hop's extra time over a local hop.
	r.ATT = (first - hop) + 0.5*r.ExpectedStops*hop + 0.5*r.ExpectedStops*doorCycle + r.Passengers*in.TransferTime
	return r, nil
}

// ExpectedStops is S = N·(1 − (1 − 1/N)^P): the expected number of distinct
// floors chosen when P passengers each pick one of N equally likely floors.
func ExpectedStops(n, p float64) float64 {
	return n * (1 - math.Pow(1-1/n, p))
}

// HighestReversal is H = N − Σ_{i=1}^{N−1} (i/N)^P: the expected highest
// floor chosen by P passengers among N equally likely floors.
func HighestReversal(n, p float64) float64 {
	h := n
	for i := 1.0; i < n; i++ {
		h -= math.Pow(i/n, p)
	}
	return h
}

// ServedFloors returns the number of floors the group serves above the
// lobby.
func (in Inputs) ServedFloors() int { return in.Floors - max(2, in.LowestServed) + 1 }

// ExpressFloors returns the number of floors above the lobby the group
// passes without serving.
func (in Inputs) ExpressFloors() int { return max(2, in.LowestServed) - 2 }

func (in Inputs) validate() error {
	switch {
	case in.Floors < 2:
		return fmt.Errorf("floors must be at least 2 (lobby plus one), got %d", in.Floors)
	case in.LowestServed != 0 && (in.LowestServed < 2 || in.LowestServed > in.Floors):
		return fmt.Errorf("lowest served floor must be between 2 and %d, got %d", in.Floors, in.LowestServed)
	case in.FloorHeight <= 0:
		return fmt.Errorf("floor height must be positive, got %v", in.FloorHeight)
	case in.Population < 1:
		return fmt.Errorf("population must be at least 1, got %d", in.Population)
	case in.Cars < 1:
		return fmt.Errorf("cars must be at least 1, got %d", in.Cars)
	case Persons(in.RatedLoadKg) < 1:
		return fmt.Errorf("rated load %d kg is too small to carry a person", in.RatedLoadKg)
	case in.Speed <= 0 || in.MaxAccel <= 0 || in.MaxJerk <= 0:
		return fmt.Errorf("speed, acceleration and jerk must be positive")
	case in.DoorOpen < 0 || in.DoorClose < 0 || in.StartDelay < 0 || in.TransferTime < 0:
		return fmt.Errorf("times must not be negative")
	case in.LoadFactor <= 0 || in.LoadFactor > 1:
		return fmt.Errorf("load factor must be in (0, 1], got %v", in.LoadFactor)
	}
	return nil
}
