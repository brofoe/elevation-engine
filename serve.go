package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"

	"elevatorsim/server"
)

// serveCmd starts the web UI on a local address and opens the browser.
func serveCmd(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", "localhost:8080", "address to listen on (localhost keeps it private to this computer)")
	open := fs.Bool("open", true, "open the UI in the default browser")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return fmt.Errorf("cannot listen on %s (is it already running? try -addr localhost:8081): %w", *addr, err)
	}
	url := "http://" + ln.Addr().String()
	fmt.Printf("ElevatorSim UI at %s (Ctrl+C to stop)\n", url)
	if *open {
		openBrowser(url)
	}
	return http.Serve(ln, server.New(server.DefaultOptions()))
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start() // best effort: the URL is printed anyway
}
