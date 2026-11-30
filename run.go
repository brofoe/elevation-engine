package main

import (
	"flag"
	"fmt"
	"strconv"
	"strings"

	"elevatorsim/sim"
)

// runCmd runs a simulation and prints one line per 100 ms tick, or the event
// log with -log=events.
func runCmd(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	cfg := sim.DefaultConfig()
	fs.IntVar(&cfg.Floors, "floors", cfg.Floors, "number of floors in the building")
	fs.IntVar(&cfg.Cars, "cars", cfg.Cars, "number of cars, one per shaft")
	fs.Uint64Var(&cfg.Seed, "seed", cfg.Seed, "random seed; the same seed replays the same run")
	requests := fs.String("requests", "10,3,15", "comma-separated floor requests, served in order")
	maxTicks := fs.Int("max-ticks", 100000, "stop after this many ticks even if requests remain")
	logMode := fs.String("log", "ticks", "output: ticks (one line per tick) or events (event log)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *logMode != "ticks" && *logMode != "events" {
		return fmt.Errorf("-log must be ticks or events, got %q", *logMode)
	}

	s, err := sim.New(cfg)
	if err != nil {
		return err
	}
	for _, field := range strings.Split(*requests, ",") {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		floor, err := strconv.Atoi(field)
		if err != nil {
			return fmt.Errorf("bad request %q: %v", field, err)
		}
		if err := s.Request(floor); err != nil {
			return err
		}
	}

	printed := 0
	if *logMode == "events" {
		printed = printEvents(s.Events, printed)
	}
	for !s.Done() && s.Tick < *maxTicks {
		s.Step()
		if *logMode == "events" {
			printed = printEvents(s.Events, printed)
		} else {
			printTick(s)
		}
	}
	return nil
}

// printTick prints the clock followed by each car's position, state and
// target. Time comes from the integer tick count so output is exact.
func printTick(s *sim.Simulation) {
	var b strings.Builder
	fmt.Fprintf(&b, "t=%d.%ds", s.Tick/10, s.Tick%10)
	for _, c := range s.Cars {
		target := "-"
		if c.Target != 0 {
			target = strconv.Itoa(c.Target)
		}
		fmt.Fprintf(&b, "  | car%d %6.2fm %4.2fm/s %-12s ->%-2s", c.ID, c.Position, c.Speed, c.State, target)
	}
	fmt.Println(b.String())
}

// printEvents prints events from index from onward and returns the new count.
func printEvents(events []sim.Event, from int) int {
	for _, e := range events[from:] {
		fmt.Println(e)
	}
	return len(events)
}
