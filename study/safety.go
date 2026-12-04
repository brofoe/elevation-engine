package study

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/sim"
)

// Safety holds the safety scenarios simulated for one design (ADR-0007,
// ADR-0026, ADR-0027).
type Safety struct {
	OneCarOut OneCarOut `json:"oneCarOut"`
	// Fire is the fire the recall and evacuation scenarios assume.
	Fire       Fire       `json:"fire"`
	FireRecall FireRecall `json:"fireRecall"`
	// Evacuation is the evacuation by elevator the checklist judges
	// (ADR-0027): the fire floor and the floors nearest it first, with the
	// fire service cars held for firefighters.
	Evacuation Evacuation `json:"evacuation"`
	// EvacuationAllCars is the same evacuation with every car carrying
	// occupants, for comparison: what holding the fire service cars costs.
	EvacuationAllCars Evacuation `json:"evacuationAllCars"`
	// EvacuationCollective is every car under ordinary collective control
	// with no fire floor, for comparison with the evacuation dispatcher.
	EvacuationCollective Evacuation `json:"evacuationCollective"`
	// PowerLoss is the power failure on standby power (ADR-0026), tried
	// with every number of cars standby power could run (ADR-0027). The
	// project's standby power picks one of them (PowerLoss.Select).
	PowerLoss PowerLoss `json:"powerLoss"`
	// Zones breaks the scenarios down by zone in a zoned building (nil for
	// a single group). The fields above are then building-wide: the worst
	// zone with one car out, every car recalled, everyone evacuated.
	Zones []ZoneSafety `json:"zones,omitempty"`
}

// Fire is the fire the fire scenarios assume (ADR-0027): the floor it is
// on, and how many fire service cars firefighters take. Crews ride to the
// floor below the fire (the staging floor) in the cars of the group that
// serves it, and those cars carry no occupants.
type Fire struct {
	Floor int `json:"floor"` // 2 or more
	Cars  int `json:"cars"`  // fire service cars taken from the group; 0 with separate fire service cars
	// IDs are which cars they are, as indices in the group serving the
	// floor below the fire: the architect's choice (ADR-0033), else nil for
	// the first Cars. The simulated scenarios don't depend on which of the
	// identical cars it is (so IDs are not part of the cache key); the live
	// run takes these ones.
	IDs []int `json:"-"`
}

// CarIDs returns the fire service cars' indices in their group: IDs, else
// the first Cars.
func (f Fire) CarIDs() []int {
	if len(f.IDs) > 0 {
		return f.IDs
	}
	return FirstCars(f.Cars)
}

// FirstCars returns the indices 0 to n-1.
func FirstCars(n int) []int {
	ids := make([]int, max(0, n))
	for i := range ids {
		ids[i] = i
	}
	return ids
}

// Staging returns the floor firefighters ride to: the one below the fire.
func (f Fire) Staging() int { return max(1, f.Floor-1) }

// ZoneSafety is one zone's own scenarios.
type ZoneSafety struct {
	Name       string     `json:"name"`
	OneCarOut  OneCarOut  `json:"oneCarOut"`
	Evacuation Evacuation `json:"evacuation"` // this zone's occupants, as in the building's evacuation
}

// OneCarOut is the redundancy check: the design with one car out of service
// (maintenance or breakdown), at the target demand.
type OneCarOut struct {
	Zone                 string   `json:"zone,omitempty"` // in a zoned building, the zone this describes (the worst)
	CarsInService        int      `json:"carsInService"`
	AnalyticalInterval   float64  `json:"analyticalInterval"`    // s; 0 when no car remains
	AnalyticalHC5Percent float64  `json:"analyticalHC5Percent"`  // % of population per 5 min
	Requirement          *Check   `json:"requirement,omitempty"` // simulated; nil when no car remains
	DeliveredPercent     float64  `json:"deliveredPercent"`      // simulated carried ÷ target demand × 100
	Pass                 bool     `json:"pass"`
	Failures             []string `json:"failures,omitempty"`
}

// FireRecall is Phase I emergency recall triggered during up-peak at the
// target demand: how long until every car is at the recall level, empty,
// with its doors open and available to firefighters.
type FireRecall struct {
	RecallFloor   int     `json:"recallFloor"`
	AlarmMinute   int     `json:"alarmMinute"`   // minutes of up-peak before the alarm
	AllRecalled   Stat    `json:"allRecalled"`   // s from alarm until the last car is recalled
	WorstRecalled float64 `json:"worstRecalled"` // s, slowest seed
	Returned      Stat    `json:"returned"`      // riders brought back to the recall level
	LeftWaiting   Stat    `json:"leftWaiting"`   // people at landings at the alarm; they must use the stairs
	Complete      bool    `json:"complete"`      // every car recalled within the time limit in every seed

	// Phase II (ADR-0026, ADR-0027): firefighters take the fire service
	// cars (of the group serving the staging floor, or the separate fire
	// service cars) as each is recalled, and ride them to the floor below
	// the fire. Their own response time to the building is not included.
	FireCars        int     `json:"fireCars"`        // cars firefighters take
	StagingFloor    int     `json:"stagingFloor"`    // the floor below the fire
	FireCarsReady   Stat    `json:"fireCarsReady"`   // s from the alarm until the last of them is at the recall level, empty, doors open
	CrewsUp         Stat    `json:"crewsUp"`         // s from the alarm until every crew is at the staging floor, doors open
	WorstCrewsUp    float64 `json:"worstCrewsUp"`    // s, slowest seed
	PhaseIIRide     float64 `json:"phaseIIRide"`     // s, CrewsUp minus FireCarsReady (means): the ride up
	PhaseIIComplete bool    `json:"phaseIIComplete"` // every crew reached the staging floor within the time limit in every seed
	SeparateFireCar bool    `json:"separateFireCar,omitempty"`
}

// Evacuation is a full-building evacuation using the elevators: everyone
// above the lobby is ready at once and the cars carry people down to the
// lobby under the named dispatcher.
type Evacuation struct {
	Dispatch  string `json:"dispatch"` // "evacuation" (fire floor first) or "collective"
	People    int    `json:"people"`
	Cars      int    `json:"cars"`           // cars carrying occupants
	Held      int    `json:"held,omitempty"` // cars held for firefighters, carrying nobody
	FireFloor int    `json:"fireFloor,omitempty"`

	Minutes50    float64 `json:"minutes50"`              // half the occupants at the lobby
	Minutes90    float64 `json:"minutes90"`              // 90% at the lobby
	Minutes100   float64 `json:"minutes100"`             // everyone at the lobby
	AvgWait      float64 `json:"avgWait"`                // s, landing wait for a car
	MaxWait      float64 `json:"maxWait"`                // s
	TopFloor     float64 `json:"topFloor"`               // min until everyone from the top floor is at the lobby
	FireFloorOut float64 `json:"fireFloorOut,omitempty"` // min until everyone from the fire floor is at the lobby
	// Curve holds the minutes until each further 5% of the occupants is at
	// the lobby: 5%, 10%, ... 100% (20 values; the time limit where never).
	Curve    []float64 `json:"curve"`
	Complete bool      `json:"complete"` // everyone evacuated within the time limit
}

// Limits on scenario length, so a broken design cannot run forever.
const (
	recallLimitMinutes = 30
	evacLimitMinutes   = 6 * 60
)

// OneCarOutCheck evaluates design r with one fewer car, analytically and by
// simulation at the demand c requires.
func OneCarOutCheck(r design.Result, c design.Criteria, o Options) (OneCarOut, error) {
	out := OneCarOut{CarsInService: r.Cars - 1}
	if out.CarsInService == 0 {
		out.Failures = []string{"the only car is out of service: the building has no elevator service"}
		return out, nil
	}
	in := r.Inputs
	in.Cars = out.CarsInService
	reduced, err := design.UpPeak(in)
	if err != nil {
		return OneCarOut{}, err
	}
	out.AnalyticalInterval, out.AnalyticalHC5Percent = reduced.Interval, reduced.HC5Percent

	cfg := SimConfig(reduced)
	ch := requirementCheck(cfg, r.Population, c, o)
	out.Requirement = &ch
	out.DeliveredPercent = 100 * ch.HC5.Mean / ch.ArrivalsPer5m
	if !ch.IntervalOK(c) {
		out.Failures = append(out.Failures,
			fmt.Sprintf("interval %.1f s exceeds %.0f s", ch.Interval.Mean, c.MaxInterval))
	}
	if !ch.DeliveredOK() {
		out.Failures = append(out.Failures,
			fmt.Sprintf("carries %.0f of the %.0f people arriving per 5 minutes; the lobby queue grows",
				ch.HC5.Mean, ch.ArrivalsPer5m))
	}
	out.Pass = len(out.Failures) == 0
	return out, nil
}

// Recall runs up-peak at per5m arrivals for o.WarmupMinutes, then starts
// Phase I recall to the lobby, once per seed; firefighters take the first
// fireCars cars as they are recalled and ride them to staging.
func Recall(cfg sim.Config, per5m float64, o Options, staging, fireCars int) FireRecall {
	return summarizeRecall(recallRuns(cfg, per5m, o, staging, fireCars), o, staging, min(fireCars, cfg.Cars))
}

// recallRun is one seed of the recall scenario.
type recallRun struct {
	seconds        float64
	returned, left int
	complete       bool
	// Phase II: s from the alarm until the last fire service car is
	// recalled and taken, and until the last crew is at the staging floor.
	fireReady, crewsUp float64
	fireDone           bool
}

const perMinute = int(60 / sim.TickSeconds)

// warmUp runs seed i of cfg at per5m up-peak arrivals for o.WarmupMinutes,
// the moment the recall and power loss scenarios strike.
func warmUp(cfg sim.Config, per5m float64, o Options, i int) *sim.Simulation {
	cfg.Seed = o.FirstSeed + uint64(i)
	s, err := sim.New(cfg)
	if err != nil {
		panic(err) // validated by the caller
	}
	if per5m > 0 {
		if err := s.SetTraffic(sim.UpPeak{PerSecond: per5m / 300}); err != nil {
			panic(err)
		}
	}
	for s.Tick < o.WarmupMinutes*perMinute {
		s.Step()
	}
	return s
}

// recallRuns simulates the recall once per seed. Cars 1 to fireCars are
// the fire service cars: firefighters take each as soon as it is recalled
// and ride it to staging.
func recallRuns(cfg sim.Config, per5m float64, o Options, staging, fireCars int) []recallRun {
	return forSeeds(o.Seeds, func(i int) recallRun {
		s := warmUp(cfg, per5m, o, i)
		var rv recallRun
		rv.left = s.Waiting()
		for i := range s.Cars {
			rv.returned += len(s.Cars[i].Riders)
		}
		_ = s.SetTraffic(nil)
		if err := s.StartRecall(1); err != nil {
			panic(err)
		}
		k := min(fireCars, len(s.Cars))
		alarm := s.Tick
		limit := alarm + recallLimitMinutes*perMinute
		recalled := make([]int, len(s.Cars)) // tick each car first reached the recall level
		taken, arrived := make([]bool, k), make([]bool, k)
		count, seen, ready, crews, up := 0, len(s.Events), 0, 0, 0
		for s.Tick < limit {
			for ; seen < len(s.Events); seen++ {
				if e := s.Events[seen]; e.Kind == sim.Recalled && recalled[e.Car] == 0 {
					recalled[e.Car] = e.Tick
					count++
				}
			}
			for c := range k {
				car := &s.Cars[c]
				if taken[c] && !arrived[c] && car.PhaseII == staging && car.Floor == staging && car.State == sim.DoorsOpen {
					arrived[c], crews, up = true, crews+1, s.Tick
				}
			}
			if n, err := TakeFireCars(s, FirstCars(k), taken, staging); err != nil {
				panic(err)
			} else if n > 0 {
				ready = s.Tick
			}
			if count == len(s.Cars) && crews == k {
				break
			}
			s.Step()
		}
		rv.complete = count == len(s.Cars)
		last := s.Tick
		if rv.complete {
			last = slices.Max(recalled)
		}
		rv.seconds = float64(last-alarm) * sim.TickSeconds
		end := float64(limit-alarm) * sim.TickSeconds
		rv.fireReady, rv.crewsUp, rv.fireDone = end, end, k > 0 && crews == k
		if k > 0 && slices.Index(taken, false) < 0 {
			rv.fireReady = float64(ready-alarm) * sim.TickSeconds
		}
		if rv.fireDone {
			rv.crewsUp = float64(up-alarm) * sim.TickSeconds
		}
		return rv
	})
}

// mergeRecall combines the zones' runs of the same seed: the building is
// recalled when its last car is. Firefighters use the cars of zone fire,
// the one serving the staging floor.
func mergeRecall(zones [][]recallRun, fire int) []recallRun {
	out := make([]recallRun, len(zones[0]))
	for i := range out {
		f := zones[fire][i]
		out[i].fireReady, out[i].crewsUp, out[i].fireDone = f.fireReady, f.crewsUp, f.fireDone
		out[i].complete = true
		for _, z := range zones {
			out[i].seconds = math.Max(out[i].seconds, z[i].seconds)
			out[i].returned += z[i].returned
			out[i].left += z[i].left
			out[i].complete = out[i].complete && z[i].complete
		}
	}
	return out
}

func summarizeRecall(runs []recallRun, o Options, staging, fireCars int) FireRecall {
	fr := FireRecall{RecallFloor: 1, AlarmMinute: o.WarmupMinutes, Complete: true,
		FireCars: fireCars, StagingFloor: staging, PhaseIIComplete: fireCars > 0}
	secs := make([]float64, len(runs))
	returned := make([]float64, len(runs))
	left := make([]float64, len(runs))
	ready := make([]float64, len(runs))
	up := make([]float64, len(runs))
	for i, rv := range runs {
		secs[i], returned[i], left[i] = rv.seconds, float64(rv.returned), float64(rv.left)
		ready[i], up[i] = rv.fireReady, rv.crewsUp
		fr.WorstRecalled = math.Max(fr.WorstRecalled, rv.seconds)
		fr.WorstCrewsUp = math.Max(fr.WorstCrewsUp, rv.crewsUp)
		fr.Complete = fr.Complete && rv.complete
		fr.PhaseIIComplete = fr.PhaseIIComplete && rv.fireDone
	}
	fr.AllRecalled, fr.Returned, fr.LeftWaiting = meanCI(secs), meanCI(returned), meanCI(left)
	if fireCars > 0 {
		fr.FireCarsReady, fr.CrewsUp = meanCI(ready), meanCI(up)
		fr.PhaseIIRide = fr.CrewsUp.Mean - fr.FireCarsReady.Mean
	} else {
		fr.WorstCrewsUp = 0
	}
	return fr
}

// FireCarService is Phase I and II for a separate fire service car, alone
// in its hoistway and idle at the lobby when the alarm sounds: it opens at
// the recall level, then firefighters ride it to floor. It has no
// randomness, so one run is exact for the model.
func FireCarService(cfg sim.Config, floor int) (ready, up float64, err error) {
	cfg.Cars = 1
	s, err := sim.New(cfg)
	if err != nil {
		return 0, 0, err
	}
	if err := s.StartRecall(1); err != nil {
		return 0, 0, err
	}
	limit := recallLimitMinutes * perMinute
	car := &s.Cars[0]
	for !(car.Recalled && car.State == sim.DoorsOpen) && s.Tick < limit {
		s.Step()
	}
	ready = float64(s.Tick) * sim.TickSeconds
	if !car.Recalled {
		return ready, ready, nil
	}
	if err := s.FirefighterService(0, floor); err != nil {
		return 0, 0, err
	}
	for s.Tick < limit {
		s.Step()
		if car.Floor == floor && car.State == sim.DoorsOpen {
			break
		}
	}
	return ready, float64(s.Tick) * sim.TickSeconds, nil
}

func allRecalled(s *sim.Simulation) bool {
	for i := range s.Cars {
		if !s.Cars[i].Recalled {
			return false
		}
	}
	return true
}

// Evacuate places population people evenly on the floors the group serves
// above the lobby, all ready at once, and simulates every car taking them
// down to the lobby under dispatcher d. No randomness is involved, so one
// run is exact for the model.
//
// Simplifications (ADR-0007): no pre-movement time, unlimited lobby
// discharge, and nobody uses the stairs.
func Evacuate(cfg sim.Config, population int, d sim.Dispatcher) Evacuation {
	fire := 0
	if e, ok := d.(sim.Evacuation); ok {
		fire = e.FireFloor
	}
	s, err := EvacuationSim(cfg, population)
	if err != nil {
		panic(err) // validated by the caller
	}
	s.Dispatcher = d
	return summarizeEvacuation(d.Name(), []evacRun{runEvacuation(s, cfg, fire, 0)}, fire)
}

// FireEvacuationSim returns a group's evacuation (EvacuationSim) with the
// fire floor and the floors nearest it first, and the fire service cars
// (held, car indices) held for firefighters: out of service at the lobby,
// carrying nobody (ADR-0027). The live evacuation runs the same one.
func FireEvacuationSim(cfg sim.Config, population, fireFloor int, held []int) (*sim.Simulation, error) {
	s, err := EvacuationSim(cfg, population)
	if err != nil {
		return nil, err
	}
	s.Dispatcher = sim.Evacuation{FireFloor: fireFloor}
	for _, c := range held {
		if c >= len(s.Cars) {
			continue
		}
		if err := s.SetOutOfService(c, true); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// TakeFireCars puts firefighters in each fire service car of s (ids, car
// indices) once it is recalled and open at the recall level, and sends it
// nonstop to floor under Phase II (ADR-0027). taken marks the cars already
// taken, parallel to ids; it returns how many it took now. The live fire
// recall uses it too.
func TakeFireCars(s *sim.Simulation, ids []int, taken []bool, floor int) (int, error) {
	n := 0
	for k, c := range ids {
		car := &s.Cars[c]
		if !taken[k] && car.Recalled && car.PhaseII == 0 && car.State == sim.DoorsOpen {
			if err := s.FirefighterService(c, floor); err != nil {
				return n, err
			}
			taken[k] = true
			n++
		}
	}
	return n, nil
}

// evacRun is one group's evacuation: when each person reached the lobby.
type evacRun struct {
	floors, people, cars, held int
	alight                     []float64 // min, for everyone delivered
	waits                      []float64 // s, landing waits of everyone delivered
	topFloor                   float64   // min until the top floor's last person is out
	fireOut                    float64   // min until the fire floor's last person is out
	hasFire                    bool      // the group serves the fire floor
	complete                   bool
}

// runEvacuation runs evacuation s of a group with configuration cfg, held
// of its cars held for firefighters, until everyone is out or the limit.
func runEvacuation(s *sim.Simulation, cfg sim.Config, fireFloor, held int) evacRun {
	limit := evacLimitMinutes * int(60/sim.TickSeconds)
	for !s.Done() && s.Tick < limit {
		s.Step()
	}
	run := evacRun{floors: cfg.Floors, people: len(s.Passengers), cars: cfg.Cars - held, held: held, complete: s.Done(),
		hasFire: fireFloor > 1 && serves(cfg, fireFloor)}
	if run.hasFire && !run.complete {
		run.fireOut = evacLimitMinutes
	}
	for _, p := range s.Passengers {
		if p.AlightTick == 0 {
			if p.Origin == cfg.Floors {
				run.topFloor = evacLimitMinutes
			}
			continue
		}
		at := float64(p.AlightTick) * sim.TickSeconds / 60
		run.alight = append(run.alight, at)
		run.waits = append(run.waits, float64(p.BoardTick-p.ArriveTick)*sim.TickSeconds)
		if p.Origin == cfg.Floors {
			run.topFloor = math.Max(run.topFloor, at)
		}
		if run.hasFire && p.Origin == fireFloor {
			run.fireOut = math.Max(run.fireOut, at)
		}
	}
	return run
}

// serves reports whether a group with configuration cfg serves floor f.
func serves(cfg sim.Config, f int) bool {
	return f == 1 || f >= max(2, cfg.LowestServed) && f <= cfg.Floors
}

// summarizeEvacuation combines the evacuations of a building's groups,
// which run at the same time and independently (ADR-0011).
func summarizeEvacuation(dispatch string, runs []evacRun, fireFloor int) Evacuation {
	ev := Evacuation{Dispatch: dispatch, FireFloor: fireFloor, Complete: true}
	var done []float64
	var waitSum float64
	top := 0
	for _, r := range runs {
		ev.People += r.people
		ev.Cars += r.cars
		ev.Held += r.held
		ev.Complete = ev.Complete && r.complete
		done = append(done, r.alight...)
		for _, w := range r.waits {
			waitSum += w
			ev.MaxWait = math.Max(ev.MaxWait, w)
		}
		if r.floors > top { // the building's top floor is in the highest zone
			top, ev.TopFloor = r.floors, r.topFloor
		}
		if r.hasFire {
			ev.FireFloorOut = r.fireOut
		}
	}
	limit := float64(evacLimitMinutes)
	if len(done) == 0 {
		ev.Minutes50, ev.Minutes90, ev.Minutes100, ev.TopFloor = limit, limit, limit, limit
		ev.Curve = slices.Repeat([]float64{limit}, 20)
		if fireFloor > 0 {
			ev.FireFloorOut = limit
		}
		return ev
	}
	sort.Float64s(done)
	at := func(frac float64) float64 {
		k := int(math.Ceil(frac*float64(ev.People)-1e-9)) - 1
		if k >= len(done) {
			return limit // not reached
		}
		return done[max(k, 0)]
	}
	ev.Minutes50, ev.Minutes90, ev.Minutes100 = at(0.5), at(0.9), at(1)
	ev.Curve = make([]float64, 20)
	for i := range ev.Curve {
		ev.Curve[i] = at(float64(i+1) / 20)
	}
	ev.AvgWait = waitSum / float64(len(done))
	return ev
}

// FireZone returns the index of the zone whose cars firefighters take: the
// one serving the floor below the fire, or the fire floor itself when that
// is the lobby. With one group it is 0.
func FireZone(zones []design.Result, fire Fire) int {
	f := fire.Staging()
	if f == 1 {
		f = fire.Floor
	}
	for i := len(zones) - 1; i >= 0; i-- {
		if serves(SimConfig(zones[i]), f) {
			return i
		}
	}
	return len(zones) - 1
}

// EvacuatePlan simulates everyone in the building evacuating by elevator
// at once (ADR-0027), every zone at the same time, the fire floor and the
// floors nearest it first. Each group runs at most cars of its cars (0: all
// of them), and the group firefighters use (FireZone) holds held of those
// for them, carrying nobody. A zone left with no car does not finish.
func EvacuatePlan(zones []design.Result, fire Fire, held, cars int) Evacuation {
	return summarizeEvacuation(sim.Evacuation{}.Name(), planRuns(zones, fire, held, cars), fire.Floor)
}

func planRuns(zones []design.Result, fire Fire, held, cars int) []evacRun {
	fz := FireZone(zones, fire)
	runs := make([]evacRun, len(zones))
	for i, r := range zones {
		cfg := SimConfig(r)
		n := cfg.Cars
		if cars > 0 {
			n = min(n, cars)
		}
		h := 0
		if i == fz {
			h = min(held, n)
		}
		if n-h < 1 {
			runs[i] = strandedRun(cfg, r.Population, h, fire.Floor)
			continue
		}
		cfg.Cars = n
		s, err := FireEvacuationSim(cfg, r.Population, fire.Floor, FirstCars(h))
		if err != nil {
			panic(err) // validated by the caller
		}
		runs[i] = runEvacuation(s, cfg, fire.Floor, h)
	}
	return runs
}

// EvacuationSim returns a simulation with population people spread evenly
// over the floors the group serves above the lobby (the remainder on the
// top floors), all waiting to go down to it.
func EvacuationSim(cfg sim.Config, population int) (*sim.Simulation, error) {
	s, err := sim.New(cfg)
	if err != nil {
		return nil, err
	}
	low := max(2, cfg.LowestServed)
	above := cfg.Floors - low + 1
	for f := low; f <= cfg.Floors; f++ {
		n := population / above
		if f > cfg.Floors-population%above { // remainder goes to the top floors
			n++
		}
		for range n {
			if err := s.AddPassenger(f, 1); err != nil {
				return nil, err
			}
		}
	}
	return s, nil
}
