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
	"slices"

	"github.com/brofoe/elevation-engine/compliance"
	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/energy"
	"github.com/brofoe/elevation-engine/metrics"
	"github.com/brofoe/elevation-engine/sim"
	"github.com/brofoe/elevation-engine/study"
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
	// Dispatch is the evacuation dispatcher: FireDispatch (the fire floor
	// and the floors nearest it first, with the fire service cars held for
	// firefighters, as the safety check judges it), EvacuationDispatch
	// (upper floors first, every car) or CollectiveDispatch. Empty means
	// collective, as in files saved before it existed, so they replay
	// unchanged.
	Dispatch string   `json:"dispatch,omitempty"`
	Actions  []Action `json:"actions,omitempty"`
}

// Evacuation dispatchers (Run.Dispatch).
const (
	FireDispatch       = "fire"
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
	Firefighter  = "firefighter"  // Phase II: firefighters take a recalled car to Floor
	ResetAlarm   = "resetAlarm"   // the fire alarm is reset: recall ends, cars return to service
	RestorePower = "restorePower" // normal power returns: cars return to service
)

// Action is one what-if, applied when the simulation is at Tick, before the
// next step.
type Action struct {
	Tick int    `json:"tick"`
	Kind string `json:"kind"`
	Car  int    `json:"car"` // car index; ignored for Recall, PowerLoss, ResetAlarm and RestorePower
	// Cars is, for PowerLoss, the cars of each group standby power runs at
	// once (0: no standby power), and for Recall, the fire service cars
	// firefighters take as each is recalled (ADR-0027), as the project had
	// them when recorded. Recalls saved before then have none.
	Cars int `json:"cars,omitempty"`
	// Floor is where firefighters ride under Phase II: the floor below the
	// fire, for Recall and Firefighter. 0 (files saved before ADR-0027)
	// means the car's top floor.
	Floor int `json:"floor,omitempty"`
	// IDs are, for Recall, which cars of their group the fire service cars
	// are (ADR-0033); none means the first Cars.
	IDs []int `json:"ids,omitempty"`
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
		Run:        Run{Mode: UpPeak, Seed: 1, DemandPercent: 100, Dispatch: FireDispatch},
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
	plan    design.Plan
	results []design.Result
	// Fire is the project's fire (ADR-0027): its floor and the fire service
	// cars firefighters take from the group serving the floor below it.
	Fire      study.Fire
	evacFire  bool       // the evacuation runs fire floor first with the fire cars held
	evac      study.Fire // the fire it started with
	taken     []bool     // fire service cars taken so far after a recall
	takeIDs   []int      // which cars of their group they are
	takeZone  int        // the group they come from
	takeFloor int        // where they go
	recall    *recallTrack
	power     *powerTrack
}

// recallTrack and powerTrack follow a live fire recall and power failure
// for the figures the run shows (Emergency): ticks are 0 until it happens.
type recallTrack struct {
	start, allBack, crewsUp int
}

type powerTrack struct {
	start, allOut, standbyCars int
	trapped                    int   // riders in the cars when the power failed
	out                        []int // per car with riders then: the tick they were out, -1 if it had none
}

// NewPlayer builds the simulation for f. Actions in f.Run are replayed as
// the simulation reaches their ticks.
func NewPlayer(f File) (*Player, error) {
	plan, err := f.Evaluate()
	if err != nil {
		return nil, err
	}
	if err := f.Compliance.Validate(); err != nil {
		return nil, err
	}
	p := &Player{Mode: f.Run.Mode, plan: plan, results: plan.Results()}
	p.standby, _ = compliance.StandbyCars(f.Compliance, plan)
	p.Fire = compliance.FireFor(f.Compliance, plan)
	fireZone := study.FireZone(p.results, p.Fire)
	if p.Mode == "" {
		p.Mode = UpPeak
	}
	if f.Run.DemandPercent < 0 {
		return nil, fmt.Errorf("demand must not be negative")
	}
	var d sim.Dispatcher
	switch f.Run.Dispatch {
	case FireDispatch:
		p.evacFire, p.evac = true, p.Fire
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
		case p.Mode == Evacuation && p.evacFire:
			var held []int
			if i == fireZone {
				held = p.Fire.CarIDs()
			}
			if s, err = study.FireEvacuationSim(cfg, z.Population, p.Fire.Floor, held); err != nil {
				return nil, err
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

// FireShown returns the fire floor while the run shows a fire: a recall
// that takes the fire service cars, or an evacuation fire floor first;
// else 0. staging is where the crews go (0 without a recall).
func (p *Player) FireShown() (fire, staging int) {
	if p.taken != nil {
		return p.Fire.Floor, p.takeFloor
	}
	if p.Mode == Evacuation && p.evacFire {
		return p.evac.Floor, 0
	}
	return 0, 0
}

// SetCompliance updates what later what-ifs read from the project: the
// fire floor and fire service cars of a recall, and the standby cars of a
// power loss. Actions already applied keep what they recorded, and an
// evacuation keeps the fire it started with, so replays stay exact.
func (p *Player) SetCompliance(c compliance.Project) error {
	if err := c.Validate(); err != nil {
		return err
	}
	p.standby, _ = compliance.StandbyCars(c, p.plan)
	p.Fire = compliance.FireFor(c, p.plan)
	return nil
}

// FireCars returns the cars (numbered across the zones) firefighters take
// after a recall, or hold in an evacuation fire floor first.
func (p *Player) FireCars() []int {
	zone, ids := study.FireZone(p.results, p.evac), p.evac.CarIDs()
	if p.taken != nil {
		zone, ids = p.takeZone, p.takeIDs
	} else if !(p.Mode == Evacuation && p.evacFire) {
		return nil
	}
	return p.across(zone, ids)
}

// FireServiceCars returns the project's fire service cars taken from the
// group (numbered across the zones), whatever is happening: the cars the
// run marks FS. None with separate fire service cars.
func (p *Player) FireServiceCars() []int {
	if p.Fire.Cars == 0 {
		return nil
	}
	return p.across(study.FireZone(p.results, p.Fire), p.Fire.CarIDs())
}

// across numbers zone's cars ids across the zones.
func (p *Player) across(zone int, ids []int) []int {
	first := 0
	for _, g := range p.Groups[:zone] {
		first += len(g.Cars)
	}
	var out []int
	for _, c := range ids {
		if c < len(p.Groups[zone].Cars) {
			out = append(out, first+c)
		}
	}
	return out
}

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
	case Recall, ResetAlarm, RestorePower:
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
		a.Car, a.Cars, a.Floor, a.IDs = 0, p.Fire.Cars, p.Fire.Staging(), slices.Clone(p.Fire.IDs)
	case Firefighter:
		if _, z, s := p.Car(car); s != nil && p.servesStaging(z) {
			a.Floor = p.Fire.Staging()
		}
	case PowerLoss:
		a.Car, a.Cars = 0, p.standby
	case ResetAlarm, RestorePower:
		a.Car = 0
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
		if a.Cars > 0 && a.Floor > 0 { // firefighters take the fire service cars as each is back
			p.takeFloor = a.Floor
			p.takeZone = study.FireZone(p.results, study.Fire{Floor: a.Floor + 1})
			ids := a.IDs
			if len(ids) == 0 {
				ids = study.FirstCars(a.Cars)
			}
			p.takeIDs = nil
			for _, c := range ids {
				if c < len(p.Groups[p.takeZone].Cars) {
					p.takeIDs = append(p.takeIDs, c)
				}
			}
			p.taken = make([]bool, len(p.takeIDs))
		}
		p.recall = &recallTrack{start: p.Tick()}
		p.applied = append(p.applied, a)
		return nil
	}
	if a.Kind == ResetAlarm {
		if p.RecallFloor() == 0 {
			return fmt.Errorf("no fire recall is active")
		}
		for _, s := range p.Groups {
			if err := s.EndRecall(); err != nil {
				return err
			}
		}
		p.taken, p.recall = nil, nil
		p.applied = append(p.applied, a)
		return nil
	}
	if a.Kind == RestorePower {
		if out, _ := p.PowerOut(); !out {
			return fmt.Errorf("the power is not out")
		}
		for _, s := range p.Groups {
			if err := s.RestorePower(); err != nil {
				return err
			}
		}
		p.power = nil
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
		pt := &powerTrack{start: p.Tick(), standbyCars: a.Cars}
		for i := range p.Cars() {
			c, _, _ := p.Car(i)
			pt.trapped += len(c.Riders)
			out := -1 // nobody aboard
			if len(c.Riders) > 0 {
				out = 0
			}
			pt.out = append(pt.out, out)
		}
		p.power = pt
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
		floor := a.Floor
		if floor == 0 {
			floor = s.Building.Floors
		}
		err = s.FirefighterService(car.ID, floor)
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

// servesStaging reports whether zone z serves the floor below the fire.
func (p *Player) servesStaging(z int) bool {
	cfg := p.Groups[z].Config
	f := p.Fire.Staging()
	return f == 1 || f >= max(2, cfg.LowestServed) && f <= cfg.Floors
}

// Step advances one tick, then applies any replayed actions now due and
// puts firefighters in the fire service cars that are back (ADR-0027).
func (p *Player) Step() {
	for _, s := range p.Groups {
		s.Step()
	}
	p.applyDue()
	if p.taken != nil {
		_, _ = study.TakeFireCars(p.Groups[p.takeZone], p.takeIDs, p.taken, p.takeFloor) // a car the user already sent is skipped
	}
	p.track()
}

// track notes when a recall and a power failure reach their milestones.
func (p *Player) track() {
	now := p.Tick()
	if r := p.recall; r != nil {
		if r.allBack == 0 && p.everyCar(func(c *sim.Car) bool { return c.Recalled || c.PhaseII != 0 || c.State == sim.Halted }) {
			r.allBack = now
		}
		if r.crewsUp == 0 && p.taken != nil && slices.Index(p.taken, false) < 0 {
			g := p.Groups[p.takeZone]
			up := true
			for _, c := range p.takeIDs {
				car := &g.Cars[c]
				up = up && car.PhaseII == p.takeFloor && car.Floor == p.takeFloor && car.State == sim.DoorsOpen
			}
			if up {
				r.crewsUp = now
			}
		}
	}
	if pt := p.power; pt != nil && pt.allOut == 0 {
		all := true
		for i, t := range pt.out {
			if t != 0 {
				continue
			}
			if c, _, _ := p.Car(i); c.Recalled && len(c.Riders) == 0 {
				pt.out[i] = now
			} else {
				all = false
			}
		}
		if all {
			pt.allOut = now
		}
	}
}

func (p *Player) everyCar(ok func(*sim.Car) bool) bool {
	for _, g := range p.Groups {
		for i := range g.Cars {
			if !ok(&g.Cars[i]) {
				return false
			}
		}
	}
	return true
}

// Emergency is what the live run shows about a fire recall or a power
// failure in progress (ADR-0032). Times are seconds from the alarm or the
// failure; a milestone not reached yet is 0.
type Emergency struct {
	// Fire recall.
	Recall       bool    `json:"recall"`
	RecallFor    float64 `json:"recallFor,omitempty"`  // s since the alarm
	AllBack      float64 `json:"allBack,omitempty"`    // every car that can return is recalled, or with firefighters
	AtLandings   int     `json:"atLandings,omitempty"` // people waiting at landings now: they must use the stairs
	CrewsUp      float64 `json:"crewsUp,omitempty"`    // every crew is at the floor below the fire
	StagingFloor int     `json:"stagingFloor,omitempty"`
	// Power failure.
	Power          bool    `json:"power"`
	PowerFor       float64 `json:"powerFor,omitempty"`       // s since the failure
	Trapped        int     `json:"trapped,omitempty"`        // people in the cars when it failed
	StillTrapped   int     `json:"stillTrapped,omitempty"`   // people in the cars now
	LongestTrapped float64 `json:"longestTrapped,omitempty"` // the longest anyone was, or still is, trapped
	AllOut         float64 `json:"allOut,omitempty"`         // everyone trapped is out
	StandbyCars    int     `json:"standbyCars,omitempty"`    // cars of each group standby power runs at once
}

// Emergency returns the figures of the recall and the power failure in
// progress, or nil when neither is.
func (p *Player) Emergency() *Emergency {
	if p.recall == nil && p.power == nil {
		return nil
	}
	now := p.Tick()
	secs := func(from, to int) float64 {
		if to == 0 {
			return 0
		}
		return float64(to-from) * sim.TickSeconds
	}
	e := &Emergency{}
	if r := p.recall; r != nil {
		e.Recall, e.RecallFor = true, secs(r.start, now)
		e.AllBack, e.CrewsUp = secs(r.start, r.allBack), secs(r.start, r.crewsUp)
		if p.taken != nil {
			e.StagingFloor = p.takeFloor
		}
		for _, g := range p.Groups {
			e.AtLandings += g.Waiting()
		}
	}
	if pt := p.power; pt != nil {
		e.Power, e.PowerFor = true, secs(pt.start, now)
		e.Trapped, e.StandbyCars = pt.trapped, pt.standbyCars
		e.AllOut = secs(pt.start, pt.allOut)
		for i, t := range pt.out {
			if t < 0 {
				continue
			}
			end := t
			if t == 0 {
				end = now
				c, _, _ := p.Car(i)
				e.StillTrapped += len(c.Riders)
			}
			e.LongestTrapped = max(e.LongestTrapped, secs(pt.start, end))
		}
	}
	return e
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
