// Package scenario is the project file an architect saves and loads, and
// the deterministic player that turns it into a running simulation. A file
// holds the building, targets, car design and an optional run: mode, seed,
// demand and the what-if actions taken during it, each stamped with the
// tick it was applied at. Loading the file replays the run exactly
// (ADR-0008). No I/O happens here.
package scenario

import (
	"fmt"
	"math"

	"elevatorsim/compliance"
	"elevatorsim/design"
	"elevatorsim/energy"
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
	// Energy holds the operating and cost inputs (ADR-0025); nil in files
	// saved before it existed means energy.DefaultInputs.
	Energy *energy.Inputs `json:"energy,omitempty"`
	Run    Run            `json:"run"`
}

// EnergyInputs returns the file's energy inputs, or the defaults.
func (f File) EnergyInputs() energy.Inputs {
	if f.Energy == nil {
		return energy.DefaultInputs()
	}
	return *f.Energy
}

// Building is the part of the sizing inputs that describes the building.
type Building struct {
	Floors      int     `json:"floors"`
	FloorHeight float64 `json:"floorHeight"` // m
	Population  int     `json:"population"`
}

// CarDesign is the elevator system being evaluated: one group, or zones.
type CarDesign struct {
	Cars        int     `json:"cars"`
	RatedLoadKg int     `json:"ratedLoadKg"`
	Speed       float64 `json:"speed"` // m/s
	// Zones splits the building into zones, from the lowest (ADR-0011).
	// When present it replaces Cars, RatedLoadKg and Speed.
	Zones []design.Zone `json:"zones,omitempty"`
}

// Modes a run can use. A two-way traffic profile's ID (design.Profiles:
// "lunch", "twoWay") is a mode too (ADR-0024).
const (
	UpPeak     = "upPeak"     // Poisson arrivals at the lobby
	Evacuation = "evacuation" // everyone above the lobby goes down at once
)

// Run is a live simulation: how it starts and what was done during it.
type Run struct {
	Mode string `json:"mode"`
	Seed uint64 `json:"seed"`
	// DemandPercent scales the mode's arrivals: up-peak's are this % of
	// the target demand, a two-way profile's this % of its own demand.
	DemandPercent float64 `json:"demandPercent"`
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
	PowerLoss    = "powerLoss"    // normal power fails; standby power lowers Cars cars of each group at a time
	Firefighter  = "firefighter"  // Phase II: firefighters take a recalled car to its group's top floor
)

// Action is one what-if, applied when the simulation is at Tick, before the
// next step.
type Action struct {
	Tick int    `json:"tick"`
	Kind string `json:"kind"`
	Car  int    `json:"car"` // car index; ignored for Recall and PowerLoss
	// Cars is, for PowerLoss, the cars of each group standby power runs at
	// once (0: no standby power), as the project had it when recorded.
	Cars int `json:"cars,omitempty"`
}

// Defaults returns a file for the 20-floor office preset with the
// recommended design filled in by the caller.
func Defaults() File {
	return File{
		Version:    Version,
		Building:   Building{Floors: 20, FloorHeight: 3.5, Population: 1200},
		Criteria:   design.OfficeCriteria(),
		Design:     CarDesign{Cars: 6, RatedLoadKg: 1250, Speed: 3.5},
		Compliance: compliance.Project{Code: compliance.DefaultCode},
		Energy:     ptr(energy.DefaultInputs()),
		Run:        Run{Mode: UpPeak, Seed: 1, DemandPercent: 100, Dispatch: EvacuationDispatch},
	}
}

func ptr[T any](v T) *T { return &v }

// Inputs returns the sizing inputs for the file's building and its single
// group design (ignoring any zones).
func (f File) Inputs() design.Inputs {
	in := design.DefaultInputs()
	in.Floors, in.FloorHeight, in.Population = f.Building.Floors, f.Building.FloorHeight, f.Building.Population
	in.Cars, in.RatedLoadKg, in.Speed = f.Design.Cars, f.Design.RatedLoadKg, f.Design.Speed
	return in
}

// Zones returns the design as zones: the file's zones, or its single group
// as one zone.
func (f File) Zones() []design.Zone {
	if len(f.Design.Zones) > 0 {
		return f.Design.Zones
	}
	d := f.Design
	return []design.Zone{{Top: f.Building.Floors, Cars: d.Cars, RatedLoadKg: d.RatedLoadKg, Speed: d.Speed}}
}

// Evaluate computes the analytical up-peak result for every zone of the
// file's design.
func (f File) Evaluate() (design.Plan, error) {
	if f.Criteria.MaxInterval <= 0 || f.Criteria.MinHC5Percent <= 0 {
		return design.Plan{}, fmt.Errorf("targets must be positive")
	}
	return design.EvaluatePlan(f.Inputs(), f.Zones(), f.Criteria)
}

// MaxRunMinutes caps a live run so memory stays bounded.
const MaxRunMinutes = 4 * 60

// Player runs a file's simulation and records or replays its actions. A
// zoned building runs one simulation per zone, stepped together; cars are
// numbered across the zones from the lowest (ADR-0011).
type Player struct {
	Groups  []*sim.Simulation // one per zone, lowest first
	Names   []string          // zone names; "" for a single group
	Mode    string
	pending []Action // from the file, not yet applied, by tick
	applied []Action // applied so far, in order
	standby int      // cars of each group on standby power, for a live PowerLoss
}

// NewPlayer builds the simulation for f. Actions in f.Run are replayed as
// the simulation reaches their ticks.
func NewPlayer(f File) (*Player, error) {
	plan, err := f.Evaluate()
	if err != nil {
		return nil, err
	}
	p := &Player{Mode: f.Run.Mode}
	p.standby, _ = compliance.StandbyCars(f.Compliance, plan)
	if p.Mode == "" {
		p.Mode = UpPeak
	}
	if f.Run.DemandPercent < 0 {
		return nil, fmt.Errorf("demand must not be negative")
	}
	var d sim.Dispatcher
	switch f.Run.Dispatch {
	case EvacuationDispatch:
		d = sim.Evacuation{}
	case CollectiveDispatch, "":
	default:
		return nil, fmt.Errorf("unknown evacuation dispatch %q", f.Run.Dispatch)
	}
	cars := 0
	for i, z := range plan.Zones {
		cfg := study.SimConfig(z.Result)
		cfg.Seed = f.Run.Seed + uint64(i) // zone 0 keeps the file's seed, so single groups replay as before
		var s *sim.Simulation
		profile, twoWay := design.ProfileByID(p.Mode)
		switch {
		case twoWay:
			if s, err = sim.New(cfg); err != nil {
				return nil, err
			}
			per5m := profile.Per5Min(z.Population, f.Criteria) * f.Run.DemandPercent / 100
			if per5m > 0 {
				if err := s.SetTraffic(sim.TwoWay{PerSecond: per5m / 300, Incoming: profile.Incoming, Outgoing: profile.Outgoing}); err != nil {
					return nil, err
				}
			}
		case p.Mode == UpPeak:
			if s, err = sim.New(cfg); err != nil {
				return nil, err
			}
			per5m := float64(z.Population) * f.Criteria.MinHC5Percent / 100 * f.Run.DemandPercent / 100
			if per5m > 0 {
				if err := s.SetTraffic(sim.UpPeak{PerSecond: per5m / 300}); err != nil {
					return nil, err
				}
			}
		case p.Mode == Evacuation:
			if s, err = study.EvacuationSim(cfg, z.Population); err != nil {
				return nil, err
			}
			if d != nil {
				s.Dispatcher = d
			}
		default:
			return nil, fmt.Errorf("unknown run mode %q", f.Run.Mode)
		}
		p.Groups = append(p.Groups, s)
		p.Names = append(p.Names, z.Name)
		cars += cfg.Cars
	}
	for i, a := range f.Run.Actions {
		if i > 0 && a.Tick < f.Run.Actions[i-1].Tick {
			return nil, fmt.Errorf("actions must be in tick order")
		}
		if err := checkAction(a, cars); err != nil {
			return nil, err
		}
	}
	p.pending = append(p.pending, f.Run.Actions...)
	p.applyDue()
	return p, nil
}

// Tick returns the current tick (the same in every zone).
func (p *Player) Tick() int { return p.Groups[0].Tick }

// Cars returns the number of cars in all zones.
func (p *Player) Cars() int {
	n := 0
	for _, s := range p.Groups {
		n += len(s.Cars)
	}
	return n
}

// Car returns car i (numbered across the zones), its zone and its
// simulation.
func (p *Player) Car(i int) (car *sim.Car, zone int, s *sim.Simulation) {
	for z, g := range p.Groups {
		if i < len(g.Cars) {
			return &g.Cars[i], z, g
		}
		i -= len(g.Cars)
	}
	return nil, -1, nil
}

// RecallFloor returns the recall level while Phase I recall is active,
// else 0.
func (p *Player) RecallFloor() int { return p.Groups[0].RecallFloor() }

// PowerOut reports whether normal power has failed, and whether standby
// power supplies the elevators yet.
func (p *Player) PowerOut() (out, onStandby bool) { return p.Groups[0].PowerOut() }

// StandbyCars is how many cars of each group standby power runs at once
// in a live power loss: the project's declared number, or the assumed one.
func (p *Player) StandbyCars() int { return p.standby }

// WaitingAt returns how many passengers wait at floor to go up and down,
// in all zones (at the lobby, each zone has its own queue).
func (p *Player) WaitingAt(floor int) (up, down int) {
	for _, s := range p.Groups {
		if floor <= s.Building.Floors {
			u, d := s.WaitingAt(floor)
			up, down = up+u, down+d
		}
	}
	return up, down
}

func checkAction(a Action, cars int) error {
	switch a.Kind {
	case Recall:
		return nil
	case PowerLoss:
		if a.Cars < 0 {
			return fmt.Errorf("action %s: negative standby cars", a.Kind)
		}
		return nil
	case OutOfService, InService, Stick, Release, Firefighter:
		if a.Car < 0 || a.Car >= cars {
			return fmt.Errorf("action %s: no car %d", a.Kind, a.Car+1)
		}
		return nil
	}
	return fmt.Errorf("unknown action %q", a.Kind)
}

// Do applies a what-if now and records it with the current tick.
func (p *Player) Do(kind string, car int) error {
	a := Action{Tick: p.Tick(), Kind: kind, Car: car}
	switch kind {
	case Recall:
		a.Car = 0
	case PowerLoss:
		a.Car, a.Cars = 0, p.standby
	}
	if err := checkAction(a, p.Cars()); err != nil {
		return err
	}
	if err := p.apply(a); err != nil {
		return err
	}
	return nil
}

func (p *Player) apply(a Action) error {
	var err error
	if a.Kind == Recall {
		if p.RecallFloor() != 0 {
			return fmt.Errorf("recall to floor %d is already active", p.RecallFloor())
		}
		for _, s := range p.Groups { // every zone's cars return together
			if err := s.StartRecall(1); err != nil {
				return err
			}
		}
		p.applied = append(p.applied, a)
		return nil
	}
	if a.Kind == PowerLoss {
		if out, _ := p.PowerOut(); out {
			return fmt.Errorf("the power is already out")
		}
		st := sim.Standby{Cars: a.Cars, StartTicks: int(math.Round(study.StandbyStartSeconds / sim.TickSeconds))}
		for _, s := range p.Groups { // the building's power fails everywhere at once
			if err := s.PowerFail(st); err != nil {
				return err
			}
		}
		p.applied = append(p.applied, a)
		return nil
	}
	car, _, s := p.Car(a.Car)
	if car == nil {
		return fmt.Errorf("no car %d", a.Car+1)
	}
	switch a.Kind {
	case OutOfService:
		err = s.SetOutOfService(car.ID, true)
	case InService:
		err = s.SetOutOfService(car.ID, false)
	case Stick:
		err = s.Stick(car.ID)
	case Release:
		err = s.Release(car.ID)
	case Firefighter:
		err = s.FirefighterService(car.ID, s.Building.Floors)
	}
	if err == nil {
		p.applied = append(p.applied, a)
	}
	return err
}

// applyDue applies replayed actions whose tick has been reached.
func (p *Player) applyDue() {
	for len(p.pending) > 0 && p.pending[0].Tick <= p.Tick() {
		_ = p.apply(p.pending[0]) // a replayed action that fails (e.g. a second recall) is skipped, as it was live
		p.pending = p.pending[1:]
	}
}

// Step advances one tick, then applies any replayed actions now due.
func (p *Player) Step() {
	for _, s := range p.Groups {
		s.Step()
	}
	p.applyDue()
}

// Actions returns every action applied so far: what a saved file replays.
func (p *Player) Actions() []Action { return append([]Action(nil), p.applied...) }

// Finished reports whether the run has nothing more to show: an evacuation
// is complete, or the time cap is reached.
func (p *Player) Finished() bool {
	if p.Tick() >= MaxRunMinutes*int(60/sim.TickSeconds) {
		return true
	}
	if p.Mode != Evacuation {
		return false
	}
	for _, s := range p.Groups {
		if !s.Done() {
			return false
		}
	}
	return true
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
	Interval  float64 `json:"interval"`  // s, rolling, lobby departures (the longest zone's, when zoned)
	HC5       float64 `json:"hc5"`       // rolling delivered per 5 min
	AvgLoad   float64 `json:"avgLoad"`   // rolling persons per lobby departure
	Evacuated float64 `json:"evacuated"` // % of occupants at the lobby (evacuation only)
}

// LiveMetrics measures the run so far from its passengers and event log.
// Zones are combined: counts add up, waits and loads are averaged over
// passengers and departures, and the interval is the longest zone's.
func (p *Player) LiveMetrics() Live {
	tick := p.Tick()
	l := Live{Seconds: float64(tick) * sim.TickSeconds}
	from := max(0, tick-5*int(60/sim.TickSeconds))
	if p.Mode == Evacuation {
		from = 0 // everyone arrived at tick 0
	}
	var waitSum, loadSum float64
	var served, departures int
	for _, s := range p.Groups {
		l.Waiting += s.Waiting()
		for i := range s.Cars {
			l.Riding += len(s.Cars[i].Riders)
		}
		for _, ps := range s.Passengers {
			if ps.AlightTick != 0 {
				l.Delivered++
			}
		}
		l.Arrived += len(s.Passengers)
		m := metrics.Compute(s, metrics.Window{From: from, To: tick + 1})
		waitSum += m.AvgWait * float64(m.Served)
		served += m.Served
		loadSum += m.AvgLoad * float64(m.Departures)
		departures += m.Departures
		l.MaxWait = max(l.MaxWait, m.MaxWait)
		l.Interval = max(l.Interval, m.Interval)
		l.HC5 += m.HC5
	}
	if served > 0 {
		l.AvgWait = waitSum / float64(served)
	}
	if departures > 0 {
		l.AvgLoad = loadSum / float64(departures)
	}
	if p.Mode == Evacuation && l.Arrived > 0 {
		l.Evacuated = 100 * float64(l.Delivered) / float64(l.Arrived)
	}
	return l
}
