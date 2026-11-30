package sim

import "fmt"

// Simulation owns the building, the car, the clock and the request queue.
type Simulation struct {
	Config   Config
	Building Building
	Car      Car
	Tick     int

	queue []int // pending floor requests, oldest first
}

// New creates a simulation with the car idle at floor 1.
func New(cfg Config) *Simulation {
	return &Simulation{
		Config:   cfg,
		Building: Building{Floors: cfg.Floors, FloorHeight: cfg.FloorHeight},
	}
}

// Request queues a floor. Requests are served in the order they arrive.
func (s *Simulation) Request(floor int) error {
	if floor < 1 || floor > s.Building.Floors {
		return fmt.Errorf("floor %d out of range 1..%d", floor, s.Building.Floors)
	}
	s.queue = append(s.queue, floor)
	return nil
}

// Pending returns how many requests are waiting to be served.
func (s *Simulation) Pending() int { return len(s.queue) }

// Done reports whether the car is idle with nothing left to do.
func (s *Simulation) Done() bool {
	return s.Car.State == Idle && len(s.queue) == 0
}

// Step advances the simulation by one tick: an idle car takes the next
// request, then the car moves or runs its door timers.
func (s *Simulation) Step() {
	if s.Car.State == Idle && len(s.queue) > 0 {
		s.Car.Target = s.queue[0]
		s.queue = s.queue[1:]
		s.Car.setState(Moving)
	}
	s.Car.step(s.Building, s.Config)
	s.Tick++
}
