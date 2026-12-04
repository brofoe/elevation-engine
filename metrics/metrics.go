// Package metrics measures a finished simulation run from its passengers and
// event log, using the same definitions as the analytical sizing so the two
// can be compared.
package metrics

import (
	"math"
	"sort"

	"github.com/brofoe/elevation-engine/energy"
	"github.com/brofoe/elevation-engine/sim"
)

// Window is the measured part of a run, in ticks: [From, To). Passengers
// count if they arrived inside it; car departures and deliveries count if
// they happened inside it. A warm-up before From lets queues settle.
type Window struct {
	From, To int
}

func (w Window) contains(tick int) bool { return tick >= w.From && tick < w.To }

func (w Window) seconds() float64 { return float64(w.To-w.From) * sim.TickSeconds }

// Metrics summarize one run. Times are in seconds.
type Metrics struct {
	Arrived  int `json:"arrived"`  // passengers who arrived in the window
	Served   int `json:"served"`   // of those, delivered by the end of the run
	Unserved int `json:"unserved"` // of those, still waiting or riding

	AvgWait float64 `json:"avgWait"` // arrival to boarding, served passengers
	P95Wait float64 `json:"p95Wait"`
	MaxWait float64 `json:"maxWait"`
	AvgRide float64 `json:"avgRide"` // boarding to alighting
	// AvgTravel is arrival at the landing to alighting at the destination:
	// the wait plus the ride, the passenger's whole journey.
	AvgTravel float64 `json:"avgTravel"`

	// Lobby departures with passengers aboard, in the window.
	Departures int     `json:"departures"`
	Interval   float64 `json:"interval"` // mean time between departures, any car
	RTT        float64 `json:"rtt"`      // mean time between one car's departures
	AvgLoad    float64 `json:"avgLoad"`  // mean persons aboard at departure

	HC5 float64 `json:"hc5"` // passengers delivered per 5 minutes

	// Energy of every car trip that left in the window, loaded or empty
	// (energy.DefaultModel, ADR-0025): drawn by the drives, and what
	// regenerative drives would return. Per passenger is per passenger
	// delivered in the window.
	EnergyWh             float64 `json:"energyWh"`
	ReturnWh             float64 `json:"returnWh"`
	WhPerPassenger       float64 `json:"whPerPassenger"`
	ReturnWhPerPassenger float64 `json:"returnWhPerPassenger"`
}

// Compute measures s over w.
func Compute(s *sim.Simulation, w Window) Metrics {
	var m Metrics
	var waits []float64
	var rideSum, travelSum float64
	for _, p := range s.Passengers {
		if !w.contains(p.ArriveTick) {
			continue
		}
		m.Arrived++
		if p.AlightTick == 0 {
			m.Unserved++
			continue
		}
		m.Served++
		waits = append(waits, seconds(p.BoardTick-p.ArriveTick))
		rideSum += seconds(p.AlightTick - p.BoardTick)
		travelSum += seconds(p.AlightTick - p.ArriveTick)
	}
	if m.Served > 0 {
		sort.Float64s(waits)
		m.AvgWait = mean(waits)
		m.P95Wait = waits[int(math.Ceil(0.95*float64(len(waits))))-1]
		m.MaxWait = waits[len(waits)-1]
		m.AvgRide = rideSum / float64(m.Served)
		m.AvgTravel = travelSum / float64(m.Served)
	}

	var lastAny = -1
	lastByCar := map[int]int{}
	var gaps, rtts []float64
	var loadSum, delivered int
	for _, e := range s.Events {
		if !w.contains(e.Tick) {
			continue
		}
		switch {
		case e.Kind == sim.Alighted:
			delivered++
		case e.Kind == sim.Departed && e.Floor == 1 && e.Load > 0:
			m.Departures++
			loadSum += e.Load
			if lastAny >= 0 {
				gaps = append(gaps, seconds(e.Tick-lastAny))
			}
			lastAny = e.Tick
			if prev, ok := lastByCar[e.Car]; ok {
				rtts = append(rtts, seconds(e.Tick-prev))
			}
			lastByCar[e.Car] = e.Tick
		}
	}
	m.Interval = mean(gaps)
	m.RTT = mean(rtts)
	if m.Departures > 0 {
		m.AvgLoad = float64(loadSum) / float64(m.Departures)
	}
	m.HC5 = float64(delivered) * 300 / w.seconds()

	u := energy.Run(s, w.From, w.To, energy.DefaultModel())
	m.EnergyWh, m.ReturnWh = u.DrawnWh, u.ReturnWh
	if delivered > 0 {
		m.WhPerPassenger = u.DrawnWh / float64(delivered)
		m.ReturnWhPerPassenger = u.ReturnWh / float64(delivered)
	}
	return m
}

func seconds(ticks int) float64 { return float64(ticks) * sim.TickSeconds }

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var sum float64
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}
