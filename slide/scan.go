// Package slide turns a finished stretch of a live run into a "slide": an
// immutable record of every car's position, state and load at every tick,
// and every passenger's trip, that is rendered as a zoomable image pyramid
// (Deep Zoom tiles) and probed point by point, the way a whole-slide image
// is archived, viewed and annotated in a pathology image management system
// (ADR-0017). No I/O happens here: callers pass writers and readers.
package slide

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"

	"github.com/brofoe/elevation-engine/scenario"
	"github.com/brofoe/elevation-engine/sim"
)

// Sample flags.
const (
	FlagMoving   = 1 << iota // between floors
	FlagDoors                // doors not fully closed
	FlagOOS                  // out of service
	FlagStuck                // halted by a fault
	FlagRecalled             // parked at the recall level (Phase I)
	FlagUp                   // moving up
)

// Sample is one car at one tick: 4 bytes, so a four-hour run of 24 cars
// is about 14 MB before compression.
type Sample struct {
	PosCM uint16 // cm above the lobby (up to 655 m)
	Flags uint8
	Load  uint8 // riders, capped at 255
}

// Car describes one car of the scanned run.
type Car struct {
	Label    string `json:"label"` // "3", "H2", "M1-2": as the UI names it, without "Car"
	Zone     int    `json:"zone"`
	Capacity int    `json:"capacity"` // persons
	Lowest   int    `json:"lowest"`   // lowest floor served above the lobby
	Top      int    `json:"top"`
}

// Trip is one passenger. Ticks are 0 until the event happened within the
// scan; Car is -1 until boarding.
type Trip struct {
	ID     int `json:"id"` // from 1, in order of arrival over all zones
	Origin int `json:"origin"`
	Dest   int `json:"dest"`
	Arrive int `json:"arrive"`
	Board  int `json:"board"`
	Alight int `json:"alight"`
	Car    int `json:"car"` // index across zones, or -1
}

// Scan is the record of a run up to a tick. Everything a viewer shows
// comes from it, so a slide looks the same after the engine changes.
type Scan struct {
	Format      int               `json:"format"`
	Mode        string            `json:"mode"`
	Seed        uint64            `json:"seed"`
	Ticks       int               `json:"ticks"` // last tick; samples run 0..Ticks
	TickSeconds float64           `json:"tickSeconds"`
	Floors      int               `json:"floors"`
	FloorHeight float64           `json:"floorHeight"`
	Zones       []string          `json:"zones"` // names; "" for a single group
	Cars        []Car             `json:"cars"`
	Trips       []Trip            `json:"trips"`
	Actions     []scenario.Action `json:"actions"` // what-ifs applied, by tick
	RecallTick  int               `json:"recallTick"`
	Summary     scenario.Live     `json:"summary"` // live metrics at the last tick
	Track       [][]Sample        `json:"-"`       // [car][tick]
}

// Format is the current scan encoding version.
const Format = 1

// MaxTicks caps a scan at the live run's limit.
const MaxTicks = scenario.MaxRunMinutes * 60 * 10

// Capture replays f (with its recorded what-ifs) to tick ticks, or until
// the run finishes, and records it. The replay is deterministic, so the
// scan is exactly what the live run showed at that tick.
func Capture(f scenario.File, ticks int) (*Scan, error) {
	if ticks < 1 {
		return nil, errors.New("nothing to capture yet: run the simulation first")
	}
	ticks = min(ticks, MaxTicks)
	p, err := scenario.NewPlayer(f)
	if err != nil {
		return nil, err
	}
	s := &Scan{Format: Format, Mode: p.Mode, Seed: f.Run.Seed, TickSeconds: sim.TickSeconds, RecallTick: -1}
	offset := make([]int, len(p.Groups)) // first global car index of each zone
	n := 0
	for z, g := range p.Groups {
		c := g.Config
		s.Floors, s.FloorHeight = max(s.Floors, c.Floors), c.FloorHeight
		s.Zones = append(s.Zones, p.Names[z])
		offset[z] = n
		for i := range c.Cars {
			s.Cars = append(s.Cars, Car{Label: label(p.Names[z], i), Zone: z, Capacity: c.CarCapacity,
				Lowest: max(2, c.LowestServed), Top: c.Floors})
		}
		n += c.Cars
	}
	if s.FloorHeight*float64(s.Floors) > 650 {
		return nil, errors.New("building too tall to scan (over 650 m)")
	}
	s.Track = make([][]Sample, n)
	for i := range s.Track {
		s.Track[i] = make([]Sample, 0, ticks+1)
	}
	record := func() {
		for i := range n {
			c, _, _ := p.Car(i)
			s.Track[i] = append(s.Track[i], sample(c))
		}
	}
	record()
	for p.Tick() < ticks && !p.Finished() {
		p.Step()
		record()
	}
	s.Ticks = p.Tick()
	s.Actions = p.Actions()
	if s.Actions == nil {
		s.Actions = []scenario.Action{}
	}
	for _, a := range s.Actions {
		if a.Kind == scenario.Recall {
			s.RecallTick = a.Tick
			break
		}
	}
	for z, g := range p.Groups {
		for _, ps := range g.Passengers {
			car := -1
			if ps.Car != sim.NoCar && ps.BoardTick != 0 {
				car = offset[z] + ps.Car
			}
			s.Trips = append(s.Trips, Trip{Origin: ps.Origin, Dest: ps.Dest, Arrive: ps.ArriveTick,
				Board: ps.BoardTick, Alight: ps.AlightTick, Car: car})
		}
	}
	sort.SliceStable(s.Trips, func(a, b int) bool { return s.Trips[a].Arrive < s.Trips[b].Arrive })
	for i := range s.Trips {
		s.Trips[i].ID = i + 1
	}
	if s.Trips == nil {
		s.Trips = []Trip{}
	}
	s.Summary = p.LiveMetrics()
	return s, nil
}

func sample(c *sim.Car) Sample {
	var f uint8
	switch c.State {
	case sim.Moving:
		if c.Direction != sim.None {
			f |= FlagMoving
		}
	case sim.DoorsOpening, sim.DoorsOpen, sim.DoorsClosing:
		f |= FlagDoors
	case sim.Halted:
		f |= FlagStuck
	}
	if c.Direction == sim.Up {
		f |= FlagUp
	}
	if c.OutOfService {
		f |= FlagOOS
	}
	if c.Recalled {
		f |= FlagRecalled
	}
	return Sample{PosCM: uint16(math.Round(max(0, c.Position) * 100)), Flags: f, Load: uint8(min(255, len(c.Riders)))}
}

// label names car i of a zone the way the UI does: "3" for a single group,
// "H2" in the High-rise zone, "M1-2" in Mid-rise 1.
func label(zone string, i int) string {
	if zone == "" {
		return fmt.Sprint(i + 1)
	}
	word, n, _ := strings.Cut(zone, " ")
	tag := word[:1] + n
	if n != "" {
		tag += "-"
	}
	return fmt.Sprintf("%s%d", tag, i+1)
}

// Encoding: gzip of a magic line, the JSON header (everything but the
// track) with its length, then the track car by car, 4 bytes per sample,
// little-endian. Car-major order compresses well: parked cars repeat.
// The magic keeps the project's first name, so scans captured before
// the rename still open.
var magic = []byte("ELEVATORSIM-SCAN\n")

// Raw returns the uncompressed encoding; its SHA-256 is the slide's
// content hash.
func (s *Scan) Raw() ([]byte, error) {
	head, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.Write(magic)
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(head)))
	b.Write(head)
	for _, tr := range s.Track {
		if len(tr) != s.Ticks+1 {
			return nil, fmt.Errorf("track has %d samples, want %d", len(tr), s.Ticks+1)
		}
		for _, x := range tr {
			b.Write([]byte{byte(x.PosCM), byte(x.PosCM >> 8), x.Flags, x.Load})
		}
	}
	return b.Bytes(), nil
}

// Encode writes the compressed scan to w and returns its content hash
// (hex SHA-256 of the uncompressed encoding).
func (s *Scan) Encode(w io.Writer) (string, error) {
	raw, err := s.Raw()
	if err != nil {
		return "", err
	}
	zw, _ := gzip.NewWriterLevel(w, gzip.BestCompression)
	if _, err := zw.Write(raw); err != nil {
		return "", err
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// Decode reads a scan written by Encode and returns it with its content
// hash, so the caller can check it against the stored one.
func Decode(r io.Reader) (*Scan, string, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, "", fmt.Errorf("scan: %w", err)
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		return nil, "", fmt.Errorf("scan: %w", err)
	}
	sum := sha256.Sum256(raw)
	if !bytes.HasPrefix(raw, magic) || len(raw) < len(magic)+4 {
		return nil, "", errors.New("scan: not an Elevation Engine scan")
	}
	rest := raw[len(magic):]
	hl := int(binary.LittleEndian.Uint32(rest))
	rest = rest[4:]
	if hl > len(rest) {
		return nil, "", errors.New("scan: truncated header")
	}
	s := &Scan{}
	if err := json.Unmarshal(rest[:hl], s); err != nil {
		return nil, "", fmt.Errorf("scan: %w", err)
	}
	if s.Format != Format {
		return nil, "", fmt.Errorf("scan: format %d, this version reads %d", s.Format, Format)
	}
	rest = rest[hl:]
	per := s.Ticks + 1
	if s.Ticks < 0 || len(rest) != 4*per*len(s.Cars) {
		return nil, "", errors.New("scan: track size doesn't match the header")
	}
	s.Track = make([][]Sample, len(s.Cars))
	for i := range s.Track {
		tr := make([]Sample, per)
		for t := range tr {
			o := 4 * (i*per + t)
			tr[t] = Sample{PosCM: uint16(rest[o]) | uint16(rest[o+1])<<8, Flags: rest[o+2], Load: rest[o+3]}
		}
		s.Track[i] = tr
	}
	return s, hex.EncodeToString(sum[:]), nil
}
