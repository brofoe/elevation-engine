package sim

import (
	"fmt"
	"math/rand/v2"
)

// Simulation owns the building, cars, passengers, clock, dispatcher, random
// number generator and event log.
type Simulation struct {
	Config     Config
	Building   Building
	Cars       []Car
	Passengers []Passenger // indexed by ID-1
	Tick       int
	Events     []Event

	// Dispatcher decides where idle cars go. New sets Collective.
	Dispatcher Dispatcher

	// Rand is the only source of randomness allowed in a run. PCG's output
	// sequence is fixed by the Go spec for a given seed, so runs replay
	// identically across Go versions.
	Rand *rand.Rand

	traffic     Traffic
	recallFloor int         // Phase I recall level while recall is active, else 0
	nextArrival float64     // seconds
	waiting     []waitQueue // indexed by floor
}

// New creates a simulation with every car idle at the lobby (floor 1).
func New(cfg Config) (*Simulation, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	s := &Simulation{
		Config:     cfg,
		Building:   Building{Floors: cfg.Floors, FloorHeight: cfg.FloorHeight},
		Cars:       make([]Car, cfg.Cars),
		Dispatcher: Collective{},
		Rand:       rand.New(rand.NewPCG(cfg.Seed, 0)),
		waiting:    make([]waitQueue, cfg.Floors+1),
	}
	for i := range s.Cars {
		s.Cars[i] = Car{ID: i, Floor: 1, calls: make([]bool, cfg.Floors+1)}
	}
	return s, nil
}

// Waiting returns the number of passengers waiting at all landings.
func (s *Simulation) Waiting() int {
	n := 0
	for _, q := range s.waiting {
		n += len(q[0]) + len(q[1])
	}
	return n
}

// Done reports whether there is nothing left to serve: no traffic being
// generated, nobody waiting or riding, and every car idle.
func (s *Simulation) Done() bool {
	if s.traffic != nil || s.Waiting() > 0 {
		return false
	}
	for i := range s.Cars {
		if s.Cars[i].State != Idle || len(s.Cars[i].Riders) > 0 {
			return false
		}
	}
	return true
}

// Step advances the simulation one tick: new arrivals appear, the
// dispatcher commands idle cars, then every car moves or runs its doors.
// Events produced carry the new tick number.
func (s *Simulation) Step() {
	s.Tick++
	s.generateArrivals()
	if s.recallFloor != 0 {
		s.recallCommands()
	} else {
		for _, cmd := range s.Dispatcher.Dispatch(s.view()) {
			s.apply(cmd)
		}
	}
	for i := range s.Cars {
		s.Cars[i].step(s)
	}
}

// StartRecall begins Phase I emergency recall (ASME A17.1 §2.27.3, EN 81-73;
// UNVERIFIED): car calls are cancelled, hall calls are ignored, nobody else
// boards, and every car returns nonstop to floor, where its riders leave and
// its doors stay open. The dispatcher is bypassed from then on.
//
// Simplification: a moving car finishes its current hop (without opening
// its doors) before returning, where A17.1 has it reverse at the next
// available floor, so recall times are slightly pessimistic.
func (s *Simulation) StartRecall(floor int) error {
	if floor < 1 || floor > s.Building.Floors {
		return fmt.Errorf("recall floor %d outside floors 1..%d", floor, s.Building.Floors)
	}
	if s.recallFloor != 0 {
		return fmt.Errorf("recall to floor %d is already active", s.recallFloor)
	}
	s.recallFloor = floor
	for i := range s.Cars {
		clear(s.Cars[i].calls)
	}
	s.emit(Event{Kind: RecallStarted, Car: NoCar, Floor: floor})
	return nil
}

// RecallFloor returns the recall level while Phase I recall is active, else 0.
func (s *Simulation) RecallFloor() int { return s.recallFloor }

// recallCommands sends every idle car home to the recall level.
func (s *Simulation) recallCommands() {
	for i := range s.Cars {
		if c := &s.Cars[i]; c.State == Idle && !c.Recalled {
			c.command(s, s.recallFloor, None)
		}
	}
}

func (s *Simulation) apply(cmd Command) {
	if cmd.Car < 0 || cmd.Car >= len(s.Cars) {
		panic(fmt.Sprintf("dispatcher %s: no car %d", s.Dispatcher.Name(), cmd.Car))
	}
	c := &s.Cars[cmd.Car]
	if c.State != Idle {
		panic(fmt.Sprintf("dispatcher %s: car %d is %v, not Idle", s.Dispatcher.Name(), cmd.Car, c.State))
	}
	if cmd.Floor < 1 || cmd.Floor > s.Building.Floors {
		panic(fmt.Sprintf("dispatcher %s: floor %d out of range", s.Dispatcher.Name(), cmd.Floor))
	}
	c.command(s, cmd.Floor, cmd.ServiceDir)
}

func (s *Simulation) view() *View {
	v := &View{Tick: s.Tick, Floors: s.Building.Floors}
	for f := 1; f <= s.Building.Floors; f++ {
		for _, d := range [...]Direction{Up, Down} {
			if q := s.waiting[f][dirIndex(d)]; len(q) > 0 {
				v.HallCalls = append(v.HallCalls, HallCall{
					Floor: f, Dir: d, Waiting: len(q), SinceTick: s.passenger(q[0]).ArriveTick,
				})
			}
		}
	}
	for i := range s.Cars {
		c := &s.Cars[i]
		v.Cars = append(v.Cars, CarView{
			ID: c.ID, State: c.State, Floor: c.Floor, Target: c.Target, ServiceDir: c.ServiceDir,
			Load: len(c.Riders), Capacity: s.Config.CarCapacity, CarCalls: c.CarCalls(),
		})
	}
	return v
}

func (s *Simulation) emit(e Event) {
	e.Tick = s.Tick
	s.Events = append(s.Events, e)
}
