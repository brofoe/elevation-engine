// Package scenario is the project file an architect saves and loads, and
// the deterministic player that turns it into a running simulation. A file
// holds the building, targets, car design and an optional run: mode, seed,
// demand and the what-if actions taken during it, each stamped with the
// tick it was applied at. Loading the file replays the run exactly
// (ADR-0008). No I/O happens here.
package scenario

import (
	"fmt"

	"elevatorsim/compliance"
	"elevatorsim/design"
	"elevatorsim/metrics"
	"elevatorsim/sim"
	"elevatorsim/study"
)

// Version is the current file format version.
const Version = 1

// File is a saved project.
type File struct {
	Version    int                `json:"version"`
	Name       string             `json:"name"`
	PresetID   string             `json:"presetId,omitempty"`
	Building   Building           `json:"building"`
	Criteria   design.Criteria    `json:"criteria"`
	Design     CarDesign          `json:"design"`
	Compliance compliance.Project `json:"compliance"`
	Run        Run                `json:"run"`
}

// Building is the part of the sizing inputs that describes the building.
type Building struct {
	Floors      int     `json:"floors"`
	FloorHeight float64 `json:"floorHeight"` // m
	Population  int     `json:"population"`
}

// CarDesign is the elevator group being evaluated.
type CarDesign struct {
	Cars        int     `json:"cars"`
	RatedLoadKg int     `json:"ratedLoadKg"`
	Speed       float64 `json:"speed"` // m/s
}

// Modes a run can use.
const (
	UpPeak     = "upPeak"     // Poisson arrivals at the lobby
	Evacuation = "evacuation" // everyone above the lobby goes down at once
)

// Run is a live simulation: how it starts and what was done during it.
type Run struct {
	Mode          string  `json:"mode"`
	Seed          uint64  `json:"seed"`
	DemandPercent float64 `json:"demandPercent"` // up-peak arrivals as % of the target demand
	// Dispatch is the evacuation dispatcher: EvacuationDispatch (upper
	// floors first) or CollectiveDispatch. Empty means collective, as in
	// files saved before it existed, so they replay unchanged.
	Dispatch string   `json:"dispatch,omitempty"`
	Actions  []Action `json:"actions,omitempty"`
}

// Evacuation dispatchers (Run.Dispatch).
const (
	EvacuationDispatch = "evacuation"
	CollectiveDispatch = "collective"
)

// Action kinds.
const (
	Recall       = "recall"       // Phase I fire recall to the lobby
	OutOfService = "outOfService" // car stops taking calls
	InService    = "inService"    // car takes calls again
	Stick        = "stick"        // stuck-car fault
	Release      = "release"      // clear a stuck fault
)

// Action is one what-if, applied when the simulation is at Tick, before the
// next step.
type Action struct {
	Tick int    `json:"tick"`
	Kind string `json:"kind"`
	Car  int    `json:"car"` // car index; ignored for Recall
}

// Defaults returns a file for the 20-floor office preset with the
// recommended design filled in by the caller.
func Defaults() File {
	return File{
		Version:    Version,
		Building:   Building{Floors: 20, FloorHeight: 3.5, Population: 1200},
		Criteria:   design.OfficeCriteria(),
		Design:     CarDesign{Cars: 6, RatedLoadKg: 1250, Speed: 3.5},
		Compliance: compliance.Project{Code: compliance.ASME},
		Run:        Run{Mode: UpPeak, Seed: 1, DemandPercent: 100, Dispatch: EvacuationDispatch},
	}
}

// Inputs returns the sizing inputs for the file's building and design.
func (f File) Inputs() design.Inputs {
	in := design.DefaultInputs()
	in.Floors, in.FloorHeight, in.Population = f.Building.Floors, f.Building.FloorHeight, f.Building.Population
	in.Cars, in.RatedLoadKg, in.Speed = f.Design.Cars, f.Design.RatedLoadKg, f.Design.Speed
	return in
}

// Evaluate computes the analytical up-peak result for the file's design.
func (f File) Evaluate() (design.Candidate, error) {
	if f.Criteria.MaxInterval <= 0 || f.Criteria.MinHC5Percent <= 0 {
		return design.Candidate{}, fmt.Errorf("targets must be positive")
	}
	r, err := design.UpPeak(f.Inputs())
	if err != nil {
		return design.Candidate{}, err
	}
	return design.Evaluate(r, f.Criteria), nil
}

// MaxRunMinutes caps a live run so memory stays bounded.
const MaxRunMinutes = 4 * 60

// Player runs a file's simulation and records or replays its actions.
type Player struct {
	Sim     *sim.Simulation
	Mode    string
	pending []Action // from the file, not yet applied, by tick
	applied []Action // applied so far, in order
}

// NewPlayer builds the simulation for f. Actions in f.Run are replayed as
// the simulation reaches their ticks.
func NewPlayer(f File) (*Player, error) {
	cand, err := f.Evaluate()
	if err != nil {
		return nil, err
	}
	cfg := study.SimConfig(cand.Result)
	cfg.Seed = f.Run.Seed
	p := &Player{Mode: f.Run.Mode}
	switch f.Run.Mode {
	case UpPeak, "":
		p.Mode = UpPeak
		if p.Sim, err = sim.New(cfg); err != nil {
			return nil, err
		}
		if f.Run.DemandPercent < 0 {
			return nil, fmt.Errorf("demand must not be negative")
		}
		per5m := float64(f.Building.Population) * f.Criteria.MinHC5Percent / 100 * f.Run.DemandPercent / 100
		if per5m > 0 {
			if err := p.Sim.SetTraffic(sim.UpPeak{PerSecond: per5m / 300}); err != nil {
				return nil, err
			}
		}
	case Evacuation:
		if p.Sim, err = study.EvacuationSim(cfg, f.Building.Population); err != nil {
			return nil, err
		}
		switch f.Run.Dispatch {
		case EvacuationDispatch:
			p.Sim.Dispatcher = sim.Evacuation{}
		case CollectiveDispatch, "":
		default:
			return nil, fmt.Errorf("unknown evacuation dispatch %q", f.Run.Dispatch)
		}
	default:
		return nil, fmt.Errorf("unknown run mode %q", f.Run.Mode)
	}
	for i, a := range f.Run.Actions {
		if i > 0 && a.Tick < f.Run.Actions[i-1].Tick {
			return nil, fmt.Errorf("actions must be in tick order")
		}
		if err := checkAction(a, cfg.Cars); err != nil {
			return nil, err
		}
	}
	p.pending = append(p.pending, f.Run.Actions...)
	p.applyDue()
	return p, nil
}

func checkAction(a Action, cars int) error {
	switch a.Kind {
	case Recall:
		return nil
	case OutOfService, InService, Stick, Release:
		if a.Car < 0 || a.Car >= cars {
			return fmt.Errorf("action %s: no car %d", a.Kind, a.Car+1)
		}
		return nil
	}
	return fmt.Errorf("unknown action %q", a.Kind)
}

// Do applies a what-if now and records it with the current tick.
func (p *Player) Do(kind string, car int) error {
	a := Action{Tick: p.Sim.Tick, Kind: kind, Car: car}
	if kind == Recall {
		a.Car = 0
	}
	if err := checkAction(a, len(p.Sim.Cars)); err != nil {
		return err
	}
	if err := p.apply(a); err != nil {
		return err
	}
	return nil
}

func (p *Player) apply(a Action) error {
	var err error
	switch a.Kind {
	case Recall:
		err = p.Sim.StartRecall(1)
	case OutOfService:
		err = p.Sim.SetOutOfService(a.Car, true)
	case InService:
		err = p.Sim.SetOutOfService(a.Car, false)
	case Stick:
		err = p.Sim.Stick(a.Car)
	case Release:
		err = p.Sim.Release(a.Car)
	}
	if err == nil {
		p.applied = append(p.applied, a)
	}
	return err
}

// applyDue applies replayed actions whose tick has been reached.
func (p *Player) applyDue() {
	for len(p.pending) > 0 && p.pending[0].Tick <= p.Sim.Tick {
		_ = p.apply(p.pending[0]) // a replayed action that fails (e.g. a second recall) is skipped, as it was live
		p.pending = p.pending[1:]
	}
}

// Step advances one tick, then applies any replayed actions now due.
func (p *Player) Step() {
	p.Sim.Step()
	p.applyDue()
}

// Actions returns every action applied so far: what a saved file replays.
func (p *Player) Actions() []Action { return append([]Action(nil), p.applied...) }

// Finished reports whether the run has nothing more to show: an evacuation
// is complete, or the time cap is reached.
func (p *Player) Finished() bool {
	if p.Sim.Tick >= MaxRunMinutes*int(60/sim.TickSeconds) {
		return true
	}
	return p.Mode == Evacuation && p.Sim.Done()
}

// Live is the running summary the UI shows next to the animation. Totals
// cover the whole run; rolling figures cover the last five minutes.
type Live struct {
	Seconds   float64 `json:"seconds"`
	Arrived   int     `json:"arrived"`
	Delivered int     `json:"delivered"`
	Waiting   int     `json:"waiting"`
	Riding    int     `json:"riding"`

	AvgWait   float64 `json:"avgWait"`   // s, rolling (whole run for evacuation), passengers who boarded
	MaxWait   float64 `json:"maxWait"`   // s, same window
	Interval  float64 `json:"interval"`  // s, rolling, lobby departures
	HC5       float64 `json:"hc5"`       // rolling delivered per 5 min
	AvgLoad   float64 `json:"avgLoad"`   // rolling persons per lobby departure
	Evacuated float64 `json:"evacuated"` // % of occupants at the lobby (evacuation only)
}

// LiveMetrics measures the run so far from its passengers and event log.
func (p *Player) LiveMetrics() Live {
	s := p.Sim
	l := Live{Seconds: float64(s.Tick) * sim.TickSeconds, Waiting: s.Waiting()}
	for i := range s.Cars {
		l.Riding += len(s.Cars[i].Riders)
	}
	for _, ps := range s.Passengers {
		if ps.AlightTick != 0 {
			l.Delivered++
		}
	}
	l.Arrived = len(s.Passengers)
	from := max(0, s.Tick-5*int(60/sim.TickSeconds))
	if p.Mode == Evacuation {
		from = 0 // everyone arrived at tick 0
	}
	m := metrics.Compute(s, metrics.Window{From: from, To: s.Tick + 1})
	l.AvgWait, l.MaxWait, l.Interval, l.HC5, l.AvgLoad = m.AvgWait, m.MaxWait, m.Interval, m.HC5, m.AvgLoad
	if p.Mode == Evacuation && l.Arrived > 0 {
		l.Evacuated = 100 * float64(l.Delivered) / float64(l.Arrived)
	}
	return l
}
