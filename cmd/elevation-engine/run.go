package main

import (
	"flag"
	"fmt"
	"strconv"
	"strings"

	"github.com/brofoe/elevation-engine/sim"
)

// runCmd runs a simulation and prints one line per 100 ms tick, or the event
// log with -log=events.
func runCmd(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	cfg := sim.DefaultConfig()
	fs.IntVar(&cfg.Floors, "floors", cfg.Floors, "number of floors in the building")
	fs.IntVar(&cfg.Cars, "cars", cfg.Cars, "number of cars, one per shaft")
	fs.IntVar(&cfg.CarCapacity, "capacity", cfg.CarCapacity, "persons per car")
	fs.Uint64Var(&cfg.Seed, "seed", cfg.Seed, "random seed; the same seed replays the same run")
	trips := fs.String("trips", "1:10,1:5,15:3", "passengers present at the start, as origin:destination pairs")
	rate := fs.Float64("rate", 0, "up-peak arrivals per minute at the lobby (0 = none)")
	minutes := fs.Float64("minutes", 5, "how long up-peak arrivals continue")
	maxTicks := fs.Int("max-ticks", 100000, "stop after this many ticks")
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
	for _, field := range strings.Split(*trips, ",") {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		from, to, ok := strings.Cut(field, ":")
		origin, err1 := strconv.Atoi(from)
		dest, err2 := strconv.Atoi(to)
		if !ok || err1 != nil || err2 != nil {
			return fmt.Errorf("bad trip %q: want origin:destination, e.g. 1:10", field)
		}
		if err := s.AddPassenger(origin, dest); err != nil {
			return err
		}
	}
	stopTraffic := -1
	if *rate > 0 {
		if err := s.SetTraffic(sim.UpPeak{PerSecond: *rate / 60}); err != nil {
			return err
		}
		stopTraffic = int(*minutes * 60 / sim.TickSeconds)
	}

	printed := 0
	if *logMode == "events" {
		printed = printEvents(s.Events, printed)
	}
	for !s.Done() && s.Tick < *maxTicks {
		if s.Tick == stopTraffic {
			_ = s.SetTraffic(nil)
		}
		s.Step()
		if *logMode == "events" {
			printed = printEvents(s.Events, printed)
		} else {
			printTick(s)
		}
	}
	return nil
}

// printTick prints the clock, the number waiting, and each car's position,
// state, load and next stop. Time comes from the integer tick count so
// output is exact.
func printTick(s *sim.Simulation) {
	var b strings.Builder
	fmt.Fprintf(&b, "t=%d.%ds waiting=%-3d", s.Tick/10, s.Tick%10, s.Waiting())
	for _, c := range s.Cars {
		target := "-"
		if c.Target != 0 {
			target = strconv.Itoa(c.Target)
		}
		fmt.Fprintf(&b, " | car%d %6.2fm %4.2fm/s %-12s %2d/%-2d ->%-2s",
			c.ID, c.Position, c.Speed, c.State, len(c.Riders), s.Config.CarCapacity, target)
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
