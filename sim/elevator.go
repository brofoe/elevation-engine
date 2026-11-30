package sim

import (
	"fmt"
	"math"
)

// Building describes the floors the cars serve.
type Building struct {
	Floors      int
	FloorHeight float64
}

// FloorPosition returns the height in meters of floor f (floor 1 is at 0 m).
func (b Building) FloorPosition(f int) float64 {
	return float64(f-1) * b.FloorHeight
}

// State is the car's position in its state machine.
type State int

const (
	Idle State = iota
	Moving
	DoorsOpening
	DoorsOpen
	DoorsClosing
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
	}
	return fmt.Sprintf("State(%d)", int(s))
}

// Direction is a car's direction of travel.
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
	ID        int
	Position  float64 // meters above floor 1
	Speed     float64 // m/s, always >= 0; Direction gives the sign
	Accel     float64 // m/s² along the direction of travel; negative while braking
	Direction Direction
	State     State
	Target    int // floor being served; 0 when there is none

	stateTicks int     // ticks spent in the current state
	trip       Profile // current trip, valid while Moving
	tripFrom   float64 // position where the current trip started
}

// emitFunc records an event for the car's current tick.
type emitFunc func(kind EventKind, floor int)

func (c *Car) setState(s State) {
	c.State = s
	c.stateTicks = 0
}

// startTrip plans a trip to floor and puts the car in Moving. The car must be
// at rest.
func (c *Car) startTrip(floor int, b Building, cfg Config, emit emitFunc) {
	delta := b.FloorPosition(floor) - c.Position
	c.Target = floor
	c.trip = PlanTrip(math.Abs(delta), cfg.Motion)
	c.tripFrom = c.Position
	switch {
	case delta > 0:
		c.Direction = Up
	case delta < 0:
		c.Direction = Down
	default:
		c.Direction = None
	}
	c.setState(Moving)
	emit(TripStarted, floor)
}

// step advances the car by one tick.
func (c *Car) step(b Building, cfg Config, emit emitFunc) {
	c.stateTicks++
	switch c.State {
	case Moving:
		// Position comes from elapsed time on the planned profile, so it
		// never drifts and lands exactly on the floor.
		t := float64(c.stateTicks) * TickSeconds
		if t >= c.trip.Duration {
			c.Position = b.FloorPosition(c.Target)
			c.Speed, c.Accel, c.Direction = 0, 0, None
			c.setState(DoorsOpening)
			emit(Arrived, c.Target)
			return
		}
		pos, vel, acc := c.trip.At(t)
		c.Position = c.tripFrom + float64(c.Direction)*pos
		c.Speed, c.Accel = vel, acc
	case DoorsOpening:
		if c.stateTicks >= cfg.DoorOpenTicks {
			c.setState(DoorsOpen)
			emit(DoorsOpened, c.Target)
		}
	case DoorsOpen:
		if c.stateTicks >= cfg.DoorDwellTicks {
			c.setState(DoorsClosing)
			emit(DoorsClosingStarted, c.Target)
		}
	case DoorsClosing:
		if c.stateTicks >= cfg.DoorCloseTicks {
			emit(DoorsClosed, c.Target)
			c.Target = 0
			c.setState(Idle)
		}
	}
}
