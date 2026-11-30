// Package sim contains the elevator simulation: the building, the car, and
// the fixed-timestep loop that advances them. It has no I/O and no wall
// clock, so the same inputs always produce the same run.
package sim

import (
	"fmt"
	"math"
)

// TickSeconds is the simulated duration of one tick (100 ms).
const TickSeconds = 0.1

// Config holds the tunable parameters of a simulation.
type Config struct {
	Floors      int     // number of floors, numbered 1..Floors
	FloorHeight float64 // meters between consecutive floors
	MaxSpeed    float64 // m/s
	Accel       float64 // m/s², used for both speeding up and braking

	DoorOpenTicks  int // ticks spent in DoorsOpening
	DoorDwellTicks int // ticks spent in DoorsOpen
	DoorCloseTicks int // ticks spent in DoorsClosing
}

// DefaultConfig returns a 20-floor building with typical mid-rise values.
func DefaultConfig() Config {
	return Config{
		Floors:         20,
		FloorHeight:    3.5,
		MaxSpeed:       2.5,
		Accel:          1.0,
		DoorOpenTicks:  20,  // 2 s
		DoorDwellTicks: 100, // 10 s
		DoorCloseTicks: 20,  // 2 s
	}
}

// Building describes the shaft the car travels in.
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

// Direction is the car's direction of travel.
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

// Car is a single elevator car.
type Car struct {
	Position  float64 // meters above floor 1
	Speed     float64 // m/s, always >= 0; Direction gives the sign
	Direction Direction
	State     State
	Target    int // floor being served; 0 when there is none

	stateTicks int // ticks spent in the current state
}

// setState switches state and resets the state timer.
func (c *Car) setState(s State) {
	c.State = s
	c.stateTicks = 0
}

// step advances the car by one tick.
func (c *Car) step(b Building, cfg Config) {
	c.stateTicks++
	switch c.State {
	case Moving:
		c.move(b, cfg)
	case DoorsOpening:
		if c.stateTicks >= cfg.DoorOpenTicks {
			c.setState(DoorsOpen)
		}
	case DoorsOpen:
		if c.stateTicks >= cfg.DoorDwellTicks {
			c.setState(DoorsClosing)
		}
	case DoorsClosing:
		if c.stateTicks >= cfg.DoorCloseTicks {
			c.Target = 0
			c.setState(Idle)
		}
	}
}

// move applies one tick of motion toward the target floor.
//
// Speed is capped three ways: by MaxSpeed, by how much it can grow in one
// tick, and by the braking curve sqrt(2·Accel·remaining), which is the
// fastest the car can go and still stop at the target. Following that curve
// means the car always arrives instead of stopping short or overshooting.
// The cost is that braking can briefly exceed Accel (up to 2× on the last
// tick), which is fine for this prototype.
func (c *Car) move(b Building, cfg Config) {
	targetPos := b.FloorPosition(c.Target)
	delta := targetPos - c.Position
	remaining := math.Abs(delta)

	if remaining == 0 {
		c.arrive(targetPos)
		return
	}
	if delta > 0 {
		c.Direction = Up
	} else {
		c.Direction = Down
	}

	speed := math.Min(c.Speed+cfg.Accel*TickSeconds, cfg.MaxSpeed)
	speed = math.Min(speed, math.Sqrt(2*cfg.Accel*remaining))
	c.Speed = speed

	step := speed * TickSeconds
	if step >= remaining {
		c.arrive(targetPos)
		return
	}
	c.Position += float64(c.Direction) * step
}

// arrive puts the car exactly on targetPos and starts opening the doors.
func (c *Car) arrive(targetPos float64) {
	c.Position = targetPos
	c.Speed = 0
	c.Direction = None
	c.setState(DoorsOpening)
}
