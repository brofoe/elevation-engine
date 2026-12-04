package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/brofoe/elevation-engine/server"
	"github.com/brofoe/elevation-engine/store"
)

// serveCmd starts the web UI on a local address and opens the browser.
func serveCmd(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", "localhost:8080", "address to listen on (localhost keeps it private to this computer)")
	open := fs.Bool("open", true, "open the UI in the default browser")
	data := fs.String("data", defaultDataPath(), `slide store (SQLite file) for captured runs; "" turns slides off`)
	if err := fs.Parse(args); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return fmt.Errorf("cannot listen on %s (is it already running? try -addr localhost:8081): %w", *addr, err)
	}
	url := "http://" + ln.Addr().String()
	fmt.Printf("Elevation Engine UI at %s (Ctrl+C to stop)\n", url)
	if *open {
		openBrowser(url)
	}
	opts := server.DefaultOptions()
	if *data != "" {
		if err := os.MkdirAll(filepath.Dir(*data), 0o755); err == nil {
			st, err := store.Open(*data)
			if err != nil {
				fmt.Fprintf(os.Stderr, "slides are off: %v\n", err)
			} else {
				defer st.Close()
				opts.Store = st
				fmt.Printf("Slides stored in %s\n", *data)
			}
		}
	}
	return http.Serve(ln, server.New(opts))
}

// defaultDataPath is the slide store in the user's config directory, so
// slides survive across working directories; "" if there is none.
func defaultDataPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Elevation Engine", "slides.db")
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
