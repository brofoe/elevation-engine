package study

import (
	"fmt"
	"math"
	"sort"

	"elevatorsim/design"
	"elevatorsim/sim"
)

// Safety holds the safety scenarios simulated for one design (ADR-0007).
type Safety struct {
	OneCarOut  OneCarOut  `json:"oneCarOut"`
	FireRecall FireRecall `json:"fireRecall"`
	Evacuation Evacuation `json:"evacuation"` // evacuation dispatcher; what the checklist judges (ADR-0009)
	// EvacuationCollective is the same evacuation under ordinary collective
	// control, for comparison.
	EvacuationCollective Evacuation `json:"evacuationCollective"`
	// EvacuationFirefighters is the evacuation with FirefighterCars of the
	// group's cars taken by firefighters (Phase II) from the start, so
	// unavailable to occupants. Filled by EvacuateReserving; zero People
	// means it was not computed.
	FirefighterCars        int        `json:"firefighterCars"`
	EvacuationFirefighters Evacuation `json:"evacuationFirefighters"`
	// Zones breaks the scenarios down by zone in a zoned building (nil for
	// a single group). The fields above are then building-wide: the worst
	// zone with one car out, every car recalled, everyone evacuated.
	Zones []ZoneSafety `json:"zones,omitempty"`
}

// ZoneSafety is one zone's own scenarios.
type ZoneSafety struct {
	Name       string     `json:"name"`
	OneCarOut  OneCarOut  `json:"oneCarOut"`
	Evacuation Evacuation `json:"evacuation"` // this zone's occupants, upper floors first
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
}

// Evacuation is a full-building evacuation using the elevators: everyone
// above the lobby is ready at once and every car carries people down to the
// lobby under the named dispatcher.
type Evacuation struct {
	Dispatch   string  `json:"dispatch"` // "evacuation" (upper floors first) or "collective"
	People     int     `json:"people"`
	Cars       int     `json:"cars"`
	Minutes50  float64 `json:"minutes50"`  // half the occupants at the lobby
	Minutes90  float64 `json:"minutes90"`  // 90% at the lobby
	Minutes100 float64 `json:"minutes100"` // everyone at the lobby
	AvgWait    float64 `json:"avgWait"`    // s, landing wait for a car
	MaxWait    float64 `json:"maxWait"`    // s
	TopFloor   float64 `json:"topFloor"`   // min until everyone from the top floor is at the lobby
	Complete   bool    `json:"complete"`   // everyone evacuated within the time limit
}

// Limits on scenario length, so a broken design cannot run forever.
const (
	recallLimitMinutes = 30
	evacLimitMinutes   = 6 * 60
)

// SafetyScenarios simulates the safety scenarios for design r. The recall
// scenario uses o.Seeds seeds with the alarm after o.WarmupMinutes.
func SafetyScenarios(r design.Result, c design.Criteria, o Options) (Safety, error) {
	if o.Seeds < 1 || o.Minutes < 1 || o.WarmupMinutes < 0 || o.DrainMinutes < 0 {
		return Safety{}, fmt.Errorf("invalid options %+v", o)
	}
	cfg := SimConfig(r)
	if err := cfg.Validate(); err != nil {
		return Safety{}, err
	}
	out, err := OneCarOutCheck(r, c, o)
	if err != nil {
		return Safety{}, err
	}
	return Safety{
		OneCarOut:            out,
		FireRecall:           Recall(cfg, float64(r.Population)*c.MinHC5Percent/100, o),
		Evacuation:           Evacuate(cfg, r.Population, sim.Evacuation{}),
		EvacuationCollective: Evacuate(cfg, r.Population, sim.Collective{}),
	}, nil
}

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
// Phase I recall to the lobby, once per seed.
func Recall(cfg sim.Config, per5m float64, o Options) FireRecall {
	return summarizeRecall(recallRuns(cfg, per5m, o), o)
}

// recallRun is one seed of the recall scenario.
type recallRun struct {
	seconds        float64
	returned, left int
	complete       bool
}

func recallRuns(cfg sim.Config, per5m float64, o Options) []recallRun {
	return forSeeds(o.Seeds, func(i int) recallRun {
		c := cfg
		c.Seed = o.FirstSeed + uint64(i)
		s, err := sim.New(c)
		if err != nil {
			panic(err) // validated by the caller
		}
		perMinute := int(60 / sim.TickSeconds)
		if per5m > 0 {
			if err := s.SetTraffic(sim.UpPeak{PerSecond: per5m / 300}); err != nil {
				panic(err)
			}
		}
		for s.Tick < o.WarmupMinutes*perMinute {
			s.Step()
		}
		var rv recallRun
		rv.left = s.Waiting()
		for i := range s.Cars {
			rv.returned += len(s.Cars[i].Riders)
		}
		_ = s.SetTraffic(nil)
		if err := s.StartRecall(1); err != nil {
			panic(err)
		}
		alarm := s.Tick
		for !allRecalled(s) && s.Tick < alarm+recallLimitMinutes*perMinute {
			s.Step()
		}
		rv.complete = allRecalled(s)
		rv.seconds = float64(s.Tick-alarm) * sim.TickSeconds
		return rv
	})
}

// mergeRecall combines the zones' runs of the same seed: the building is
// recalled when its last car is.
func mergeRecall(zones [][]recallRun) []recallRun {
	out := make([]recallRun, len(zones[0]))
	for i := range out {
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

func summarizeRecall(runs []recallRun, o Options) FireRecall {
	fr := FireRecall{RecallFloor: 1, AlarmMinute: o.WarmupMinutes, Complete: true}
	secs := make([]float64, len(runs))
	returned := make([]float64, len(runs))
	left := make([]float64, len(runs))
	for i, rv := range runs {
		secs[i], returned[i], left[i] = rv.seconds, float64(rv.returned), float64(rv.left)
		fr.WorstRecalled = math.Max(fr.WorstRecalled, rv.seconds)
		fr.Complete = fr.Complete && rv.complete
	}
	fr.AllRecalled, fr.Returned, fr.LeftWaiting = meanCI(secs), meanCI(returned), meanCI(left)
	return fr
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
// discharge, every car in service, and nobody uses the stairs.
func Evacuate(cfg sim.Config, population int, d sim.Dispatcher) Evacuation {
	return summarizeEvacuation(d.Name(), []evacRun{runEvacuation(cfg, population, d)})
}

// evacRun is one group's evacuation: when each person reached the lobby.
type evacRun struct {
	floors, people, cars int
	alight               []float64 // min, for everyone delivered
	waits                []float64 // s, landing waits of everyone delivered
	topFloor             float64   // min until the top floor's last person is out
	complete             bool
}

func runEvacuation(cfg sim.Config, population int, d sim.Dispatcher) evacRun {
	s, err := EvacuationSim(cfg, population)
	if err != nil {
		panic(err) // validated by the caller
	}
	s.Dispatcher = d
	limit := evacLimitMinutes * int(60/sim.TickSeconds)
	for !s.Done() && s.Tick < limit {
		s.Step()
	}
	run := evacRun{floors: cfg.Floors, people: len(s.Passengers), cars: cfg.Cars, complete: s.Done()}
	for _, p := range s.Passengers {
		if p.AlightTick == 0 {
			continue
		}
		at := float64(p.AlightTick) * sim.TickSeconds / 60
		run.alight = append(run.alight, at)
		run.waits = append(run.waits, float64(p.BoardTick-p.ArriveTick)*sim.TickSeconds)
		if p.Origin == cfg.Floors {
			run.topFloor = math.Max(run.topFloor, at)
		}
	}
	return run
}

// summarizeEvacuation combines the evacuations of a building's groups,
// which run at the same time and independently (ADR-0011).
func summarizeEvacuation(dispatch string, runs []evacRun) Evacuation {
	ev := Evacuation{Dispatch: dispatch, Complete: true}
	var done []float64
	var waitSum float64
	top := 0
	for _, r := range runs {
		ev.People += r.people
		ev.Cars += r.cars
		ev.Complete = ev.Complete && r.complete
		done = append(done, r.alight...)
		for _, w := range r.waits {
			waitSum += w
			ev.MaxWait = math.Max(ev.MaxWait, w)
		}
		if r.floors > top { // the building's top floor is in the highest zone
			top, ev.TopFloor = r.floors, r.topFloor
		}
	}
	if len(done) == 0 {
		return ev
	}
	sort.Float64s(done)
	limit := float64(evacLimitMinutes)
	at := func(frac float64) float64 {
		k := int(math.Ceil(frac*float64(ev.People))) - 1
		if k >= len(done) {
			return limit // not reached
		}
		return done[max(k, 0)]
	}
	ev.Minutes50, ev.Minutes90, ev.Minutes100 = at(0.5), at(0.9), at(1)
	ev.AvgWait = waitSum / float64(len(done))
	return ev
}

// EvacuateReserving simulates the evacuation of design r with reserved of
// its cars taken by firefighters for the whole evacuation, under the
// evacuation dispatcher. This is the conservative case: in practice
// firefighters take the fire service cars some minutes after the alarm.
// With no car left for occupants the result is not Complete and its times
// are the scenario's limit.
func EvacuateReserving(r design.Result, reserved int) Evacuation {
	cfg := SimConfig(r)
	left := cfg.Cars - reserved
	if left < 1 {
		limit := float64(evacLimitMinutes)
		return Evacuation{Dispatch: sim.Evacuation{}.Name(), People: r.Population,
			Minutes50: limit, Minutes90: limit, Minutes100: limit, TopFloor: limit}
	}
	cfg.Cars = left
	return Evacuate(cfg, r.Population, sim.Evacuation{})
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
