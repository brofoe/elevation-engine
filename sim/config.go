// Package sim contains the elevator simulation engine: building, cars, motion
// and the fixed-timestep loop. It does no I/O and never reads the wall clock;
// all randomness comes from a seeded generator, so the same Config and inputs
// always produce the same run.
package sim

import "fmt"

// TickSeconds is the simulated duration of one tick (100 ms).
const TickSeconds = 0.1

// Config holds the tunable parameters of a simulation.
type Config struct {
	Floors      int     // number of floors, numbered 1..Floors
	Cars        int     // number of cars, one per shaft
	FloorHeight float64 // meters between consecutive floors

	Motion MotionLimits

	DoorOpenTicks  int // ticks spent in DoorsOpening
	DoorDwellTicks int // ticks spent in DoorsOpen
	DoorCloseTicks int // ticks spent in DoorsClosing

	Seed uint64 // seed for the simulation's random number generator
}

// DefaultConfig returns a 20-floor, single-car building with typical
// mid-rise values.
func DefaultConfig() Config {
	return Config{
		Floors:      20,
		Cars:        1,
		FloorHeight: 3.5,
		Motion: MotionLimits{
			MaxSpeed: 2.5, // m/s
			MaxAccel: 1.0, // m/s²
			MaxJerk:  1.5, // m/s³
		},
		DoorOpenTicks:  20,  // 2 s
		DoorDwellTicks: 100, // 10 s
		DoorCloseTicks: 20,  // 2 s
		Seed:           1,
	}
}

// Validate reports the first problem with c, or nil if it is usable.
func (c Config) Validate() error {
	switch {
	case c.Floors < 2:
		return fmt.Errorf("floors must be at least 2, got %d", c.Floors)
	case c.Cars < 1:
		return fmt.Errorf("cars must be at least 1, got %d", c.Cars)
	case c.FloorHeight <= 0:
		return fmt.Errorf("floor height must be positive, got %v", c.FloorHeight)
	case c.Motion.MaxSpeed <= 0 || c.Motion.MaxAccel <= 0 || c.Motion.MaxJerk <= 0:
		return fmt.Errorf("motion limits must be positive, got %+v", c.Motion)
	case c.DoorOpenTicks < 1 || c.DoorDwellTicks < 1 || c.DoorCloseTicks < 1:
		return fmt.Errorf("door timings must be at least 1 tick")
	}
	return nil
}
