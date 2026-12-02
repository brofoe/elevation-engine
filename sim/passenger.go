package sim

import (
	"fmt"
	"math/rand/v2"
)

// Passenger is one person making one trip. Tick fields are 0 until the
// event happens (a passenger can't arrive and board in the same tick 0).
type Passenger struct {
	ID         int `json:"id"` // from 1
	Origin     int `json:"origin"`
	Dest       int `json:"dest"`
	ArriveTick int `json:"arriveTick"` // appeared at the landing
	BoardTick  int `json:"boardTick"`  // started boarding; waiting ends here
	AlightTick int `json:"alightTick"` // finished leaving the car
	Car        int `json:"car"`        // car taken, or NoCar
}

// Dir is the direction the passenger wants to travel.
func (p Passenger) Dir() Direction {
	if p.Dest > p.Origin {
		return Up
	}
	return Down
}

// Traffic generates passenger arrivals.
type Traffic interface {
	// NextGap returns seconds until the next arrival.
	NextGap(r *rand.Rand) float64
	// Trip returns the next passenger's origin and destination.
	Trip(r *rand.Rand, b Building) (origin, dest int)
}

// UpPeak is morning arrival traffic: Poisson arrivals at the lobby, each
// going to a floor chosen uniformly from those the group serves above it,
// as in the up-peak sizing method (equal floor populations).
type UpPeak struct {
	PerSecond float64 // mean arrival rate
}

func (u UpPeak) NextGap(r *rand.Rand) float64 { return r.ExpFloat64() / u.PerSecond }

func (UpPeak) Trip(r *rand.Rand, b Building) (int, int) {
	low := max(2, b.LowestServed)
	return 1, low + r.IntN(b.Floors-low+1)
}

// TwoWay is two-way traffic, such as the lunch peak: Poisson arrivals, each
// trip incoming (lobby to a floor above), outgoing (a floor above to the
// lobby) or interfloor (between two floors above the lobby), by the given
// shares; the rest of the trips are interfloor. Floors are chosen
// uniformly from those the group serves (equal floor populations). A
// group serving one floor above the lobby has no interfloor trips: they
// become outgoing.
type TwoWay struct {
	PerSecond float64 // mean arrival rate
	Incoming  float64 // share of trips from the lobby up, 0..1
	Outgoing  float64 // share of trips down to the lobby, 0..1
}

func (t TwoWay) NextGap(r *rand.Rand) float64 { return r.ExpFloat64() / t.PerSecond }

func (t TwoWay) Trip(r *rand.Rand, b Building) (int, int) {
	low := max(2, b.LowestServed)
	n := b.Floors - low + 1 // floors served above the lobby
	x := r.Float64()
	switch {
	case x < t.Incoming:
		return 1, low + r.IntN(n)
	case x < t.Incoming+t.Outgoing || n < 2:
		return low + r.IntN(n), 1
	}
	o := low + r.IntN(n)
	d := low + r.IntN(n-1)
	if d >= o {
		d++
	}
	return o, d
}

// waitQueue holds waiting passenger IDs at one landing, one queue per
// direction, oldest first.
type waitQueue [2][]int

func dirIndex(d Direction) int {
	if d == Down {
		return 1
	}
	return 0
}

// AddPassenger places a passenger at origin, wanting dest, at the current
// tick.
func (s *Simulation) AddPassenger(origin, dest int) error {
	if origin < 1 || origin > s.Building.Floors || dest < 1 || dest > s.Building.Floors {
		return fmt.Errorf("trip %d -> %d outside floors 1..%d", origin, dest, s.Building.Floors)
	}
	if origin == dest {
		return fmt.Errorf("trip %d -> %d goes nowhere", origin, dest)
	}
	if !s.Building.Serves(origin) || !s.Building.Serves(dest) {
		return fmt.Errorf("trip %d -> %d uses a floor in the express zone (served: 1 and %d..%d)",
			origin, dest, max(2, s.Building.LowestServed), s.Building.Floors)
	}
	p := Passenger{ID: len(s.Passengers) + 1, Origin: origin, Dest: dest, ArriveTick: s.Tick, Car: NoCar}
	s.Passengers = append(s.Passengers, p)
	q := &s.waiting[origin][dirIndex(p.Dir())]
	*q = append(*q, p.ID)
	s.emit(Event{Kind: PassengerArrived, Car: NoCar, Floor: origin, Target: dest, Passenger: p.ID})
	return nil
}

// SetTraffic starts generating arrivals from t, or stops when t is nil.
func (s *Simulation) SetTraffic(t Traffic) error {
	if u, ok := t.(UpPeak); ok && u.PerSecond <= 0 {
		return fmt.Errorf("arrival rate must be positive, got %v", u.PerSecond)
	}
	if w, ok := t.(TwoWay); ok {
		if w.PerSecond <= 0 {
			return fmt.Errorf("arrival rate must be positive, got %v", w.PerSecond)
		}
		if w.Incoming < 0 || w.Outgoing < 0 || w.Incoming+w.Outgoing > 1+1e-9 {
			return fmt.Errorf("traffic shares %v in and %v out must be 0 or more and add up to at most 1", w.Incoming, w.Outgoing)
		}
	}
	s.traffic = t
	if t != nil {
		s.nextArrival = float64(s.Tick)*TickSeconds + t.NextGap(s.Rand)
	}
	return nil
}

// passenger returns the passenger with the given ID.
func (s *Simulation) passenger(id int) *Passenger { return &s.Passengers[id-1] }

// generateArrivals adds every arrival due by the current tick.
func (s *Simulation) generateArrivals() {
	now := float64(s.Tick) * TickSeconds
	for s.traffic != nil && s.nextArrival <= now {
		origin, dest := s.traffic.Trip(s.Rand, s.Building)
		if err := s.AddPassenger(origin, dest); err != nil {
			panic(err) // a Traffic produced an impossible trip: programming error
		}
		s.nextArrival += s.traffic.NextGap(s.Rand)
	}
}

// popWaiting removes and returns the oldest passenger waiting at floor to
// travel in dir.
func (s *Simulation) popWaiting(floor int, dir Direction) (int, bool) {
	if dir == None {
		return 0, false
	}
	q := &s.waiting[floor][dirIndex(dir)]
	if len(*q) == 0 {
		return 0, false
	}
	id := (*q)[0]
	*q = (*q)[1:]
	return id, true
}

func (s *Simulation) waitingCount(floor int, dir Direction) int {
	if dir == None {
		return 0
	}
	return len(s.waiting[floor][dirIndex(dir)])
}
