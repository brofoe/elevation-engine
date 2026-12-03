package sim

import (
	"fmt"
	"math"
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

	powerOut  bool    // normal power has failed (PowerFail)
	standby   Standby // the standby supply after a power failure
	standbyAt int     // tick the standby supply starts
	standbyOn bool    // StandbyOn emitted
}

// Standby is the standby (emergency) power supply for the elevators.
type Standby struct {
	Cars       int // cars it can run at once; 0 means no standby power
	StartTicks int // ticks from the power failure until it supplies the elevators
}

// New creates a simulation with every car idle at the lobby (floor 1).
func New(cfg Config) (*Simulation, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	s := &Simulation{
		Config:     cfg,
		Building:   Building{Floors: cfg.Floors, FloorHeight: cfg.FloorHeight, LowestServed: cfg.LowestServed},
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
	switch {
	case s.powerOut:
		s.standbyCommands()
	case s.recallFloor != 0:
		s.recallCommands()
	default:
		for _, cmd := range s.Dispatcher.Dispatch(s.view()) {
			s.apply(cmd)
		}
	}
	for i := range s.Cars {
		if c := &s.Cars[i]; !s.powerOut || c.powered {
			c.step(s)
		}
	}
}

// returnFloor is where cars are being sent: the recall level under Phase I
// recall, the lobby (designated level) after a power failure, else 0.
func (s *Simulation) returnFloor() int {
	if s.recallFloor != 0 {
		return s.recallFloor
	}
	if s.powerOut {
		return 1
	}
	return 0
}

// PowerFail cuts the building's normal power (emergency power operation,
// ASME A17.1 §2.27.2, EN 81-72; UNVERIFIED). Every car stops where it
// is, in the hoistway or at a landing, and its riders are trapped; a rider
// already stepping out finishes. Once standby power starts (after
// st.StartTicks), it lowers up to st.Cars cars at a time, riders first, to
// the lobby, where they open their doors, let everyone out and stay. With
// no standby power the cars stay where they are. The dispatcher is bypassed
// until RestorePower, and a car already stuck by a fault stays stuck.
//
// Simplifications: riders in a car stopped at a landing are trapped too
// (conservative), and cars are lowered in order of riders aboard.
func (s *Simulation) PowerFail(st Standby) error {
	if s.powerOut {
		return fmt.Errorf("the power is already out")
	}
	if st.Cars < 0 || st.StartTicks < 0 {
		return fmt.Errorf("invalid standby power %+v", st)
	}
	s.powerOut, s.standby, s.standbyAt = true, st, s.Tick+st.StartTicks
	for i := range s.Cars {
		c := &s.Cars[i]
		clear(c.calls)
		if c.transferLeft > 0 && !c.boarding {
			s.passenger(c.transferID).AlightTick = s.Tick
			s.emit(Event{Kind: Alighted, Car: c.ID, Floor: c.Floor, Passenger: c.transferID, Load: len(c.Riders)})
		}
		c.transferLeft = 0
		if c.State == Halted || c.Recalled {
			// Stuck by a fault, or already recalled: empty at the
			// return floor with its doors open, where it stays.
			continue
		}
		c.Speed, c.Accel, c.Direction = 0, 0, None
		c.powerHeld = true
		c.setState(Halted)
	}
	s.emit(Event{Kind: PowerLost, Car: NoCar, Floor: s.returnFloor()})
	return nil
}

// PowerOut reports whether normal power has failed, and whether standby
// power now supplies the elevators.
func (s *Simulation) PowerOut() (out, onStandby bool) {
	return s.powerOut, s.standbyOn
}

// standbyFirst reports whether standby power should go to a before b: a
// car in firefighter service first (fire service elevators run on standby
// power, IBC 2021 §3007.8; UNVERIFIED), then the car with the most riders.
func standbyFirst(a, b *Car) bool {
	if (a.PhaseII != 0) != (b.PhaseII != 0) {
		return a.PhaseII != 0
	}
	return len(a.Riders) > len(b.Riders)
}

// standbyCommands gives standby power to the next cars, up to its
// capacity, and sends them to the lobby.
func (s *Simulation) standbyCommands() {
	if s.standby.Cars == 0 || s.Tick < s.standbyAt {
		return
	}
	if !s.standbyOn {
		s.standbyOn = true
		s.emit(Event{Kind: StandbyOn, Car: NoCar, Floor: s.returnFloor()})
	}
	active := 0
	for i := range s.Cars {
		if c := &s.Cars[i]; c.powered && !c.Recalled {
			active++
		}
	}
	for ; active < s.standby.Cars; active++ {
		next := -1
		for i := range s.Cars {
			c := &s.Cars[i]
			if c.powered || c.Recalled || (c.State == Halted && !c.powerHeld) {
				continue
			}
			if next < 0 || standbyFirst(c, &s.Cars[next]) {
				next = i
			}
		}
		if next < 0 {
			break
		}
		c := &s.Cars[next]
		c.powered = true
		if c.powerHeld {
			c.powerHeld = false
			c.Target = 0
			c.setState(Idle)
		}
	}
	s.recallCommands()
}

// FirefighterService puts a recalled car under Phase II emergency in-car
// operation (ASME A17.1 §2.27.3.3, EN 81-72; UNVERIFIED):
// firefighters board at the recall level and take it nonstop to floor,
// where its doors open and stay open. From then on the car answers only
// them. The time firefighters take to reach the building is not modelled.
func (s *Simulation) FirefighterService(id, floor int) error {
	c, err := s.car(id)
	if err != nil {
		return err
	}
	if s.returnFloor() == 0 {
		return fmt.Errorf("firefighter service needs Phase I recall first")
	}
	if !c.Recalled || c.State != DoorsOpen {
		return fmt.Errorf("car %d is not at the recall level yet", id+1)
	}
	if floor < 1 || floor > s.Building.Floors || !s.Building.Serves(floor) {
		return fmt.Errorf("floor %d is not a served floor", floor)
	}
	c.Recalled, c.PhaseII = false, floor
	s.emit(Event{Kind: PhaseII, Car: id, Floor: c.Floor, Target: floor})
	c.setState(DoorsClosing)
	s.emit(Event{Kind: DoorsClosingStarted, Car: id, Floor: c.Floor, Load: len(c.Riders)})
	return nil
}

// RestorePower ends a power failure: normal power returns to every car.
// A car still stopped by the failure levels to the nearest floor and opens
// its doors there; cars lowered to the lobby go back to normal service
// (unless Phase I recall is still active), and the dispatcher takes over
// again. A car stuck by a fault stays stuck until released.
func (s *Simulation) RestorePower() error {
	if !s.powerOut {
		return fmt.Errorf("the power is not out")
	}
	s.powerOut, s.standby, s.standbyAt, s.standbyOn = false, Standby{}, 0, false
	for i := range s.Cars {
		c := &s.Cars[i]
		c.powered = false
		if s.recallFloor == 0 {
			c.Recalled = false
		}
		c.restoreCalls(s)
		if c.powerHeld {
			c.powerHeld = false
			s.level(c)
		}
	}
	s.emit(Event{Kind: PowerRestored, Car: NoCar, Floor: 1})
	return nil
}

// EndRecall resets the fire alarm (Phase I recall reset): cars recalled to
// the lobby, and those firefighters had, go back to normal service; the
// dispatcher takes over again, and people still waiting are served. The
// time firefighters take to hand cars back is not modelled.
func (s *Simulation) EndRecall() error {
	if s.recallFloor == 0 {
		return fmt.Errorf("no fire recall is active")
	}
	floor := s.recallFloor
	s.recallFloor = 0
	for i := range s.Cars {
		c := &s.Cars[i]
		if !s.powerOut {
			c.Recalled = false
		}
		c.PhaseII = 0
		c.restoreCalls(s)
	}
	s.emit(Event{Kind: RecallEnded, Car: NoCar, Floor: floor})
	return nil
}

// restoreCalls registers a car call for every rider's destination again: an
// emergency cancels car calls, and riders still aboard when it ends must
// get where they were going.
func (c *Car) restoreCalls(s *Simulation) {
	for _, id := range c.Riders {
		c.calls[s.passenger(id).Dest] = true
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
	if floor < 1 || floor > s.Building.Floors || !s.Building.Serves(floor) {
		return fmt.Errorf("recall floor %d is not a served floor", floor)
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

// WaitingAt returns how many passengers wait at floor to go up and down.
func (s *Simulation) WaitingAt(floor int) (up, down int) {
	q := s.waiting[floor]
	return len(q[0]), len(q[1])
}

func (s *Simulation) car(id int) (*Car, error) {
	if id < 0 || id >= len(s.Cars) {
		return nil, fmt.Errorf("no car %d (cars are 0..%d)", id, len(s.Cars)-1)
	}
	return &s.Cars[id], nil
}

// SetOutOfService takes a car out of service or returns it. Out of
// service, it boards nobody and takes no hall calls, delivers the riders it
// already has, then parks where it is. Phase I recall still overrides it.
func (s *Simulation) SetOutOfService(id int, out bool) error {
	c, err := s.car(id)
	if err != nil {
		return err
	}
	if c.OutOfService == out {
		return nil
	}
	c.OutOfService = out
	kind := InService
	if out {
		kind = OutOfService
	}
	s.emit(Event{Kind: kind, Car: id, Floor: c.Floor, Load: len(c.Riders)})
	return nil
}

// Stick injects a stuck-car fault: a moving car stops dead in the hoistway
// with its riders trapped. A car that is not moving is armed and sticks as
// soon as it next starts to move.
func (s *Simulation) Stick(id int) error {
	c, err := s.car(id)
	if err != nil {
		return err
	}
	if c.State == Halted || c.StickArmed {
		return nil
	}
	c.StickArmed = true
	if c.State == Moving && float64(c.stateTicks-s.Config.StartDelayTicks) > 0 {
		c.stick(s)
	}
	return nil
}

// Release clears a stuck fault (or disarms one that has not triggered). A
// stuck car levels to the nearest floor and opens its doors there, then
// carries on with its riders.
func (s *Simulation) Release(id int) error {
	c, err := s.car(id)
	if err != nil {
		return err
	}
	c.StickArmed = false
	if c.State != Halted {
		return nil
	}
	s.emit(Event{Kind: Released, Car: id, Floor: c.Floor, Load: len(c.Riders)})
	s.level(c)
	return nil
}

// level sends a halted car to the nearest served floor, where it opens
// its doors.
func (s *Simulation) level(c *Car) {
	nearest := 1 + int(math.Round(c.Position/s.Building.FloorHeight))
	nearest = max(1, min(s.Building.Floors, nearest))
	if !s.Building.Serves(nearest) {
		// Stuck in an express zone: level to the closer served floor.
		low := max(2, s.Building.LowestServed)
		if c.Position-s.Building.FloorPosition(1) < s.Building.FloorPosition(low)-c.Position {
			nearest = 1
		} else {
			nearest = low
		}
	}
	c.Target, c.ServiceDir = nearest, None
	delta := s.Building.FloorPosition(nearest) - c.Position
	if delta == 0 {
		c.Floor = nearest
		c.arrive(s)
		return
	}
	c.trip = PlanTrip(math.Abs(delta), s.Config.Motion)
	c.tripFrom = c.Position
	c.Direction = Up
	if delta < 0 {
		c.Direction = Down
	}
	c.setState(Moving)
	s.emit(Event{Kind: Departed, Car: c.ID, Floor: c.Floor, Target: nearest, Load: len(c.Riders)})
}

// RecallFloor returns the recall level while Phase I recall is active, else 0.
func (s *Simulation) RecallFloor() int { return s.recallFloor }

// recallCommands sends every idle car home to the return floor, and a car
// in firefighter service to the firefighters' floor. After a power failure
// only cars with standby power move.
func (s *Simulation) recallCommands() {
	for i := range s.Cars {
		c := &s.Cars[i]
		if c.State != Idle || (s.powerOut && !c.powered) {
			continue
		}
		switch {
		case c.PhaseII != 0:
			c.command(s, c.PhaseII, None)
		case !c.Recalled:
			c.command(s, s.returnFloor(), None)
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
	if !s.Building.Serves(cmd.Floor) {
		panic(fmt.Sprintf("dispatcher %s: floor %d is not served", s.Dispatcher.Name(), cmd.Floor))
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
			InService: !c.OutOfService && c.State != Halted,
		})
	}
	return v
}

func (s *Simulation) emit(e Event) {
	e.Tick = s.Tick
	s.Events = append(s.Events, e)
}
