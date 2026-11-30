// Command elevatorsim helps architects size and test elevator systems.
//
//	elevatorsim size [flags]   recommend cars, size and speed for a building
//	elevatorsim run [flags]    run a tick-by-tick simulation
//
// With no subcommand it runs the simulation.
package main

import (
	"fmt"
	"os"
)

func main() {
	args := os.Args[1:]
	cmd := "run"
	if len(args) > 0 && (args[0] == "run" || args[0] == "size") {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "size":
		err = sizeCmd(args)
	default:
		err = runCmd(args)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
}
