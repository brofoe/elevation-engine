// Command elevation-engine helps architects size and test elevator systems.
//
//	elevation-engine size [flags]       recommend cars, size and speed for a building
//	elevation-engine validate [flags]   check a design's numbers by simulation
//	elevation-engine check [flags]      safety scenarios and code compliance checklist
//	elevation-engine serve [flags]      web UI at http://localhost:8080
//	elevation-engine run [flags]        run a tick-by-tick simulation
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
	if len(args) > 0 && (args[0] == "run" || args[0] == "size" || args[0] == "validate" || args[0] == "check" || args[0] == "serve") {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "size":
		err = sizeCmd(args)
	case "validate":
		err = validateCmd(args)
	case "check":
		err = checkCmd(args)
	case "serve":
		err = serveCmd(args)
	default:
		err = runCmd(args)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
}
