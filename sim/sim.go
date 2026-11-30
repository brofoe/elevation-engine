package sim

import (
	"fmt"
	"math/rand/v2"
)

// Simulation owns the building, the cars, the clock, the request queue, the
// random number generator and the event log.
type Simulation struct {
	Config   Config
	Building Building
	Cars     []Car
	Tick     int
	Events   []Event

	// Rand is the only source of randomness allowed in a run. PCG's output
	// sequence is fixed by the Go spec for a given seed, so runs replay
	// identically across Go versions.
	Rand *rand.Rand

	queue []int // pending floor requests, oldest first
}

// New creates a simulation with every car idle at floor 1.
func New(cfg Config) (*Simulation, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	s := &Simulation{
		Config:   cfg,
		Building: Building{Floors: cfg.Floors, FloorHeight: cfg.FloorHeight},
		Cars:     make([]Car, cfg.Cars),
		Rand:     rand.New(rand.NewPCG(cfg.Seed, 0)),
	}
	for i := range s.Cars {
		s.Cars[i].ID = i
	}
	return s, nil
}

// Request queues a floor request. Requests are served in arrival order.
func (s *Simulation) Request(floor int) error {
	if floor < 1 || floor > s.Building.Floors {
		return fmt.Errorf("floor %d out of range 1..%d", floor, s.Building.Floors)
	}
	s.queue = append(s.queue, floor)
	s.emit(NoCar, RequestQueued, floor)
	return nil
}

// Pending returns how many requests are waiting for a car.
func (s *Simulation) Pending() int { return len(s.queue) }

// Done reports whether every car is idle and nothing is queued.
func (s *Simulation) Done() bool {
	if len(s.queue) > 0 {
		return false
	}
	for i := range s.Cars {
		if s.Cars[i].State != Idle {
			return false
		}
	}
	return true
}

// Step advances the simulation one tick. Events it produces carry the new
// tick number, so a state printed after Step and its events share a time.
//
// Placeholder dispatch: idle cars, in index order, each take the oldest
// queued request. This is replaced by the pluggable dispatcher in step 2.
func (s *Simulation) Step() {
	s.Tick++
	for i := range s.Cars {
		c := &s.Cars[i]
		emit := func(k EventKind, floor int) { s.emit(c.ID, k, floor) }
		if c.State == Idle && len(s.queue) > 0 {
			floor := s.queue[0]
			s.queue = s.queue[1:]
			c.startTrip(floor, s.Building, s.Config, emit)
		}
		c.step(s.Building, s.Config, emit)
	}
}

func (s *Simulation) emit(car int, kind EventKind, floor int) {
	s.Events = append(s.Events, Event{Tick: s.Tick, Car: car, Kind: kind, Floor: floor})
}
