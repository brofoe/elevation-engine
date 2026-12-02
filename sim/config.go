// Package sim contains the elevator simulation engine: building, cars,
// passengers, dispatch and the fixed-timestep loop. It does no I/O and never
// reads the wall clock; all randomness comes from a seeded generator, so the
// same Config and inputs always produce the same run.
package sim

import "fmt"

// TickSeconds is the simulated duration of one tick (100 ms).
const TickSeconds = 0.1

// Config holds the tunable parameters of a simulation.
type Config struct {
	Floors      int // number of floors, numbered 1..Floors; floor 1 is the main lobby
	Cars        int // number of cars, one per shaft
	CarCapacity int // persons per car
	// RatedLoadKg is the car's rated load. The run doesn't use it; energy
	// estimates read it from the run (ADR-0025). 0 means CarCapacity × 75 kg.
	RatedLoadKg int
	FloorHeight float64 // meters between consecutive floors

	// LowestServed is the lowest floor above the lobby the cars serve. In a
	// zoned building, a high-rise group serves the lobby and floors
	// LowestServed..Floors; the floors between pass in an express zone with
	// no landing doors. 0 means 2: every floor is served.
	LowestServed int

	Motion MotionLimits

	DoorOpenTicks   int // ticks spent in DoorsOpening
	DoorCloseTicks  int // ticks spent in DoorsClosing
	StartDelayTicks int // ticks between doors closed and the car starting to move
	TransferTicks   int // ticks for one passenger to board or alight

	// Doors stay open at least this long, even with nobody transferring.
	// Source: ADA / ASME A17.1 door-timing guidance (about 3 s for a car
	// call, longer for a hall call). Status: UNVERIFIED.
	MinDwellCarCallTicks  int
	MinDwellHallCallTicks int

	Seed uint64 // seed for the simulation's random number generator
}

// DefaultConfig returns a 20-floor, single-car building with typical
// mid-rise values.
func DefaultConfig() Config {
	return Config{
		Floors:      20,
		Cars:        1,
		CarCapacity: 13, // 1000 kg car
		FloorHeight: 3.5,
		Motion: MotionLimits{
			MaxSpeed: 2.5, // m/s
			MaxAccel: 1.0, // m/s²
			MaxJerk:  1.5, // m/s³
		},
		DoorOpenTicks:         20, // 2.0 s
		DoorCloseTicks:        20, // 2.0 s
		StartDelayTicks:       5,  // 0.5 s
		TransferTicks:         12, // 1.2 s
		MinDwellCarCallTicks:  30, // 3.0 s
		MinDwellHallCallTicks: 50, // 5.0 s
		Seed:                  1,
	}
}

// Validate reports the first problem with c, or nil if it is usable.
func (c Config) Validate() error {
	switch {
	case c.Floors < 2:
		return fmt.Errorf("floors must be at least 2, got %d", c.Floors)
	case c.Cars < 1:
		return fmt.Errorf("cars must be at least 1, got %d", c.Cars)
	case c.CarCapacity < 1:
		return fmt.Errorf("car capacity must be at least 1 person, got %d", c.CarCapacity)
	case c.FloorHeight <= 0:
		return fmt.Errorf("floor height must be positive, got %v", c.FloorHeight)
	case c.LowestServed != 0 && (c.LowestServed < 2 || c.LowestServed > c.Floors):
		return fmt.Errorf("lowest served floor must be between 2 and %d, got %d", c.Floors, c.LowestServed)
	case c.Motion.MaxSpeed <= 0 || c.Motion.MaxAccel <= 0 || c.Motion.MaxJerk <= 0:
		return fmt.Errorf("motion limits must be positive, got %+v", c.Motion)
	case c.DoorOpenTicks < 1 || c.DoorCloseTicks < 1 || c.TransferTicks < 1:
		return fmt.Errorf("door and transfer timings must be at least 1 tick")
	case c.StartDelayTicks < 0 || c.MinDwellCarCallTicks < 0 || c.MinDwellHallCallTicks < 0:
		return fmt.Errorf("start delay and minimum dwell must not be negative")
	}
	return nil
}
