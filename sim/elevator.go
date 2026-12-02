package sim

import (
	"fmt"
	"math"
)

// Building describes the floors the cars serve.
type Building struct {
	Floors      int
	FloorHeight float64
	// LowestServed is the lowest floor above the lobby with landing doors
	// for this group; see Config.LowestServed. 0 means 2.
	LowestServed int
}

// Serves reports whether the group has a landing at floor f: the lobby and
// every floor from the lowest served to the top.
func (b Building) Serves(f int) bool {
	return f == 1 || f >= max(2, b.LowestServed) && f <= b.Floors
}

// FloorPosition returns the height in meters of floor f (floor 1 is at 0 m).
func (b Building) FloorPosition(f int) float64 {
	return float64(f-1) * b.FloorHeight
}

// State is the car's position in its state machine.
type State int

const (
	Idle   State = iota // stopped, doors closed, waiting for a command
	Moving              // start delay, then traveling to Target
	DoorsOpening
	DoorsOpen // passengers alight, then board, until the minimum dwell has passed
	DoorsClosing
	Halted // stuck in the hoistway by a fault, until released
)

func (s State) String() string {
	switch s {
	case Idle:
		return "Idle"
	case Moving:
		return "Moving"
	case DoorsOpening:
		return "DoorsOpening"
	case DoorsOpen:
		return "DoorsOpen"
	case DoorsClosing:
		return "DoorsClosing"
	case Halted:
		return "Halted"
	}
	return fmt.Sprintf("State(%d)", int(s))
}

// Direction is a direction of travel.
type Direction int

const (
	Down Direction = -1
	None Direction = 0
	Up   Direction = 1
)

func (d Direction) String() string {
	switch d {
	case Up:
		return "Up"
	case Down:
		return "Down"
	}
	return "None"
}

// Car is one elevator car in its own shaft.
type Car struct {
	ID         int
	Position   float64   // meters above floor 1
	Speed      float64   // m/s, always >= 0; Direction gives the sign
	Accel      float64   // m/s² along the direction of travel; negative while braking
	Direction  Direction // direction of motion; None when stopped
	ServiceDir Direction // which hall calls the car serves at its stops
	State      State
	Floor      int   // floor the car is at, or last left while moving
	Target     int   // current stop; 0 when Idle
	Riders     []int // IDs of passengers on board
	Recalled   bool  // parked at the recall level with doors open (Phase I), or lowered there on standby power
	// PhaseII is the floor firefighters are taking the car to, or have
	// taken it to, under Phase II in-car operation; 0 otherwise.
	PhaseII int

	// OutOfService: the car takes no hall calls and boards nobody, but
	// delivers the riders it has, then parks where it is.
	OutOfService bool
	// StickArmed: a stuck fault is waiting for the car to start moving.
	StickArmed bool

	calls        []bool  // calls[f]: a rider wants floor f
	stateTicks   int     // ticks spent in the current state
	trip         Profile // current hop, valid while Moving
	tripFrom     float64 // position where the hop started
	transferLeft int     // ticks until the current boarding or alighting finishes
	transferID   int     // passenger transferring
	boarding     bool    // current transfer is a boarding
	minDwell     int     // minimum DoorsOpen ticks at this stop
	powerHeld    bool    // stopped by a power failure, waiting for standby power
	powered      bool    // given standby power after a power failure
}

// WaitingForPower reports whether the car was stopped by a power failure
// and has no standby power yet.
func (c *Car) WaitingForPower() bool { return c.powerHeld }

// CarCalls returns the floors riders have requested, ascending.
func (c *Car) CarCalls() []int {
	var out []int
	for f, on := range c.calls {
		if on {
			out = append(out, f)
		}
	}
	return out
}

func (c *Car) setState(s State) {
	c.State = s
	c.stateTicks = 0
}

// command sends an Idle car to floor. A zero-length hop opens the doors at
// once. The hop starts from where the car is, which is a floor except for
// a car that a power failure stopped between floors.
func (c *Car) command(s *Simulation, floor int, svc Direction) {
	c.Target, c.ServiceDir = floor, svc
	delta := s.Building.FloorPosition(floor) - c.Position
	if delta == 0 {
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
	s.emit(Event{Kind: Departed, Car: c.ID, Floor: c.Floor, Target: floor, Load: len(c.Riders)})
}

func (c *Car) arrive(s *Simulation) {
	c.Position = s.Building.FloorPosition(c.Target)
	c.Floor = c.Target
	c.Speed, c.Accel, c.Direction = 0, 0, None
	s.emit(Event{Kind: Arrived, Car: c.ID, Floor: c.Floor, Load: len(c.Riders)})
	if home := s.returnFloor(); home != 0 && c.PhaseII == 0 && c.Floor != home {
		// Recall: keep the doors shut and wait to be sent home.
		c.Target = 0
		c.setState(Idle)
		return
	}
	c.setState(DoorsOpening)
}

// step advances the car by one tick.
func (c *Car) step(s *Simulation) {
	c.stateTicks++
	cfg := s.Config
	switch c.State {
	case Moving:
		// Position comes from elapsed time on the planned profile, so it
		// never drifts and lands exactly on the floor.
		t := float64(c.stateTicks-cfg.StartDelayTicks) * TickSeconds
		if t <= 0 {
			return
		}
		if t >= c.trip.Duration {
			c.arrive(s)
			return
		}
		pos, vel, acc := c.trip.At(t)
		c.Position = c.tripFrom + float64(c.Direction)*pos
		c.Speed, c.Accel = vel, acc
		if c.StickArmed {
			c.stick(s)
		}
	case DoorsOpening:
		if c.stateTicks >= cfg.DoorOpenTicks {
			c.openDoors(s)
		}
	case DoorsOpen:
		c.transfer(s)
	case DoorsClosing:
		if c.stateTicks >= cfg.DoorCloseTicks {
			s.emit(Event{Kind: DoorsClosed, Car: c.ID, Floor: c.Floor, Load: len(c.Riders)})
			c.Target = 0
			c.setState(Idle)
		}
	}
}

func (c *Car) openDoors(s *Simulation) {
	if c.ServiceDir == None {
		// No particular call (e.g. parking): serve whoever is waiting.
		if s.waitingCount(c.Floor, Up) > 0 {
			c.ServiceDir = Up
		} else if s.waitingCount(c.Floor, Down) > 0 {
			c.ServiceDir = Down
		}
	}
	carCall := c.calls[c.Floor]
	c.calls[c.Floor] = false
	c.minDwell = s.Config.MinDwellHallCallTicks
	if carCall && s.waitingCount(c.Floor, c.ServiceDir) == 0 {
		c.minDwell = s.Config.MinDwellCarCallTicks
	}
	c.setState(DoorsOpen)
	s.emit(Event{Kind: DoorsOpened, Car: c.ID, Floor: c.Floor, Load: len(c.Riders)})
}

// transfer moves passengers one at a time, riders out first, then waiting
// passengers in, and closes the doors once nobody is left to move and the
// minimum dwell has passed.
func (c *Car) transfer(s *Simulation) {
	if c.transferLeft > 0 {
		c.transferLeft--
		if c.transferLeft > 0 {
			return
		}
		if !c.boarding {
			s.passenger(c.transferID).AlightTick = s.Tick
			s.emit(Event{Kind: Alighted, Car: c.ID, Floor: c.Floor, Passenger: c.transferID, Load: len(c.Riders)})
		}
	}

	if c.PhaseII != 0 {
		return // firefighters have the car: the doors stay open
	}
	if s.returnFloor() != 0 {
		c.recallTransfer(s)
		return
	}
	for i, id := range c.Riders {
		if s.passenger(id).Dest == c.Floor {
			c.Riders = append(c.Riders[:i], c.Riders[i+1:]...)
			c.transferID, c.boarding, c.transferLeft = id, false, s.Config.TransferTicks
			return
		}
	}
	if len(c.Riders) < s.Config.CarCapacity && !c.OutOfService {
		if id, ok := s.popWaiting(c.Floor, c.ServiceDir); ok {
			p := s.passenger(id)
			p.BoardTick, p.Car = s.Tick, c.ID
			c.Riders = append(c.Riders, id)
			c.calls[p.Dest] = true
			c.transferID, c.boarding, c.transferLeft = id, true, s.Config.TransferTicks
			s.emit(Event{Kind: Boarded, Car: c.ID, Floor: c.Floor, Passenger: id, Load: len(c.Riders)})
			return
		}
	}
	if c.stateTicks >= c.minDwell {
		c.setState(DoorsClosing)
		s.emit(Event{Kind: DoorsClosingStarted, Car: c.ID, Floor: c.Floor, Load: len(c.Riders)})
	}
}

// recallTransfer runs the doors during Phase I recall: away from the recall
// level they close at once; at it, every rider leaves and the doors stay open.
func (c *Car) recallTransfer(s *Simulation) {
	if c.Floor != s.returnFloor() {
		c.setState(DoorsClosing)
		s.emit(Event{Kind: DoorsClosingStarted, Car: c.ID, Floor: c.Floor, Load: len(c.Riders)})
		return
	}
	if len(c.Riders) > 0 {
		id := c.Riders[0]
		c.Riders = c.Riders[1:]
		c.transferID, c.boarding, c.transferLeft = id, false, s.Config.TransferTicks
		return
	}
	if !c.Recalled {
		c.Recalled = true
		s.emit(Event{Kind: Recalled, Car: c.ID, Floor: c.Floor})
	}
}

// stick stops the car dead where it is.
func (c *Car) stick(s *Simulation) {
	c.StickArmed = false
	c.Speed, c.Accel, c.Direction = 0, 0, None
	c.setState(Halted)
	s.emit(Event{Kind: Stuck, Car: c.ID, Floor: c.Floor, Load: len(c.Riders)})
}

// DoorFraction returns how far open the doors are, from 0 (closed) to 1.
func (c *Car) DoorFraction(cfg Config) float64 {
	switch c.State {
	case DoorsOpening:
		return math.Min(1, float64(c.stateTicks)/float64(cfg.DoorOpenTicks))
	case DoorsOpen:
		return 1
	case DoorsClosing:
		return math.Max(0, 1-float64(c.stateTicks)/float64(cfg.DoorCloseTicks))
	}
	return 0
}
