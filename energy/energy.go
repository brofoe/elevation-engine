// Package energy estimates the electrical energy elevators use: each
// simulated trip from its motion, load and counterweight, and a design's
// year from its trips and standby power (ADR-0025). It reads a finished
// run's event log and does no I/O.
//
// The physical values are typical figures written from memory, not taken
// from a standard or a manufacturer. Status: UNVERIFIED. The estimate is
// for comparing designs and budgeting, not a guarantee of consumption.
package energy

import (
	"math"

	"github.com/brofoe/elevation-engine/sim"
)

// gravity in m/s².
const gravity = 9.81

// Model holds the physical assumptions of the estimate.
type Model struct {
	PersonKg float64 `json:"personKg"` // mass of one passenger (EN 81-20 uses 75 kg)
	// CarMassFactor is the empty car's mass (sling, platform, cab and
	// doors) as a multiple of the rated load.
	CarMassFactor float64 `json:"carMassFactor"`
	// Balance is the counterweight's balance: it weighs the empty car plus
	// this share of the rated load (traction lifts use 40-50%).
	Balance float64 `json:"balance"`
	// Friction is the guide, rope and sheave loss, as a force that is this
	// share of the weight of everything moving.
	Friction float64 `json:"friction"`
	// Efficiency is the drive, motor and machine efficiency, the same when
	// the motor drives (power in = work / efficiency) and when it brakes a
	// heavier side (power returned = work x efficiency, with a
	// regenerative drive).
	Efficiency float64 `json:"efficiency"`
	// StandbyW is one car's power when it isn't moving: controller, drive,
	// displays, and car light and fan switched off when idle.
	StandbyW float64 `json:"standbyW"`
}

// DefaultModel returns the typical values the estimate uses. Status:
// UNVERIFIED.
func DefaultModel() Model {
	return Model{PersonKg: 75, CarMassFactor: 1.2, Balance: 0.45, Friction: 0.02, Efficiency: 0.8, StandbyW: 150}
}

// Hop returns the electrical energy (Wh) a car draws for one trip of
// profile p, up or down, with persons aboard, and the energy a
// regenerative drive would return to the building while braking or while
// the heavier side runs down. Without a regenerative drive, that energy is
// burnt in a braking resistor.
//
// The machine's force along the travel is constant apart from inertia:
// the load against the counterweight, plus friction. Each phase of the
// trip (speeding up, cruising, braking) is netted separately.
func (m Model) Hop(p sim.Profile, up bool, ratedKg float64, persons int) (drawn, returned float64) {
	if p.Distance == 0 {
		return 0, 0
	}
	load := float64(persons) * m.PersonKg
	car := m.CarMassFactor * ratedKg
	cwt := car + m.Balance*ratedKg
	moving := car + load + cwt
	dir := 1.0
	if !up {
		dir = -1
	}
	force := (car+load-cwt)*gravity*dir + m.Friction*moving*gravity // N, along the travel
	kinetic := moving * p.PeakSpeed * p.PeakSpeed / 2               // J
	accel, cruise, brake := p.Phases()
	for _, work := range [3]float64{kinetic + force*accel, force * cruise, -kinetic + force*brake} {
		if work > 0 {
			drawn += work / m.Efficiency
		} else {
			returned -= work * m.Efficiency
		}
	}
	return drawn / 3600, returned / 3600
}

// PeakKW returns the most electrical power (kW) one car draws on trip p:
// its rated load going up, at the moment speed and acceleration together
// demand the most (ADR-0027). It is what standby power must supply for
// each car it runs. Motor starting current, regenerated power, other
// loads and margins are left to the electrical engineer. Status:
// UNVERIFIED, from the typical values of the model.
func (m Model) PeakKW(p sim.Profile, ratedKg float64) float64 {
	car := m.CarMassFactor * ratedKg
	cwt := car + m.Balance*ratedKg
	moving := car + ratedKg + cwt
	force := (car+ratedKg-cwt)*gravity + m.Friction*moving*gravity // N, steady, going up full
	peak := 0.0
	for t := 0.0; t < p.Duration; t += 0.02 {
		_, v, a := p.At(t)
		peak = math.Max(peak, (force+moving*a)*v)
	}
	return peak / m.Efficiency / 1000
}

// Use is the energy of the trips in part of a run.
type Use struct {
	Trips    int     `json:"trips"`    // car trips (departures), loaded or empty
	DrawnWh  float64 `json:"drawnWh"`  // energy drawn by the drives
	ReturnWh float64 `json:"returnWh"` // energy regenerative drives would return
}

// Run measures the trips that left in ticks [from, to) of a finished run,
// from its event log.
func Run(s *sim.Simulation, from, to int, m Model) Use {
	cfg := s.Config
	rated := float64(cfg.RatedLoadKg)
	if rated <= 0 {
		rated = float64(cfg.CarCapacity) * m.PersonKg
	}
	var u Use
	for _, e := range s.Events {
		if e.Kind != sim.Departed || e.Tick < from || e.Tick >= to || e.Target == e.Floor {
			continue
		}
		dist := math.Abs(float64(e.Target-e.Floor)) * cfg.FloorHeight
		d, r := m.Hop(sim.PlanTrip(dist, cfg.Motion), e.Target > e.Floor, rated, e.Load)
		u.Trips++
		u.DrawnWh += d
		u.ReturnWh += r
	}
	return u
}
