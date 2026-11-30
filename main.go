// Command elevatorsim runs a single-car elevator simulation and prints one
// line per 100 ms tick.
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"elevatorsim/sim"
)

func main() {
	floors := flag.Int("floors", 20, "number of floors in the building")
	requests := flag.String("requests", "10,3,15", "comma-separated floor requests, served in order")
	maxTicks := flag.Int("max-ticks", 100000, "stop after this many ticks even if requests remain")
	flag.Parse()

	cfg := sim.DefaultConfig()
	cfg.Floors = *floors
	s := sim.New(cfg)

	for _, field := range strings.Split(*requests, ",") {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		floor, err := strconv.Atoi(field)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bad request %q: %v\n", field, err)
			os.Exit(2)
		}
		if err := s.Request(floor); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}

	for !s.Done() && s.Tick < *maxTicks {
		s.Step()
		target := "-"
		if s.Car.Target != 0 {
			target = strconv.Itoa(s.Car.Target)
		}
		// Time is printed from the integer tick count so output is exact.
		fmt.Printf("t=%d.%ds  pos=%6.2fm  state=%-12s  target=%s\n",
			s.Tick/10, s.Tick%10, s.Car.Position, s.Car.State, target)
	}
}
