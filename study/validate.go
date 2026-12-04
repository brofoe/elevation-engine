// Package study runs experiments made of many simulations: validating an
// analytical design by Monte Carlo simulation over many seeds, run in
// parallel. Results are gathered by seed index, so output does not depend
// on goroutine scheduling.
package study

import (
	"fmt"
	"math"
	"runtime"
	"sync"

	"github.com/brofoe/elevation-engine/design"
	"github.com/brofoe/elevation-engine/metrics"
	"github.com/brofoe/elevation-engine/sim"
)

// Options control a validation run.
type Options struct {
	Seeds         int    // independent runs per check
	FirstSeed     uint64 // runs use FirstSeed, FirstSeed+1, ...
	WarmupMinutes int    // simulated before measuring, so queues settle
	Minutes       int    // measured period
	DrainMinutes  int    // after arrivals stop, time allowed to deliver everyone
}

// DefaultOptions returns 20 seeds of one measured hour after a 10-minute
// warm-up.
func DefaultOptions() Options {
	return Options{Seeds: 20, FirstSeed: 1, WarmupMinutes: 10, Minutes: 60, DrainMinutes: 30}
}

// Stat is a mean with an approximate 95% confidence interval half-width
// (1.96 standard errors, normal approximation).
type Stat struct {
	Mean float64 `json:"mean"`
	CI95 float64 `json:"ci95"`
}

// Check is the outcome of one demand level.
type Check struct {
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	ArrivalsPer5m float64 `json:"arrivalsPer5m"`
	AvgWait       Stat    `json:"avgWait"`
	P95Wait       Stat    `json:"p95Wait"`
	AvgRide       Stat    `json:"avgRide"`
	AvgTravel     Stat    `json:"avgTravel"` // wait plus ride
	// Energy per passenger delivered (Wh): drawn by the drives, and what
	// regenerative drives would return (ADR-0025).
	WhPerPassenger       Stat              `json:"whPerPassenger"`
	ReturnWhPerPassenger Stat              `json:"returnWhPerPassenger"`
	Interval             Stat              `json:"interval"`
	RTT                  Stat              `json:"rtt"`
	AvgLoad              Stat              `json:"avgLoad"`
	HC5                  Stat              `json:"hc5"`
	Unserved             Stat              `json:"unserved"`
	Runs                 []metrics.Metrics `json:"runs"`
}

// Validation compares a design's analytical predictions with simulation.
type Validation struct {
	Design      design.Result   `json:"design"`
	Criteria    design.Criteria `json:"criteria"`
	Options     Options         `json:"options"`
	Capacity    Check           `json:"capacity"`    // arrivals at the design's calculated capacity
	Requirement Check           `json:"requirement"` // arrivals at the target demand
	// Traffic is the design under each two-way profile
	// (design.Profiles), for wait, travel time and throughput beyond the
	// up-peak it is sized for.
	Traffic []TrafficCheck `json:"traffic"`
}

// TrafficCheck is the design under one two-way traffic profile.
type TrafficCheck struct {
	Profile design.Profile `json:"profile"`
	Check   Check          `json:"check"`
}

// SimConfig builds the simulation configuration matching design r.
func SimConfig(r design.Result) sim.Config {
	ticks := func(s float64) int { return int(math.Round(s / sim.TickSeconds)) }
	cfg := sim.DefaultConfig()
	cfg.Floors = r.Floors
	cfg.LowestServed = r.LowestServed
	cfg.FloorHeight = r.FloorHeight
	cfg.Cars = r.Cars
	cfg.CarCapacity = r.Persons
	cfg.RatedLoadKg = r.RatedLoadKg
	cfg.Motion = sim.MotionLimits{MaxSpeed: r.Speed, MaxAccel: r.MaxAccel, MaxJerk: r.MaxJerk}
	cfg.DoorOpenTicks = ticks(r.DoorOpen)
	cfg.DoorCloseTicks = ticks(r.DoorClose)
	cfg.StartDelayTicks = ticks(r.StartDelay)
	cfg.TransferTicks = ticks(r.TransferTime)
	return cfg
}

// Validate simulates design r at two demand levels: its own calculated
// handling capacity (the like-for-like comparison with the formulas), and
// the demand implied by c.
func Validate(r design.Result, c design.Criteria, o Options) (Validation, error) {
	if o.Seeds < 1 || o.Minutes < 1 || o.WarmupMinutes < 0 || o.DrainMinutes < 0 {
		return Validation{}, fmt.Errorf("invalid options %+v", o)
	}
	cfg := SimConfig(r)
	if err := cfg.Validate(); err != nil {
		return Validation{}, err
	}
	v := Validation{Design: r, Criteria: c, Options: o, Traffic: []TrafficCheck{}}
	v.Capacity = runCheck("capacity",
		"arrivals at the design's calculated handling capacity", cfg, r.HC5, upPeak, o)
	v.Requirement = requirementCheck(cfg, r.Population, c, o)
	for _, p := range design.Profiles() {
		mix := func(perSecond float64) sim.Traffic {
			return sim.TwoWay{PerSecond: perSecond, Incoming: p.Incoming, Outgoing: p.Outgoing}
		}
		per5m := p.Per5Min(r.Population, c)
		v.Traffic = append(v.Traffic, TrafficCheck{Profile: p, Check: runCheck(p.ID,
			fmt.Sprintf("%s: %s, %.0f people per 5 minutes", p.Name, p.Mix(), per5m), cfg, per5m, mix, o)})
	}
	return v, nil
}

// upPeak is the traffic of the sizing checks.
func upPeak(perSecond float64) sim.Traffic { return sim.UpPeak{PerSecond: perSecond} }

// requirementCheck simulates arrivals at the demand the criteria require.
func requirementCheck(cfg sim.Config, population int, c design.Criteria, o Options) Check {
	return runCheck("requirement",
		fmt.Sprintf("arrivals at the target, %.0f%% of %d people per 5 minutes", c.MinHC5Percent, population),
		cfg, float64(population)*c.MinHC5Percent/100, upPeak, o)
}

// IntervalOK reports whether the simulated interval meets the target.
func (ch Check) IntervalOK(c design.Criteria) bool { return ch.Interval.Mean <= c.MaxInterval }

// DeliveredOK reports whether the simulated group keeps up with the demand:
// at least 98% of arrivals carried per 5 minutes, and no lasting queue.
func (ch Check) DeliveredOK() bool {
	return ch.HC5.Mean >= 0.98*ch.ArrivalsPer5m && ch.Unserved.Mean < 1
}

// forSeeds runs f for seed indexes 0..n-1 on a goroutine pool and returns
// the results by index, so output never depends on scheduling.
func forSeeds[T any](n int, f func(i int) T) []T {
	out := make([]T, n)
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < runtime.GOMAXPROCS(0); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				out[i] = f(i)
			}
		}()
	}
	for i := range out {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return out
}

// runCheck simulates o.Seeds runs of the traffic made by traffic at per5m
// arrivals per 5 minutes.
func runCheck(name, desc string, cfg sim.Config, per5m float64, traffic func(perSecond float64) sim.Traffic, o Options) Check {
	runs := forSeeds(o.Seeds, func(i int) metrics.Metrics {
		c := cfg
		c.Seed = o.FirstSeed + uint64(i)
		return simulate(c, traffic(per5m/300), o)
	})

	stat := func(f func(metrics.Metrics) float64) Stat {
		xs := make([]float64, len(runs))
		for i, m := range runs {
			xs[i] = f(m)
		}
		return meanCI(xs)
	}
	return Check{
		Name: name, Description: desc, ArrivalsPer5m: per5m, Runs: runs,
		AvgWait:   stat(func(m metrics.Metrics) float64 { return m.AvgWait }),
		P95Wait:   stat(func(m metrics.Metrics) float64 { return m.P95Wait }),
		AvgRide:   stat(func(m metrics.Metrics) float64 { return m.AvgRide }),
		AvgTravel: stat(func(m metrics.Metrics) float64 { return m.AvgTravel }),
		Interval:  stat(func(m metrics.Metrics) float64 { return m.Interval }),
		RTT:       stat(func(m metrics.Metrics) float64 { return m.RTT }),
		AvgLoad:   stat(func(m metrics.Metrics) float64 { return m.AvgLoad }),
		HC5:       stat(func(m metrics.Metrics) float64 { return m.HC5 }),
		Unserved:  stat(func(m metrics.Metrics) float64 { return float64(m.Unserved) }),

		WhPerPassenger:       stat(func(m metrics.Metrics) float64 { return m.WhPerPassenger }),
		ReturnWhPerPassenger: stat(func(m metrics.Metrics) float64 { return m.ReturnWhPerPassenger }),
	}
}

// simulate runs one seed of traffic t and measures it.
func simulate(cfg sim.Config, t sim.Traffic, o Options) metrics.Metrics {
	s, err := sim.New(cfg)
	if err != nil {
		panic(err) // cfg was validated by the caller
	}
	if err := s.SetTraffic(t); err != nil {
		panic(err)
	}
	perMinute := int(60 / sim.TickSeconds)
	from := o.WarmupMinutes * perMinute
	to := from + o.Minutes*perMinute
	for s.Tick < to {
		s.Step()
	}
	// Stop arrivals and let the system finish serving people who arrived in
	// the window, so their waits are counted rather than dropped.
	_ = s.SetTraffic(nil)
	for limit := to + o.DrainMinutes*perMinute; !s.Done() && s.Tick < limit; {
		s.Step()
	}
	return metrics.Compute(s, metrics.Window{From: from, To: to})
}

func meanCI(xs []float64) Stat {
	n := float64(len(xs))
	var sum float64
	for _, x := range xs {
		sum += x
	}
	m := sum / n
	if len(xs) < 2 {
		return Stat{Mean: m}
	}
	var ss float64
	for _, x := range xs {
		ss += (x - m) * (x - m)
	}
	sd := math.Sqrt(ss / (n - 1))
	return Stat{Mean: m, CI95: 1.96 * sd / math.Sqrt(n)}
}
